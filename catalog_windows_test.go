//go:build windows

package main

import (
	"archive/zip"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Drive the built application, not a mocked checkbox. Keep all source data
// synthetic and test that catalog-only mode never creates a schedule product.
func TestPortableC05(t *testing.T) {
	exe := os.Getenv("REDTS_SMOKE_EXE")
	if exe == "" {
		t.Skip("set REDTS_SMOKE_EXE to the built Windows executable")
	}
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "source.zip"), filepath.Join(dir, "catalog.zip")
	if e := os.WriteFile(src, poTestZip(t, map[string][]byte{"U8/Anexo 2.xlsx": catalogFixture(t, true, false, true)}), 0600); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	app := exec.CommandContext(ctx, exe)
	if e := app.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { _ = app.Process.Kill(); _ = app.Wait() }()
	pid := uint32(app.Process.Pid)
	root := smokeWait(t, ctx, "ventana REDTSUpdaterV2", func() uintptr { return smokeFindWindow(pid, "REDTSUpdaterV2", 0) })
	smokeClick(t, root, 204)
	get := user.NewProc("GetDlgItem")
	process, _, _ := get.Call(root, 104)
	smokeWait(t, ctx, "pestaña PO DTPM", func() uintptr {
		if smokeText(process) == "DESCARGAR Y PROCESAR PO" {
			return process
		}
		return 0
	})
	catalog, _, _ := get.Call(root, 314)
	if catalog == 0 {
		t.Fatal("checkbox catálogo no existe")
	}
	checked, _, _ := send.Call(catalog, 0xF0, 0, 0)
	if checked != 0 {
		t.Fatal("catálogo debe estar desactivado por defecto")
	}
	smokeClick(t, root, 305)
	smokeClick(t, root, 306)
	smokeClick(t, root, 314)
	smokeWait(t, ctx, "checkbox catálogo activado", func() uintptr {
		state, _, _ := send.Call(catalog, 0xF0, 0, 0)
		if state == 1 {
			return catalog
		}
		return 0
	})
	edits := smokeInputEdits(root)
	if len(edits) != 3 {
		t.Fatal("entradas inesperadas")
	}
	smokeSet(t, edits[0], src)
	smokeSet(t, edits[2], dst)
	smokeClick(t, root, 104)
	prompt := smokeWait(t, ctx, "confirmación", func() uintptr { return smokeFindWindow(pid, "#32770", root) })
	smokeClick(t, prompt, 6)
	result := smokeWait(t, ctx, "resultado", func() uintptr {
		h := smokeFindWindow(pid, "#32770", root)
		if h != prompt {
			return h
		}
		return 0
	})
	if msg := smokeDialogText(result); !strings.Contains(msg, "Actualización completada") {
		t.Fatal(msg)
	}
	z, e := zip.OpenReader(dst)
	if e != nil {
		t.Fatal(e)
	}
	defer z.Close()
	if len(z.File) != 1 || z.File[0].Name != catalogFile {
		t.Fatal("ZIP contiene productos no seleccionados")
	}
	r, e := z.File[0].Open()
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	f, e := openWorkbookReader(r)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	rows, e := workbookRows(f, catalogSheet)
	if e != nil || len(rows) != 3 || rows[1][5] != "Terminal A" || rows[2][5] != "Terminal B" {
		t.Fatal("catálogo no coincide")
	}
}
