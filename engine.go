package main

import (
	"archive/zip"
	"fmt"
	"github.com/xuri/excelize/v2"
	"math"
	"path/filepath"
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
	validityNotice       string
}

func (r Row) key() string      { return strings.Join(r[:5], "\x1f") }
func (r Row) identity() string { return strings.Join(r[1:5], "\x1f") }
func cell(f *excelize.File, s string, c, r int, raw bool) (string, error) {
	a, _ := excelize.CoordinatesToCellName(c, r)
	v, e := f.GetCellValue(s, a, excelize.Options{RawCellValue: raw})
	return strings.TrimSpace(v), e
}
func parseClock(v string) (int, error) {
	v = strings.TrimSpace(v)
	if n, e := strconv.ParseFloat(v, 64); e == nil && n >= 0 && n < 1 {
		// Excel stores a fraction of a civil day. Match Anexo 8's
		// conversion, keeping the result in the same day at midnight.
		return int(math.Min(86399, math.Round(n*86400))), nil
	}
	for _, layout := range []string{"15:04:05", "15:04", "3:04:05 PM", "3:04 PM"} {
		if t, e := time.Parse(layout, strings.ToUpper(v)); e == nil {
			return t.Hour()*3600 + t.Minute()*60 + t.Second(), nil
		}
	}
	return 0, fmt.Errorf("hora inválida: %q", v)
}
func normalizeTime(v string, seconds bool) string {
	v = strings.TrimSpace(v)
	t, e := parseClock(v)
	if e != nil {
		return v
	}
	return clock(t, seconds || t%60 != 0 || strings.Count(v, ":") == 2)
}
func clock(t int, sec bool) string {
	if sec {
		return fmt.Sprintf("%02d:%02d:%02d", t/3600, t/60%60, t%60)
	}
	return fmt.Sprintf("%02d:%02d", t/3600, t/60%60)
}
func sourceCellError(s string, c, r int, err error) error {
	axis, _ := excelize.CoordinatesToCellName(c, r)
	col, _ := excelize.ColumnNumberToName(c)
	return fmt.Errorf("hoja %q, fila %d, columna %s (%s): %w", s, r, col, axis, err)
}
func readTime(f *excelize.File, s string, c, r int) (string, error) {
	a, _ := excelize.CoordinatesToCellName(c, r)
	v, e := cell(f, s, c, r, true)
	if e != nil {
		return "", sourceCellError(s, c, r, e)
	}
	kind, e := f.GetCellType(s, a)
	if e != nil {
		return "", sourceCellError(s, c, r, e)
	}
	if kind == excelize.CellTypeBool || kind == excelize.CellTypeError {
		return "", sourceCellError(s, c, r, fmt.Errorf("hora inválida: %q", v))
	}
	t, e := parseClock(v)
	if e != nil {
		return "", sourceCellError(s, c, r, e)
	}
	id, e := f.GetCellStyle(s, a)
	if e != nil {
		return "", sourceCellError(s, c, r, e)
	}
	st, e := f.GetStyle(id)
	if e != nil {
		return "", sourceCellError(s, c, r, e)
	}
	sec := st.NumFmt == 21 || st.NumFmt == 47 || st.NumFmt == 46 || st.NumFmt == 19
	if st.CustomNumFmt != nil {
		sec = sec || strings.Contains(strings.ToLower(*st.CustomNumFmt), "s")
	}
	return clock(t, sec || t%60 != 0 || strings.Count(v, ":") == 2), nil
}

var annexOneBaseColumns = [7]int{1, 2, 3, 4, 5, 6, 7}

func annexOneHeader(rr []string) ([7]int, bool, error) {
	var c [7]int
	var duplicate string
	for i, v := range rr {
		var k int
		switch headerKey(v) {
		case "unidad", "unidadservicio", "unidadservicios", "unidaddeservicio", "unidaddeservicios", "unidadnegocio", "unidaddenegocio":
			k = 0
		case "codigousuario", "codusuario", "serviciousuario", "codigoserviciousuario", "codigodeserviciousuario", "codigousuarioservicio":
			k = 1
		case "sentido":
			k = 2
		case "tipodia", "tipodedia":
			k = 3
		case "tramohorario", "tramodehorario", "tramo":
			k = 4
		case "horainicio", "horadeinicio", "horainicioservicio", "horadeiniciodeservicio":
			k = 5
		case "horatermino", "horadetermino", "horaterminoservicio", "horadeterminodeservicio":
			k = 6
		default:
			continue
		}
		if c[k] != 0 {
			duplicate = v
			continue
		}
		c[k] = i + 1
	}
	if c[2] == 0 || c[3] == 0 {
		return c, false, nil
	}
	if duplicate != "" {
		return c, true, fmt.Errorf("encabezado duplicado %q", duplicate)
	}
	for _, pos := range c {
		if pos == 0 {
			return c, true, fmt.Errorf("faltan columnas del encabezado de Anexo 1")
		}
	}
	return c, true, nil
}

func readRows(f *excelize.File, s string, start int, _ bool) ([]Row, error) {
	rr, e := workbookRows(f, s)
	if e != nil {
		return nil, e
	}
	// The base workbook is also the output template. Detect a moved known
	// header instead of overwriting the wrong cells with fixed output columns.
	if start == 3 && len(rr) >= 2 {
		if c, known, err := annexOneHeader(rr[1]); known {
			if err != nil {
				return nil, fmt.Errorf("%s: hoja %q, fila 2: %w", f.Path, s, err)
			}
			if c != annexOneBaseColumns {
				return nil, fmt.Errorf("%s: hoja %q, fila 2: el Excel base requiere sus columnas en el orden A–G", f.Path, s)
			}
		}
	}
	rows, e := readAnnexOneRows(f, s, rr, start, annexOneBaseColumns)
	if e != nil && f.Path != "" {
		e = fmt.Errorf("%s: %w", f.Path, e)
	}
	return rows, e
}

func readAnnexOneRows(f *excelize.File, s string, rr [][]string, start int, c [7]int, expected ...string) ([]Row, error) {
	var out []Row
	for i := start; i <= len(rr); i++ {
		if e := checkStop(); e != nil {
			return nil, e
		}
		var r Row
		r[0] = val(rr[i-1], c[0]-1)
		if r[0] == "" {
			// A formatting-only or auxiliary row is not a service. A row
			// containing an operational field must never disappear silently.
			for _, col := range c[1:] {
				if val(rr[i-1], col-1) != "" {
					return nil, sourceCellError(s, c[0], i, fmt.Errorf("registro incompleto: unidad vacía"))
				}
			}
			// Anexo 1 can also carry a TS code that is not exported to A–G.
			if start > 1 && start-2 < len(rr) {
				for col, h := range rr[start-2] {
					switch headerKey(h) {
					case "codigots", "codts", "serviciots", "codigoserviciots", "codigotsservicio", "codigodeserviciots":
						if val(rr[i-1], col) != "" {
							return nil, sourceCellError(s, c[0], i, fmt.Errorf("registro incompleto: unidad vacía"))
						}
					}
				}
			}
			continue
		}
		if len(expected) > 0 {
			unit := poNumber(r[0])
			if unit == "" {
				return nil, sourceCellError(s, c[0], i, fmt.Errorf("unidad inválida %q", r[0]))
			}
			if unit != expected[0] {
				return nil, sourceCellError(s, c[0], i, fmt.Errorf("unidad de fila U%s no coincide con U%s indicada para el Anexo 1", unit, expected[0]))
			}
			r[0] = unit
		} else if _, e := strconv.Atoi(r[0]); e != nil {
			return nil, sourceCellError(s, c[0], i, fmt.Errorf("unidad inválida %q", r[0]))
		}
		for j := 1; j < 5; j++ {
			r[j] = val(rr[i-1], c[j]-1)
		}
		if r[1] == "" {
			return nil, sourceCellError(s, c[1], i, fmt.Errorf("registro incompleto: Código Usuario vacío"))
		}
		for j := 5; j < 7; j++ {
			var e error
			r[j], e = readTime(f, s, c[j], i)
			if e != nil {
				return nil, e
			}
		}
		out = append(out, r)
	}
	return out, nil
}
func readAnnex(z *zip.File, fullName ...string) ([]Row, Source, error) {
	var src Source
	name := z.Name
	if len(fullName) > 0 {
		name = fullName[0]
	}
	src.File = filepath.Base(z.Name)
	rd, e := z.Open()
	if e != nil {
		return nil, src, e
	}
	defer rd.Close()
	f, e := openWorkbookReader(rd)
	if e != nil {
		return nil, src, e
	}
	defer f.Close()
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, src, fmt.Errorf("anexo sin hojas")
	}
	info := sheets[0]
	for _, s := range sheets {
		v, _ := cell(f, s, 1, 1, false)
		if strings.Contains(strings.ToUpper(v), "ANEXO") {
			info = s
			break
		}
	}
	src.From, _ = cell(f, info, 4, 4, false)
	src.To, _ = cell(f, info, 4, 5, false)
	src.validityNotice, e = publishedValidity(f, info)
	if e != nil {
		return nil, src, e
	}
	var table string
	var rows [][]string
	var columns [7]int
	var first int
	for _, s := range sheets {
		visible, e := f.GetSheetVisible(s)
		if e != nil {
			return nil, src, e
		}
		if !visible {
			continue
		}
		rr, e := workbookRows(f, s)
		if e != nil {
			return nil, src, e
		}
		for i, r := range rr {
			if i >= 25 {
				break
			}
			c, match, e := annexOneHeader(r)
			if !match {
				continue
			}
			if e != nil {
				return nil, src, fmt.Errorf("hoja %q, fila %d: %w", s, i+1, e)
			}
			if table != "" {
				return nil, src, fmt.Errorf("encabezado de Anexo 1 ambiguo: hoja %q fila %d y hoja %q fila %d", table, first-1, s, i+1)
			}
			table, rows, columns, first = s, rr, c, i+2
		}
	}
	if table == "" {
		return nil, src, fmt.Errorf("encabezado de Anexo 1 no encontrado en hojas visibles")
	}
	src.Unit, e = annexOneExpectedUnit(f, name, table, first)
	if e != nil {
		return nil, src, e
	}
	parsed, e := readAnnexOneRows(f, table, rows, first, columns, src.Unit)
	src.Count = len(parsed)
	if e == nil && len(parsed) == 0 {
		e = fmt.Errorf("anexo vacío en hoja %q", table)
	}
	return parsed, src, e
}
func index(rows []Row) (map[string]Row, error) {
	m := map[string]Row{}
	for _, r := range rows {
		if e := checkStop(); e != nil {
			return nil, e
		}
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
		if e := checkStop(); e != nil {
			return nil, e
		}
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
		if e := checkStop(); e != nil {
			return nil, e
		}
		if _, ok := a[r.key()]; !ok {
			ng[r.identity()] = append(ng[r.identity()], r)
		}
	}
	for k, rs := range og {
		if e := checkStop(); e != nil {
			return nil, e
		}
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
		if e := checkStop(); e != nil {
			return nil, e
		}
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
func process(base, archive, dest string, log func(string), replace ...bool) error {
	if e := protectExportInputs(dest, base, archive); e != nil {
		return e
	}
	a, _ := filepath.Abs(base)
	b, _ := filepath.Abs(dest)
	if strings.EqualFold(a, b) {
		return fmt.Errorf("la salida no puede sobrescribir el Excel base")
	}
	f, e := openWorkbookFile(base)
	if e != nil {
		return e
	}
	defer f.Close()
	s := f.GetSheetList()[0]
	old, e := readRows(f, s, 3, false)
	if e != nil {
		return e
	}
	var rows []Row
	var sources []Source
	units := map[string]bool{}
	e = walkManualExcelZIP(archive, func(entry *zip.File, name string) error {
		rr, src, e := readAnnex(entry, name)
		if e != nil {
			return fmt.Errorf("%s: %w", name, e)
		}
		if units[src.Unit] {
			return fmt.Errorf("U%s: Anexo 1 duplicado en %s", src.Unit, name)
		}
		units[src.Unit] = true
		src.File = name
		rows = append(rows, rr...)
		sources = append(sources, src)
		log(fmt.Sprintf("%s: %d registros | %s", src.File, src.Count, src.validityNotice))
		return nil
	})
	if e != nil {
		return e
	}
	if len(sources) == 0 {
		return fmt.Errorf("ZIP sin anexos Excel")
	}
	for _, r := range old {
		if !units[poNumber(r[0])] {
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
	trace := traceAnexo1Cells(anexo1Trace{origin: traceFilename(archive), base: traceFilename(base), coverage: "Actualización de las unidades presentes; no certifica el PO completo"}, old, rows, sources)
	if e = annotateAnexo1(f, trace); e != nil {
		return e
	}
	overwrite := len(replace) == 0 || replace[0]
	if e = writeExport(dest, overwrite, func(p string) error {
		return saveCheckedWorkbook(f, p, func(reopened *excelize.File) error {
			return validateAnexo1(reopened, s, rows, sources, changes, true, trace)
		})
	}, base, archive); e != nil {
		return e
	}
	log(fmt.Sprintf("Registros anteriores: %d | Actualizados: %d | Diferencias: %d", len(old), len(rows), len(changes)))
	return nil
}
