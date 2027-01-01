package main

import (
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestTraceAuto8PreservesOriginalMemberPaths(t *testing.T) {
	dir := t.TempDir()
	official := filepath.Join(dir, "PO-local.zip")
	extra := filepath.Join(dir, "extra.zip")
	out := filepath.Join(dir, "out.xlsx")
	member := "U2/Origen/Anexo 8.xlsx"
	writeCodeFixture(t, official, poTestZip(t, map[string][]byte{member: poFixture(t, "2", "200", "201", false)}))
	writeCodeFixture(t, extra, poTestZip(t, map[string][]byte{"U8.zip": poTestZip(t, map[string][]byte{"Anexo 8.xlsx": poFixture(t, "8", "800", "801", false)})}))
	if e := processAuto8Selected(extra, "", out, 0, false, func(string) {}, official, map[string]bool{member: true}); e != nil {
		t.Fatal(e)
	}
	f, e := excelize.OpenFile(out)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	for axis, want := range map[string]string{"H13": "PO-local.zip", "I13": member, "H14": "extra.zip", "I14": "U8.zip/Anexo 8.xlsx"} {
		got, e := f.GetCellValue(departureTraceSheet, axis)
		if e != nil || got != want {
			t.Fatalf("%s: %q!=%q %v", axis, got, want, e)
		}
	}
}
