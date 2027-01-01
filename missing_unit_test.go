package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func h02Edit(t *testing.T, input []byte, edit func(*excelize.File)) []byte {
	t.Helper()
	f, e := excelize.OpenReader(bytes.NewReader(input))
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	edit(f)
	b, e := f.WriteToBuffer()
	if e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func h02AssertRejected(t *testing.T, dst, file, cell string, run func() error) {
	t.Helper()
	old := []byte("salida anterior intacta")
	writeCodeFixture(t, dst, old)
	e := run()
	if e == nil || !strings.Contains(e.Error(), "unidad vacía") || !strings.Contains(e.Error(), file) || !strings.Contains(e.Error(), cell) || !strings.Contains(e.Error(), "Sheet1") {
		t.Fatalf("diagnóstico faltante: %v", e)
	}
	got, e := os.ReadFile(dst)
	if e != nil || !bytes.Equal(got, old) {
		t.Fatal("se modificó la salida anterior")
	}
}
func TestH02AnnexOneMissingUnit(t *testing.T) {
	for _, bad := range []string{"", "   "} {
		t.Run("unidad="+bad, func(t *testing.T) {
			dir := t.TempDir()
			src, base, dst := filepath.Join(dir, "source.zip"), filepath.Join(dir, "base.xlsx"), filepath.Join(dir, "out.xlsx")
			h01Base(t, base)
			writeCodeFixture(t, src, poTestZip(t, map[string][]byte{"U4/Anexo 1.xlsx": h01Annex(t, "4", "4", bad)}))
			for name, run := range map[string]func() error{
				"manual": func() error { return process(base, src, dst, func(string) {}) },
				"po":     func() error { return processPO1(src, dst, func(string) {}, base) },
			} {
				t.Run(name, func(t *testing.T) { h02AssertRejected(t, dst, "Anexo 1.xlsx", "A8", run) })
			}
		})
	}
}
func TestH02BaseMissingUnit(t *testing.T) {
	dir := t.TempDir()
	src, base, dst := filepath.Join(dir, "source.zip"), filepath.Join(dir, "base.xlsx"), filepath.Join(dir, "out.xlsx")
	h01Base(t, base)
	f, e := excelize.OpenFile(base)
	if e != nil {
		t.Fatal(e)
	}
	c03SheetRow(t, f, "Sheet1", "A4", "", "OTRO", "Ida", "Laboral", "Diurno", "07:00", "22:00")
	if e = f.Save(); e != nil {
		t.Fatal(e)
	}
	f.Close()
	writeCodeFixture(t, src, poTestZip(t, map[string][]byte{"U4/Anexo 1.xlsx": h01Annex(t, "4", "4")}))
	h02AssertRejected(t, dst, "base.xlsx", "A4", func() error { return process(base, src, dst, func(string) {}) })
}
func TestH02DeparturesMissingUnit(t *testing.T) {
	for _, tc := range []struct {
		unit, annex, dir string
		convert          bool
	}{
		{"2", "Anexo 8.xlsx", "Ida", false}, {"8", "Anexo 4.xlsx", "Ida", true}, {"8", "Anexo 4.xlsx", "FS", true},
	} {
		t.Run(tc.annex+tc.dir, func(t *testing.T) {
			dir := t.TempDir()
			src, zipPath, dst := filepath.Join(dir, tc.annex), filepath.Join(dir, "po.zip"), filepath.Join(dir, "out.xlsx")
			raw := h02Edit(t, poFixture(t, tc.unit, "TS407", "G13", tc.convert), func(f *excelize.File) {
				c03SheetRow(t, f, "Sheet1", "A9", "", "TS407", "G13", tc.dir, "Laboral", "07:00:00", "", "", "C2D")
			})
			writeCodeFixture(t, src, raw)
			writeCodeFixture(t, zipPath, poTestZip(t, map[string][]byte{"U" + tc.unit + "/" + tc.annex: raw}))
			h02AssertRejected(t, dst, tc.annex, "A9", func() error { return processDepartureOutput(src, dst, tc.convert, 0, true, func(string) {}) })
			h02AssertRejected(t, dst, tc.annex, "A9", func() error { return processPO(zipPath, "", dst, 0, true, func(string) {}) })
		})
	}
}
func TestH02EmptyRowsAndValidFS(t *testing.T) {
	raw := h02Edit(t, h01Annex(t, "4", "4"), func(f *excelize.File) {
		c03SheetRow(t, f, "Sheet1", "I8", "Nota ajena a columnas operacionales")
		c03SheetRow(t, f, "Sheet1", "A9", "4", "TS4", "BUS2", "Ida", "Laboral", "Diurno", "00:00:00", "23:00:00")
	})
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "po.zip"), filepath.Join(dir, "out.xlsx")
	writeCodeFixture(t, src, poTestZip(t, map[string][]byte{"U4/Anexo 1.xlsx": raw}))
	if e := processPO1(src, dst, func(string) {}); e != nil {
		t.Fatal(e)
	}
	for _, convert := range []bool{false, true} {
		raw := h02Edit(t, poFixture(t, "8", "TS407", "G13", convert), func(f *excelize.File) {
			c03SheetRow(t, f, "Sheet1", "K9", "Nota ajena")
			c03SheetRow(t, f, "Sheet1", "A10", "8", "TS407", "G13", "Ida", "Laboral", "00:00:00", "", "", "C2D")
			if convert {
				c03SheetRow(t, f, "Sheet1", "A11", "8", "TS407", "G13", "FS", "Laboral", "07:00:00", "", "", "C2D")
			}
		})
		f, e := excelize.OpenReader(bytes.NewReader(raw))
		if e != nil {
			t.Fatal(e)
		}
		rows, _, x, e := readDepartures(f, convert)
		f.Close()
		want := 0
		if convert {
			want = 1
		}
		if e != nil || len(rows) != 2 || x != want || rows[1][5] != "00:00:00" {
			t.Fatalf("convert=%v rows=%v FS=%d err=%v", convert, rows, x, e)
		}
	}
}

func TestH02TSOnlyAndReorderedUnit(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "po.zip"), filepath.Join(dir, "out.xlsx")
	raw := h02Edit(t, h01Annex(t, "4", "4"), func(f *excelize.File) {
		c03SheetRow(t, f, "Sheet1", "B8", "TS499")
	})
	writeCodeFixture(t, src, poTestZip(t, map[string][]byte{"U4/Anexo 1.xlsx": raw}))
	h02AssertRejected(t, dst, "Anexo 1.xlsx", "A8", func() error { return processPO1(src, dst, func(string) {}) })
	src = filepath.Join(dir, "anexo8.xlsx")
	h05Fixture(t, src, []int{5, 1, 2, 3, 4, 0, 6, 7, 8}, func(_, row []string) { row[5] = "" }, false)
	h02AssertRejected(t, dst, "anexo8.xlsx", "F8", func() error { return processDepartureOutput(src, dst, false, 0, true, func(string) {}) })
}
