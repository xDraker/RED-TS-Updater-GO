package main

import (
	"bytes"
	"github.com/xuri/excelize/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestP0Annex4Schema(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		edit       func(*excelize.File)
	}{
		{"duplicate", "duplicado", func(f *excelize.File) {
			c03SheetRow(t, f, "Sheet1", "J7", "Código TS")
			c03SheetRow(t, f, "Sheet1", "J8", "TS999")
		}},
		{"missing", "Tipo Bus", func(f *excelize.File) { c03SheetRow(t, f, "Sheet1", "I7", "Desconocido") }},
		{"second_table", "ambiguo", func(f *excelize.File) {
			if _, e := f.NewSheet("Duplicada"); e != nil {
				t.Fatal(e)
			}
			c03SheetRow(t, f, "Duplicada", "A7", "Unidad", "Código TS", "Código Usuario", "Sentido", "Tipo Día", "Hora Salida", "MH", "Periodo", "Tipo Bus")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src, dst := filepath.Join(dir, "anexo4.xlsx"), filepath.Join(dir, "out.xlsx")
			writeCodeFixture(t, src, h02Edit(t, poFixture(t, "8", "800", "801", true), tc.edit))
			previous := []byte("salida anterior")
			writeCodeFixture(t, dst, previous)
			e := processDepartureOutput(src, dst, true, 0, true, func(string) {})
			if e == nil || !strings.Contains(e.Error(), tc.want) {
				t.Fatalf("error esperado %q: %v", tc.want, e)
			}
			after, _ := os.ReadFile(dst)
			if !bytes.Equal(after, previous) {
				t.Fatal("alteró salida")
			}
		})
	}
}
func TestP0Anexo4ReorderedMidnightAndOptionalUser(t *testing.T) {
	raw := h02Edit(t, poFixture(t, "8", "800", "801", true), func(f *excelize.File) {
		c03SheetRow(t, f, "Sheet1", "A7", "Hora Inicio", "Código TS", "Código Usuario", "Sentido", "Tipo Día", "Unidad", "MH", "Periodo", "Tipo Bus")
		c03SheetRow(t, f, "Sheet1", "A8", "00:00:00", "800", "", "Ida", "Laboral", "8", "", "", "C2D")
		c03SheetRow(t, f, "Sheet1", "A9", "05:00:00", "800", "", "FS", "Laboral", "8", "", "", "C2D")
		if _, e := f.NewSheet("Arcos"); e != nil {
			t.Fatal(e)
		}
		c03SheetRow(t, f, "Arcos", "A2", "Unidad", "Código TS", "Sentido", "Tipo Día", "Distancia")
	})
	f, e := excelize.OpenReader(bytes.NewReader(raw))
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	rows, _, x, e := readDepartures(f, true)
	if e != nil || len(rows) != 1 || rows[0][5] != "00:00:00" || rows[0][2] != "" || x != 1 {
		t.Fatalf("rows=%v FS=%d err=%v", rows, x, e)
	}
}
func TestP0SelectedIncompatibleAnnexCannotPublish(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "po.zip"), filepath.Join(dir, "out.xlsx")
	// Valid selected U8 and a user-selected but incompatible U2/Anexo 4.
	writeCodeFixture(t, src, poTestZip(t, map[string][]byte{
		"U8/Anexo 4.xlsx": poFixture(t, "8", "800", "801", true),
		"U2/Anexo 4.xlsx": poFixture(t, "2", "200", "201", true),
	}))
	previous := []byte("salida anterior")
	writeCodeFixture(t, dst, previous)
	e := processPOInput(poInput{archive: src, expected: []string{"2", "8"}}, "", dst, dir, 0, true, false, func(string) {}, map[string]bool{"U8/Anexo 4.xlsx": true, "U2/Anexo 4.xlsx": true})
	if e == nil || !strings.Contains(e.Error(), "incompatible") {
		t.Fatalf("selección inválida no rechazada: %v", e)
	}
	after, _ := os.ReadFile(dst)
	if !bytes.Equal(after, previous) {
		t.Fatal("salida alterada")
	}
	if e = processPOInput(poInput{archive: src, expected: []string{"2"}}, "", dst, dir, 0, true, false, func(string) {}, map[string]bool{"U8/Anexo 4.xlsx": true}); e == nil || !strings.Contains(e.Error(), "nómina") {
		t.Fatalf("nómina no aplicada: %v", e)
	}
}
func TestP0PublishedDatesAreValidatedWithoutInventing(t *testing.T) {
	for _, tc := range []struct {
		name     string
		convert  bool
		from, to interface{}
		want     string
		bad      bool
	}{
		{"reverse_excel", true, time.Date(2027, 11, 14, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 12, 0, 0, 0, 0, time.UTC), "vigencia invertida", true},
		{"reverse_text", false, "31/12/2026", "01/01/2026", "vigencia invertida", true},
		{"ordinary_excel", true, time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC), time.Date(2027, 11, 12, 0, 0, 0, 0, time.UTC), "2026-11-14 a 2027-11-12", false},
		{"unknown", false, "", "31/12/2026", "vigencia no confirmada", false},
		{"year_only", false, 2026, "31/12/2026", "vigencia no confirmada", false},
		{"invalid", false, "31/02/2026", "31/12/2026", "fecha de vigencia inválida", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src, dst := filepath.Join(dir, "source.xlsx"), filepath.Join(dir, "out.xlsx")
			raw := h02Edit(t, poFixture(t, "8", "800", "801", tc.convert), func(f *excelize.File) {
				c03SheetRow(t, f, "Sheet1", "A4", "FECHA INICIO", "", "", tc.from)
				c03SheetRow(t, f, "Sheet1", "A5", "FECHA TÉRMINO", "", "", tc.to)
			})
			writeCodeFixture(t, src, raw)
			var logs []string
			old := []byte("salida anterior")
			writeCodeFixture(t, dst, old)
			e := processDepartureOutput(src, dst, tc.convert, 0, true, func(s string) { logs = append(logs, s) })
			if tc.bad {
				if e == nil || !strings.Contains(e.Error(), tc.want) {
					t.Fatalf("error esperado: %v", e)
				}
				after, _ := os.ReadFile(dst)
				if !bytes.Equal(after, old) {
					t.Fatal("salida alterada")
				}
			} else {
				if e != nil || !strings.Contains(strings.Join(logs, "\n"), tc.want) {
					t.Fatalf("logs=%v error=%v", logs, e)
				}
			}
		})
	}
}
func TestP0AnnexOneReversedValidity(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "po.zip"), filepath.Join(dir, "out.xlsx")
	raw := h02Edit(t, h01Annex(t, "4", "4"), func(f *excelize.File) {
		c03SheetRow(t, f, "Sheet1", "A4", "FECHA INICIO", "", "", "31/12/2026")
		c03SheetRow(t, f, "Sheet1", "A5", "FECHA TÉRMINO", "", "", "01/01/2026")
	})
	writeCodeFixture(t, src, poTestZip(t, map[string][]byte{"U4/Anexo 1.xlsx": raw}))
	old := []byte("salida anterior")
	writeCodeFixture(t, dst, old)
	e := processPO1(src, dst, func(string) {})
	if e == nil || !strings.Contains(e.Error(), "vigencia invertida") {
		t.Fatalf("error=%v", e)
	}
	after, _ := os.ReadFile(dst)
	if !bytes.Equal(after, old) {
		t.Fatal("se modificó salida")
	}
}
func TestP0AmbiguousPOPathChoice(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "po.zip")
	writeCodeFixture(t, src, poTestZip(t, map[string][]byte{"U4.zip": poTestZip(t, map[string][]byte{"U5/Anexo 8.xlsx": poFixture(t, "4", "400", "401", false)})}))
	choices, e := listPOChoices(src, dir)
	if e == nil || !strings.Contains(e.Error(), "contradictorias") {
		t.Fatalf("ruta ambigua: %v %v", choices, e)
	}
}
