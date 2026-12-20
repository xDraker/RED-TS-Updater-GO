package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func writeCodeFixture(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.WriteFile(path, content, 0600); err != nil {
		t.Fatal(err)
	}
}

func requireCodeBlock(t *testing.T, err error) *userCodeBlock {
	t.Helper()
	var block *userCodeBlock
	if !errors.As(err, &block) {
		t.Fatalf("se esperaba bloqueo por códigos, se obtuvo %v", err)
	}
	return block
}

func TestUserCodeResolutionByUnitAndTS(t *testing.T) {
	rows := []Departure{
		{"4", "TEST-TS", "TEST-U4"}, {" U4 ", " test-ts ", ""},
		{"5", "TEST-TS", "TEST-U5"}, {"5", "TEST-TS", ""},
		{"8", "TEST-TS", ""}, {"4", "TEST-OTRO", ""},
	}
	before := append([]Departure(nil), rows...)
	var log []string
	block := requireCodeBlock(t, validateUserCodes(rows, nil, nil, nil, func(s string) { log = append(log, s) }))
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
	if got, want := block.issues, []userCodeIssue{
		{userCodeKey{"4", "TEST-OTRO"}, 1, nil}, {userCodeKey{"8", "TEST-TS"}, 1, nil},
	}; !reflect.DeepEqual(got, want) {
		t.Fatalf("incidencias: %v, esperado %v", got, want)
	}
	if !strings.Contains(strings.Join(log, "\n"), "Códigos recuperados: 2 salidas") {
		t.Fatalf("resumen de recuperación: %v", log)
	}
}

func TestUserCodeConflictIsNotGuessedAndIsReported(t *testing.T) {
	dir := t.TempDir()
	refs := filepath.Join(dir, "referencia-anidada.zip")
	writeCodeFixture(t, refs, poTestZip(t, map[string][]byte{"interno.zip": poTestZip(t, map[string][]byte{
		"referencia-a.xlsx":     poFixture(t, "4", "TEST-DOBLE", "TEST-U4-A", false),
		"referencia-b.xlsx":     poFixture(t, "4", "TEST-DOBLE", "TEST-U4-B", false),
		"referencia-unica.xlsx": poFixture(t, "5", "TEST-DOBLE", "TEST-U5", false),
	})}))
	rows := []Departure{{"4", "TEST-DOBLE", ""}, {"4", "TEST-FIJO", "USUARIO-CONSERVADO"}, {"5", "TEST-DOBLE", ""}}
	block := requireCodeBlock(t, validateUserCodes(rows, nil, []string{refs}, nil, func(string) {}))
	if rows[0][2] != "" || rows[1][2] != "USUARIO-CONSERVADO" || rows[2][2] != "TEST-U5" {
		t.Fatalf("equivalencias incorrectas: %v", rows)
	}
	path, err := saveUserCodeReport(block, dir)
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got, err := f.GetRows("Control códigos")
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"Unidad", "Código TS", "Salidas del servicio", "Estado", "Códigos encontrados"},
		{"4", "TEST-DOBLE", "1", "Equivalencias contradictorias", "TEST-U4-A, TEST-U4-B"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Control códigos: %v, esperado %v", got, want)
	}
}

func TestUserCodeConflictAlreadyPresentCannotBeSilentlyCleared(t *testing.T) {
	rows := []Departure{{"4", "TEST-TS", "TEST-A"}, {"4", "TEST-TS", "TEST-B"}}
	before := append([]Departure(nil), rows...)
	block := requireCodeBlock(t, validateUserCodes(rows, nil, nil, nil, func(string) {}))
	if !reflect.DeepEqual(rows, before) {
		t.Fatalf("se reescribió un código informado: %v", rows)
	}
	if got, want := block.issues, []userCodeIssue{{userCodeKey{"4", "TEST-TS"}, 2, []string{"TEST-A", "TEST-B"}}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("incidencias: %v, esperado %v", got, want)
	}
}

func TestPOWithoutUserCodeBlocksExportKeepsDiagnostic(t *testing.T) {
	for _, tc := range []struct {
		name     string
		output   int
		compress bool
	}{
		{"consolidado", 0, false}, {"por unidad", 1, false}, {"ambos", 2, false}, {"zip", 2, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src := filepath.Join(dir, "po.zip")
			dst := filepath.Join(dir, "salida.xlsx")
			writeCodeFixture(t, src, poTestZip(t, map[string][]byte{
				"U4/Anexo 8.xlsx": poFixture(t, "4", "TEST-FALTANTE", "", false),
				"U5/Anexo 8.xlsx": poFixture(t, "5", "TEST-VALIDO", "VAL", false),
			}))
			log := func(string) {}
			var err error
			switch {
			case tc.compress:
				dst = filepath.Join(dir, "salida.zip")
				writeCodeFixture(t, dst, []byte("anterior"))
				err = integratedPO(src, "", dst, tc.output, true, true, [2]bool{false, true}, log)
			case tc.output == 1:
				dst = filepath.Join(dir, "por unidad")
				err = processPO(src, "", dst, tc.output, false, log)
			default:
				writeCodeFixture(t, dst, []byte("anterior"))
				err = processPO(src, "", dst, tc.output, true, log)
			}
			requireCodeBlock(t, reportBlockedUserCodes(err, filepath.Join(dir, "seleccion.xlsx")))
			if tc.output == 1 {
				if _, err := os.Stat(dst); !os.IsNotExist(err) {
					t.Fatalf("se creó salida por unidad: %v", err)
				}
			} else if existing, err := os.ReadFile(dst); err != nil || string(existing) != "anterior" {
				t.Fatalf("cambió el destino anterior: %q %v", existing, err)
			}
			if _, err := os.Stat(filepath.Join(dir, "salida - por unidad")); !os.IsNotExist(err) {
				t.Fatalf("se creó salida por unidad: %v", err)
			}
			files, err := filepath.Glob(filepath.Join(dir, "Control códigos - *.xlsx"))
			if err != nil || len(files) != 1 {
				t.Fatalf("se esperaba solo un informe separado: %v %v", files, err)
			}
			f, err := excelize.OpenFile(files[0])
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if sheets := f.GetSheetList(); !reflect.DeepEqual(sheets, []string{"Control códigos"}) {
				t.Fatalf("el informe contiene hojas operativas: %v", sheets)
			}
			if got, err := f.GetCellValue("Control códigos", "B2"); err != nil || got != "TEST-FALTANTE" {
				t.Fatalf("no se registró el TS: %q %v", got, err)
			}
		})
	}
}

func TestExplicitCodeContradictedByReferenceBlocksLocalAnnex(t *testing.T) {
	for _, convert := range []bool{false, true} {
		dir := t.TempDir()
		src, refs, dst := filepath.Join(dir, "origen.xlsx"), filepath.Join(dir, "referencia.xlsx"), filepath.Join(dir, "salida.xlsx")
		writeCodeFixture(t, src, poFixture(t, "4", "TEST-TS", "FUENTE", convert))
		writeCodeFixture(t, refs, poFixture(t, "4", "TEST-TS", "OTRO", false))
		block := requireCodeBlock(t, processDepartureOutput(src, dst, convert, 0, false, func(string) {}, refs))
		if !reflect.DeepEqual(block.issues[0].candidates, []string{"FUENTE", "OTRO"}) {
			t.Fatalf("no muestra las dos equivalencias: %v", block.issues)
		}
		if _, err := os.Stat(dst); !os.IsNotExist(err) {
			t.Fatalf("se generó un archivo operativo: %v", err)
		}
	}
}

func TestPOAcceptsUniqueRecoveryAndPreservesDeparture(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "po.zip"), filepath.Join(dir, "salida.xlsx")
	writeCodeFixture(t, src, poTestZip(t, map[string][]byte{
		"U4/Anexo 8.xlsx": poFixture(t, "4", "TEST-TS", "", false),
		"U4/Anexo 1.xlsx": poFixture(t, "4", "TEST-TS", "RECUPERADO", false),
	}))
	if err := processPO(src, "", dst, 0, false, func(string) {}); err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := f.GetRows("Salidas")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 8 || !reflect.DeepEqual(rows[7], []string{"4", "TEST-TS", "RECUPERADO", "Ida", "Laboral", "06:00:00", "", "", "C2D"}) {
		t.Fatalf("salida alterada: %v", rows)
	}
}

func TestUserCodeFallbackConflictAndUnavailability(t *testing.T) {
	for _, available := range []bool{true, false} {
		rows := []Departure{{"4", "TEST-FALTA", ""}, {"4", "TEST-FIJO", "A"}}
		networkErr := errors.New("referencia no disponible")
		block := requireCodeBlock(t, validateUserCodes(rows, nil, nil, func(codes userCodeIndex, _ func(string)) error {
			if !available {
				return networkErr
			}
			codes.add("4", "TEST-FALTA", "OK")
			codes.add("4", "TEST-FIJO", "B")
			return nil
		}, func(string) {}))
		if available && (rows[0][2] != "OK" || len(block.issues) != 1 || block.issues[0].ts != "TEST-FIJO") {
			t.Fatalf("la referencia aportó un conflicto no detectado: %v / %v", rows, block)
		}
		if !available && (rows[0][2] != "" || block.recoveryErr != networkErr || block.issues[0].ts != "TEST-FALTA") {
			t.Fatalf("faltante o error de recuperación no registrado: %v / %v", rows, block)
		}
	}
}

func TestUserCodeReportDoesNotOverwriteOtherDiagnostics(t *testing.T) {
	dir := t.TempDir()
	block := &userCodeBlock{issues: []userCodeIssue{{userCodeKey{"4", "TEST-A"}, 1, nil}}}
	a, err := saveUserCodeReport(block, dir)
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(a)
	if err != nil {
		t.Fatal(err)
	}
	block.issues[0].ts = "TEST-B"
	b, err := saveUserCodeReport(block, dir)
	if err != nil || a == b {
		t.Fatalf("se reutilizó un informe: %s %s %v", a, b, err)
	}
	newA, err := os.ReadFile(a)
	if err != nil || !bytes.Equal(newA, original) {
		t.Fatalf("se alteró informe anterior: %v", err)
	}
}

func TestIntegratedPOPublishesNoPartialAnnexOne(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "origen.zip")
	a1 := excelize.NewFile()
	defer a1.Close()
	for row, vals := range map[string][]string{
		"A1": {"Anexo 1"},
		"A2": {"", "", "", "4"},
		"A6": {"Unidad", "Código TS", "Código Usuario", "Sentido", "Tipo Día", "Tramo Horario", "Hora Inicio", "Hora Término"},
		"A7": {"4", "OTRO-TS", "GTEST", "Ida", "Laboral", "Diurno", "06:00:00", "23:00:00"},
	} {
		if err := a1.SetSheetRow("Sheet1", row, &vals); err != nil {
			t.Fatal(err)
		}
	}
	b, err := a1.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	writeCodeFixture(t, src, poTestZip(t, map[string][]byte{
		"U4/Anexo 1.xlsx": b.Bytes(),
		"U4/Anexo 8.xlsx": poFixture(t, "4", "TEST-FALTANTE", "", false),
	}))
	log := func(string) {}
	if err := integratedPO(src, "", filepath.Join(dir, "solo-anexo1"), 0, false, false, [2]bool{true, false}, log); err != nil {
		t.Fatalf("el Anexo 1 independiente debe seguir funcionando: %v", err)
	}
	for _, tc := range []struct {
		name string
		zip  bool
	}{{"integrado-zip.zip", true}, {"integrado-carpeta", false}} {
		dest := filepath.Join(dir, tc.name)
		err := integratedPO(src, "", dest, 2, false, tc.zip, [2]bool{true, true}, log)
		requireCodeBlock(t, reportBlockedUserCodes(err, dest))
		if _, err := os.Stat(dest); !os.IsNotExist(err) {
			t.Fatalf("se publicaron resultados parciales: %v", err)
		}
	}
}

func TestUserCodeCaseDifferencesAreNotConflicts(t *testing.T) {
	rows := []Departure{
		{"14", "TEST-TS", "417E", "Ida", "Laboral", "06:00:00", "", "", "C2D"},
		{"14", "TEST-TS", "417e", "Ida", "Laboral", "06:10:00", "", "", "C2D"},
		{"14", "TEST-TS", "", "Ida", "Laboral", "06:20:00", "", "", "C2D"},
	}
	embedded := []Departure{{"14", "test-ts", "417e"}}
	if err := validateUserCodes(rows, embedded, nil, nil, func(string) {}); err != nil {
		t.Fatalf("las mayúsculas son equivalentes: %v", err)
	}
	if got := []string{rows[0][2], rows[1][2], rows[2][2]}; !reflect.DeepEqual(got, []string{"417E", "417e", "417E"}) {
		t.Fatalf("cambió la escritura original o no se recuperó el código: %v", got)
	}
	f := excelize.NewFile()
	defer f.Close()
	if err := writeDepartures(f, rows, AnnexMeta{Unit: "14", Capacities: [][]string{{"C2D", "90"}}}, true); err != nil {
		t.Fatal(err)
	}
	if got, err := f.GetCellValue("417E", "D3"); err != nil || got != "417E" {
		t.Fatalf("el itinerario perdió su código de cabecera: %q %v", got, err)
	}
	embedded = append(embedded, Departure{"14", "TEST-TS", "0417E"})
	block := requireCodeBlock(t, validateUserCodes(rows, embedded, nil, nil, func(string) {}))
	if len(block.issues) != 1 || !reflect.DeepEqual(block.issues[0].candidates, []string{"0417E", "417E"}) {
		t.Fatalf("un cero inicial debe seguir distinguiendo códigos: %v", block.issues)
	}
}
