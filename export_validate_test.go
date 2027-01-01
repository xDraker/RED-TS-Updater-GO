package main

import (
	"archive/zip"
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestCheckedDepartureExportRejectsChangedWorkbook(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "salida.xlsx")
	rows := []Departure{
		{"8", "807Y", "B07Y", "Ida", "Laboral", "00:00:00", "MH", "P", "B2", "PA1"},
		{"8", "807Y", "B07Y", "Retorno", "Laboral", "23:59:59", "", "", "B2", "PA2"},
		{"8", "810", "B10", "Ida", "Domingo", "05:30:00", "", "", "B2"},
	}
	meta := AnnexMeta{Unit: "8", Year: "2026", From: "01-12-2026", To: "31-12-2026", Capacities: [][]string{{"B2", "90"}}}
	metas := map[string]AnnexMeta{"8": meta}
	log := func(string) {}
	if e := saveDepartureOutputs(rows, meta, metas, dest, true, 0, false, log); e != nil {
		t.Fatal(e)
	}
	prior, e := os.ReadFile(dest)
	if e != nil {
		t.Fatal(e)
	}
	validate := func(f *excelize.File) error { return validateDepartureWorkbook(f, rows, meta, metas, true, false) }
	corruptions := map[string]func(*excelize.File) error{
		"código intercambiado":  func(f *excelize.File) error { return f.SetCellValue("Salidas", "C8", "807Y") },
		"hora modificada":       func(f *excelize.File) error { return f.SetCellValue("Salidas", "F8", "00:01:00") },
		"capacidad modificada":  func(f *excelize.File) error { return f.SetCellValue("Capacidades", "D2", 91) },
		"itinerario perdido":    func(f *excelize.File) error { return f.DeleteSheet("B10") },
		"itinerario modificado": func(f *excelize.File) error { return f.SetCellValue("B07Y", "D10", "00:01:00") },
		"inyectado modificado":  func(f *excelize.File) error { return f.SetCellValue(injectionSheet, "H2", "PA9") },
		"tipo día modificado":   func(f *excelize.File) error { return f.SetCellValue("B07Y", "B7", "Domingo") },
	}
	for name, edit := range corruptions {
		t.Run(name, func(t *testing.T) {
			e := writeExport(dest, true, func(stage string) error {
				f, e := excelize.OpenFile(dest)
				if e != nil {
					return e
				}
				defer f.Close()
				if e = edit(f); e != nil {
					return e
				}
				return saveCheckedWorkbook(f, stage, validate)
			})
			if e == nil {
				t.Fatal("aceptó exportación alterada")
			}
			got, e := os.ReadFile(dest)
			if e != nil || sha256.Sum256(got) != sha256.Sum256(prior) {
				t.Fatal("salida anterior modificada")
			}
			assertNoExportTemps(t, dir)
		})
	}
}

func TestCheckedAnexo1RejectsDifferentRecord(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "control.xlsx")
	f := excelize.NewFile()
	defer f.Close()
	rows := []Row{{"4", "G13", "Ida", "Laboral", "1", "05:30:00", "23:59:00"}}
	if e := f.SetSheetRow("Sheet1", "A2", &[]string{"Unidad", "Código Usuario", "Sentido", "Tipo Día", "Tramo Horario", "Hora Inicio Servicio", "Hora Término Servicio"}); e != nil {
		t.Fatal(e)
	}
	sources := []Source{{Unit: "4", From: "01/12/2026", To: "31/12/2026", File: "legacy-Am\x82ricas.xlsx", Count: 1}}
	if e := writeOutput(f, "Sheet1", nil, rows, sources, nil); e != nil {
		t.Fatal(e)
	}
	validate := func(w *excelize.File) error { return validateAnexo1(w, "Sheet1", rows, sources, nil, true) }
	if e := saveCheckedWorkbook(f, dest, validate); e != nil {
		t.Fatal(e)
	}
	e := writeExport(dest, true, func(stage string) error {
		w, e := excelize.OpenFile(dest)
		if e != nil {
			return e
		}
		defer w.Close()
		if e = w.SetCellValue("Sheet1", "B3", "G16"); e != nil {
			return e
		}
		return saveCheckedWorkbook(w, stage, validate)
	})
	if e == nil {
		t.Fatal("aceptó cambio de servicio")
	}
	if e := checkWorkbook(dest, validate); e != nil {
		t.Fatal("salida anterior sin validar", e)
	}
	assertNoExportTemps(t, dir)
}

func TestCheckedZipRejectsDifferentInventoryAndContent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.zip")
	expected := map[string]zipMemberDigest{"U4/test.xlsx": {3, sha256.Sum256([]byte("abc"))}}
	for _, tc := range []struct {
		name    string
		members []string
		data    string
		valid   bool
	}{
		{"valido", []string{"U4/test.xlsx"}, "abc", true},
		{"distinto", []string{"U4/test.xlsx"}, "abd", false},
		{"faltante", nil, "abc", false},
		{"duplicado", []string{"U4/test.xlsx", "U4/test.xlsx"}, "abc", false},
		{"ruta", []string{"otra.xlsx"}, "abc", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, e := os.Create(path)
			if e != nil {
				t.Fatal(e)
			}
			z := zip.NewWriter(f)
			for _, n := range tc.members {
				w, e := z.Create(n)
				if e != nil {
					t.Fatal(e)
				}
				if _, e = w.Write([]byte(tc.data)); e != nil {
					t.Fatal(e)
				}
			}
			if e = z.Close(); e != nil {
				t.Fatal(e)
			}
			if e = f.Close(); e != nil {
				t.Fatal(e)
			}
			if e = validateExportZip(path, expected); (e == nil) != tc.valid {
				t.Fatalf("resultado %v", e)
			}
		})
	}
}
