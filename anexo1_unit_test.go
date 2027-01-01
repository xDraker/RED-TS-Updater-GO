package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func h01Annex(t *testing.T, metadata string, units ...string) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	s := "Sheet1"
	if metadata != "" {
		c03SheetRow(t, f, s, "A1", "ANEXO-PO N°1: HORARIOS DE OPERACIÓN")
		c03SheetRow(t, f, s, "A2", "UNIDAD DE SERVICIOS", "", "", metadata)
	}
	c03SheetRow(t, f, s, "A6", "Unidad", "Código TS", "Código Usuario", "Sentido", "Tipo Día", "Tramo Horario", "Hora Inicio", "Hora Término")
	for i, u := range units {
		c03SheetRow(t, f, s, "A"+strconv.Itoa(7+i), u, "TS"+u, "BUS"+strconv.Itoa(1+i), "Ida", "Laboral", "Diurno", "06:23:05", "23:58:49")
	}
	b, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func h01Base(t *testing.T, file string) {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	s := "Sheet1"
	c03SheetRow(t, f, s, "A2", "Unidad", "Código Usuario", "Sentido", "Tipo Día", "Tramo Horario", "Hora Inicio", "Hora Término")
	c03SheetRow(t, f, s, "A3", "04", "BUS1", "Ida", "Laboral", "Diurno", "05:00", "23:00")
	c03SheetRow(t, f, s, "A4", "5", "OTRO", "Ida", "Laboral", "Diurno", "07:00", "22:00")
	if err := f.SaveAs(file); err != nil {
		t.Fatal(err)
	}
}

func TestH01RejectsContradictoryAnnexOneUnits(t *testing.T) {
	stopRequested.Store(false)
	cases := []struct {
		name, member, metadata string
		units                  []string
		want                   string
	}{
		{"path_vs_rows", "U4/Anexo 1.xlsx", "", []string{"5"}, "U5"},
		{"metadata_vs_path", "U4/Anexo 1.xlsx", "5", []string{"4"}, "metadatos"},
		{"metadata_vs_rows", "Anexo 1.xlsx", "4", []string{"5"}, "U5"},
		{"mixed_units", "U4/Anexo 1.xlsx", "4", []string{"4", "5"}, "U5"},
		{"conflicting_path", "U4/PO U5 - Anexo 1.xlsx", "5", []string{"5"}, "contradictorias"},
		{"no_declaration", "Anexo 1.xlsx", "", []string{"4"}, "no identificada"},
		{"invalid_metadata", "U4/Anexo 1.xlsx", "DESCONOCIDA", []string{"4"}, "metadatos inválida"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src, base, dst := filepath.Join(dir, "source.zip"), filepath.Join(dir, "base.xlsx"), filepath.Join(dir, "out.xlsx")
			writeCodeFixture(t, src, poTestZip(t, map[string][]byte{tc.member: h01Annex(t, tc.metadata, tc.units...)}))
			h01Base(t, base)
			baseBefore, _ := os.ReadFile(base)
			zipBefore, _ := os.ReadFile(src)
			for name, run := range map[string]func() error{
				"manual": func() error { return process(base, src, dst, func(string) {}) },
				"po":     func() error { return processPO1(src, dst, func(string) {}, base) },
			} {
				t.Run(name, func(t *testing.T) {
					previous := []byte("salida anterior")
					writeCodeFixture(t, dst, previous)
					err := run()
					if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "Anexo 1.xlsx") {
						t.Fatalf("esperaba %q: %v", tc.want, err)
					}
					after, e := os.ReadFile(dst)
					if e != nil || !bytes.Equal(after, previous) {
						t.Fatal("salida alterada")
					}
				})
			}
			baseAfter, _ := os.ReadFile(base)
			zipAfter, _ := os.ReadFile(src)
			if !bytes.Equal(baseAfter, baseBefore) || !bytes.Equal(zipAfter, zipBefore) {
				t.Fatal("fuente alterada")
			}
		})
	}
}
func TestH01CanonicalUnitPreservesUnrelatedServices(t *testing.T) {
	stopRequested.Store(false)
	for _, tc := range []struct{ name, member, metadata, unit string }{
		{"all_match", "U04/PO U4 - Anexo 1.xlsx", "U04", "04"},
		{"only_path", "U4/Anexo 1.xlsx", "", "4"},
		{"only_metadata", "Anexo 1.xlsx", "U4", "U4"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src, base, dst := filepath.Join(dir, "s.zip"), filepath.Join(dir, "base.xlsx"), filepath.Join(dir, "out.xlsx")
			h01Base(t, base)
			writeCodeFixture(t, src, poTestZip(t, map[string][]byte{tc.member: h01Annex(t, tc.metadata, tc.unit)}))
			for _, run := range []func() error{
				func() error { return process(base, src, dst, func(string) {}) },
				func() error { return processPO1(src, dst, func(string) {}, base) },
			} {
				if err := run(); err != nil {
					t.Fatal(err)
				}
				f, err := excelize.OpenFile(dst)
				if err != nil {
					t.Fatal(err)
				}
				rows, err := readRows(f, f.GetSheetList()[0], 3, false)
				f.Close()
				if err != nil || len(rows) != 2 || rows[0][0] != "4" || rows[0][1] != "BUS1" || rows[0][5] != "06:23:05" || rows[1] != (Row{"5", "OTRO", "Ida", "Laboral", "Diurno", "07:00", "22:00"}) {
					t.Fatalf("filas incorrectas: %v, %v", rows, err)
				}
			}
		})
	}
}
func TestH01NestedPORejectsConflictingUnits(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "po.zip"), filepath.Join(dir, "out.xlsx")
	nested := poTestZip(t, map[string][]byte{"U5/Anexo 1.xlsx": h01Annex(t, "5", "5")})
	writeCodeFixture(t, src, poTestZip(t, map[string][]byte{"U4.zip": nested}))
	err := processPO1(src, dst, func(string) {})
	if err == nil || !strings.Contains(err.Error(), "U4.zip/U5/Anexo 1.xlsx") || !strings.Contains(err.Error(), "contradictorias") {
		t.Fatalf("error inesperado: %v", err)
	}
	if _, e := os.Stat(dst); !os.IsNotExist(e) {
		t.Fatal("publicó salida")
	}
}
