package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestManualOneIntegrity(t *testing.T) {
	for _, tc := range []struct{ name, problem string }{
		{"mismatch", "incompatible"}, {"duplicate", "duplicado"}, {"auxiliary", "A:G"}, {"reserved", "datos ajenos"}, {"missing", "unidad vacía"}, {"nested", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			base, src, dest := filepath.Join(dir, "base.xlsx"), filepath.Join(dir, "in.zip"), filepath.Join(dir, "out.xlsx")
			c03Base(t, base, "22:00")
			x := c03AnnexOne(t, "00:05", false, false)
			entries := map[string][]byte{"U4/Anexo 1.xlsx": x}
			switch tc.name {
			case "mismatch":
				entries = map[string][]byte{"U2/Anexo 1.xlsx": x}
			case "duplicate":
				entries["otra/U4/Anexo 1.xlsm"] = x
			case "nested":
				entries["U8.zip"] = poTestZip(t, map[string][]byte{"Anexo 1.xlsx": poC02Annex1Fixture(t, "8")})
			case "missing":
				f, e := excelize.OpenReader(bytes.NewReader(x))
				if e != nil {
					t.Fatal(e)
				}
				defer f.Close()
				c03SheetRow(t, f, "Horarios", "B9", "TS", "COD", "Ida", "Laboral", "Noche", "23:00", "00:10")
				b, e := f.WriteToBuffer()
				if e != nil {
					t.Fatal(e)
				}
				entries["U4/Anexo 1.xlsx"] = b.Bytes()
			default:
				f, e := excelize.OpenFile(base)
				if e != nil {
					t.Fatal(e)
				}
				defer f.Close()
				if tc.name == "auxiliary" {
					c03SheetRow(t, f, "Sheet1", "B3", "OLD")
					c03SheetRow(t, f, "Sheet1", "H3", "Nota de OLD")
				} else {
					if _, e = f.NewSheet("Cambios"); e != nil {
						t.Fatal(e)
					}
					c03SheetRow(t, f, "Cambios", "A1", "Manual")
				}
				if e = f.Save(); e != nil {
					t.Fatal(e)
				}
			}
			writeCodeFixture(t, src, poTestZip(t, entries))
			exportFixtureWrite(t, dest, "anterior")
			err := process(base, src, dest, func(string) {}, true)
			if tc.problem != "" {
				if err == nil || !strings.Contains(err.Error(), tc.problem) {
					t.Fatalf("esperaba %q, error %v", tc.problem, err)
				}
				assertExportBytes(t, dest, "anterior")
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			f, e := excelize.OpenFile(dest)
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			for cell, want := range map[string]string{"G3": "00:05:00", "A4": "8"} {
				if got, e := f.GetCellValue("Sheet1", cell); e != nil || got != want {
					t.Fatalf("%s=%q %v", cell, got, e)
				}
			}
		})
	}
}

func TestDepartureSchema(t *testing.T) {
	for _, tc := range []struct{ name, problem string }{{"swapped", "fuera de orden"}, {"hidden", ""}, {"ambiguous", "ambigua"}, {"missing", "A9"}, {"duplicate", "duplicado"}} {
		t.Run(tc.name, func(t *testing.T) {
			f, e := excelize.OpenReader(bytes.NewReader(poFixture(t, "2", "TS1", "USR1", false)))
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			switch tc.name {
			case "swapped":
				c03SheetRow(t, f, "Sheet1", "B7", "Codigo Usuario", "Codigo TS")
				c03SheetRow(t, f, "Sheet1", "B8", "USR1", "TS1")
			case "missing":
				c03SheetRow(t, f, "Sheet1", "B9", "TS1", "USR1", "Ida", "Laboral", "06:00")
			case "duplicate":
				c03SheetRow(t, f, "Sheet1", "J7", "Unidad")
			default:
				if _, e = f.NewSheet("Extra"); e != nil {
					t.Fatal(e)
				}
				c03SheetRow(t, f, "Extra", "A1", "Unidad", "Codigo TS", "Codigo Usuario", "Sentido", "Tipo Dia", "Hora Salida", "MH", "Periodo", "Tipo Bus")
				if tc.name == "hidden" {
					if e = f.SetSheetVisible("Extra", false); e != nil {
						t.Fatal(e)
					}
				}
			}
			rows, _, _, e := readDepartures(f, false)
			if tc.problem != "" {
				if e == nil || !strings.Contains(e.Error(), tc.problem) {
					t.Fatalf("esperaba %s, obtuvo %v", tc.problem, e)
				}
				return
			}
			if e != nil || len(rows) != 1 || rows[0][1] != "TS1" || rows[0][2] != "USR1" {
				t.Fatalf("%v %v", rows, e)
			}
		})
	}
}

func TestManualMixedArchive(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "all.zip"), filepath.Join(dir, "out.xlsx")
	writeCodeFixture(t, src, poTestZip(t, map[string][]byte{"U2.xlsx": poFixture(t, "2", "T2", "A", false), "U8.zip": poTestZip(t, map[string][]byte{"U8.xlsm": poFixture(t, "8", "T8", "B", false), "~$old.xlsx": []byte("ignore")})}))
	if e := processDepartureOutput(src, dst, false, 2, false, func(string) {}); e != nil {
		t.Fatal(e)
	}
	assertCoverageRows(t, dst, []string{"2", "8"})
	f, e := excelize.OpenFile(dst)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	for cell, want := range map[string]string{"D2": "T2", "D3": "A", "B10": "06:00:00", "C10": "C2D"} {
		if v, e := f.GetCellValue("U2_A", cell); e != nil || v != want {
			t.Fatalf("%s=%q %v", cell, v, e)
		}
	}
	assertNoExportTemps(t, dir)
}

func TestCommercialDuplicates(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	c03SheetRow(t, f, "Sheet1", "A1", "Unidad", "Codigo TS", "Codigo Usuario", "Sentido", "Tipo Dia", "Hora Inicio", "Tipo Bus")
	for i, v := range []string{"FS", "Ida", "Ida"} {
		c03SheetRow(t, f, "Sheet1", []string{"A2", "A3", "A4"}[i], "8", "TS", "X", v, "Laboral", "00:00", "B")
	}
	rows, _, x, e := readDepartures(f, true)
	if e != nil || x != 1 || len(rows) != 2 {
		t.Fatalf("%v %d %v", rows, x, e)
	}
	var log string
	reportDuplicates(rows, func(s string) { log += s })
	if !strings.Contains(log, "ADVERTENCIA") {
		t.Fatal(log)
	}
}

func TestCorruptOutputAndRecovery(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "out.zip")
	exportFixtureWrite(t, p, "truncado")
	if verifyArchive(p) == nil {
		t.Fatal("ZIP truncado aceptado")
	}
	jobs := []stagedExport{{path: p, stage: p + ".new", backup: p + ".old"}, {path: p + "2", stage: p + "2.new"}}
	journal, e := beginRecovery(jobs)
	if e != nil {
		t.Fatal(e)
	}
	data, e := os.ReadFile(journal)
	if e != nil {
		t.Fatal(e)
	}
	var items []recoveryEntry
	if e = json.Unmarshal(data, &items); e != nil || len(items) != 2 || items[0].Previous != jobs[0].backup {
		t.Fatalf("%v %v", items, e)
	}
	f := excelize.NewFile()
	defer f.Close()
	if e = saveChecked(f, filepath.Join(dir, "bad.xlsx"), "Sheet1", nil, []Row{{"2"}}); e == nil {
		t.Fatal("aceptó libro sin datos")
	}
}

func TestOriginalUnitsAndConvertedTogether(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "po.zip"), filepath.Join(dir, "out.xlsx")
	files := map[string][]byte{}
	for _, u := range []string{"2", "3", "4", "5"} {
		files["U"+u+"/Anexo 8.xlsx"] = poFixture(t, u, "TS"+u, "X"+u, false)
		files["U"+u+"/Anexo 4.xlsx"] = []byte("no debe utilizarse")
	}
	files["U8/Anexo 4.xlsx"] = poFixture(t, "8", "TS8", "X8", true)
	files["U8/Anexo 8.xlsx"] = []byte("no debe utilizarse")
	writeCodeFixture(t, src, poTestZip(t, files))
	units := []string{"2", "3", "4", "5", "8"}
	if e := processPOInput(poInput{archive: src, expected: units}, "", dst, dir, 0, false, false, func(string) {}); e != nil {
		t.Fatal(e)
	}
	assertCoverageRows(t, dst, units)
}

func TestCancelBeforePublishingBatch(t *testing.T) {
	dir := t.TempDir()
	var jobs []stagedExport
	for _, name := range []string{"one.xlsx", "two.xlsx"} {
		dst := filepath.Join(dir, name)
		exportFixtureWrite(t, dst, "original")
		job, e := prepareExport(dst, true)
		if e != nil {
			t.Fatal(e)
		}
		job.stage = dst + ".prepared"
		exportFixtureWrite(t, job.stage, "nuevo")
		jobs = append(jobs, job)
	}
	stopRequested.Store(true)
	defer stopRequested.Store(false)
	if e := publishExports(jobs); e == nil {
		t.Fatal("publicación no cancelada")
	}
	for _, j := range jobs {
		assertExportBytes(t, j.path, "original")
	}
	assertNoExportTemps(t, dir)
}
