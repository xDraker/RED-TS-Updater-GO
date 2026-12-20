package main

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func exportFixtureWrite(t *testing.T, p, data string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func assertExportBytes(t *testing.T, p, want string) {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil || string(b) != want {
		t.Fatalf("%s: %q, %v; want %q", p, b, err, want)
	}
}

func assertNoExportTemps(t *testing.T, root string) {
	t.Helper()
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if strings.HasPrefix(d.Name(), ".redts-") {
			t.Errorf("archivo temporal no retirado: %s", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestA04ZipPreservesLastValidExport(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "salida.zip")
	save := func(data string) error {
		return compressedOutput(dest, true, func(d string) error { return os.WriteFile(filepath.Join(d, "datos.txt"), []byte(data), 0600) })
	}
	if e := save("original"); e != nil {
		t.Fatal(e)
	}
	prior, e := os.ReadFile(dest)
	if e != nil {
		t.Fatal(e)
	}
	if e := compressedOutput(dest, false, func(string) error { t.Error("no debe generar al rechazar reemplazo"); return nil }); e == nil {
		t.Fatal("aceptó reemplazo")
	}
	problem := errors.New("escritura fallida")
	if e := compressedOutput(dest, true, func(string) error { return problem }); !errors.Is(e, problem) {
		t.Fatal(e)
	}
	if e := compressedOutput(dest, true, func(d string) error {
		exportFixtureWrite(t, filepath.Join(d, "parcial.txt"), "parcial")
		stopRequested.Store(true)
		return nil
	}); !errors.Is(e, context.Canceled) {
		stopRequested.Store(false)
		t.Fatalf("sin cancelación: %v", e)
	}
	stopRequested.Store(false)
	assertExportBytes(t, dest, string(prior))
	if e := save("reemplazo"); e != nil {
		t.Fatal(e)
	}
	r, e := zip.OpenReader(dest)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	if len(r.File) != 1 || r.File[0].Name != "datos.txt" {
		t.Fatal("contenido ZIP inesperado")
	}
	f, e := r.File[0].Open()
	if e != nil {
		t.Fatal(e)
	}
	got, e := io.ReadAll(f)
	f.Close()
	if e != nil || string(got) != "reemplazo" {
		t.Fatalf("ZIP inválido: %q %v", got, e)
	}
	assertNoExportTemps(t, dir)
}

func TestA04ProtectsSourceAndConcurrentOutput(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "entrada.xlsx")
	alias := filepath.Join(dir, "alias.xlsx")
	exportFixtureWrite(t, source, "entrada")
	if e := os.Link(source, alias); e != nil {
		t.Fatal(e)
	}
	write := func(p string) error { exportFixtureWrite(t, p, "salida"); return nil }
	for _, path := range []string{source, alias} {
		if e := writeExport(path, true, write, source); e == nil {
			t.Fatal("permitió sobrescribir la entrada")
		}
		assertExportBytes(t, path, "entrada")
	}
	fresh := filepath.Join(dir, "nuevo.xlsx")
	if e := writeExport(fresh, false, func(name string) error {
		exportFixtureWrite(t, fresh, "otro proceso")
		return write(name)
	}); e == nil {
		t.Fatal("sobrescribió una salida concurrente")
	}
	assertExportBytes(t, fresh, "otro proceso")
	assertNoExportTemps(t, dir)
}

func TestA04StagesAllWorkbooksBeforePublishing(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "consolidado.xlsx")
	unitDir := filepath.Join(dir, "consolidado - por unidad")
	if e := os.Mkdir(unitDir, 0755); e != nil {
		t.Fatal(e)
	}
	old := filepath.Join(unitDir, "PO 2026 U8 - Anexo 8.xlsx")
	exportFixtureWrite(t, dest, "consolidado anterior")
	exportFixtureWrite(t, old, "unidad anterior")
	rows := []Departure{
		{"8", "801", "A", "Ida", "Laboral", "06:00:00", "", "", "A2D"},
		{"9", "901", "B", "Retorno", "Domingo", "02:00:00", "", "", "A2D"},
	}
	metas := map[string]AnnexMeta{
		"8": {Unit: "8", Year: "2026", Capacities: [][]string{{"A2D", "60"}}},
		"9": {Unit: "9", Year: "2026", Capacities: [][]string{{"A2D", "60"}}},
	}
	err := saveDepartureOutputs(rows, AnnexMeta{}, metas, dest, true, 2, true, func(s string) {
		if strings.HasSuffix(s, "U9 - Anexo 8.xlsx") {
			stopRequested.Store(true)
		}
	})
	stopRequested.Store(false)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("sin cancelación: %v", err)
	}
	assertExportBytes(t, dest, "consolidado anterior")
	assertExportBytes(t, old, "unidad anterior")
	if _, err := os.Stat(filepath.Join(unitDir, "PO 2026 U9 - Anexo 8.xlsx")); !os.IsNotExist(err) {
		t.Fatalf("publicó U9: %v", err)
	}
	assertNoExportTemps(t, dir)
}
