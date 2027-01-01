package main

import (
	"archive/zip"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

// A successful SaveAs is not enough: reopen the staged file and compare the
// operational contents before allowing it to replace any destination.
func saveCheckedWorkbook(f *excelize.File, path string, validate func(*excelize.File) error) error {
	if e := checkStop(); e != nil {
		return e
	}
	if e := f.SaveAs(path); e != nil {
		return e
	}
	// Release the writer's temporary XML before opening a separate reader.
	if e := f.Close(); e != nil {
		return e
	}
	return checkWorkbook(path, validate)
}

func checkWorkbook(path string, validate func(*excelize.File) error) error {
	if e := checkStop(); e != nil {
		return e
	}
	f, e := openWorkbookFile(path)
	if e != nil {
		return fmt.Errorf("no se pudo reabrir Excel preparado: %w", e)
	}
	defer f.Close()
	if e = validate(f); e != nil {
		return fmt.Errorf("validación del Excel preparado: %w", e)
	}
	return checkStop()
}

func sameClock(a, b string) bool {
	x, e := parseClock(a)
	if e != nil {
		return false
	}
	y, e := parseClock(b)
	return e == nil && x == y
}

func validateAnexo1(f *excelize.File, sheet string, want []Row, sources []Source, changes []Change, withChanges bool, traces ...map[string]string) error {
	if len(f.GetSheetList()) == 0 || f.GetSheetList()[0] != sheet {
		return fmt.Errorf("falta hoja principal %q", sheet)
	}
	got, e := readRows(f, sheet, 3, false)
	if e != nil {
		return e
	}
	if len(got) != len(want) {
		return fmt.Errorf("hoja %q: %d registros; se esperaban %d", sheet, len(got), len(want))
	}
	for i, r := range want {
		if e := checkStop(); e != nil {
			return e
		}
		if got[i].key() != r.key() || !sameClock(got[i][5], r[5]) || !sameClock(got[i][6], r[6]) {
			return fmt.Errorf("hoja %q: registro %d no coincide", sheet, i+1)
		}
	}
	ctl, e := workbookRows(f, "Control actualización")
	if e != nil {
		return e
	}
	if len(ctl) < 18 || val(ctl[3], 1) != strconv.Itoa(len(want)) || val(ctl[5], 1) != strconv.Itoa(len(sources)) || val(ctl[6], 1) != strconv.Itoa(len(changes)) {
		return fmt.Errorf("control de actualización no coincide")
	}
	for i, src := range sources {
		if i+18 >= len(ctl) {
			return fmt.Errorf("falta origen %d en el control", i+1)
		}
		have := ctl[i+18]
		want := []string{src.Unit, src.From, src.To, strconv.Itoa(src.Count), src.File, src.validityNotice}
		for j, v := range want {
			// Legacy ZIP names can contain non-UTF-8 bytes. Excel XML
			// already serializes those bytes as replacement runes.
			if val(have, j) != strings.TrimSpace(string([]rune(v))) {
				return fmt.Errorf("origen %d del control columna %d no coincide", i+1, j+1)
			}
		}
	}
	if len(traces) > 0 {
		if e := validateAnexo1Trace(f, traces[0]); e != nil {
			return e
		}
	}
	idx, e := f.GetSheetIndex("Cambios")
	if e != nil {
		return e
	}
	if !withChanges {
		if idx >= 0 {
			return fmt.Errorf("hoja Cambios inesperada")
		}
		return nil
	}
	if idx < 0 {
		return fmt.Errorf("falta hoja Cambios")
	}
	rr, e := workbookRows(f, "Cambios")
	if e != nil {
		return e
	}
	if len(rr) != len(changes)+1 {
		return fmt.Errorf("cantidad de cambios no coincide")
	}
	for i, c := range changes {
		row := c.New
		if row == nil {
			row = c.Old
		}
		u := row[0]
		a, b, d, z := "", "", "", ""
		if c.Old != nil {
			a, b = c.Old[5], c.Old[6]
		}
		if c.New != nil {
			d, z = c.New[5], c.New[6]
		}
		if c.Old != nil && c.New != nil && c.Old[0] != c.New[0] {
			u = c.Old[0] + " → " + c.New[0]
		}
		for j, v := range []string{c.Kind, u, row[1], row[2], row[3], row[4], a, b, d, z} {
			if val(rr[i+1], j) != v {
				return fmt.Errorf("fila %d de Cambios no coincide", i+2)
			}
		}
	}
	return nil
}

func validateSummary(f *excelize.File, want []Departure, meta AnnexMeta, converted bool) error {
	// Stream the large summary rather than allocating another copy of all rows.
	rr, e := f.Rows("Salidas")
	if e != nil {
		return e
	}
	defer rr.Close()
	points, e := readInjectionPoints(f)
	if e != nil {
		return e
	}
	line := 0
	for rr.Next() {
		line++
		if e := checkStop(); e != nil {
			return e
		}
		r, e := rr.Columns(excelize.Options{RawCellValue: true})
		if e != nil {
			return e
		}
		switch {
		case line == 1:
			if val(r, 0) != "ANEXO-PO N° 8: ITINERARIOS" {
				return fmt.Errorf("título de Salidas no coincide")
			}
		case line >= 2 && line <= 5 && converted:
			v := []string{meta.Unit, meta.Year, meta.From, meta.To}[line-2]
			if val(r, 3) != strings.TrimSpace(v) {
				return fmt.Errorf("metadato de Salidas fila %d no coincide", line)
			}
		case line == 7:
			headers := []string{"Unidad", "Codigo TS", "Codigo Usuario", "Sentido", "Tipo Dia", "Hora Salida", "MH", "Periodo", "Tipo Bus"}
			if len(r) != len(headers) {
				return fmt.Errorf("encabezado de Salidas inválido")
			}
			for i, h := range headers {
				if val(r, i) != h {
					return fmt.Errorf("encabezado de Salidas columna %d no coincide", i+1)
				}
			}
		case line >= 8:
			if line-8 >= len(want) {
				return fmt.Errorf("Salidas contiene filas adicionales")
			}
			d := want[line-8]
			if len(r) > departureColumns {
				return fmt.Errorf("Salidas fila %d contiene columnas adicionales", line)
			}
			for i := 0; i < departureColumns; i++ {
				if i == 5 {
					if !sameClock(val(r, i), d[i]) {
						return fmt.Errorf("Salidas fila %d: hora no coincide", line)
					}
				} else if val(r, i) != d[i] {
					return fmt.Errorf("Salidas fila %d columna %d no coincide", line, i+1)
				}
			}
			saved, ok := points[line]
			if ok {
				if d[injectionPoint] == "" || val(saved, 7) != d[injectionPoint] {
					return fmt.Errorf("Inyectados fila %d no coincide", line)
				}
				if e := restoreInjectionPoint(&d, saved); e != nil {
					return e
				}
				delete(points, line)
			} else if d[injectionPoint] != "" {
				return fmt.Errorf("falta punto de inicio en Salidas fila %d", line)
			}
		}
	}
	if e = rr.Error(); e != nil {
		return e
	}
	if line != len(want)+7 || len(points) != 0 {
		return fmt.Errorf("Salidas o Inyectados incompletos: %d de %d salidas", line-7, len(want))
	}
	return nil
}

func validateCapacities(f *excelize.File, sheet string, expected [][]string) error {
	r, e := workbookRows(f, sheet, excelize.Options{RawCellValue: true})
	if e != nil {
		return e
	}
	if len(r) == 0 || len(r) != len(expected)+1 || val(r[0], 2) != "Tipo Bus" || val(r[0], 3) != "Capacidad" {
		return fmt.Errorf("tabla %q de capacidades no coincide", sheet)
	}
	for i, c := range expected {
		if val(r[i+1], 2) != c[0] || val(r[i+1], 3) != c[1] {
			return fmt.Errorf("tabla %q: capacidad %d no coincide", sheet, i+1)
		}
	}
	return nil
}

type itineraryKey struct{ unit, ts string }

// Read only two rows for the sheet's identity. GetCellValue would load and
// retain the complete worksheet in Excelize before the streaming check.
func itineraryIdentity(f *excelize.File, sheet string) (itineraryKey, error) {
	var result itineraryKey
	rows, e := f.Rows(sheet)
	if e != nil {
		return result, e
	}
	defer rows.Close()
	for i := 0; i < 2; i++ {
		if !rows.Next() {
			if e = rows.Error(); e != nil {
				return result, e
			}
			return result, fmt.Errorf("hoja %q: falta identidad de itinerario", sheet)
		}
		r, e := rows.Columns(excelize.Options{RawCellValue: true})
		if e != nil {
			return result, e
		}
		if i == 0 {
			result.unit = val(r, 3)
		} else {
			result.ts = val(r, 3)
		}
	}
	return result, nil
}

func validateItinerary(f *excelize.File, sheet string, rows []Departure, meta AnnexMeta) error {
	rr, e := f.Rows(sheet)
	if e != nil {
		return e
	}
	defer rr.Close()
	users := map[string]string{}
	var blocks [12][]Departure
	max := 0
	for _, d := range rows {
		putUserCode(users, d[2])
		b := slot(d)
		if b < 0 || b >= len(blocks) {
			return fmt.Errorf("franja inválida en itinerario")
		}
		blocks[b] = append(blocks[b], d)
		if len(blocks[b]) > max {
			max = len(blocks[b])
		}
	}
	user := ""
	if len(users) == 1 {
		for _, v := range users {
			user = v
		}
	}
	metadata := []string{rows[0][0], rows[0][1], user, meta.Year, meta.From + " al " + meta.To}
	lineno := 0
	for rr.Next() {
		lineno++
		if e := checkStop(); e != nil {
			return e
		}
		r, e := rr.Columns(excelize.Options{RawCellValue: true})
		if e != nil {
			return e
		}
		if lineno <= 5 && (val(r, 3) != strings.TrimSpace(metadata[lineno-1]) || val(r, 0) != []string{"UNIDAD DE NEGOCIO", "CÓDIGO TS", "CÓDIGO USUARIO", "AÑO", "VIGENCIA"}[lineno-1]) {
			return fmt.Errorf("hoja %q: metadato fila %d no coincide", sheet, lineno)
		}
		if lineno == 7 || lineno == 8 {
			for b := 0; b < 6; b++ {
				v := []string{"Laboral", "Sábado", "Domingo y Festivos"}[b/2]
				if lineno == 8 {
					v = []string{"Diurno", "Nocturno"}[b%2]
				}
				if val(r, 1+b*4) != v {
					return fmt.Errorf("hoja %q: encabezado de tipo día o servicio no coincide", sheet)
				}
			}
		}
		if lineno == 9 {
			for b := 0; b < 6; b++ {
				for j, h := range []string{"IDA", "TB", "RET", "TB"} {
					if val(r, 1+b*4+j) != h {
						return fmt.Errorf("hoja %q: encabezado de sentido no coincide", sheet)
					}
				}
			}
		}
		if lineno < 10 {
			continue
		}
		pos := lineno - 10
		if pos >= max || val(r, 0) != strconv.Itoa(pos+1) || len(r) > 25 {
			return fmt.Errorf("hoja %q: fila de itinerario inesperada", sheet)
		}
		for b, block := range blocks {
			h, tb := val(r, 1+b*2), val(r, 2+b*2)
			if pos < len(block) {
				if !sameClock(h, block[pos][5]) || tb != block[pos][8] {
					return fmt.Errorf("hoja %q fila %d: salida no coincide", sheet, lineno)
				}
			} else if h != "" || tb != "" {
				return fmt.Errorf("hoja %q fila %d: salida adicional", sheet, lineno)
			}
		}
	}
	if e = rr.Error(); e != nil {
		return e
	}
	if lineno != max+9 {
		return fmt.Errorf("hoja %q: itinerario incompleto", sheet)
	}
	return nil
}

func validateDepartureWorkbook(f *excelize.File, want []Departure, meta AnnexMeta, metas map[string]AnnexMeta, converted, multi bool, reports ...[][]string) error {
	if e := validateSummary(f, want, meta, converted && !multi); e != nil {
		return e
	}
	expectedCaps := map[string]AnnexMeta{}
	expected := map[itineraryKey][]Departure{}
	if converted {
		if multi {
			for u, m := range metas {
				expectedCaps["U"+u+"_Capacidades"] = m
			}
		} else {
			expectedCaps["Capacidades"] = meta
		}
		for _, d := range want {
			k := itineraryKey{d[0], d[1]}
			expected[k] = append(expected[k], d)
		}
	}
	seenInjection := false
	seenTrace := false
	var report [][]string
	if len(reports) > 0 {
		report = reports[0]
	}
	for _, s := range f.GetSheetList() {
		if e := checkStop(); e != nil {
			return e
		}
		if s == "Salidas" {
			continue
		}
		if s == departureTraceSheet {
			if report == nil {
				return fmt.Errorf("Control itinerarios inesperado")
			}
			if e := validateDepartureTrace(f, report); e != nil {
				return e
			}
			seenTrace = true
			continue
		}
		if s == injectionSheet {
			seenInjection = true
			continue
		}
		if m, ok := expectedCaps[s]; ok {
			if e := validateCapacities(f, s, m.Capacities); e != nil {
				return e
			}
			delete(expectedCaps, s)
			continue
		}
		if !converted {
			return fmt.Errorf("hoja de salida inesperada %q", s)
		}
		k, e := itineraryIdentity(f, s)
		if e != nil {
			return e
		}
		unit := k.unit
		rows, ok := expected[k]
		if !ok {
			return fmt.Errorf("hoja %q: itinerario inesperado o duplicado", s)
		}
		m := meta
		if multi {
			if !strings.HasPrefix(s, "U"+unit+"_") {
				return fmt.Errorf("hoja %q: unidad no coincide con nombre", s)
			}
			m = metas[unit]
		}
		if e := validateItinerary(f, s, rows, m); e != nil {
			return e
		}
		delete(expected, k)
	}
	hasPoints := false
	for _, d := range want {
		if d[injectionPoint] != "" {
			hasPoints = true
			break
		}
	}
	if seenTrace != (report != nil) || seenInjection != hasPoints || len(expectedCaps) != 0 || len(expected) != 0 {
		return fmt.Errorf("faltan hojas de itinerarios, capacidades o inyectados")
	}
	return nil
}

type zipMemberDigest struct {
	size int64
	hash [32]byte
}

func validatedZipMember(r io.Reader, size int64) (zipMemberDigest, error) {
	h := sha256.New()
	if e := poCopy(h, r, size, nil); e != nil {
		return zipMemberDigest{}, e
	}
	var digest [32]byte
	copy(digest[:], h.Sum(nil))
	return zipMemberDigest{size, digest}, nil
}

func validateExportZip(path string, want map[string]zipMemberDigest) error {
	if len(want) == 0 {
		return fmt.Errorf("ZIP de salida vacío")
	}
	archive, e := zip.OpenReader(path)
	if e != nil {
		return e
	}
	defer archive.Close()
	if len(archive.File) != len(want) {
		return fmt.Errorf("ZIP: cantidad de archivos no coincide")
	}
	seen := map[string]bool{}
	for _, member := range archive.File {
		if e := checkStop(); e != nil {
			return e
		}
		w, ok := want[member.Name]
		if !ok || seen[member.Name] || !member.Mode().IsRegular() || member.UncompressedSize64 != uint64(w.size) {
			return fmt.Errorf("ZIP: archivo inesperado, duplicado o tamaño incorrecto %q", member.Name)
		}
		seen[member.Name] = true
		r, e := member.Open()
		if e != nil {
			return e
		}
		got, e := validatedZipMember(r, w.size)
		closeErr := r.Close()
		if e != nil {
			return e
		}
		if closeErr != nil {
			return closeErr
		}
		if got != w {
			return fmt.Errorf("ZIP: contenido de %q no coincide", member.Name)
		}
	}
	return nil
}

func fileZipDigest(path string) (zipMemberDigest, error) {
	f, e := os.Open(path)
	if e != nil {
		return zipMemberDigest{}, e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil {
		return zipMemberDigest{}, e
	}
	if !info.Mode().IsRegular() {
		return zipMemberDigest{}, fmt.Errorf("archivo no regular %q", path)
	}
	return validatedZipMember(f, info.Size())
}
