package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestWindowsUNCAndExtendedPrefix(t *testing.T) {
	short := `\\santiago\G.COF\Operación [Prueba]\salida.xlsx`
	got, e := windowsExportPathString(short)
	if e != nil || got != short {
		t.Fatalf("UNC corta: %q %v", got, e)
	}
	long := `\\santiago\G.COF\` + strings.Repeat("ruta extensa\\", 25) + "salida.xlsx"
	got, e = windowsExportPathString(long)
	if e != nil || got != `\\?\UNC\`+long[2:] {
		t.Fatalf("UNC larga: %q %v", got, e)
	}
	got, e = windowsExportPathString(got)
	if e != nil || !strings.HasPrefix(got, `\\?\UNC\`) {
		t.Fatalf("UNC extendida: %q %v", got, e)
	}
}

func TestWindowsLongUnicodeExportAndLockedDestination(t *testing.T) {
	dir := filepath.Join(t.TempDir(), strings.Repeat("Ñandú [ruta]", 10), strings.Repeat("carpeta larga ", 9)+"final")
	dest := filepath.Join(dir, "Horarios de operación.xlsx")
	if len(dest) < 260 {
		t.Fatal("ruta insuficientemente larga")
	}
	write := func(value string) error {
		return writeExport(dest, true, func(p string) error { return os.WriteFile(p, []byte(value), 0600) })
	}
	if e := write("anterior"); e != nil {
		t.Fatal(e)
	}
	assertExportBytes(t, dest, "anterior")
	p, e := exportWindowsPath(dest)
	if e != nil {
		t.Fatal(e)
	}
	h, e := syscall.CreateFile(p, syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING, 0, 0)
	if e != nil {
		t.Fatal(e)
	}
	e = write("nuevo")
	syscall.CloseHandle(h)
	if e == nil || (!strings.Contains(e.Error(), "bloqueado") && !errors.Is(e, syscall.Errno(5))) {
		t.Fatalf("no informó bloqueo %v", e)
	}
	assertExportBytes(t, dest, "anterior")
	assertNoExportTemps(t, dir)
	if e = write("nuevo"); e != nil {
		t.Fatal(e)
	}
	assertExportBytes(t, dest, "nuevo")
}

func TestWindowsInvalidTargetsRejectedBeforeWrite(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"NUL.xlsx", "archivo.xlsx:stream", "otro.xlsx."} {
		p := filepath.Join(dir, name)
		if e := writeExport(p, true, func(s string) error { t.Error("escritura iniciada sobre nombre inseguro"); return nil }); e == nil {
			t.Fatalf("nombre admitido %s", name)
		}
	}
	entries, e := os.ReadDir(dir)
	if e != nil || len(entries) != 0 {
		t.Fatalf("archivos inesperados %v %v", entries, e)
	}
}
func TestWindowsExportErrorMessagesPreserveCause(t *testing.T) {
	for _, tc := range []struct {
		code    syscall.Errno
		message string
	}{{5, "permisos"}, {32, "bloqueado"}, {53, "red"}, {112, "espacio"}, {206, "longitud"}} {
		got := describeExportError(&os.PathError{Op: "open", Path: "destino", Err: tc.code})
		if !errors.Is(got, tc.code) || !strings.Contains(got.Error(), tc.message) {
			t.Fatalf("%d: %v", tc.code, got)
		}
		if again := describeExportError(got); again != got {
			t.Fatal("error duplicado")
		}
	}
}
