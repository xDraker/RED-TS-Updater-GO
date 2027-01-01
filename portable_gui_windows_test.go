package main

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/xuri/excelize/v2"
)

// TestPortableC01 drives the already-built portable executable via the same
// Win32 controls as a user. All workbook data are synthetic; no download mode.
func TestPortableC01(t *testing.T) {
	exe := os.Getenv("REDTS_SMOKE_EXE")
	if exe == "" {
		t.Skip("set REDTS_SMOKE_EXE to the built Windows executable")
	}
	for _, tc := range []struct{ name, code, reference, state, candidates, point string }{
		{"exporta", "TEST-A", "", "", "", ""},
		{"exporta_inyectado", "TESTY", "TEST", "", "", "PARADA-INTERMEDIA"},
		{"bloquea_faltante", "", "", "Código faltante", "", ""},
		{"bloquea_contradictorio", "TEST-A", "TEST-B", "Equivalencias contradictorias", "TEST-A, TEST-B", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			unit, ts := "4", "TEST-TS"
			if tc.point != "" {
				unit, ts = "8", "TEST-TSY"
			}
			dir := t.TempDir()
			out := filepath.Join(dir, "destino")
			if err := os.Mkdir(out, 0700); err != nil {
				t.Fatal(err)
			}
			src, dst := filepath.Join(dir, "po local.zip"), filepath.Join(out, "salida.zip")
			entries := map[string][]byte{"U4/Anexo 8.xlsx": poFixture(t, "4", ts, tc.code, false)}
			if tc.point != "" {
				entries = map[string][]byte{"U8/Anexo 4.xlsx": fixtureInjection(t, unit, ts, tc.code, tc.point), "U8/Anexo 3.xlsx": poFixture(t, unit, ts, tc.reference, false)}
			} else if tc.reference != "" {
				entries["U4/Anexo 1.xlsx"] = poFixture(t, "4", ts, tc.reference, false)
			}
			writeCodeFixture(t, src, poTestZip(t, entries))
			previous := poTestZip(t, map[string][]byte{"anterior.txt": []byte("conservar")})
			if tc.state != "" {
				writeCodeFixture(t, dst, previous)
			}

			ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
			defer cancel()
			app := exec.CommandContext(ctx, exe)
			if err := app.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = app.Process.Kill(); _ = app.Wait() }()
			pid := uint32(app.Process.Pid)
			root := smokeWait(t, ctx, "ventana REDTSUpdaterV2", func() uintptr {
				return smokeFindWindow(pid, "REDTSUpdaterV2", 0)
			})
			if version := os.Getenv("REDTS_EXPECT_VERSION"); version != "" {
				want := "RED-TS Updater | " + version + " | MIT - xDraker"
				if got := smokeText(root); got != want {
					t.Fatalf("título=%q, esperado=%q", got, want)
				}
			}
			smokeClick(t, root, 204) // PO DTPM
			// Wait for tab state acknowledgement before reading or setting inputs.
			process, _, _ := user.NewProc("GetDlgItem").Call(root, 104)
			smokeWait(t, ctx, "pestaña PO DTPM", func() uintptr {
				if smokeText(process) == "DESCARGAR Y PROCESAR PO" {
					return process
				}
				return 0
			})
			smokeClick(t, root, 301) // Consolidado
			smokeClick(t, root, 305) // Disable Anexo 1; keep Anexo 8 and ZIP enabled.
			edits := smokeInputEdits(root)
			if len(edits) != 3 {
				t.Fatalf("se esperaban 3 entradas, se detectaron %d", len(edits))
			}
			smokeSet(t, edits[0], src)
			smokeSet(t, edits[2], dst)
			smokeClick(t, root, 104)
			prompt := smokeWait(t, ctx, "confirmación de reemplazo", func() uintptr {
				return smokeFindWindow(pid, "#32770", root)
			})
			if got := smokeDialogText(prompt); !strings.Contains(got, "reemplazar archivos de salida") {
				t.Fatalf("confirmación inesperada: %q", got)
			}
			smokeClick(t, prompt, 6) // Yes: check the old ZIP is preserved even if overwrite was allowed.
			result := smokeWait(t, ctx, "resultado del proceso", func() uintptr {
				h := smokeFindWindow(pid, "#32770", root)
				if h != prompt {
					return h
				}
				return 0
			})
			summary := smokeDialogText(result)
			if tc.state == "" {
				checkPortableFeedback(t, root, feedbackSuccess)
			} else {
				checkPortableFeedback(t, root, feedbackError)
			}
			t.Logf("EXE: %s", summary)

			files, err := os.ReadDir(out)
			if err != nil {
				t.Fatal(err)
			}
			if tc.state == "" {
				if !strings.Contains(summary, "Actualización completada") || len(files) != 1 {
					t.Fatalf("exportación no completada: %q; archivos: %v", summary, files)
				}
				got := smokeReadExport(t, dst, tc.point)
				want := []string{unit, ts, tc.code, "Ida", "Laboral", "06:00:00", "", "", "C2D"}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("salida=%q, esperado=%q", got, want)
				}
				return
			}

			if !strings.Contains(summary, "ERROR:") || !strings.Contains(summary, "Control códigos") {
				t.Fatalf("el EXE no informó el bloqueo: %q", summary)
			}
			if got, err := os.ReadFile(dst); err != nil || !bytes.Equal(got, previous) {
				t.Fatalf("se alteró el ZIP anterior: %v", err)
			}
			reports, err := filepath.Glob(filepath.Join(out, "Control códigos - *.xlsx"))
			if err != nil || len(reports) != 1 || len(files) != 2 {
				t.Fatalf("se esperaba solo el informe y el ZIP anterior: %v, %v, %v", reports, files, err)
			}
			f, err := excelize.OpenFile(reports[0])
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			const sheet = "Control códigos"
			if got := f.GetSheetList(); !reflect.DeepEqual(got, []string{sheet}) {
				t.Fatalf("hojas del diagnóstico: %v", got)
			}
			want := []string{"4", ts, "1", tc.state, tc.candidates}
			for i, expected := range want {
				cell := string(rune('A'+i)) + "2"
				if got, err := f.GetCellValue(sheet, cell); err != nil || got != expected {
					t.Fatalf("diagnóstico %s=%q, esperado=%q: %v", cell, got, expected, err)
				}
			}
		})
	}
}

func smokeReadExport(t *testing.T, dst string, point string) []string {
	t.Helper()
	z, err := zip.OpenReader(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if len(z.File) != 1 || z.File[0].Name != "Anexos 8 consolidado.xlsx" {
		t.Fatalf("contenido inesperado del ZIP: %v", z.File)
	}
	r, err := z.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	f, err := excelize.OpenReader(r)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := f.GetRows("Salidas")
	if err != nil || len(rows) != 8 {
		t.Fatalf("salidas inesperadas: %v, %v", rows, err)
	}
	if point != "" {
		want := [][]string{injectionHeader, {"8", rows[7][0], rows[7][1], rows[7][2], rows[7][3], rows[7][4], rows[7][5], point}}
		got, e := f.GetRows(injectionSheet)
		if e != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("punto de inicio no conservado: %v, %v", got, e)
		}
	}
	return rows[7]
}

func smokeWait(t *testing.T, ctx context.Context, what string, find func() uintptr) uintptr {
	t.Helper()
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		if h := find(); h != 0 {
			return h
		}
		select {
		case <-ctx.Done():
			t.Fatalf("no se detectó %s: %v", what, ctx.Err())
		case <-tick.C:
		}
	}
}

type smokeWindowSearch struct {
	pid          uint32
	class        string
	owner, found uintptr
}

var smokeEnumLock sync.Mutex
var smokeSearch smokeWindowSearch

var smokeEnumCallback = syscall.NewCallback(func(h, _ uintptr) uintptr {
	s := &smokeSearch
	var actual uint32
	user.NewProc("GetWindowThreadProcessId").Call(h, uintptr(unsafe.Pointer(&actual)))
	if actual != s.pid || smokeClass(h) != s.class {
		return 1
	}
	if s.owner != 0 {
		hOwner, _, _ := user.NewProc("GetWindow").Call(h, 4) // GW_OWNER
		if hOwner != s.owner {
			return 1
		}
	}
	visible, _, _ := user.NewProc("IsWindowVisible").Call(h)
	if visible == 0 {
		return 1
	}
	s.found = h
	return 0
})

func smokeFindWindow(pid uint32, wantClass string, owner uintptr) uintptr {
	smokeEnumLock.Lock()
	defer smokeEnumLock.Unlock()
	smokeSearch = smokeWindowSearch{pid: pid, class: wantClass, owner: owner}
	user.NewProc("EnumWindows").Call(smokeEnumCallback, 0)
	return smokeSearch.found
}

func smokeClass(h uintptr) string {
	var b [128]uint16
	user.NewProc("GetClassNameW").Call(h, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return syscall.UTF16ToString(b[:])
}

func smokeChildren(h uintptr) []uintptr {
	getWindow := user.NewProc("GetWindow")
	var children []uintptr
	for v, _, _ := getWindow.Call(h, 5); v != 0; v, _, _ = getWindow.Call(v, 2) {
		children = append(children, v)
	}
	return children
}

func smokeInputEdits(h uintptr) []uintptr {
	type edit struct {
		h  uintptr
		y  int32
		id uintptr
	}
	var edits []edit
	for _, v := range smokeChildren(h) {
		if smokeClass(v) != "Edit" {
			continue
		}
		id, _, _ := user.NewProc("GetDlgCtrlID").Call(v)
		if id == 309 { // Expected-units edit is not an input/output path.
			continue
		}
		style, _, _ := user.NewProc("GetWindowLongW").Call(v, uintptr(^uint32(15))) // GWL_STYLE (-16)
		if style&4 != 0 {                                                           // ES_MULTILINE: skip log box.
			continue
		}
		var rect [4]int32
		user.NewProc("GetWindowRect").Call(v, uintptr(unsafe.Pointer(&rect[0])))
		edits = append(edits, edit{v, rect[1], id})
	}
	sort.Slice(edits, func(i, j int) bool {
		if edits[i].id >= 401 && edits[i].id <= 403 && edits[j].id >= 401 && edits[j].id <= 403 {
			return edits[i].id < edits[j].id
		}
		return edits[i].y < edits[j].y
	})
	var handles []uintptr
	for _, e := range edits {
		handles = append(handles, e.h)
	}
	return handles
}

func smokeDialogText(h uintptr) string {
	var parts []string
	for _, v := range smokeChildren(h) {
		if smokeClass(v) == "Static" {
			if s := smokeText(v); s != "" {
				parts = append(parts, s)
			}
		}
	}
	return strings.Join(parts, " ")
}

func smokeText(h uintptr) string {
	var b [2048]uint16
	var result uintptr
	if h != 0 {
		user.NewProc("SendMessageTimeoutW").Call(h, 0xD, uintptr(len(b)), uintptr(unsafe.Pointer(&b[0])), 2, 1000, uintptr(unsafe.Pointer(&result)))
	}
	return syscall.UTF16ToString(b[:])
}

func smokeSet(t *testing.T, h uintptr, value string) {
	t.Helper()
	p, err := syscall.UTF16PtrFromString(value)
	if err != nil {
		t.Fatal(err)
	}
	var result uintptr
	ok, _, err := user.NewProc("SendMessageTimeoutW").Call(h, 0xC, 0, uintptr(unsafe.Pointer(p)), 2, 3000, uintptr(unsafe.Pointer(&result)))
	runtime.KeepAlive(p)
	if ok == 0 || result == 0 || smokeText(h) != value {
		t.Fatalf("no se pudo introducir %q: %v", value, err)
	}
}

func smokeClick(t *testing.T, parent uintptr, id uintptr) {
	t.Helper()
	button, _, _ := user.NewProc("GetDlgItem").Call(parent, id)
	if button == 0 {
		t.Fatalf("no se encontró el control %d", id)
	}
	if ok, _, err := user.NewProc("PostMessageW").Call(parent, 0x111, id, button); ok == 0 {
		t.Fatalf("no se pudo pulsar %d: %v", id, err)
	}
}

// TestPortableC03 exercises the independent Anexo 1 tab and the real diagnostic.
func TestPortableC03(t *testing.T) {
	exe := os.Getenv("REDTS_SMOKE_EXE")
	if exe == "" {
		t.Skip("set REDTS_SMOKE_EXE to the built Windows executable")
	}
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "po local.zip"), filepath.Join(dir, "salida.xlsx")
	writeCodeFixture(t, src, poTestZip(t, map[string][]byte{
		"U4/Anexo 1.xlsx": c03AnnexOne(t, "NO_ES_HORA", true, false),
	}))
	previous := []byte("conservar archivo anterior")
	writeCodeFixture(t, dst, previous)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	app := exec.CommandContext(ctx, exe)
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = app.Process.Kill(); _ = app.Wait() }()
	pid := uint32(app.Process.Pid)
	root := smokeWait(t, ctx, "ventana REDTSUpdaterV2", func() uintptr {
		return smokeFindWindow(pid, "REDTSUpdaterV2", 0)
	})
	process, _, _ := user.NewProc("GetDlgItem").Call(root, 104)
	smokeWait(t, ctx, "pestaña Anexo 1", func() uintptr {
		if smokeText(process) == "PROCESAR ACTUALIZACIÓN" {
			return process
		}
		return 0
	})
	edits := smokeInputEdits(root)
	if len(edits) != 3 {
		t.Fatalf("se esperaban 3 entradas, se detectaron %d", len(edits))
	}
	smokeSet(t, edits[1], src)
	smokeSet(t, edits[2], dst)
	smokeClick(t, root, 104)
	prompt := smokeWait(t, ctx, "confirmación de reemplazo", func() uintptr {
		return smokeFindWindow(pid, "#32770", root)
	})
	if got := smokeDialogText(prompt); !strings.Contains(got, "¿Reemplazar el archivo de salida?") {
		t.Fatalf("confirmación inesperada: %q", got)
	}
	smokeClick(t, prompt, 6)
	result := smokeWait(t, ctx, "resultado del proceso", func() uintptr {
		h := smokeFindWindow(pid, "#32770", root)
		if h != prompt {
			return h
		}
		return 0
	})
	summary := smokeDialogText(result)
	t.Logf("EXE: %s", summary)
	for _, want := range []string{"ERROR:", "Anexo 1.xlsx", "Horarios", "fila 8", "A8", "NO_ES_HORA"} {
		if !strings.Contains(summary, want) {
			t.Fatalf("se esperaba %q en el mensaje del EXE: %q", want, summary)
		}
	}
	if got, err := os.ReadFile(dst); err != nil || !bytes.Equal(got, previous) {
		t.Fatalf("se alteró el Excel anterior: %v", err)
	}
}
