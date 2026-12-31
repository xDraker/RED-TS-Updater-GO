package main

import "testing"

func TestWindowScale(t *testing.T) {
	for dpi, want := range map[int]int{96: 520, 120: 650, 144: 780} {
		f := formLayout{dpi: dpi}
		if got := f.px(520); got != want {
			t.Fatalf("%d DPI: %d", dpi, got)
		}
	}
}
