package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

// Solo escenarios ficticios; no se descarga el PO ni se usan archivos operacionales.
func TestUserCodeResolutionByUnitAndTS(t *testing.T) {
	rows := []Departure{
		{"4", "TEST-TS", "TEST-U4"},
		{" U4 ", " test-ts ", ""},
		{"5", "TEST-TS", "TEST-U5"},
		{"5", "TEST-TS", ""},
		{"8", "TEST-TS", ""},
		{"4", "TEST-OTRO", ""},
	}
	before := append([]Departure(nil), rows...)
	var log []string
	if err := resolveUsers(rows, nil, func(line string) { log = append(log, line) }); err != nil {
		t.Fatal(err)
	}
	want := []string{"TEST-U4", "TEST-U4", "TEST-U5", "TEST-U5", "", ""}
	for i, row := range rows {
		if row[2] != want[i] {
			t.Errorf("fila %d: usuario=%q, esperado %q", i, row[2], want[i])
		}
		row[2] = before[i][2]
		if row != before[i] {
			t.Errorf("fila %d: se alteró otro campo: %v", i, row)
		}
	}
	if got, want := userIssues(rows), map[string]int{"8|TEST-TS": 1, "4|TEST-OTRO": 1}; !reflect.DeepEqual(got, want) {
		t.Fatalf("incidencias: %v, esperado %v", got, want)
	}
	if joined := strings.Join(log, "\n"); !strings.Contains(joined, "Códigos recuperados: 2 salidas") {
		t.Fatalf("resumen de recuperación: %v", log)
	}
}

func TestUserCodeConflictIsNotGuessedAndIsReported(t *testing.T) {
	dir := t.TempDir()
	refs := filepath.Join(dir, "referencia-anidada.zip")
	content := poTestZip(t, map[string][]byte{"interno.zip": poTestZip(t, map[string][]byte{
		"referencia-a.xlsx":     poFixture(t, "4", "TEST-DOBLE", "TEST-U4-A", false),
		"referencia-b.xlsx":     poFixture(t, "4", "TEST-DOBLE", "TEST-U4-B", false),
		"referencia-unica.xlsx": poFixture(t, "5", "TEST-DOBLE", "TEST-U5", false),
	})})
	if err := os.WriteFile(refs, content, 0600); err != nil {
		t.Fatal(err)
	}
	rows := []Departure{{"4", "TEST-DOBLE", ""}, {"4", "TEST-FIJO", "USUARIO-CONSERVADO"}, {"5", "TEST-DOBLE", ""}}
	if err := resolveUsers(rows, []string{refs}, func(string) {}); err != nil {
		t.Fatal(err)
	}
	if rows[0][2] != "" || rows[1][2] != "USUARIO-CONSERVADO" || rows[2][2] != "TEST-U5" {
		t.Fatalf("equivalencias incorrectas: %v", rows)
	}
	f := excelize.NewFile()
	defer f.Close()
	if err := writeUserControl(f, rows); err != nil {
		t.Fatal(err)
	}
	got, err := f.GetRows("Control códigos")
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"Unidad", "Código TS", "Salidas del servicio", "Estado"}, {"4", "TEST-DOBLE", "1", "Sin equivalencia única"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Control códigos: %v, esperado %v", got, want)
	}
}

func TestUserCodeConflictAlreadyPresentCannotBeSilentlyCleared(t *testing.T) {
	rows := []Departure{{"4", "TEST-TS", "TEST-A"}, {"4", "TEST-TS", "TEST-B"}}
	before := append([]Departure(nil), rows...)
	if err := resolveUsers(rows, nil, func(string) {}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(rows, before) {
		t.Fatalf("se reescribió un código informado: %v", rows)
	}
	if got, want := userIssues(rows), map[string]int{"4|TEST-TS": 2}; !reflect.DeepEqual(got, want) {
		t.Fatalf("incidencias: %v, esperado %v", got, want)
	}
}

func TestPOWithoutUserCodeKeepsDiagnosticBaseline(t *testing.T) {
	// Caracterización temporal de C01: hoy el PO permite exportar con advertencia.
	// Si la validación estricta se aprueba, sustituir por rechazo de salida normal.
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "po.zip"), filepath.Join(dir, "salida.xlsx")
	b := poTestZip(t, map[string][]byte{"U4/Anexo 8.xlsx": poFixture(t, "4", "TEST-FALTANTE", "", false)})
	if err := os.WriteFile(src, b, 0600); err != nil {
		t.Fatal(err)
	}
	var log []string
	if err := processPO(src, "", dst, 0, false, func(line string) { log = append(log, line) }); err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if got, err := f.GetCellValue("Salidas", "C8"); err != nil || got != "" {
		t.Fatalf("código inventado o error: %q %v", got, err)
	}
	if got, err := f.GetCellValue("Control códigos", "B2"); err != nil || got != "TEST-FALTANTE" {
		t.Fatalf("no se registró el TS del aviso: %q %v", got, err)
	}
	if joined := strings.Join(log, "\n"); !strings.Contains(joined, "ADVERTENCIA") || !strings.Contains(joined, "TEST-FALTANTE") {
		t.Fatalf("falta advertencia: %v", log)
	}
}
