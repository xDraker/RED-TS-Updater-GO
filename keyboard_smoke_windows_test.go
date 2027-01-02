package main

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

type keyboardGUIThreadInfo struct {
	Size, Flags                                        uint32
	Active, Focus, Capture, MenuOwner, MoveSize, Caret uintptr
	Rect                                               winRect
}

func smokeFocused(root uintptr) uintptr {
	thread, _, _ := user.NewProc("GetWindowThreadProcessId").Call(root, 0)
	v := keyboardGUIThreadInfo{Size: uint32(unsafe.Sizeof(keyboardGUIThreadInfo{}))}
	ok, _, _ := user.NewProc("GetGUIThreadInfo").Call(thread, uintptr(unsafe.Pointer(&v)))
	if ok == 0 {
		return 0
	}
	return v.Focus
}
func smokeKeyboardKey(t *testing.T, target, key uintptr) {
	t.Helper()
	if ok, _, err := post.Call(target, 0x100, key, 1); ok == 0 {
		t.Fatal(err)
	}
	if ok, _, err := post.Call(target, 0x101, key, 0xC0000001); ok == 0 {
		t.Fatal(err)
	}
}
func smokeControlID(h uintptr) uintptr { n, _, _ := user.NewProc("GetDlgCtrlID").Call(h); return n }

// Real built EXE: focus travels through every tab, respects hidden/disabled
// controls, scrolls into view, and Enter does not submit an incomplete path.
func TestPortableKeyboard(t *testing.T) {
	exe := os.Getenv("REDTS_SMOKE_EXE")
	if exe == "" {
		t.Skip("set REDTS_SMOKE_EXE to the built Windows executable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	app := exec.CommandContext(ctx, exe)
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = app.Process.Kill(); _ = app.Wait() }()
	root := smokeWait(t, ctx, "ventana de teclado", func() uintptr { return smokeFindWindow(uint32(app.Process.Pid), "REDTSUpdaterV2", 0) })
	waitID := func(id uintptr) uintptr {
		return smokeWait(t, ctx, "foco del control", func() uintptr {
			h := smokeFocused(root)
			if h != 0 && smokeControlID(h) == id {
				return h
			}
			return 0
		})
	}
	focus := waitID(201)
	// Tab traverses the four tabs. Enter activates the selected tab.
	for _, id := range []uintptr{202, 203, 204} {
		smokeKeyboardKey(t, focus, 9)
		focus = waitID(id)
	}
	smokeKeyboardKey(t, focus, 13)
	process, _, _ := user.NewProc("GetDlgItem").Call(root, 104)
	smokeWait(t, ctx, "pestaña PO DTPM activada por Enter", func() uintptr {
		if smokeText(process) == "DESCARGAR Y PROCESAR PO" {
			return process
		}
		return 0
	})
	// Move into the form. Mode 3 uses the roster, not hidden field 402.
	for _, id := range []uintptr{401, 101, 309, 403, 103, 301, 302, 303, 304, 305, 306, 314, 104} {
		smokeKeyboardKey(t, focus, 9)
		focus = waitID(id)
	}
	// Escape returns to the active tab and does not launch processing.
	smokeKeyboardKey(t, focus, 27)
	focus = waitID(204)
	// Enter while editing the path must not submit or show a modal.
	smokeKeyboardKey(t, focus, 9)
	focus = waitID(401)
	smokeKeyboardKey(t, focus, 13)
	time.Sleep(80 * time.Millisecond)
	if smokeFocused(root) != focus {
		t.Fatal("Enter en el campo cambió de foco o abrió un diálogo")
	}
	// Test real Shift+Tab from the focused input. Bring the running app
	// foreground; send modifier and Tab on the desktop, then release both.
	user.NewProc("SetForegroundWindow").Call(root)
	smokeWait(t, ctx, "ventana activa para Shift+Tab", func() uintptr {
		h, _, _ := user.NewProc("GetForegroundWindow").Call()
		if h == root {
			return h
		}
		return 0
	})
	keybd := user.NewProc("keybd_event")
	keybd.Call(0x10, 0, 0, 0)
	keybd.Call(9, 0, 0, 0)
	keybd.Call(9, 0, 2, 0)
	keybd.Call(0x10, 0, 2, 0)
	focus = waitID(204)
	// Every mode can be selected by keyboard; click via message is only used
	// to reset mode for independent traversal, not for navigation assertions.
	for _, mode := range []int{0, 1, 2, 3} {
		smokeClick(t, root, uintptr(201+mode))
		focus = waitID(uintptr(201 + mode))
		seen := map[uintptr]bool{}
		start := focus
		for step := 0; step < 40; step++ {
			smokeKeyboardKey(t, focus, 9)
			old := focus
			focus = smokeWait(t, ctx, "siguiente foco", func() uintptr {
				h := smokeFocused(root)
				if h != 0 && h != old {
					return h
				}
				return 0
			})
			if !layoutRectContains(layoutClientBounds(root), layoutSmokeBounds(focus)) {
				t.Fatalf("modo %d foco %d fuera del área visible", mode, smokeControlID(focus))
			}
			seen[smokeControlID(focus)] = true
			if focus == start {
				break
			}
		}
		for _, id := range []uintptr{201, 202, 203, 204, 401, 403, 104} {
			if !seen[id] {
				t.Fatalf("modo %d control %d omitido", mode, id)
			}
		}
		if seen[105] {
			t.Fatal("STOP deshabilitado recibió foco")
		}
		if seen[314] != (mode == 3) {
			t.Fatalf("modo %d: foco del catálogo visible incorrectamente", mode)
		}
		if mode == 3 && seen[402] {
			t.Fatal("referencia oculta recibió foco")
		}
	}
	// Native Space toggles a focused checkbox, even with the custom Tab route.
	smokeKeyboardKey(t, focus, 27)
	focus = waitID(204)
	for i := 0; i < 20 && smokeControlID(focus) != 305; i++ {
		old := focus
		smokeKeyboardKey(t, old, 9)
		focus = smokeWait(t, ctx, "casilla Anexo 1", func() uintptr {
			h := smokeFocused(root)
			if h != 0 && h != old {
				return h
			}
			return 0
		})
	}
	if smokeControlID(focus) != 305 {
		t.Fatal("no se llegó a casilla Anexo 1")
	}
	before, _, _ := send.Call(focus, 0xF0, 0, 0) // BM_GETCHECK
	smokeKeyboardKey(t, focus, 32)
	smokeWait(t, ctx, "casilla alternada con Espacio", func() uintptr {
		after, _, _ := send.Call(focus, 0xF0, 0, 0)
		if before != after {
			return focus
		}
		return 0
	})
	runtime.KeepAlive(app)
}

// Exercise the actual native selector implementation with an in-memory annex
// inventory. No DTPM download is required and no synthetic data is published.
func TestPortableKeyboardPicker(t *testing.T) {
	if os.Getenv("REDTS_SMOKE_EXE") == "" {
		t.Skip("Windows UI smoke only")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	instance, _, _ := kernel.NewProc("GetModuleHandleW").Call(0)
	owner, _, _ := create.Call(0, ptr("STATIC"), ptr("Selector test"), 0x00CA0000, 50, 50, 620, 480, 0, 0, instance, 0)
	if owner == 0 {
		t.Fatal("no se creó ventana de prueba")
	}
	oldWindow, oldList, oldSelect, oldChoices, oldSelections := window, poList, poSelectButton, poChoices, poSelections
	window = owner
	defer func() {
		if pickerWindow != 0 {
			user.NewProc("DestroyWindow").Call(pickerWindow)
		}
		user.NewProc("DestroyWindow").Call(owner)
		window, poList, poSelectButton, poChoices, poSelections = oldWindow, oldList, oldSelect, oldChoices, oldSelections
	}()
	poSelectButton = control("BUTTON", "Consultar anexos DTPM", 0, 20, 20, 250, 30, 310)
	poList = control("LISTBOX", "", 0x8|1, 20, 60, 320, 160, 312)
	poChoices = []poChoice{{Name: "Anexo8U2.xlsx", Unit: "2", Annex: 8}, {Name: "Anexo8U3.xlsx", Unit: "3", Annex: 8}}
	for i, c := range poChoices {
		send.Call(poList, 0x180, 0, ptr(c.Name))
		if i == 0 {
			send.Call(poList, 0x185, 1, uintptr(i))
		}
	}
	user.NewProc("ShowWindow").Call(owner, 5)
	user.NewProc("SetFocus").Call(poSelectButton)
	showPOPicker()
	if pickerWindow == 0 || getFocus() != pickerChecks[0] {
		t.Fatal("el selector no abrió con el foco en la primera opción")
	}
	key := func(h, k uintptr) {
		t.Helper()
		if !handleKeyboard(winmsg{H: h, M: 0x100, W: k, L: 1}) {
			t.Fatal("tecla no manejada")
		}
	}
	key(pickerChecks[0], 9)
	if getFocus() != pickerChecks[1] {
		t.Fatal("Tab no avanzó al segundo anexo")
	}
	key(pickerChecks[1], 9)
	if getFocus() != pickerAccept {
		t.Fatal("Tab no avanzó a Aceptar")
	}
	key(pickerAccept, 9)
	if getFocus() != pickerCancel {
		t.Fatal("Tab no avanzó a Cancelar")
	}
	// Change provisional selection, then Escape: previous selection remains.
	send.Call(pickerChecks[1], 0xF1, 1, 0)
	key(pickerCancel, 27)
	var m winmsg
	if ok, _, _ := user.NewProc("PeekMessageW").Call(uintptr(unsafe.Pointer(&m)), pickerWindow, 0x10, 0x10, 1); ok == 0 {
		t.Fatal("Escape no solicitó cerrar selector")
	}
	user.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&m)))
	if pickerWindow != 0 || getFocus() != poSelectButton {
		t.Fatal("Escape no restauró el foco al control de origen")
	}
	if selected := selectedPOChoices(); len(selected) != 1 || !selected[poChoices[0].Name] {
		t.Fatalf("Escape alteró selección: %v", selected)
	}
	// Enter on Accept commits only the selected native checkbox contents.
	showPOPicker()
	send.Call(pickerChecks[1], 0xF1, 1, 0)
	focusControl(pickerAccept, true)
	key(pickerAccept, 13)
	if pickerWindow != 0 || getFocus() != poSelectButton || len(selectedPOChoices()) != 2 {
		t.Fatal("Aceptar con Enter no conservó selección y foco")
	}
}
