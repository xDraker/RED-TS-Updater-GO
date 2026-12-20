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

func TestPOC02Inventory(t *testing.T) {
	got, err := parsePOInventory(" U08; 4, u15 \n")
	if err != nil || !reflect.DeepEqual(got, []string{"4", "8", "15"}) {
		t.Fatalf("nómina: %v, %v", got, err)
	}
	for _, s := range []string{"U100", "U0", "U4,04", "santiago", ",;"} {
		if _, err := parsePOInventory(s); err == nil {
			t.Errorf("nómina inválida aceptada: %q", s)
		}
	}
	known := "https://www.dtpm.cl/descargas/poss26/PO-vigente_12Dic2026.zip"
	want := []string{"2", "3", "4", "5", "8", "9", "10", "11", "12", "13", "14", "15", "16", "18", "19"}
	if got := officialPOInventory(known); !reflect.DeepEqual(got, want) {
		t.Fatalf("nómina oficial: %v", got)
	}
	for _, s := range []string{strings.Replace(known, "12Dic2026", "01Ene2027", 1), strings.Replace(known, "www.dtpm.cl", "not-dtpm.invalid", 1), known + "?alternate=1", "PO-vigente_12Dic2026.zip"} {
		if got := officialPOInventory(s); len(got) != 0 {
			t.Errorf("se reutilizó nómina oficial para %s: %v", s, got)
		}
	}
}

func TestPOC02FullAndPartial(t *testing.T) {
	stopRequested.Store(false)
	dir := t.TempDir()
	u4 := poFixture(t, "4", "400", "404", false)
	u8 := poFixture(t, "8", "800", "808", true)
	sentinel := []byte("preservar ZIP previo")
	log := func(string) {}
	for _, tc := range []struct {
		name, errorText string
		files           map[string][]byte
	}{
		{"ausente", "unidades ausentes: U8 (Anexo 4)", map[string][]byte{"U4/Anexo 8.xlsx": u4}},
		{"presente_sin_requerido", "faltan anexos requeridos en unidades presentes: U8 (Anexo 4)", map[string][]byte{"U4/Anexo 8.xlsx": u4, "U8/Anexo 8.xlsx": []byte("no debe abrir el anexo alternativo")}},
		{"presente_solo_documento", "faltan anexos requeridos en unidades presentes: U8 (Anexo 4)", map[string][]byte{"U4/Anexo 8.xlsx": u4, "U8/nota.txt": []byte("sin anexo")}},
		{"unidad_no_declarada", "unidades no declaradas: U9", map[string][]byte{"U4/Anexo 8.xlsx": u4, "U8/Anexo 4.xlsx": u8, "U9/Anexo 4.xlsx": poFixture(t, "9", "900", "909", true)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := filepath.Join(dir, tc.name+"-entrada.zip")
			dst := filepath.Join(dir, tc.name+"-salida.zip")
			if err := os.WriteFile(src, poTestZip(t, tc.files), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(dst, sentinel, 0600); err != nil {
				t.Fatal(err)
			}
			err := integratedPO(src, "", dst, 0, true, true, [2]bool{false, true}, log, []string{"U4", "U8"})
			if err == nil || !strings.Contains(err.Error(), tc.errorText) {
				t.Fatalf("se esperaba %q; resultado: %v", tc.errorText, err)
			}
			content, err := os.ReadFile(dst)
			if err != nil || !bytes.Equal(content, sentinel) {
				t.Fatalf("se alteró salida existente: %v", err)
			}
		})
	}
	src := filepath.Join(dir, "ausente-entrada.zip")
	partial := filepath.Join(dir, "parcial")
	var messages []string
	if err := integratedPO(src, "", partial, 0, false, false, [2]bool{false, true}, func(s string) { messages = append(messages, s) }); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(messages, "\n"), "modo parcial") {
		t.Fatal("no se informó el alcance parcial")
	}
	assertCoverageRows(t, filepath.Join(partial, "Anexos 8 consolidado.xlsx"), []string{"4"})

	complete := filepath.Join(dir, "completo")
	src = filepath.Join(dir, "completo.zip")
	if err := os.WriteFile(src, poTestZip(t, map[string][]byte{
		"U4/Anexo 8.xlsx": u4, "U4/Anexo 4.xlsx": []byte("no abrir"),
		"U8/Anexo 4.xlsx": u8, "U8/Anexo 8.xlsx": []byte("no abrir"),
	}), 0600); err != nil {
		t.Fatal(err)
	}
	err := integratedPO(src, "", complete, 0, false, false, [2]bool{false, true}, log, []string{"4", "8"})
	if err != nil {
		t.Fatal(err)
	}
	assertCoverageRows(t, filepath.Join(complete, "Anexos 8 consolidado.xlsx"), []string{"4", "8"})

	// The intentional only-Anexo-4 route ignores the roster's Anexo-8 units.
	out4 := filepath.Join(dir, "solo-anexo4.xlsx")
	err = processPOInput(poInput{archive: src, expected: []string{"4", "8"}}, "", out4, dir, 0, false, true, log)
	if err != nil {
		t.Fatal(err)
	}
	assertCoverageRows(t, out4, []string{"8"})
}

func assertCoverageRows(t *testing.T, output string, units []string) {
	t.Helper()
	f, err := excelize.OpenFile(output)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := f.GetRows("Salidas")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, row := range rows[7:] {
		got = append(got, val(row, 0))
	}
	if !reflect.DeepEqual(got, units) {
		t.Fatalf("unidades exportadas: %v; esperadas: %v", got, units)
	}
}

func poC02Annex1Fixture(t *testing.T, unit string) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	for row, values := range map[string][]string{
		"A1": {"Anexo 1"}, "A2": {"", "", "", unit},
		"A6": {"Unidad", "Código TS", "Código Usuario", "Sentido", "Tipo Día", "Tramo Horario", "Hora Inicio", "Hora Término"},
		"A7": {unit, "TS" + unit, "BUS" + unit, "Ida", "Laboral", "Diurno", "06:00:00", "23:00:00"},
	} {
		if err := f.SetSheetRow("Sheet1", row, &values); err != nil {
			t.Fatal(err)
		}
	}
	b, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestPOC02IntegratedStopsWithoutPublishingPartialProducts(t *testing.T) {
	stopRequested.Store(false)
	dir := t.TempDir()
	log := func(string) {}
	sentinel := []byte("ZIP anterior")
	for _, tc := range []struct {
		name, errorText string
		products        [2]bool
		files           map[string][]byte
	}{
		{"sin_unidad_a1", "unidades ausentes: U8 (Anexo 1)", [2]bool{true, false}, map[string][]byte{"U4/Anexo 1.xlsx": poC02Annex1Fixture(t, "4")}},
		{"sin_anexo_a1", "faltan anexos requeridos en unidades presentes: U8 (Anexo 1)", [2]bool{true, false}, map[string][]byte{
			"U4/Anexo 1.xlsx": poC02Annex1Fixture(t, "4"), "U8/Anexo 4.xlsx": poFixture(t, "8", "800", "808", true),
		}},
		{"a1_valido_itinerario_incompleto", "faltan anexos requeridos en unidades presentes: U8 (Anexo 4)", [2]bool{true, true}, map[string][]byte{
			"U4/Anexo 1.xlsx": poC02Annex1Fixture(t, "4"), "U8/Anexo 1.xlsx": poC02Annex1Fixture(t, "8"),
			"U4/Anexo 8.xlsx": poFixture(t, "4", "400", "404", false),
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := filepath.Join(dir, tc.name+"-entrada.zip")
			if err := os.WriteFile(src, poTestZip(t, tc.files), 0600); err != nil {
				t.Fatal(err)
			}
			for _, zipMode := range []bool{false, true} {
				dst := filepath.Join(dir, tc.name+"-carpeta")
				if zipMode {
					dst = filepath.Join(dir, tc.name+"-salida.zip")
					if err := os.WriteFile(dst, sentinel, 0600); err != nil {
						t.Fatal(err)
					}
				}
				err := integratedPO(src, "", dst, 0, true, zipMode, tc.products, log, []string{"4", "8"})
				if err == nil || !strings.Contains(err.Error(), tc.errorText) {
					t.Fatalf("se esperaba %q; resultado: %v", tc.errorText, err)
				}
				if zipMode {
					got, err := os.ReadFile(dst)
					if err != nil || !bytes.Equal(got, sentinel) {
						t.Fatalf("se alteró la salida anterior: %v", err)
					}
				} else if _, err := os.Stat(dst); !os.IsNotExist(err) {
					t.Fatalf("se publicó carpeta parcial: %v", err)
				}
			}
		})
	}
}
