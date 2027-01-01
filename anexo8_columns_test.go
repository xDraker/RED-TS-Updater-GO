package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

var h05Headers = []string{"Unidad", "Código TS Servicio", "Código Usuario Servicio", "Sentido", "Tipo Día", "Hora Salida", "MH", "Período", "Tipo Bus"}
var h05Values = []string{"4", "TS407", "G13", "Ida", "Laboral", "05:29:59", "M1", "P2", "C2D"}

func h05Fixture(t *testing.T, path string, order []int, override func([]string, []string), duplicateSheet bool) {
	t.Helper()
	f, err := excelize.OpenReader(bytes.NewReader(poFixture(t, "4", "TS407", "G13", false)))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	header, row := make([]string, 0, len(order)), make([]string, 0, len(order))
	for _, i := range order {
		if i < 0 {
			header, row = append(header, "Observación ajena"), append(row, "No corresponde a una columna operacional")
		} else {
			header, row = append(header, h05Headers[i]), append(row, h05Values[i])
		}
	}
	if override != nil {
		override(header, row)
	}
	for _, sheet := range []string{"Sheet1", "Otra tabla"} {
		if sheet == "Otra tabla" {
			if !duplicateSheet {
				break
			}
			if _, err := f.NewSheet(sheet); err != nil {
				t.Fatal(err)
			}
		}
		if err := f.SetSheetRow(sheet, "A7", &header); err != nil {
			t.Fatal(err)
		}
		if err := f.SetSheetRow(sheet, "A8", &row); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
}

func TestH05OriginalAnnex8HeaderOrder(t *testing.T) {
	stopRequested.Store(false)
	for _, tc := range []struct {
		name  string
		order []int
	}{
		{"canonical", []int{0, 1, 2, 3, 4, 5, 6, 7, 8}},
		{"swapped_TS_usuario", []int{0, 2, 1, 3, 4, 5, 6, 7, 8}},
		{"reordered_all_with_extra", []int{-1, 7, 2, 8, 5, 3, 0, 6, 4, 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src, dst := filepath.Join(dir, "anexo8.xlsx"), filepath.Join(dir, "out.xlsx")
			h05Fixture(t, src, tc.order, nil, false)
			before, err := os.ReadFile(src)
			if err != nil {
				t.Fatal(err)
			}
			if err := processDepartureOutput(src, dst, false, 0, true, func(string) {}); err != nil {
				t.Fatal(err)
			}
			f, err := excelize.OpenFile(dst)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			records, _, _, err := readDepartures(f, false)
			if err != nil || len(records) != 1 {
				t.Fatalf("records=%v err=%v", records, err)
			}
			for i, want := range h05Values {
				if records[0][i] != want {
					t.Fatalf("%s: obtuvo %q, esperaba %q", h05Headers[i], records[0][i], want)
				}
			}
			raw, err := f.GetRows("Salidas")
			if err != nil || len(raw) != 8 || val(raw[7], 1) != "TS407" || val(raw[7], 2) != "G13" {
				t.Fatalf("columnas exportadas incorrectas: %v, %v", raw, err)
			}
			after, err := os.ReadFile(src)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatal("la fuente se modificó")
			}
		})
	}
}

func TestH05RejectInvalidAnnex8HeaderWithoutPublishing(t *testing.T) {
	stopRequested.Store(false)
	order := []int{0, 1, 2, 3, 4, 5, 6, 7, 8}
	for _, tc := range []struct {
		name           string
		override       func([]string, []string)
		duplicateSheet bool
		want           string
	}{
		{"missing_usuario", func(h, _ []string) { h[2] = "Desconocido" }, false, "Código Usuario"},
		{"duplicate_ts", func(h, _ []string) { h[2] = "Codigo TS" }, false, "encabezado duplicado"},
		{"duplicate_usuario", func(h, _ []string) { h[1] = "Codigo Usuario" }, false, "encabezado duplicado"},
		{"missing_tipo_bus", func(h, _ []string) { h[8] = "Otro" }, false, "Tipo Bus"},
		{"second_table", nil, true, "ambiguo"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src, dst := filepath.Join(dir, "anexo8.xlsx"), filepath.Join(dir, "out.xlsx")
			h05Fixture(t, src, order, tc.override, tc.duplicateSheet)
			backup := []byte("salida anterior protegida")
			if err := os.WriteFile(dst, backup, 0600); err != nil {
				t.Fatal(err)
			}
			err := processDepartureOutput(src, dst, false, 0, true, func(string) {})
			if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "anexo8.xlsx") {
				t.Fatalf("esperaba %q, obtuvo %v", tc.want, err)
			}
			after, e := os.ReadFile(dst)
			if e != nil || !bytes.Equal(backup, after) {
				t.Fatal("se reemplazó la salida anterior")
			}
		})
	}
}

func TestH05MovedHourReportsActualColumn(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "anexo8.xlsx"), filepath.Join(dir, "out.xlsx")
	h05Fixture(t, src, []int{5, 1, 2, 3, 4, 0, 6, 7, 8}, func(_, r []string) { r[0] = "NO_ES_HORA" }, false)
	err := processDepartureOutput(src, dst, false, 0, false, func(string) {})
	if err == nil || !strings.Contains(err.Error(), "A8") || !strings.Contains(err.Error(), "NO_ES_HORA") {
		t.Fatalf("error de hora inesperado: %v", err)
	}
	if _, e := os.Stat(dst); !os.IsNotExist(e) {
		t.Fatal("publicó salida inválida")
	}
}
