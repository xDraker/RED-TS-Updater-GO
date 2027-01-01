package main

import (
	"bytes"
	"github.com/xuri/excelize/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func h03Base(t *testing.T, path string, formula, retired bool) {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	s := "Sheet1"
	c03SheetRow(t, f, s, "A2", "Unidad", "Código Usuario", "Sentido", "Tipo Día", "Tramo Horario", "Hora Inicio", "Hora Término", "Dato auxiliar", "Cantidad", "Vigente")
	c03SheetRow(t, f, s, "A3", "4", "ZZZ", "Ida", "Laboral", "Diurno", "05:00", "23:00", "aux Z", 17, true)
	c03SheetRow(t, f, s, "A5", "04", "BUS1", "Ida", "Laboral", "Diurno", "06:00", "22:00", "aux B", 21, false)
	style, e := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Color: "FF0000"}})
	if e != nil {
		t.Fatal(e)
	}
	if e = f.SetCellStyle(s, "H5", "H5", style); e != nil {
		t.Fatal(e)
	}
	if formula {
		if e = f.SetCellFormula(s, "K5", "=I5+1"); e != nil {
			t.Fatal(e)
		}
	}
	if retired {
		c03SheetRow(t, f, s, "A6", "4", "OLD", "Ida", "Laboral", "Diurno", "05:00", "23:00", "no perder")
	}
	if e = f.SaveAs(path); e != nil {
		t.Fatal(e)
	}
}
func h03Input(t *testing.T, path string) {
	raw := h02Edit(t, h01Annex(t, "4", "4", "4", "4"), func(f *excelize.File) {
		c03SheetRow(t, f, "Sheet1", "C7", "BUS1")
		c03SheetRow(t, f, "Sheet1", "C8", "AAA")
		c03SheetRow(t, f, "Sheet1", "C9", "ZZZ")
	})
	writeCodeFixture(t, path, poTestZip(t, map[string][]byte{"U4/Anexo 1.xlsx": raw}))
}
func TestH03AuxiliaryFollowsIdentity(t *testing.T) {
	for _, mode := range []string{"manual", "po"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			base, src, dst := filepath.Join(dir, "base.xlsx"), filepath.Join(dir, "source.zip"), filepath.Join(dir, "out.xlsx")
			h03Base(t, base, false, false)
			h03Input(t, src)
			var e error
			if mode == "manual" {
				e = process(base, src, dst, func(string) {})
			} else {
				e = processPO1(src, dst, func(string) {}, base)
			}
			if e != nil {
				t.Fatal(e)
			}
			f, e := excelize.OpenFile(dst)
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			for _, tc := range []struct{ cell, want string }{{"B3", "AAA"}, {"H3", ""}, {"I3", ""}, {"J3", ""}, {"B4", "BUS1"}, {"H4", "aux B"}, {"I4", "21"}, {"J4", "0"}, {"B5", "ZZZ"}, {"H5", "aux Z"}, {"I5", "17"}, {"J5", "1"}} {
				got, e := f.GetCellValue("Sheet1", tc.cell, excelize.Options{RawCellValue: true})
				if e != nil || got != tc.want {
					t.Errorf("%s = %q, esperaba %q: %v", tc.cell, got, tc.want, e)
				}
			}
			st, e := f.GetCellStyle("Sheet1", "H4")
			if e != nil {
				t.Fatal(e)
			}
			style, e := f.GetStyle(st)
			if e != nil || style.Font == nil || !style.Font.Bold {
				t.Fatal("estilo auxiliar no preservado")
			}
		})
	}
}
func TestH03AmbiguousAuxiliaryPreservesPriorOutput(t *testing.T) {
	for _, tc := range []struct {
		name             string
		formula, retired bool
		want             string
	}{{"formula", true, false, "fórmula"}, {"retired", false, true, "sin correspondencia"}} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			base, src, dst := filepath.Join(dir, "base.xlsx"), filepath.Join(dir, "source.zip"), filepath.Join(dir, "out.xlsx")
			h03Base(t, base, tc.formula, tc.retired)
			h03Input(t, src)
			before, _ := os.ReadFile(base)
			old := []byte("salida anterior")
			writeCodeFixture(t, dst, old)
			e := process(base, src, dst, func(string) {})
			if e == nil || !strings.Contains(e.Error(), tc.want) {
				t.Fatalf("diagnóstico esperado %q: %v", tc.want, e)
			}
			after, _ := os.ReadFile(dst)
			baseAfter, _ := os.ReadFile(base)
			if !bytes.Equal(after, old) || !bytes.Equal(before, baseAfter) {
				t.Fatal("salida o fuente alterada")
			}
		})
	}
}

func TestH03TransferAndOrphanAreNotAssigned(t *testing.T) {
	for _, tc := range []struct {
		name   string
		orphan bool
	}{{"transfer", false}, {"orphan", true}} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			base, src, dst := filepath.Join(dir, "base.xlsx"), filepath.Join(dir, "source.zip"), filepath.Join(dir, "out.xlsx")
			f := excelize.NewFile()
			c03SheetRow(t, f, "Sheet1", "A2", "Unidad", "Código Usuario", "Sentido", "Tipo Día", "Tramo Horario", "Hora Inicio", "Hora Término", "Aux")
			if tc.orphan {
				c03SheetRow(t, f, "Sheet1", "H3", "dato sin identidad")
			} else {
				c03SheetRow(t, f, "Sheet1", "A3", "4", "BUS1", "Ida", "Laboral", "Diurno", "05:00", "23:00", "TS anterior")
			}
			if e := f.SaveAs(base); e != nil {
				t.Fatal(e)
			}
			f.Close()
			raw := h01Annex(t, "5", "5")
			// Include U4 replacement so BUS1 ceases to have its original unit.
			writeCodeFixture(t, src, poTestZip(t, map[string][]byte{"U4/Anexo 1.xlsx": h02Edit(t, h01Annex(t, "4", "4"), func(f *excelize.File) { c03SheetRow(t, f, "Sheet1", "C7", "AAA") }), "U5/Anexo 1.xlsx": raw}))
			previous := []byte("salida anterior")
			writeCodeFixture(t, dst, previous)
			e := process(base, src, dst, func(string) {})
			if e == nil || !strings.Contains(e.Error(), "sin correspondencia") {
				t.Fatalf("esperaba bloqueo: %v", e)
			}
			after, _ := os.ReadFile(dst)
			if !bytes.Equal(previous, after) {
				t.Fatal("salida alterada")
			}
		})
	}
}
func TestH03StationaryFormulaAndLeadingZeros(t *testing.T) {
	dir := t.TempDir()
	base, src, dst := filepath.Join(dir, "base.xlsx"), filepath.Join(dir, "source.zip"), filepath.Join(dir, "out.xlsx")
	h01Base(t, base)
	f, e := excelize.OpenFile(base)
	if e != nil {
		t.Fatal(e)
	}
	if e = f.SetCellFormula("Sheet1", "H3", "=LEN(B3)"); e != nil {
		t.Fatal(e)
	}
	if e = f.SetCellStr("Sheet1", "I3", "00017"); e != nil {
		t.Fatal(e)
	}
	if e = f.Save(); e != nil {
		t.Fatal(e)
	}
	f.Close()
	writeCodeFixture(t, src, poTestZip(t, map[string][]byte{"U4/Anexo 1.xlsx": h01Annex(t, "4", "4")}))
	if e = process(base, src, dst, func(string) {}); e != nil {
		t.Fatal(e)
	}
	f, e = excelize.OpenFile(dst)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	form, e := f.GetCellFormula("Sheet1", "H3")
	if e != nil || form != "=LEN(B3)" {
		t.Fatalf("fórmula %q %v", form, e)
	}
	v, e := f.GetCellValue("Sheet1", "I3")
	if e != nil || v != "00017" {
		t.Fatalf("texto %q %v", v, e)
	}
}
