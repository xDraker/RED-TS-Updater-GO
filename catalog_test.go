package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func catalogFixture(t *testing.T, returnDirection, conflict, dates bool) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	put := func(s, axis string, v []string) {
		t.Helper()
		if e := f.SetSheetRow(s, axis, &v); e != nil {
			t.Fatal(e)
		}
	}
	if e := f.SetSheetName("Sheet1", "Trazados"); e != nil {
		t.Fatal(e)
	}
	put("Trazados", "A2", []string{"UNIDAD DE SERVICIO", "", "", "8"})
	put("Trazados", "A4", []string{"FECHA INICIO", "", "", "2026-11-14"})
	put("Trazados", "A5", []string{"FECHA TÉRMINO", "", "", "2027-11-12"})
	put("Trazados", "A7", []string{"Unidad", "Codigo TS", "Codigo Usuario", "Sentido", "Nombre Servicio", "Inicio Sentido", "Tipo Trazado", "Correlativo"})
	put("Trazados", "A8", []string{"8", "8080", "TEST8", "Ida", "A - B", "Terminal A", "HABITUAL", "1"})
	put("Trazados", "A9", []string{"8", "8080", "TEST8", "Ida", "A - B", "Terminal A", "HABITUAL", "2"})
	put("Trazados", "A10", []string{"8", "8080", "TEST8", "Ida", "A - B", "Desvío", "FERIA", "1"})
	if returnDirection {
		put("Trazados", "A11", []string{"8", "8080", "TEST8", "Ret", "A - B", "Terminal B", "HABITUAL", "1"})
	}
	if conflict {
		put("Trazados", "A12", []string{"8", "8080", "TEST8", "Ida", "A - B", "Otro terminal", "HABITUAL", "3"})
	}
	if _, e := f.NewSheet("Ficha"); e != nil {
		t.Fatal(e)
	}
	if dates {
		put("Ficha", "A4", []string{"FECHA INICIO", "", "2026-11-14"})
		put("Ficha", "A5", []string{"FECHA TÉRMINO", "", "2027-11-12"})
	}
	put("Ficha", "A6", []string{"UNIDAD DE SERVICIO", "", "8"})
	put("Ficha", "A7", []string{"CODIGO USUARIO", "", "TEST8"})
	put("Ficha", "A8", []string{"CODIGO TS", "", "8080"})
	put("Ficha", "A9", []string{"NOMBRE DEL SERVICIO", "", "A - B"})
	put("Ficha", "A10", []string{"INICIO DEL SERVICIO DE IDA", "", "Terminal A"})
	end := "--"
	if returnDirection {
		end = "Terminal B"
	}
	put("Ficha", "A11", []string{"INICIO DEL SERVICIO DE REGRESO", "", "" + end})
	b, e := f.WriteToBuffer()
	if e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func catalogReadFixture(t *testing.T, b []byte) []catalogRow {
	t.Helper()
	f, e := openWorkbookReader(bytes.NewReader(b))
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	rows, e := readCatalog(f, "8", "fixture.xlsx")
	if e != nil {
		t.Fatal(e)
	}
	return rows
}
func TestCatalogExactIdentityDirectionAndHabitual(t *testing.T) {
	rows := catalogReadFixture(t, catalogFixture(t, true, false, true))
	if len(rows) != 2 || rows[0][3] != "Ida" || rows[0][5] != "Terminal A" || rows[1][3] != "Retorno" || rows[1][5] != "Terminal B" {
		t.Fatalf("sentidos incorrectos: %#v", rows)
	}
	for _, r := range rows {
		if r[0] != "8" || r[1] != "8080" || r[2] != "TEST8" || r[6] != "2026-11-14" || r[7] != "2027-11-12" || r[9] != "HABITUAL" || r[10] != "CONFIRMADO" || r[12] != "1" {
			t.Fatalf("fila incorrecta %#v", r)
		}
	}
}
func TestCatalogNoReturnAndContradiction(t *testing.T) {
	rows := catalogReadFixture(t, catalogFixture(t, false, false, true))
	if len(rows) != 1 || rows[0][3] != "Ida" || rows[0][10] != "CONFIRMADO" || !strings.Contains(rows[0][11], "no acredita circularidad") {
		t.Fatalf("%#v", rows)
	}
	rows = catalogReadFixture(t, catalogFixture(t, true, true, true))
	if rows[0][10] != "CONFLICTO" || rows[0][4] != "" || rows[0][5] != "" || rows[1][10] != "CONFIRMADO" {
		t.Fatalf("%#v", rows)
	}
	rows = catalogReadFixture(t, catalogFixture(t, false, false, false))
	if rows[0][10] != "SIN CONFIRMAR" || rows[0][5] != "" {
		t.Fatalf("%#v", rows)
	}
}
func TestCatalogProductOptionalAndTransactional(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "source.zip")
	fixture := catalogFixture(t, true, false, true)
	arc := poTestZip(t, map[string][]byte{"U8/Anexo 2.xlsx": fixture, "U8/Anexo 1.xlsx": poC02Annex1Fixture(t, "8")})
	if e := os.WriteFile(src, arc, 0600); e != nil {
		t.Fatal(e)
	}
	log := func(string) {}
	old := filepath.Join(dir, "old")
	if e := integratedPO(src, "", old, 0, false, false, [2]bool{true, false}, log); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(filepath.Join(old, catalogFile)); !os.IsNotExist(e) {
		t.Fatal("catalogue changed default exports")
	}
	dest := filepath.Join(dir, "new")
	if e := integratedPOProducts(src, "", dest, 0, false, false, [3]bool{true, false, true}, log); e != nil {
		t.Fatal(e)
	}
	f, e := openWorkbookFile(filepath.Join(dest, catalogFile))
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	got, e := workbookRows(f, catalogSheet)
	if e != nil {
		t.Fatal(e)
	}
	if len(got) != 3 || !reflect.DeepEqual(got[0], catalogHeaders) || got[1][5] != "Terminal A" {
		t.Fatalf("%#v", got)
	}
	zipped := filepath.Join(dir, "cat.zip")
	if e := integratedPOProducts(src, "", zipped, 0, false, true, [3]bool{false, false, true}, log); e != nil {
		t.Fatal(e)
	}
	z, e := zip.OpenReader(zipped)
	if e != nil {
		t.Fatal(e)
	}
	if len(z.File) != 1 || z.File[0].Name != catalogFile {
		t.Fatal("unexpected ZIP content")
	}
	z.Close()
	previous, e := os.ReadFile(zipped)
	if e != nil {
		t.Fatal(e)
	}
	if e := integratedPOProducts(src, "", zipped, 0, true, true, [3]bool{false, false, true}, log, []string{"8", "9"}); e == nil {
		t.Fatal("missing expected unit accepted")
	}
	after, e := os.ReadFile(zipped)
	if e != nil || !bytes.Equal(previous, after) {
		t.Fatal("previous output changed")
	}
	sourceAfter, e := os.ReadFile(src)
	if e != nil || !bytes.Equal(arc, sourceAfter) {
		t.Fatal("source changed")
	}
}
func TestCatalogOfficialOptional(t *testing.T) {
	// Optional local cross-check with public ZIP; never downloads in CI.
	source := os.Getenv("REDTS_QA_CATALOG_ZIP")
	if source == "" {
		t.Skip("public PO ZIP not supplied")
	}
	dir := t.TempDir()
	dest := filepath.Join(dir, catalogFile)
	if e := processCatalogInput(poInput{archive: source}, dest, dir, false, func(s string) { t.Log(s) }); e != nil {
		t.Fatal(e)
	}
	f, e := openWorkbookFile(dest)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	rows, e := workbookRows(f, catalogSheet)
	if e != nil {
		t.Fatal(e)
	}
	counts := map[string]int{}
	historic := 0
	for _, r := range rows[1:] {
		counts[r[10]]++
		if r[7] != "" && r[7] < "2027-01-02" {
			historic++
		}
	}
	t.Logf("catalogue records %d / statuses %v / historical %d", len(rows)-1, counts, historic)
	if counts["CONFIRMADO"] == 0 || historic == 0 {
		t.Fatal("no confirmed or historical directions")
	}
}
