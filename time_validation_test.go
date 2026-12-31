package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func c03SheetRow(t *testing.T, f *excelize.File, sheet, cell string, values ...interface{}) {
	t.Helper()
	if err := f.SetSheetRow(sheet, cell, &values); err != nil {
		t.Fatal(err)
	}
}

func c03AnnexOne(t *testing.T, rawEnd interface{}, reordered, duplicate bool) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	if err := f.SetSheetName("Sheet1", "Plantilla oculta"); err != nil {
		t.Fatal(err)
	}
	i, err := f.NewSheet("Horarios")
	if err != nil {
		t.Fatal(err)
	}
	f.SetActiveSheet(i)
	if err := f.SetSheetVisible("Plantilla oculta", false); err != nil {
		t.Fatal(err)
	}
	c03SheetRow(t, f, "Plantilla oculta", "A1", "Unidad", "Código TS", "Código Usuario", "Sentido", "Tipo Día", "Tramo Horario", "Hora Inicio", "Hora Término")
	c03SheetRow(t, f, "Plantilla oculta", "A2", "4", "TEST", "DECOY", "Ida", "Laboral", "Diurno", "IGNORAR", "23:00")
	if reordered {
		c03SheetRow(t, f, "Horarios", "A7", "Hora Término", "Tipo Día", "Código Usuario Servicio", "Sentido", "Unidad de Servicio", "Hora Inicio", "Tramo Horario", "Código TS Servicio")
		c03SheetRow(t, f, "Horarios", "A8", rawEnd, "Laboral", "GTEST", "Ida", "4", "23:59:57", "Nocturno", "TEST")
	} else {
		c03SheetRow(t, f, "Horarios", "A7", "Unidad", "Código TS Servicio", "Código Usuario Servicio", "Sentido", "Tipo Día", "Tramo Horario", "Hora Inicio", "Hora Término")
		c03SheetRow(t, f, "Horarios", "A8", "4", "TEST", "GTEST", "Ida", "Laboral", "Nocturno", "23:59:57", rawEnd)
	}
	if duplicate {
		if err := f.SetCellValue("Horarios", "I7", "Hora Inicio"); err != nil {
			t.Fatal(err)
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func c03Base(t *testing.T, path string, start interface{}) {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	c03SheetRow(t, f, "Sheet1", "A2", "Unidad de Servicio", "Código Usuario Servicio", "Sentido", "Tipo Día", "Tramo Horario", "Hora Inicio Servicio", "Hora Término Servicio")
	c03SheetRow(t, f, "Sheet1", "A3", "4", "GTEST", "Ida", "Laboral", "Nocturno", start, "00:00:05")
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
}

func TestC03OfficialAnnexOneExportKeepsMidnightAndSeconds(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "source.zip"), filepath.Join(dir, "output.xlsx")
	writeCodeFixture(t, src, poTestZip(t, map[string][]byte{
		"U4/Anexo 1.xlsx": c03AnnexOne(t, 5.0/86400, true, false),
	}))
	if err := processPO1(src, dst, func(string) {}); err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s := f.GetSheetList()[0]
	rows, err := readRows(f, s, 3, false)
	if err != nil {
		t.Fatal(err)
	}
	want := Row{"4", "GTEST", "Ida", "Laboral", "Nocturno", "23:59:57", "00:00:05"}
	if len(rows) != 1 || rows[0] != want {
		t.Fatalf("obtenido=%v; esperado=%v", rows, want)
	}
}

func TestC03AnnexOneInvalidClockDoesNotReplaceExistingFile(t *testing.T) {
	for _, tc := range []struct {
		name      string
		value     interface{}
		reordered bool
		axis      string
	}{
		{"texto en columna original", "NO_ES_HORA", false, "H8"},
		{"texto en columna movida", "NO_ES_HORA", true, "A8"},
		{"hora fuera de rango", "24:17:00", false, "H8"},
		{"minutos fuera de rango", "05:60", false, "H8"},
		{"valor vacío", "", false, "H8"},
		{"valor booleano", false, false, "H8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src, dst, base := filepath.Join(dir, "source.zip"), filepath.Join(dir, "output.xlsx"), filepath.Join(dir, "base.xlsx")
			c03Base(t, base, "23:59:57")
			writeCodeFixture(t, src, poTestZip(t, map[string][]byte{"U4/Anexo 1.xlsx": c03AnnexOne(t, tc.value, tc.reordered, false)}))
			previous := []byte("archivo anterior")
			for _, run := range []func() error{
				func() error { return processPO1(src, dst, func(string) {}) },
				func() error { return process(base, src, dst, func(string) {}) },
			} {
				writeCodeFixture(t, dst, previous)
				err := run()
				for _, want := range []string{"Anexo 1.xlsx", "Horarios", "fila 8", tc.axis, "hora inválida"} {
					if err == nil || !strings.Contains(err.Error(), want) {
						t.Fatalf("se esperaba %q en el diagnóstico, obtenido %v", want, err)
					}
				}
				after, e := os.ReadFile(dst)
				if e != nil || !bytes.Equal(previous, after) {
					t.Fatalf("se alteró el archivo de salida: %v", e)
				}
			}
		})
	}
}

func TestC03InvalidBaseAndAmbiguousAnnexHaveDiagnostics(t *testing.T) {
	dir := t.TempDir()
	src, dst, base := filepath.Join(dir, "source.zip"), filepath.Join(dir, "output.xlsx"), filepath.Join(dir, "base.xlsx")
	writeCodeFixture(t, src, poTestZip(t, map[string][]byte{"U4/Anexo 1.xlsx": c03AnnexOne(t, "00:05:00", false, true)}))
	if err := processPO1(src, dst, func(string) {}); err == nil || !strings.Contains(err.Error(), "encabezado duplicado") {
		t.Fatalf("esperaba diagnóstico de columna duplicada: %v", err)
	}
	c03Base(t, base, "NO_ES_HORA")
	e := process(base, src, dst, func(string) {})
	for _, want := range []string{"base.xlsx", "Sheet1", "F3", "NO_ES_HORA"} {
		if e == nil || !strings.Contains(e.Error(), want) {
			t.Fatalf("esperaba %q: %v", want, e)
		}
	}
	if _, e = os.Stat(dst); !os.IsNotExist(e) {
		t.Fatalf("se publicó una salida inválida: %v", e)
	}
}

func TestC03Anexo4ReorderedHourIsNotSilentlyLost(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "anexo4.xlsx"), filepath.Join(dir, "out.xlsx")
	f := excelize.NewFile()
	defer f.Close()
	s := f.GetSheetList()[0]
	// Column A is intentionally blank: the unit and hour come from the headers.
	c03SheetRow(t, f, s, "B7", "Hora Inicio", "Código TS", "Código Usuario", "Sentido", "Tipo Día", "Tipo Bus", "Unidad")
	c03SheetRow(t, f, s, "B8", "NO_ES_HORA", "TS1", "G1", "Ida", "Laboral", "C2D", "8")
	if e := f.SaveAs(src); e != nil {
		t.Fatal(e)
	}
	e := processDepartureOutput(src, dst, true, 0, true, func(string) {})
	for _, want := range []string{"anexo4.xlsx", "Sheet1", "B8", "NO_ES_HORA"} {
		if e == nil || !strings.Contains(e.Error(), want) {
			t.Fatalf("esperaba %q, obtenido %v", want, e)
		}
	}
	if _, e = os.Stat(dst); !os.IsNotExist(e) {
		t.Fatalf("se publicó una salida inválida: %v", e)
	}
}

func TestC03ClockSemantics(t *testing.T) {
	for _, tc := range []struct{ value, want string }{
		{"00:00", "00:00:00"}, {"05:30:01", "05:30:01"}, {"5:30 PM", "17:30:00"},
		{"0.99999999999", "23:59:59"}, {"", ""}, {"24:10", ""}, {"1.25", ""}, {"NaN", ""},
	} {
		got, e := departureTime(tc.value)
		if got != tc.want || (e == nil) != (tc.want != "") {
			t.Errorf("%q: %q %v, esperado %q", tc.value, got, e, tc.want)
		}
	}
}
