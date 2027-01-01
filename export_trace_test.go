package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestTraceMixedPOAndPerUnit(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "PO-local.zip")
	dest := filepath.Join(dir, "consolidado.xlsx")
	u8 := h02Edit(t, poFixture(t, "8", "800", "801", true), func(f *excelize.File) {
		c03SheetRow(t, f, "Sheet1", "A4", "FECHA INICIO")
		c03SheetRow(t, f, "Sheet1", "A5", "FECHA TÉRMINO")
		c03SheetRow(t, f, "Sheet1", "A9", "8", "800", "", "Ida", "Laboral", "05:30:00", "", "", "C2D")
		c03SheetRow(t, f, "Sheet1", "A10", "8", "800", "801", "FS", "Laboral", "05:00:00", "", "", "C2D")
	})
	writeCodeFixture(t, archive, poTestZip(t, map[string][]byte{
		"U2/Anexo 8.xlsx": poFixture(t, "2", "200", "201", false),
		"U2/Anexo 4.xlsx": []byte("no aplicable"),
		"U8.zip":          poTestZip(t, map[string][]byte{"Anexo 4.xlsx": u8}),
	}))
	input := poInput{archive: archive, expected: []string{"2", "8"}}
	if e := processPOInput(input, "", dest, dir, 2, false, false, func(string) {}); e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		file  string
		cells map[string]string
	}{
		{dest, map[string]string{"B3": "Consolidado", "B5": "U2, U8", "B7": "3", "B8": "1", "B9": "1", "B13": "Anexo 8", "H13": "PO-local.zip", "I13": "U2/Anexo 8.xlsx", "B14": "Anexo 4", "E14": "2", "F14": "1", "G14": "1", "I14": "U8.zip/Anexo 4.xlsx", "B18": "Anexo 4", "D18": "U2/Anexo 4.xlsx"}},
		{filepath.Join(dir, "consolidado - por unidad", "PO 2026 U8 - Anexo 8.xlsx"), map[string]string{"B3": "Por unidad", "B6": "U8", "B7": "2", "B8": "1", "B9": "1", "A13": "8", "I13": "U8.zip/Anexo 4.xlsx"}},
	} {
		f, e := excelize.OpenFile(tc.file)
		if e != nil {
			t.Fatal(e)
		}
		for coord, want := range tc.cells {
			got, e := f.GetCellValue(departureTraceSheet, coord)
			if e != nil || got != want {
				t.Fatalf("%s %s: %q!=%q, %v", tc.file, coord, got, want, e)
			}
		}
		r, e := f.GetRows(departureTraceSheet)
		if e != nil {
			t.Fatal(e)
		}
		for _, row := range r {
			for _, v := range row {
				if strings.Contains(v, dir) {
					t.Fatal("ruta de usuario expuesta", v)
				}
			}
		}
		parsed, _, _, e := readDepartures(f, false)
		if e != nil || len(parsed) == 0 {
			t.Fatalf("relectura Anexo8: %d %v", len(parsed), e)
		}
		f.Close()
	}
}

func TestTraceAnexo1PreservedUnits(t *testing.T) {
	dir := t.TempDir()
	base, archive, dest := filepath.Join(dir, "base.xlsx"), filepath.Join(dir, "source.zip"), filepath.Join(dir, "out.xlsx")
	h01Base(t, base)
	writeCodeFixture(t, archive, poTestZip(t, map[string][]byte{"U4/Anexo 1.xlsx": h01Annex(t, "4", "4")}))
	if e := process(base, archive, dest, func(string) {}); e != nil {
		t.Fatal(e)
	}
	f, e := excelize.OpenFile(dest)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	for cell, want := range map[string]string{"B8": "source.zip", "B16": "base.xlsx", "E19": "U4/Anexo 1.xlsx", "A24": "4", "B24": "1", "C24": "1", "D24": "1", "A25": "5", "B25": "1", "C25": "0", "D25": "1", "E25": "Conservado desde Excel base; vigencia no confirmada"} {
		got, e := f.GetCellValue("Control actualización", cell)
		if e != nil || got != want {
			t.Fatalf("%s: %q!=%q, %v", cell, got, want, e)
		}
	}
}

func TestTraceOriginRedactsLocalDirectories(t *testing.T) {
	for in, want := range map[string]string{"C:\\Users\\Operador\\Documents\\PO.xlsx": "PO.xlsx", "/home/private/PO.zip": "PO.zip", "": "No informado"} {
		if got := traceFilename(in); got != want {
			t.Fatalf("origen %q != %q", got, want)
		}
	}
}

func TestTraceRejectsTamperedReport(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	rows := []Departure{{"8", "800", "801", "Ida", "Laboral", "06:00:00", "", "", "C2D"}}
	trace := departureTrace{mode: "Anexo 4 → 8", coverage: "Parcial", sources: map[string]traceSource{"8": {unit: "8", archive: "PO.zip", member: "U8/Anexo 4.xlsx", annex: "Anexo 4", fs: 2, departures: 1}}}
	report := departureTraceRows(trace, rows, "Consolidado")
	if e := writeDepartureTrace(f, report); e != nil {
		t.Fatal(e)
	}
	if e := validateDepartureTrace(f, report); e != nil {
		t.Fatal(e)
	}
	if e := f.SetCellValue(departureTraceSheet, "F13", 99); e != nil {
		t.Fatal(e)
	}
	if e := validateDepartureTrace(f, report); e == nil {
		t.Fatal("aceptó FS alteradas")
	}
}
