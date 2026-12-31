package main

import (
	"fmt"
	"github.com/xuri/excelize/v2"
	"path/filepath"
	"testing"
)

func TestMultiUnit100k(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	rows := make([]Departure, 0, 100000)
	metas := map[string]AnnexMeta{}
	for u := 8; u < 18; u++ {
		unit := fmt.Sprint(u)
		metas[unit] = AnnexMeta{Unit: unit, Year: "2026", From: "2026-11-14", To: "2027-11-12", Capacities: [][]string{{"A2D", "60"}}}
		for i := 0; i < 10000; i++ {
			rows = append(rows, Departure{unit, fmt.Sprint(i % 25), "", "Ida", "Laboral", "06:00:00", "", "", "A2D"})
		}
	}
	if e := writeMulti(f, rows, metas, func(string) {}); e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(t.TempDir(), "multi.xlsx")
	if e := f.SaveAs(p); e != nil {
		t.Fatal(e)
	}
	g, e := excelize.OpenFile(p)
	if e != nil {
		t.Fatal(e)
	}
	defer g.Close()
	it, e := g.Rows("Salidas")
	if e != nil {
		t.Fatal(e)
	}
	defer it.Close()
	n := 0
	for it.Next() {
		n++
	}
	if e = it.Error(); e != nil {
		t.Fatal(e)
	}
	if n != 100007 {
		t.Fatalf("rows: %d", n)
	}
	if len(g.GetSheetList()) != 261 {
		t.Fatalf("sheets: %d", len(g.GetSheetList()))
	}
}
