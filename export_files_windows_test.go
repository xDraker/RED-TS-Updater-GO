package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func lockExport(t *testing.T, p string) func() {
	t.Helper()
	path, e := syscall.UTF16PtrFromString(p)
	if e != nil {
		t.Fatal(e)
	}
	h, e := syscall.CreateFile(path, syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING, 0, 0)
	if e != nil {
		t.Fatal(e)
	}
	return func() { syscall.CloseHandle(h) }
}

func TestA04LockedWindowsZip(t *testing.T) {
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
	unlock := lockExport(t, dest)
	err := save("nuevo")
	unlock()
	if err == nil {
		t.Fatal("sobrescribió ZIP bloqueado")
	}
	assertExportBytes(t, dest, string(prior))
	assertNoExportTemps(t, dir)
	if e := save("nuevo"); e != nil {
		t.Fatal(e)
	}
	r, e := zip.OpenReader(dest)
	if e != nil {
		t.Fatal(e)
	}
	r.Close()
}

func TestA04WindowsRollbackAfterLockedSecondFile(t *testing.T) {
	dir := t.TempDir()
	paths := []string{filepath.Join(dir, "primero.xlsx"), filepath.Join(dir, "bloqueado.xlsx")}
	for _, p := range paths {
		exportFixtureWrite(t, p, "original "+p)
	}
	var jobs []stagedExport
	for _, p := range paths {
		j, e := prepareExport(p, true)
		if e != nil {
			t.Fatal(e)
		}
		j.stage, e = stageExport(p, func(name string) error { return os.WriteFile(name, []byte("nuevo"), 0600) })
		if e != nil {
			t.Fatal(e)
		}
		jobs = append(jobs, j)
		defer os.Remove(j.stage)
	}
	unlock := lockExport(t, paths[1])
	err := publishExports(jobs)
	unlock()
	if err == nil {
		t.Fatal("sobrescribió el segundo archivo bloqueado")
	}
	for _, p := range paths {
		assertExportBytes(t, p, "original "+p)
	}
	for _, j := range jobs {
		os.Remove(j.stage)
	}
	assertNoExportTemps(t, dir)
}
