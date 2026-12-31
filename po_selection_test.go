package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestPOSelectionInventory(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "po.zip")
	f, e := os.Create(p)
	if e != nil {
		t.Fatal(e)
	}
	z := zip.NewWriter(f)
	for _, n := range []string{"U2/Anexo 8.xlsx", "U2/Anexo 4.xlsx", "U8/Anexo 4.xlsx", "U8/Anexo 1.xlsx"} {
		if _, e = z.Create(n); e != nil {
			t.Fatal(e)
		}
	}
	if e = z.Close(); e != nil {
		t.Fatal(e)
	}
	if e = f.Close(); e != nil {
		t.Fatal(e)
	}
	choices, e := listPOChoices(p, dir)
	if e != nil {
		t.Fatal(e)
	}
	if len(choices) != 2 {
		t.Fatalf("inventario: %+v", choices)
	}
	for _, c := range choices {
		if eligiblePOChoice(c, 1, false) != (c.Unit == "2") {
			t.Fatal(c)
		}
		if eligiblePOChoice(c, 2, false) != (c.Unit == "8") {
			t.Fatal(c)
		}
		if !eligiblePOChoice(c, 2, true) {
			t.Fatal(c)
		}
	}
}
