package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func fixtureInjection(t *testing.T, unit, ts, code, point string) []byte {
	t.Helper()
	f, e := excelize.OpenReader(bytes.NewReader(poFixture(t, unit, ts, code, true)))
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	if e = f.SetCellValue("Sheet1", "J7", "PUNTO_INICIO"); e != nil {
		t.Fatal(e)
	}
	if e = f.SetCellValue("Sheet1", "J8", point); e != nil {
		t.Fatal(e)
	}
	b, e := f.WriteToBuffer()
	if e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}

func TestPOKeepsInjectedStartAndHistoricalCodeDoesNotInterfere(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	for cell, row := range map[string][]string{
		"A1": {"Unidad de Negocio", "Código TS Servicio", "Código Usuario Servicio", "Estado del servicio"},
		"A2": {"3", "TEST-TS", "VIGENTE", "Vigente"},
		"A3": {"3", "TEST-TS", "ANTIGUO", " Eliminado "},
	} {
		if e := f.SetSheetRow("Sheet1", cell, &row); e != nil {
			t.Fatal(e)
		}
	}
	hist, e := f.WriteToBuffer()
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "po.zip"), filepath.Join(dir, "salida.xlsx")
	writeCodeFixture(t, src, poTestZip(t, map[string][]byte{
		"U3/Anexo 1.xlsx": hist.Bytes(),
		"U3/Anexo 8.xlsx": poFixture(t, "3", "TEST-TS", "VIGENTE", false),
		"U8/Anexo 3.xlsx": poFixture(t, "8", "TESTY", "V50", false),
		"U8/Anexo 4.xlsx": fixtureInjection(t, "8", "TESTY", "V50y", "PARADA-INTERMEDIA"),
	}))
	if e = processPO(src, "", dst, 0, false, func(s string) { t.Log(s) }); e != nil {
		t.Fatal(e)
	}
	out, e := excelize.OpenFile(dst)
	if e != nil {
		t.Fatal(e)
	}
	defer out.Close()
	rows, e := out.GetRows("Salidas")
	if e != nil || len(rows) != 9 || len(rows[7]) != 9 || len(rows[8]) != 9 || rows[7][2] != "VIGENTE" || rows[8][2] != "V50y" {
		t.Fatalf("salidas: %v, %v", rows, e)
	}
	got, e := out.GetRows(injectionSheet)
	want := [][]string{injectionHeader, {"9", "8", "TESTY", "V50y", "Ida", "Laboral", "06:00:00", "PARADA-INTERMEDIA"}}
	if e != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("inyectados: %v, %v", got, e)
	}
	re := filepath.Join(dir, "reimportado.xlsx")
	if e = processDepartureOutput(dst, re, false, 0, false, func(string) {}); e != nil {
		t.Fatal(e)
	}
	out2, e := excelize.OpenFile(re)
	if e != nil {
		t.Fatal(e)
	}
	defer out2.Close()
	got, e = out2.GetRows(injectionSheet)
	if e != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("se perdió punto de inicio al reimportar: %v, %v", got, e)
	}
}

func TestPOInjectionDoesNotWaiveRealConflicts(t *testing.T) {
	for _, tc := range []struct{ name, point, param, external string }{
		{"sin_punto", "", "BASE", ""},
		{"codigo_distinto", "INTERMEDIO", "OTRO", ""},
		{"referencia_explicita", "INTERMEDIO", "BASE", "OTRO"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src, dst := filepath.Join(dir, "po.zip"), filepath.Join(dir, "salida.xlsx")
			ref := ""
			if tc.external != "" {
				ref = filepath.Join(dir, "ref.xlsx")
				writeCodeFixture(t, ref, poFixture(t, "8", "TESTY", tc.external, false))
			}
			writeCodeFixture(t, src, poTestZip(t, map[string][]byte{
				"U8/Anexo 3.xlsx": poFixture(t, "8", "TESTY", tc.param, false),
				"U8/Anexo 4.xlsx": fixtureInjection(t, "8", "TESTY", "BASEY", tc.point),
			}))
			requireCodeBlock(t, processPO(src, ref, dst, 0, false, func(string) {}))
			if _, e := os.Stat(dst); !os.IsNotExist(e) {
				t.Fatalf("se creó salida: %v", e)
			}
		})
	}
	rows := []Departure{{"8", "TESTY", "BASEY"}, {"8", "TESTY", "OTROY"}}
	rows[0][injectionPoint] = "INTERMEDIO"
	rows[1][injectionPoint] = "OTRO PUNTO"
	params := []Departure{{"8", "TESTY", "BASE"}}
	if len(applicablePOParameters(rows, params, func(string) {})) != 1 {
		t.Fatal("se descartó evidencia ante dos códigos operativos distintos")
	}
}

func TestReferenceInactiveDoesNotHideUnknownOrCurrentCode(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	for cell, row := range map[string][]string{
		"A1": {"Unidad de Negocio", "Código TS Servicio", "Código Usuario Servicio", "Estado del servicio"},
		"A2": {"3", "TEST-TS", "ACTUAL", "Vigente"},
		"A3": {"3", "TEST-TS", "ANTIGUO", "Eliminado"},
		"A4": {"3", "TEST-TS", "NOCLASIFICADO", "Otro"},
	} {
		if e := f.SetSheetRow("Sheet1", cell, &row); e != nil {
			t.Fatal(e)
		}
	}
	var got []string
	if e := scanUserCodes(f, func(_, _, code string) { got = append(got, code) }); e != nil {
		t.Fatal(e)
	}
	if strings.Join(got, ",") != "ACTUAL,NOCLASIFICADO" {
		t.Fatalf("códigos: %v", got)
	}
}
