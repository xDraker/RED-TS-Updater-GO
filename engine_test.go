package main

import "testing"

func TestTime(t *testing.T) {
	for _, x := range []struct {
		in, out string
		sec     bool
	}{{"05:30", "05:30:00", true}, {"05:30:00", "05:30:00", false}, {"0.5", "12:00", false}, {"5:30 PM", "17:30", false}} {
		if v := normalizeTime(x.in, x.sec); v != x.out {
			t.Errorf("%s => %s, want %s", x.in, v, x.out)
		}
	}
}
func TestCompare(t *testing.T) {
	a := Row{"2", "101", "I", "L", "1", "05:30", "23:00"}
	b := a
	b[5] = "05:30:00"
	c, e := compare([]Row{a}, []Row{b})
	if e != nil || len(c) != 0 {
		t.Fatal(c, e)
	}
	b[0] = "3"
	b[5] = "05:30:15"
	c, e = compare([]Row{a}, []Row{b})
	if e != nil || len(c) != 1 || c[0].Kind != "Cambio de unidad y horario" {
		t.Fatal(c, e)
	}
}
