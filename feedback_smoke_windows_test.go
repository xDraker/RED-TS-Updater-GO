package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

func checkPortableFeedback(t *testing.T, root uintptr, phase feedbackPhase) {
	t.Helper()
	status, _, _ := user.NewProc("GetDlgItem").Call(root, 501)
	if status == 0 || smokeText(status) != phase.label() {
		t.Fatalf("estado visible %q; esperado %q", smokeText(status), phase.label())
	}
	progress, _, _ := user.NewProc("GetDlgItem").Call(root, 502)
	if progress != 0 {
		visible, _, _ := user.NewProc("IsWindowVisible").Call(progress)
		if (visible != 0) != phase.active() {
			t.Fatalf("indicador incoherente: %s", phase.label())
		}
	}
	stop, _, _ := user.NewProc("GetDlgItem").Call(root, 105)
	enabled, _, _ := user.NewProc("IsWindowEnabled").Call(stop)
	if (enabled != 0) != phase.canStop() {
		t.Fatalf("detener incoherente: %s", phase.label())
	}
}

// A local synthetic PO gives the real EXE enough work to stop cooperatively.
// The previous export is present and its bytes must survive cancellation.
func TestPortableFeedbackCancel(t *testing.T) {
	exe := os.Getenv("REDTS_SMOKE_EXE")
	if exe == "" {
		t.Skip("set REDTS_SMOKE_EXE to built Windows executable")
	}
	f, err := excelize.OpenReader(bytes.NewReader(poFixture(t, "4", "TEST-TS", "TEST-A", false)))
	if err != nil {
		t.Fatal(err)
	}
	for i := 9; i < 40000; i++ {
		row := []interface{}{"4", "TEST-TS", "TEST-A", "Ida", "Laboral", fmt.Sprintf("%02d:%02d:%02d", (i/3600)%24, (i/60)%60, i%60), "", "", "C2D"}
		if err = f.SetSheetRow("Sheet1", fmt.Sprintf("A%d", i), &row); err != nil {
			t.Fatal(err)
		}
	}
	b, err := f.WriteToBuffer()
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "destino")
	if err = os.Mkdir(out, 0700); err != nil {
		t.Fatal(err)
	}
	src, dst := filepath.Join(dir, "po.zip"), filepath.Join(out, "salida.zip")
	writeCodeFixture(t, src, poTestZip(t, map[string][]byte{"U4/Anexo 8.xlsx": b.Bytes()}))
	previous := poTestZip(t, map[string][]byte{"anterior.txt": []byte("conservar")})
	writeCodeFixture(t, dst, previous)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	app := exec.CommandContext(ctx, exe)
	if err = app.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = app.Process.Kill(); _ = app.Wait() }()
	pid := uint32(app.Process.Pid)
	root := smokeWait(t, ctx, "ventana de procesamiento", func() uintptr { return smokeFindWindow(pid, "REDTSUpdaterV2", 0) })
	checkPortableFeedback(t, root, feedbackIdle)
	smokeClick(t, root, 204)
	process, _, _ := user.NewProc("GetDlgItem").Call(root, 104)
	smokeWait(t, ctx, "PO DTPM", func() uintptr {
		if smokeText(process) == "DESCARGAR Y PROCESAR PO" {
			return process
		}
		return 0
	})
	smokeClick(t, root, 301)
	smokeClick(t, root, 305)
	edits := smokeInputEdits(root)
	smokeSet(t, edits[0], src)
	smokeSet(t, edits[2], dst)
	smokeClick(t, root, 104)
	prompt := smokeWait(t, ctx, "confirmación", func() uintptr { return smokeFindWindow(pid, "#32770", root) })
	smokeClick(t, prompt, 6)
	status, _, _ := user.NewProc("GetDlgItem").Call(root, 501)
	smokeWait(t, ctx, "procesando", func() uintptr {
		if smokeText(status) == feedbackProcessing.label() {
			return status
		}
		return 0
	})
	checkPortableFeedback(t, root, feedbackProcessing)
	smokeClick(t, root, 105)
	result := smokeWait(t, ctx, "resultado de cancelación", func() uintptr {
		h := smokeFindWindow(pid, "#32770", root)
		if h != prompt {
			return h
		}
		return 0
	})
	if s := smokeDialogText(result); !strings.Contains(s, "Proceso cancelado") {
		t.Fatalf("resultado inesperado %q", s)
	}
	// Terminal text is set before the modal. The old export must be intact.
	checkPortableFeedback(t, root, feedbackCanceled)
	if got, err := os.ReadFile(dst); err != nil || !bytes.Equal(got, previous) {
		t.Fatal("cancelación reemplazó la exportación anterior")
	}
	var log uintptr
	for _, h := range smokeChildren(root) {
		if smokeClass(h) == "Edit" {
			style, _, _ := user.NewProc("GetWindowLongW").Call(h, uintptr(^uint32(15)))
			if style&4 != 0 {
				log = h
				break
			}
		}
	}
	assertNoExportTemps(t, out)
	if log == 0 || !strings.Contains(smokeText(log), "Cancelación solicitada") {
		t.Fatal("registro no conserva la solicitud de detención")
	}
}
