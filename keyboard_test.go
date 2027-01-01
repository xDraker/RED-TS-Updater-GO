package main

import (
	"slices"
	"testing"
)

func TestKeyboardLayoutOrder(t *testing.T) {
	for mode := 0; mode < 4; mode++ {
		for _, width := range []int{460, 825} {
			p := mainFormLayout(width, 400, formLayoutState{Mode: mode, Reference: mode != 3, Zip: mode != 0, Selector: mode == 1 || mode == 2})
			ids := layoutFocusOrder(p)
			if len(ids) < 8 || !slices.Equal(ids[:4], []string{"tab0", "tab1", "tab2", "tab3"}) {
				t.Fatalf("modo %d: pestañas fuera de orden %v", mode, ids)
			}
			if slices.Index(ids, "field0") >= slices.Index(ids, "browse0") || slices.Index(ids, "process") >= slices.Index(ids, "stop") || ids[len(ids)-1] != "log" {
				t.Fatalf("modo %d: recorrido no lógico %v", mode, ids)
			}
			if mode == 3 && (slices.Contains(ids, "field1") || !slices.Contains(ids, "roster")) {
				t.Fatal("PO DTPM navega por una referencia oculta")
			}
			for _, id := range ids {
				if id == "rosterLabel" || id == "label0" || id == "logLabel" {
					t.Fatalf("etiqueta enfocada %s", id)
				}
			}
		}
	}
	for _, w := range []int{330, 670} {
		ids := layoutFocusOrder(poPickerLayout(w, 400, 7))
		want := []string{"all", "none", "choice0", "choice1", "choice2", "choice3", "choice4", "choice5", "choice6", "accept", "cancel"}
		if !slices.Equal(ids, want) {
			t.Fatalf("selector: %v", ids)
		}
	}
}
func TestKeyboardWrapAndReverse(t *testing.T) {
	for _, tc := range []struct {
		count, current int
		backward       bool
		want           int
	}{
		{0, 0, false, -1}, {4, -1, false, 0}, {4, -1, true, 3}, {4, 0, true, 3}, {4, 3, false, 0}, {4, 2, true, 1}, {4, 1, false, 2}, {1, 0, true, 0},
	} {
		if got := nextFocusIndex(tc.count, tc.current, tc.backward); got != tc.want {
			t.Fatalf("%+v: %d", tc, got)
		}
	}
}
