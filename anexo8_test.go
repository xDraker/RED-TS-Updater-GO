package main

import "testing"

func TestDepartureSlots(t *testing.T) {
	for _, v := range []struct {
		h    string
		want int
	}{{"00:00:00", 2}, {"05:00:00", 2}, {"05:29:59", 2}, {"05:30:00", 0}, {"23:59:59", 0}} {
		d := Departure{"15", "1505", "505", "Ida", "Laboral", v.h, "", "", "C2D"}
		if slot(d) != v.want {
			t.Fatalf("%s: %d", v.h, slot(d))
		}
	}
	if v, e := departureTime("0.21527777777777779"); e != nil || v != "05:10:00" {
		t.Fatalf("%s %v", v, e)
	}
}
