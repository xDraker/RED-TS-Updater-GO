package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"github.com/xuri/excelize/v2"
)

// Verify the full integrated entry point, not only workbook generation.
// All inputs are synthetic; U2 must use the published Anexo 8, U8 the Anexo 4,
// and the integrated ZIP must contain matching consolidated and unit outputs.
func TestQualityIntegratedZipMatchesUnitExports(t *testing.T) {
	stopRequested.Store(false)
	defer stopRequested.Store(false)
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "PO-fixture.zip"), filepath.Join(dir, "resultado.zip")
	u2 := h02Edit(t, poFixture(t, "2", "TS2", "BUS1", false), func(f *excelize.File) {
		c03SheetRow(t, f, "Sheet1", "A8", "2", "TS2", "BUS1", "Ida", "Laboral", "00:00:00", "MH-original", "P-original", "C2D")
	})
	u8 := h02Edit(t, fixtureInjection(t, "8", "TS8Y", "BUS1Y", "PARADA-QA"), func(f *excelize.File) {
		c03SheetRow(t, f, "Sheet1", "A8", "8", "TS8Y", "BUS1Y", "Ida", "Laboral", "05:29:59", "", "", "C2D", "PARADA-QA")
		c03SheetRow(t, f, "Sheet1", "A9", "8", "TS8", "BUS1", "Ret", "Sábado", "23:59:59", "", "", "C2D", "")
		c03SheetRow(t, f, "Sheet1", "A10", "8", "TS8", "BUS1", "FS", "Laboral", "05:00:00", "", "", "C2D", "")
	})
	data := poTestZip(t, map[string][]byte{
		"U2/Anexo 1.xlsx": h01Annex(t, "2", "2"),
		"U2/Anexo 8.xlsx": u2,
		"U2/Anexo 4.xlsx": []byte("no corresponde: no debe abrirse"),
		"U8.zip": poTestZip(t, map[string][]byte{
			"Anexo 1.xlsx": h01Annex(t, "8", "8"),
			"Anexo 3.xlsx": poFixture(t, "8", "TS8Y", "BUS1", false),
			"Anexo 4.xlsx": u8,
		}),
	})
	writeCodeFixture(t, src, data)
	if e := integratedPO(src, "", dst, 2, false, true, [2]bool{true, true}, func(string) {}, []string{"2", "8"}); e != nil {
		t.Fatal(e)
	}
	z, e := zip.OpenReader(dst)
	if e != nil {
		t.Fatal(e)
	}
	defer z.Close()
	names := make([]string, 0, len(z.File))
	files := map[string]*zip.File{}
	for _, entry := range z.File {
		names = append(names, entry.Name)
		files[entry.Name] = entry
	}
	sort.Strings(names)
	unitDir := "Anexos 8 consolidado - por unidad/"
	expectedNames := []string{unitDir + "PO 2026 U2 - Anexo 8.xlsx", unitDir + "PO 2026 U8 - Anexo 8.xlsx", "Anexos 8 consolidado.xlsx", "Horarios RED-TS.xlsx"}
	sort.Strings(expectedNames)
	if !reflect.DeepEqual(names, expectedNames) {
		t.Fatalf("inventario ZIP %v != %v", names, expectedNames)
	}
	open := func(name string) *excelize.File {
		t.Helper()
		r, e := files[name].Open()
		if e != nil {
			t.Fatal(e)
		}
		defer r.Close()
		f, e := excelize.OpenReader(r)
		if e != nil {
			t.Fatal(e)
		}
		return f
	}
	summary := open("Horarios RED-TS.xlsx")
	rows, e := readRows(summary, summary.GetSheetList()[0], 3, false)
	summary.Close()
	if e != nil || len(rows) != 2 || rows[0][0] != "2" || rows[1][0] != "8" || rows[0][1] != "BUS1" || rows[0][5] != "06:23:05" || rows[1][6] != "23:58:49" {
		t.Fatalf("Anexo 1: %v %v", rows, e)
	}
	consolidated := open("Anexos 8 consolidado.xlsx")
	defer consolidated.Close()
	got, _, _, e := readDepartures(consolidated, false)
	if e != nil {
		t.Fatal(e)
	}
	want := []Departure{
		{"2", "TS2", "BUS1", "Ida", "Laboral", "00:00:00", "MH-original", "P-original", "C2D"},
		{"8", "TS8", "BUS1", "Retorno", "Sábado", "23:59:59", "", "", "C2D"},
		{"8", "TS8Y", "BUS1Y", "Ida", "Laboral", "05:29:59", "", "", "C2D", "PARADA-QA"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("consolidado %v != %v", got, want)
	}
	for cell, v := range map[string]string{"B7": "3", "B8": "1", "B13": "Anexo 8", "B14": "Anexo 4"} {
		actual, e := consolidated.GetCellValue(departureTraceSheet, cell)
		if e != nil || actual != v {
			t.Fatalf("control %s=%q != %q (%v)", cell, actual, v, e)
		}
	}
	for _, unit := range []string{"2", "8"} {
		f := open(unitDir + "PO 2026 U" + unit + " - Anexo 8.xlsx")
		perUnit, _, _, e := readDepartures(f, false)
		f.Close()
		var subset []Departure
		for _, d := range got {
			if d[0] == unit {
				subset = append(subset, d)
			}
		}
		if e != nil || !reflect.DeepEqual(perUnit, subset) {
			t.Fatalf("U%s %v != %v (%v)", unit, perUnit, subset, e)
		}
	}
	after, e := os.ReadFile(src)
	if e != nil || !bytes.Equal(after, data) {
		t.Fatal("ZIP de origen modificado")
	}
	assertNoExportTemps(t, dir)
}

// Optional reproducible real-data gate. It never downloads or publishes data.
// The known official archive must be supplied explicitly; destination must
// not exist, and all normal transactional validations remain active.
func TestQualityOfficialPO(t *testing.T) {
	source := os.Getenv("REDTS_QA_PO_ZIP")
	if source == "" {
		t.Skip("set REDTS_QA_PO_ZIP to the verified 12Dic2026 local archive")
	}
	stopRequested.Store(false)
	defer stopRequested.Store(false)
	f, e := os.Open(source)
	if e != nil {
		t.Fatal(e)
	}
	h := sha256.New()
	_, e = io.Copy(h, f)
	f.Close()
	if e != nil {
		t.Fatal(e)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != "f79e4f8d8ffc588248a1cee5c491c5bb7e5725bd1ec9e6e89284eb3ca203d94b" {
		t.Fatalf("SHA ZIP no coincide: %s", got)
	}
	dest := os.Getenv("REDTS_QA_OUTPUT_DIRECTORY")
	if dest == "" {
		dest = filepath.Join(t.TempDir(), "resultado")
	}
	if _, e = os.Stat(dest); !os.IsNotExist(e) {
		t.Fatal("la carpeta de salida debe ser nueva")
	}
	if e = integratedPO(source, "", dest, 0, false, false, [2]bool{true, true}, func(string) {}); e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		name, sheet  string
		start, count int
	}{{"Horarios RED-TS.xlsx", "Horarios RED-Transantiago", 3, 1982}, {"Anexos 8 consolidado.xlsx", "Salidas", 8, 142030}} {
		f, e := excelize.OpenFile(filepath.Join(dest, tc.name))
		if e != nil {
			t.Fatal(e)
		}
		rows, e := f.Rows(tc.sheet)
		if e != nil {
			f.Close()
			t.Fatal(e)
		}
		line, n := 0, 0
		units := map[string]bool{}
		for rows.Next() {
			line++
			r, e := rows.Columns(excelize.Options{RawCellValue: true})
			if e != nil {
				rows.Close()
				f.Close()
				t.Fatal(e)
			}
			if line >= tc.start && val(r, 0) != "" {
				n++
				units[val(r, 0)] = true
			}
		}
		e = rows.Error()
		rows.Close()
		if e != nil || n != tc.count || len(units) != 15 {
			f.Close()
			t.Fatalf("%s filas %d unidades %d error %v", tc.name, n, len(units), e)
		}
		for _, unit := range []string{"2", "3", "4", "5", "8", "9", "10", "11", "12", "13", "14", "15", "16", "18", "19"} {
			if !units[unit] {
				t.Fatalf("falta U%s en %s", unit, tc.name)
			}
		}
		if tc.sheet == "Salidas" {
			fs, e := f.GetCellValue(departureTraceSheet, "B8")
			if e != nil || fs != "193119" {
				t.Fatalf("FS: %q %v", fs, e)
			}
		}
		f.Close()
		t.Log(fmt.Sprintf("%s: %d filas, %d unidades", tc.name, n, len(units)))
	}
}
