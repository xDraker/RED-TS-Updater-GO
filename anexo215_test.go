package main

import (
	"github.com/xuri/excelize/v2"
	"os"
	"path/filepath"
	"testing"
)

func TestIndependentOutputs(t *testing.T) {
	rows := []Departure{{"8", "801", "A", "Ida", "Laboral", "06:00:00", "", "", "A2D"}, {"9", "901", "B", "Retorno", "Domingo", "02:00:00", "", "", "A2D"}}
	metas := map[string]AnnexMeta{"8": {Unit: "8", Year: "2026", Capacities: [][]string{{"A2D", "60"}}}, "9": {Unit: "9", Year: "2026", Capacities: [][]string{{"A2D", "60"}}}}
	dest := filepath.Join(t.TempDir(), "consolidado.xlsx")
	log := func(string) {}
	if e := saveDepartureOutputs(rows, AnnexMeta{}, metas, dest, true, 2, false, log); e != nil {
		t.Fatal(e)
	}
	for _, u := range []string{"8", "9"} {
		p := filepath.Join(filepath.Dir(dest), "consolidado - por unidad", "PO 2026 U"+u+" - Anexo 8.xlsx")
		f, e := excelize.OpenFile(p)
		if e != nil {
			t.Fatal(e)
		}
		v, e := f.GetCellValue("Salidas", "A8")
		f.Close()
		if e != nil || v != u {
			t.Fatalf("unit %s: %s %v", u, v, e)
		}
	}
	if _, e := os.Stat(dest); e != nil {
		t.Fatal(e)
	}
	if e := saveDepartureOutputs(rows, AnnexMeta{}, metas, dest, true, 2, false, log); e == nil {
		t.Fatal("expected overwrite refusal")
	}
}
