package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestPOFindOfficialZIP(t *testing.T) {
	doc := "<a href='/freq.zip'>Consolidado de Frecuencias</a><a href='/descargas/PO-vigente_nuevo.zip'><strong>Consolidado PO vigente</strong></a>"
	got, e := findPOZip(poPage, doc)
	if e != nil || got != "https://www.dtpm.cl/descargas/PO-vigente_nuevo.zip" {
		t.Fatalf("%s %v", got, e)
	}
	for _, bad := range []string{
		"<a href='https://example.com/po.zip'>PO Consolidado</a>",
		"<a href='/a.zip'>PO Consolidado</a><a href='/b.zip'>Consolidado PO vigente</a>",
		"<a href='/a.xlsx'>PO Consolidado</a>",
	} {
		if _, e := findPOZip(poPage, bad); e == nil {
			t.Fatalf("aceptado: %s", bad)
		}
	}
}

func TestPOAnnexRules(t *testing.T) {
	for _, v := range []struct {
		name, unit  string
		annex, want int
	}{
		{"PO U2 - Anexo 4.xlsx", "2", 4, 8},
		{"U3/PO - Anexo 8.xlsx", "3", 8, 8},
		{"PO U4 - Anexo 8_rectificado.xlsx", "4", 8, 8},
		{"Unidad de Negocio 5/Anexo-PO N° 8.xlsx", "5", 8, 8},
		{"U8.zip/Anexo 4.xlsx", "8", 4, 4},
		{"U15/Anexo 8.xlsm", "15", 8, 4},
		{"U19/Anexo 4.xlsx", "19", 4, 4},
		{"U2/Anexo 40.xlsx", "2", 40, 8},
	} {
		if u, a := poUnit(v.name), poAnnex(v.name); u != v.unit || a != v.annex || poExpected(u) != v.want {
			t.Errorf("%s: U%s anexo %d esperado %d", v.name, u, a, poExpected(u))
		}
	}
}

func poFixture(t *testing.T, unit, ts, user string, convert bool) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	s := "Sheet1"
	set := func(cell string, value interface{}) {
		t.Helper()
		if e := f.SetCellValue(s, cell, value); e != nil {
			t.Fatal(e)
		}
	}
	set("D2", unit)
	set("D3", "2026")
	set("D4", "01/01/2026")
	set("D5", "31/12/2026")
	headers := []interface{}{"Unidad", "Codigo TS", "Codigo Usuario", "Sentido", "Tipo Dia", "Hora Salida", "MH", "Periodo", "Tipo Bus"}
	if e := f.SetSheetRow(s, "A7", &headers); e != nil {
		t.Fatal(e)
	}
	row := []interface{}{unit, ts, user, "Ida", "Laboral", "06:00:00", "", "", "C2D"}
	if e := f.SetSheetRow(s, "A8", &row); e != nil {
		t.Fatal(e)
	}
	caps := "Capacidades"
	if convert {
		caps = "Diccionario"
	}
	if _, e := f.NewSheet(caps); e != nil {
		t.Fatal(e)
	}
	if convert {
		h := []interface{}{"", "Tipología", "Capacidad"}
		r := []interface{}{"", "C2D", 90}
		if e := f.SetSheetRow(caps, "A1", &h); e != nil {
			t.Fatal(e)
		}
		if e := f.SetSheetRow(caps, "A2", &r); e != nil {
			t.Fatal(e)
		}
	} else {
		h := []interface{}{"Tipo Bus", "Capacidad"}
		r := []interface{}{"C2D", 90}
		if e := f.SetSheetRow(caps, "C1", &h); e != nil {
			t.Fatal(e)
		}
		if e := f.SetSheetRow(caps, "C2", &r); e != nil {
			t.Fatal(e)
		}
	}
	b, e := f.WriteToBuffer()
	if e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func poTestZip(t *testing.T, entries map[string][]byte) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, data := range entries {
		w, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write(data); e != nil {
			t.Fatal(e)
		}
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func TestPOMixedZIP(t *testing.T) {
	stopRequested.Store(false)
	dir := t.TempDir()
	archive := filepath.Join(dir, "po.zip")
	dest := filepath.Join(dir, "output.xlsx")
	nested := poTestZip(t, map[string][]byte{
		"Anexo 4.xlsx": poFixture(t, "8", "800", "801", true),
		"Anexo 8.xlsx": []byte("wrong annex must not be opened"),
	})
	data := poTestZip(t, map[string][]byte{
		"U2/Anexo 8.xlsx": poFixture(t, "2", "200", "201", false),
		"U2/Anexo 4.xlsx": []byte("wrong annex must not be opened"),
		"U8.zip":          nested,
	})
	if e := os.WriteFile(archive, data, 0600); e != nil {
		t.Fatal(e)
	}
	if e := processPO(archive, "", dest, 0, false, func(s string) { t.Log(s) }); e != nil {
		t.Fatal(e)
	}
	f, e := excelize.OpenFile(dest)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	rows, e := f.GetRows("Salidas")
	if e != nil {
		t.Fatal(e)
	}
	if len(rows) != 9 || val(rows[7], 1) != "200" || val(rows[7], 2) != "201" || val(rows[8], 1) != "800" || val(rows[8], 2) != "801" {
		t.Fatalf("filas inesperadas: %v", rows)
	}
}
func TestPOMissingRequiredAnnex(t *testing.T) {
	stopRequested.Store(false)
	dir := t.TempDir()
	archive := filepath.Join(dir, "po.zip")
	dest := filepath.Join(dir, "output.xlsx")
	data := poTestZip(t, map[string][]byte{"U2/Anexo 4.xlsx": []byte("wrong"), "U8/Anexo 4.xlsx": poFixture(t, "8", "800", "801", true)})
	if e := os.WriteFile(archive, data, 0600); e != nil {
		t.Fatal(e)
	}
	e := processPO(archive, "", dest, 0, false, func(string) {})
	if e == nil || !strings.Contains(e.Error(), "U2 (Anexo 8)") {
		t.Fatalf("error inesperado: %v", e)
	}
	if _, e := os.Stat(dest); !os.IsNotExist(e) {
		t.Fatal("no se debe producir consolidado parcial")
	}
}

func TestPOOnly4(t *testing.T) {
	stopRequested.Store(false)
	dir := t.TempDir()
	archive := filepath.Join(dir, "po.zip")
	dest := filepath.Join(dir, "output.xlsx")
	data := poTestZip(t, map[string][]byte{
		"U2/Anexo 4.xlsx": []byte("omit"),
		"U2/Anexo 8.xlsx": []byte("omit"),
		"U5/Anexo 4.xlsx": []byte("omit"),
		"U8/Anexo 4.xlsx": poFixture(t, "8", "800", "801", true),
	})
	if e := os.WriteFile(archive, data, 0600); e != nil {
		t.Fatal(e)
	}
	if e := processPO(archive, "", dest, 0, false, func(s string) { t.Log(s) }, true); e != nil {
		t.Fatal(e)
	}
	f, e := excelize.OpenFile(dest)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	rows, e := f.GetRows("Salidas")
	if e != nil {
		t.Fatal(e)
	}
	if len(rows) != 8 || val(rows[7], 0) != "8" || val(rows[7], 2) != "801" {
		t.Fatalf("filas inesperadas: %v", rows)
	}
}
