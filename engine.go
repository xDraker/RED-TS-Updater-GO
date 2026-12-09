package main

import (
	"archive/zip"
	"fmt"
	"github.com/xuri/excelize/v2"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Row [7]string
type Change struct {
	Kind     string
	Old, New *Row
}
type Source struct {
	Unit, From, To, File string
	Count                int
}

func (r Row) key() string      { return strings.Join(r[:5], "\x1f") }
func (r Row) identity() string { return strings.Join(r[1:5], "\x1f") }
func cell(f *excelize.File, s string, c, r int, raw bool) (string, error) {
	a, _ := excelize.CoordinatesToCellName(c, r)
	v, e := f.GetCellValue(s, a, excelize.Options{RawCellValue: raw})
	return strings.TrimSpace(v), e
}
func normalizeTime(v string, seconds bool) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return v
	}
	if n, e := strconv.ParseFloat(v, 64); e == nil && n >= 0 && n < 1 {
		t := int(math.Round(n * 86400))
		return clock(t, seconds || t%60 != 0)
	}
	for _, layout := range []string{"15:04:05", "15:04", "3:04:05 PM", "3:04 PM"} {
		if t, e := time.Parse(layout, strings.ToUpper(v)); e == nil {
			return clock(t.Hour()*3600+t.Minute()*60+t.Second(), seconds || strings.Count(v, ":") == 2)
		}
	}
	return v
}
func clock(t int, sec bool) string {
	if sec {
		return fmt.Sprintf("%02d:%02d:%02d", t/3600, t/60%60, t%60)
	}
	return fmt.Sprintf("%02d:%02d", t/3600, t/60%60)
}
func readTime(f *excelize.File, s string, c, r int) (string, error) {
	a, _ := excelize.CoordinatesToCellName(c, r)
	v, e := cell(f, s, c, r, true)
	if e != nil {
		return "", e
	}
	id, e := f.GetCellStyle(s, a)
	if e != nil {
		return "", e
	}
	st, e := f.GetStyle(id)
	if e != nil {
		return "", e
	}
	sec := st.NumFmt == 21 || st.NumFmt == 47 || st.NumFmt == 46 || st.NumFmt == 19
	if st.CustomNumFmt != nil {
		sec = sec || strings.Contains(strings.ToLower(*st.CustomNumFmt), "s")
	}
	return normalizeTime(v, sec), nil
}
func readRows(f *excelize.File, s string, start int, annex bool) ([]Row, error) {
	rr, e := f.GetRows(s)
	if e != nil {
		return nil, e
	}
	out := []Row{}
	for i := start; i <= len(rr); i++ {
 if e:=checkStop();e!=nil{return nil,e}
		var r Row
		for j := 0; j < 7; j++ {
			c := j + 1
			if annex && j > 0 {
				c++
			}
			if j >= 5 {
				r[j], e = readTime(f, s, c, i)
			} else {
				r[j], e = cell(f, s, c, i, false)
			}
			if e != nil {
				return nil, e
			}
		}
		if r[0] == "" {
			continue
		}
		if _, e := strconv.Atoi(r[0]); e != nil {
			return nil, fmt.Errorf("unidad inválida %q, %s fila %d", r[0], s, i)
		}
		if r[1] == "" || r[5] == "" || r[6] == "" {
			return nil, fmt.Errorf("registro incompleto %s fila %d", s, i)
		}
		out = append(out, r)
	}
	return out, nil
}
func readAnnex(z *zip.File) ([]Row, Source, error) {
	var src Source
	src.File = filepath.Base(z.Name)
	rd, e := z.Open()
	if e != nil {
		return nil, src, e
	}
	defer rd.Close()
	f, e := excelize.OpenReader(rd)
	if e != nil {
		return nil, src, e
	}
	defer f.Close()
	sheets := f.GetSheetList()
	info := sheets[0]
	for _, s := range sheets {
		v, _ := cell(f, s, 1, 1, false)
		if strings.Contains(strings.ToUpper(v), "ANEXO") {
			info = s
			break
		}
	}
	src.Unit, _ = cell(f, info, 4, 2, false)
	if _, e := strconv.Atoi(src.Unit); e != nil {
		m := regexp.MustCompile(`(?i)\bU(\d+)\b`).FindStringSubmatch(src.File)
		if len(m) > 1 {
			src.Unit = m[1]
		}
	}
	src.From, _ = cell(f, info, 4, 4, false)
	src.To, _ = cell(f, info, 4, 5, false)
	for _, s := range sheets {
		for i := 1; i <= 25; i++ {
			d, _ := cell(f, s, 4, i, false)
			v, _ := cell(f, s, 5, i, false)
			if strings.EqualFold(d, "Sentido") && strings.Contains(strings.ToUpper(v), "TIPO") {
				rows, e := readRows(f, s, i+1, true)
				src.Count = len(rows)
				if e == nil && len(rows) == 0 {
					e = fmt.Errorf("anexo vacío")
				}
				return rows, src, e
			}
		}
	}
	return nil, src, fmt.Errorf("encabezado no encontrado")
}
func index(rows []Row) (map[string]Row, error) {
	m := map[string]Row{}
	for _, r := range rows {
		if _, ok := m[r.key()]; ok {
			return nil, fmt.Errorf("clave duplicada: %v", r[:5])
		}
		m[r.key()] = r
	}
	return m, nil
}
func same(a, b Row) bool {
	return normalizeTime(a[5], true) == normalizeTime(b[5], true) && normalizeTime(a[6], true) == normalizeTime(b[6], true)
}
func compare(old, new []Row) ([]Change, error) {
	a, e := index(old)
	if e != nil {
		return nil, e
	}
	b, e := index(new)
	if e != nil {
		return nil, e
	}
	var out []Change
	og := map[string][]Row{}
	ng := map[string][]Row{}
	for _, r := range old {
		if n, ok := b[r.key()]; ok {
			if !same(r, n) {
				x, y := r, n
				out = append(out, Change{"Horario modificado", &x, &y})
			}
		} else {
			og[r.identity()] = append(og[r.identity()], r)
		}
	}
	for _, r := range new {
		if _, ok := a[r.key()]; !ok {
			ng[r.identity()] = append(ng[r.identity()], r)
		}
	}
	for k, rs := range og {
		ns := ng[k]
		if len(rs) == 1 && len(ns) == 1 {
			x, y := rs[0], ns[0]
			kind := "Cambio de unidad"
			if !same(x, y) {
				kind += " y horario"
			}
			out = append(out, Change{kind, &x, &y})
			delete(ng, k)
		} else {
			for _, r := range rs {
				x := r
				out = append(out, Change{"Registro retirado", &x, nil})
			}
		}
	}
	for _, rs := range ng {
		for _, r := range rs {
			x := r
			out = append(out, Change{"Registro nuevo", nil, &x})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		x, y := a.New, b.New
		if x == nil {
			x = a.Old
		}
		if y == nil {
			y = b.Old
		}
		return x.key() < y.key()
	})
	return out, nil
}
func process(base, archive, dest string, log func(string)) error {
	a, _ := filepath.Abs(base)
	b, _ := filepath.Abs(dest)
	if strings.EqualFold(a, b) {
		return fmt.Errorf("la salida no puede sobrescribir el Excel base")
	}
	f, e := excelize.OpenFile(base)
	if e != nil {
		return e
	}
	defer f.Close()
	s := f.GetSheetList()[0]
	old, e := readRows(f, s, 3, false)
	if e != nil {
		return e
	}
	z, e := zip.OpenReader(archive)
	if e != nil {
		return e
	}
	defer z.Close()
	var rows []Row
	var sources []Source
	units := map[string]bool{}
	for _, entry := range z.File {
 if e:=checkStop();e!=nil{return e}
		ext := strings.ToLower(filepath.Ext(entry.Name))
		if ext != ".xlsx" && ext != ".xlsm" {
			continue
		}
		rr, src, e := readAnnex(entry)
		if e != nil {
			return fmt.Errorf("%s: %w", entry.Name, e)
		}
		for _, r := range rr {
			units[r[0]] = true
		}
		rows = append(rows, rr...)
		sources = append(sources, src)
		log(fmt.Sprintf("%s: %d registros", src.File, src.Count))
	}
	if len(sources) == 0 {
		return fmt.Errorf("ZIP sin anexos Excel")
	}
	for _, r := range old {
		if !units[r[0]] {
			rows = append(rows, r)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, _ := strconv.Atoi(rows[i][0])
		b, _ := strconv.Atoi(rows[j][0])
		if a != b {
			return a < b
		}
		return strings.ToUpper(rows[i][1]) < strings.ToUpper(rows[j][1])
	})
	changes, e := compare(old, rows)
	if e != nil {
		return e
	}
	if e = writeOutput(f, s, old, rows, sources, changes); e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(dest), 0755); e != nil {
		return e
	}
	tmp, e := os.CreateTemp(filepath.Dir(dest), "redts-*.xlsx")
	if e != nil {
		return e
	}
	name := tmp.Name()
	tmp.Close()
	defer os.Remove(name)
	if e = f.SaveAs(name); e != nil {
		return e
	}
	if e=checkStop();e!=nil{return e}
 if e = os.Rename(name, dest); e != nil {
		return e
	}
	log(fmt.Sprintf("Registros anteriores: %d | Actualizados: %d | Diferencias: %d", len(old), len(rows), len(changes)))
	return nil
}
