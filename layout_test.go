package main

import "testing"

func rectOverlap(a, b layoutRect) bool {
	return a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
}
func assertLayout(t *testing.T, p layoutPlan, w, h int) {
	t.Helper()
	if p.Height < h {
		t.Fatalf("contenido %d menor que cliente %d", p.Height, h)
	}
	maxOffset := maxLayout(0, p.Height-h)
	for name, a := range p.Rects {
		if a.X < 0 || a.Y < 0 || a.W < 1 || a.H < 1 || a.X+a.W > w || a.Y+a.H > p.Height {
			t.Fatalf("%s fuera de contenido %v", name, a)
		}
		// Every control can be reached by scrolling; it need not start visible.
		if a.H > h || a.Y+a.H > h+maxOffset {
			t.Fatalf("%s no alcanzable en viewport %dx%d", name, w, h)
		}
		for other, b := range p.Rects {
			if name != other && rectOverlap(a, b) {
				t.Fatalf("controles superpuestos: %s %v %s %v", name, a, other, b)
			}
		}
	}
}
func TestAdaptiveMainLayoutDPIAndWorkArea(t *testing.T) {
	states := []formLayoutState{
		{Mode: 0, Reference: true}, {Mode: 1, Reference: true, Zip: true, Selector: true}, {Mode: 1, Zip: true, Selector: true},
		{Mode: 2, Reference: true, Zip: true}, {Mode: 2, Zip: true, Selector: true},
		{Mode: 3, Zip: true}, {Mode: 3}, {Mode: 2, Zip: true, Selector: true, POList: true},
	}
	for _, dpi := range []int{96, 120, 144} {
		// Representative available client after taskbar, frame and scrollbar.
		for _, size := range [][2]int{{1280, 685}, {800, 580}, {620, 460}} {
			w, h := layoutUnscale(size[0], dpi), layoutUnscale(size[1], dpi)
			for _, state := range states {
				p := mainFormLayout(w, h, state)
				assertLayout(t, p, w, h)
				for _, key := range []string{"tab0", "tab3", "field0", "field2", "browse2", "process", "stop"} {
					if _, ok := p.Rects[key]; !ok {
						t.Fatalf("falta %s en modo %d", key, state.Mode)
					}
				}
				if size[0] == 1280 {
					// All processing controls fit originally on a 1366×768 monitor at 100–150%; the log can scroll.
					for _, key := range []string{"process", "stop"} {
						r := p.Rects[key]
						if r.Y+r.H > h {
							t.Fatalf("DPI %d modo %d: acción %s fuera de primera vista %v, h=%d", dpi, state.Mode, key, r, h)
						}
					}
				}
				for key, r := range p.Rects {
					if layoutScale(r.X+r.W, dpi) > size[0] {
						t.Fatalf("redondeo DPI desborda %s", key)
					}
				}
			}
		}
	}
}
func TestAdaptivePickerLayout(t *testing.T) {
	for _, w := range []int{660, 460, 300} {
		for _, h := range []int{540, 360, 280} {
			for _, n := range []int{1, 7, 15, 30} {
				p := poPickerLayout(w, h, n)
				assertLayout(t, p, w, h)
				if len(p.Rects) != n+5 {
					t.Fatalf("selector: %d controles frente a %d", len(p.Rects), n+5)
				}
				if p.Rects["accept"].Y != p.Rects["cancel"].Y {
					t.Fatal("acciones no alineadas")
				}
			}
		}
	}
}
