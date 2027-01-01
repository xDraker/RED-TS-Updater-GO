package main

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"
	"unsafe"
)

func layoutSmokeBounds(h uintptr) winRect {
	var r winRect
	user.NewProc("GetWindowRect").Call(h, uintptr(unsafe.Pointer(&r)))
	return r
}
func layoutClientBounds(h uintptr) winRect {
	var r winRect
	user.NewProc("GetClientRect").Call(h, uintptr(unsafe.Pointer(&r)))
	var point struct{ X, Y int32 }
	user.NewProc("ClientToScreen").Call(h, uintptr(unsafe.Pointer(&point)))
	return winRect{point.X, point.Y, point.X + r.Right, point.Y + r.Bottom}
}
func layoutRectContains(outer, inner winRect) bool {
	return inner.Left >= outer.Left && inner.Top >= outer.Top && inner.Right <= outer.Right && inner.Bottom <= outer.Bottom && inner.Right > inner.Left && inner.Bottom > inner.Top
}
func TestLayoutFitsMonitorRect(t *testing.T) {
	work := winRect{-1366, 0, 0, 720}
	r := fitLayoutWindow(work, 1500, 1190, nil)
	if !layoutRectContains(work, r) {
		t.Fatalf("ventana inicial fuera de pantalla: %v", r)
	}
	preferred := winRect{-100, 500, 1000, 1500}
	r = fitLayoutWindow(work, 1100, 1000, &preferred)
	if !layoutRectContains(work, r) {
		t.Fatalf("ventana DPI fuera de pantalla: %v", r)
	}
}

// Built EXE only. Resize the real window and scroll its native controls;
// no source data, network, or changes to monitor settings.
func TestPortableLayout(t *testing.T) {
	exe := os.Getenv("REDTS_SMOKE_EXE")
	if exe == "" {
		t.Skip("set REDTS_SMOKE_EXE to the built Windows executable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	app := exec.CommandContext(ctx, exe)
	if e := app.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { _ = app.Process.Kill(); _ = app.Wait() }()
	root := smokeWait(t, ctx, "ventana adaptable", func() uintptr { return smokeFindWindow(uint32(app.Process.Pid), "REDTSUpdaterV2", 0) })
	bounds, work := layoutSmokeBounds(root), monitorWork(root, nil)
	if !layoutRectContains(work, bounds) {
		t.Fatalf("ventana inicial %v excede área de trabajo %v", bounds, work)
	}
	if ok, _, e := user.NewProc("SetWindowPos").Call(root, 0, 0, 0, 620, 500, 0x16); ok == 0 {
		t.Fatalf("redimensionar: %v", e)
	}
	get := func(id uintptr) uintptr { h, _, _ := user.NewProc("GetDlgItem").Call(root, id); return h }
	smokeClick(t, root, 204)
	process := get(104)
	smokeWait(t, ctx, "pestaña PO DTPM redimensionada", func() uintptr {
		if smokeText(process) == "DESCARGAR Y PROCESAR PO" {
			return process
		}
		return 0
	})
	user.NewProc("SendMessageW").Call(root, 0x0115, 6, 0) // top
	visible := map[uintptr]bool{}
	required := []uintptr{201, 202, 203, 204, 401, 403, 309, 301, 302, 303, 304, 305, 306, 104, 105, 501}
	check := func() {
		client := layoutClientBounds(root)
		for _, id := range required {
			h := get(id)
			if h == 0 {
				t.Fatalf("control ausente %d", id)
			}
			show, _, _ := user.NewProc("IsWindowVisible").Call(h)
			if show != 0 && layoutRectContains(client, layoutSmokeBounds(h)) {
				visible[id] = true
			}
		}
	}
	check()
	// Scroll in logical increments to ensure every control can be brought into
	// view; bottom scroll must also expose the multiline process log.
	for i := 0; i < 24; i++ {
		user.NewProc("SendMessageW").Call(root, 0x0115, 1, 0)
		check()
	}
	user.NewProc("SendMessageW").Call(root, 0x0115, 7, 0)
	check()
	for _, id := range required {
		if !visible[id] {
			t.Fatalf("control %d quedó fuera de la ventana aun desplazando", id)
		}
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
	if log == 0 || !layoutRectContains(layoutClientBounds(root), layoutSmokeBounds(log)) {
		t.Fatal("registro no accesible al final de la ventana")
	}
}
