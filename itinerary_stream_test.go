package main

import (
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestStreamedItineraryRetainsGridAndStyles(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	meta := AnnexMeta{Unit: "8", Year: "2026", From: "01/01/2026", To: "31/12/2026", Capacities: [][]string{{"C2D", "90"}}}
	rows := []Departure{
		{"8", "TS-8", "TEST", "Ida", "Laboral", "05:29:59", "", "", "C2D"},
		{"8", "TS-8", "TEST", "Ida", "Laboral", "05:30:00", "", "", "C2D"},
		{"8", "TS-8", "TEST", "Retorno", "Sábado", "23:59:59", "", "", "C2D"},
		{"8", "TS-8", "TEST", "Retorno", "Domingo", "00:00:00", "", "", "C2D"},
	}
	if e := writeDepartures(f, rows, meta, true); e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(t.TempDir(), "itinerario.xlsx")
	if e := f.SaveAs(p); e != nil {
		t.Fatal(e)
	}
	reopened, e := excelize.OpenFile(p)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	if e = validateDepartureWorkbook(reopened, rows, meta, nil, true, false); e != nil {
		t.Fatal(e)
	}
	s := "TEST"
	for cell, want := range map[string]string{"D1": "8", "D2": "TS-8", "D3": "TEST", "D5": "01/01/2026 al 31/12/2026", "A9": "No Salida", "B7": "Laboral", "F8": "Nocturno", "J7": "Sábado", "R7": "Domingo y Festivos", "B10": "05:30:00", "F10": "05:29:59", "L10": "23:59:59", "X10": "00:00:00", "D10": "", "E10": ""} {
		got, e := reopened.GetCellValue(s, cell)
		if e != nil || got != want {
			t.Fatalf("%s=%q want %q (%v)", cell, got, want, e)
		}
	}
	for col, want := range map[string]float64{"A": 23, "B": 13, "Y": 13} {
		got, e := reopened.GetColWidth(s, col)
		if e != nil || got != want {
			t.Fatalf("ancho %s=%f want %f (%v)", col, got, want, e)
		}
	}
	panes, e := reopened.GetPanes(s)
	if e != nil || !panes.Freeze || panes.YSplit != 9 || panes.TopLeftCell != "A10" || panes.ActivePane != "bottomLeft" {
		t.Fatalf("panel inmovilizado: %+v %v", panes, e)
	}
	merges, e := reopened.GetMergeCells(s)
	if e != nil || len(merges) != 13 {
		t.Fatalf("combinadas: %d (%v)", len(merges), e)
	}
	seen := map[string]bool{}
	for _, m := range merges {
		seen[m.GetStartAxis()+":"+m.GetEndAxis()] = true
	}
	for _, key := range []string{"D5:F5", "B7:E7", "B8:E8", "V7:Y7", "V8:Y8"} {
		if !seen[key] {
			t.Fatalf("falta combinación %s", key)
		}
	}
	// Preserve styles even on blank slots and merged children.
	head, e := reopened.GetCellStyle(s, "A7")
	if e != nil || head == 0 {
		t.Fatal("encabezado sin estilo")
	}
	body, e := reopened.GetCellStyle(s, "D10")
	if e != nil || body == 0 || body == head {
		t.Fatal("celda vacía perdió borde/estilo")
	}
	blank, e := reopened.GetCellStyle(s, "Y9")
	if e != nil || blank != head {
		t.Fatal("encabezado final perdió estilo")
	}
	green, e := reopened.GetCellStyle(s, "D5")
	if e != nil || green == 0 || green == head || green == body {
		t.Fatal("vigencia perdió estilo")
	}
	ts, e := reopened.GetCellStyle(s, "F10")
	if e != nil || ts == 0 || ts == body {
		t.Fatal("hora perdió estilo")
	}
	style, e := reopened.GetStyle(ts)
	if e != nil || style.CustomNumFmt == nil || *style.CustomNumFmt != "hh:mm:ss" {
		t.Fatalf("formato hora: %+v %v", style, e)
	}
}
