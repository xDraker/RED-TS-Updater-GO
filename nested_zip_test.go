package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"github.com/xuri/excelize/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func h04Zip(t *testing.T, entries ...struct {
	name string
	data []byte
}) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, x := range entries {
		w, e := z.Create(x.name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write(x.data); e != nil {
			t.Fatal(e)
		}
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func TestH04ManualNestedAnnexOne(t *testing.T) {
	dir := t.TempDir()
	base, src, dst := filepath.Join(dir, "base.xlsx"), filepath.Join(dir, "po.zip"), filepath.Join(dir, "out.xlsx")
	h01Base(t, base)
	nested := poTestZip(t, map[string][]byte{"Anexo 1.xlsx": h01Annex(t, "", "4"), "~$Anexo 1.xlsx": []byte("lock")})
	writeCodeFixture(t, src, poTestZip(t, map[string][]byte{"U4.zip": nested, "~$bad.xlsx": []byte("lock")}))
	if e := process(base, src, dst, func(string) {}); e != nil {
		t.Fatal(e)
	}
	f, e := excelize.OpenFile(dst)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	rows, e := readRows(f, "Sheet1", 3, false)
	if e != nil || len(rows) != 2 || rows[0][5] != "06:23:05" || rows[1][1] != "OTRO" {
		t.Fatalf("rows=%v err=%v", rows, e)
	}
	source, e := f.GetCellValue("Control actualización", "E19")
	if e != nil || source != "U4.zip/Anexo 1.xlsx" {
		t.Fatalf("trazabilidad %q %v", source, e)
	}
}
func TestH04ManualNestedDepartures(t *testing.T) {
	for _, convert := range []bool{false, true} {
		t.Run(fmt.Sprint(convert), func(t *testing.T) {
			dir := t.TempDir()
			src, dst := filepath.Join(dir, "source.zip"), filepath.Join(dir, "out.xlsx")
			a := 8
			if convert {
				a = 4
			}
			name := fmt.Sprintf("Anexo %d.xlsx", a)
			data := poTestZip(t, map[string][]byte{"U4/" + name: poFixture(t, "4", "400", "401", convert), "U8.zip": poTestZip(t, map[string][]byte{name: poFixture(t, "8", "800", "801", convert), "~$x.xlsx": []byte("lock")})})
			writeCodeFixture(t, src, data)
			if e := processDepartureOutput(src, dst, convert, 0, true, func(string) {}); e != nil {
				t.Fatal(e)
			}
			f, e := excelize.OpenFile(dst)
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			rows, _, _, e := readDepartures(f, false)
			if e != nil || len(rows) != 2 || rows[0][0] != "4" || rows[1][0] != "8" {
				t.Fatalf("rows=%v err=%v", rows, e)
			}
		})
	}
}
func TestH04DuplicateAndConflictingUnitProtectOutput(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		data       []byte
	}{
		{"contradiction", "contradictorias", poTestZip(t, map[string][]byte{"U4.zip": poTestZip(t, map[string][]byte{"U5/Anexo 1.xlsx": h01Annex(t, "5", "5")})})},
		{"duplicate", "duplicad", h04Zip(t, struct {
			name string
			data []byte
		}{"U4/Anexo 1.xlsx", h01Annex(t, "4", "4")}, struct {
			name string
			data []byte
		}{"u4/ANEXO 1.xlsx", h01Annex(t, "4", "4")})},
		{"path", "ruta", poTestZip(t, map[string][]byte{"../U4/Anexo 1.xlsx": h01Annex(t, "4", "4")})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			base, src, dst := filepath.Join(dir, "base.xlsx"), filepath.Join(dir, "source.zip"), filepath.Join(dir, "out.xlsx")
			h01Base(t, base)
			writeCodeFixture(t, src, tc.data)
			old := []byte("salida anterior")
			writeCodeFixture(t, dst, old)
			e := process(base, src, dst, func(string) {})
			if e == nil || !strings.Contains(strings.ToLower(e.Error()), tc.want) {
				t.Fatalf("diagnóstico %q: %v", tc.want, e)
			}
			after, _ := os.ReadFile(dst)
			if !bytes.Equal(after, old) {
				t.Fatal("salida alterada")
			}
		})
	}
}
func TestH04DepthAndBudget(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "source.zip")
	b := poTestZip(t, map[string][]byte{"Anexo 1.xlsx": h01Annex(t, "4", "4")})
	for i := 0; i < 5; i++ {
		b = poTestZip(t, map[string][]byte{"nested.zip": b})
	}
	writeCodeFixture(t, src, b)
	budget := poMaxBytes
	if e := poWalk(src, "", dir, 0, &budget, func(*zip.File, string) error { t.Fatal("visitó ZIP muy profundo"); return nil }); e == nil || !strings.Contains(e.Error(), "profundo") {
		t.Fatalf("error=%v", e)
	}
	writeCodeFixture(t, src, poTestZip(t, map[string][]byte{"Anexo 1.xlsx": h01Annex(t, "4", "4")}))
	budget = 1
	if e := poWalk(src, "", dir, 0, &budget, func(*zip.File, string) error { t.Fatal("visitó Excel fuera de presupuesto"); return nil }); e == nil {
		t.Fatal("presupuesto ignorado")
	}
}

func TestH04AppendLocalAndReference(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "local.zip")
	raw := poFixture(t, "8", "800", "801", false)
	writeCodeFixture(t, source, poTestZip(t, map[string][]byte{"U8.zip": poTestZip(t, map[string][]byte{"Anexo 8.xlsx": raw, "~$lock.xlsx": []byte("lock")})}))
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	w, e := z.Create("U4 - Anexo 8.xlsx")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = w.Write(poFixture(t, "4", "400", "401", false)); e != nil {
		t.Fatal(e)
	}
	if e = appendLocal8(z, source, dir, func(string) {}); e != nil {
		t.Fatal(e)
	}
	if e = z.Close(); e != nil {
		t.Fatal(e)
	}
	mixed, dst := filepath.Join(dir, "mixed.zip"), filepath.Join(dir, "out.xlsx")
	writeCodeFixture(t, mixed, buf.Bytes())
	zr, e := zip.OpenReader(mixed)
	if e != nil {
		t.Fatal(e)
	}
	if len(zr.File) != 2 || zr.File[1].Name != "local/0001/U8.zip/Anexo 8.xlsx" {
		t.Fatalf("ruta perdida: %v", zr.File)
	}
	zr.Close()
	if e = processDepartureOutput(mixed, dst, false, 0, true, func(string) {}); e != nil {
		t.Fatal(e)
	}
	f, e := excelize.OpenFile(dst)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	rows, _, _, e := readDepartures(f, false)
	if e != nil || len(rows) != 2 {
		t.Fatalf("rows=%v err=%v", rows, e)
	}
	codes := make(userCodeIndex)
	if e = codes.readReferences([]string{source}); e != nil {
		t.Fatal(e)
	}
	if len(codes[userKey("8", "800")]) != 1 || codes[userKey("8", "800")]["801"] != "801" {
		t.Fatalf("referencia anidada perdida: %v", codes)
	}
}
func TestH04NestedDepartureUnitMismatch(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "source.zip"), filepath.Join(dir, "out.xlsx")
	writeCodeFixture(t, src, poTestZip(t, map[string][]byte{"U4.zip": poTestZip(t, map[string][]byte{"Anexo 8.xlsx": poFixture(t, "5", "500", "501", false)})}))
	previous := []byte("salida anterior")
	writeCodeFixture(t, dst, previous)
	e := processDepartureOutput(src, dst, false, 0, true, func(string) {})
	if e == nil || !strings.Contains(e.Error(), "U4.zip/Anexo 8.xlsx") || !strings.Contains(e.Error(), "no coincide") {
		t.Fatalf("error %v", e)
	}
	after, _ := os.ReadFile(dst)
	if !bytes.Equal(previous, after) {
		t.Fatal("salida modificada")
	}
}
