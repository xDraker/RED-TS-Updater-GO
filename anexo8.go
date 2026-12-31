package main

import (
	"archive/zip"
	"fmt"
	"github.com/xuri/excelize/v2"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const departureColumns = 9
const injectionPoint = departureColumns

type Departure [departureColumns + 1]string
type AnnexMeta struct {
	Unit, Year, From, To string
	Capacities           [][]string
}

func val(r []string, i int) string {
	if i < 0 || i >= len(r) {
		return ""
	}
	return strings.TrimSpace(r[i])
}
func departureTime(s string) (string, error) {
	t, e := parseClock(s)
	if e != nil {
		return "", e
	}
	return clock(t, true), nil
}
func dayIndex(s string) int {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "laboral":
		return 0
	case "sábado", "sabado":
		return 1
	case "domingo", "domingo y festivos":
		return 2
	}
	return -1
}
func slot(d Departure) int {
	i := dayIndex(d[4]) * 4
	if d[5] < "05:30:00" {
		i += 2
	}
	if d[3] == "Retorno" {
		i++
	}
	return i
}
func headerKey(s string) string {
	s = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u").Replace(strings.ToLower(s))
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}
func annexColumns(r []string) [8]int {
	c := [8]int{-1, -1, -1, -1, -1, -1, -1, -1}
	for i, v := range r {
		switch headerKey(v) {
		case "unidad", "unidadservicio", "unidaddeservicio", "unidaddeservicios", "unidadservicios", "unidadnegocio", "unidaddenegocio", "us":
			c[0] = i
		case "codigots", "codts", "serviciots", "codigoserviciots", "codigotsservicio":
			c[1] = i
		case "serviciousuario", "codigousuario", "codigousuarioservicio", "codigodeserviciousuario", "codigoserviciousuario":
			c[2] = i
		case "sentido":
			c[3] = i
		case "tipodia", "tipodedia":
			c[4] = i
		case "horainicio", "horadeinicio", "horainicioitinerario", "horasalida", "horadesalida":
			c[5] = i
		case "tipobus", "tipodebus":
			c[6] = i
		case "puntoinicio", "puntodeinicio":
			c[7] = i
		}
	}
	return c
}
func readCapacityTable(rr [][]string) [][]string {
	for i, r := range rr {
		bus, cap := -1, -1
		for j, v := range r {
			switch headerKey(v) {
			case "tipobus", "tipodebus", "tipologia":
				bus = j
			case "capacidad", "capacidadbus", "capacidaddebus":
				cap = j
			}
		}
		if bus < 0 || cap < 0 {
			continue
		}
		var out [][]string
		for _, v := range rr[i+1:] {
			n, e := strconv.ParseFloat(val(v, cap), 64)
			if e == nil && n > 0 && n <= 10000 && n == math.Trunc(n) && val(v, bus) != "" {
				out = append(out, []string{val(v, bus), strconv.Itoa(int(n))})
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}
func readDepartures(f *excelize.File, convert bool) ([]Departure, AnnexMeta, int, error) {
	var meta AnnexMeta
	s, header, e := departureTable(f, convert)
	if e != nil {
		return nil, meta, 0, e
	}
	it, e := f.Rows(s)
	if e != nil {
		return nil, meta, 0, e
	}
	defer it.Close()
	for i := 1; i <= header; i++ {
		if !it.Next() {
			return nil, meta, 0, fmt.Errorf("%s: encabezado inaccesible", s)
		}
	}
	headings, e := it.Columns()
	if e != nil {
		return nil, meta, 0, e
	}
	cols := annexColumns(headings)
	meta.Unit, _ = f.GetCellValue(s, "D2")
	meta.Year, _ = f.GetCellValue(s, "D3")
	meta.From, _ = f.GetCellValue(s, "D4")
	meta.To, _ = f.GetCellValue(s, "D5")
	if convert {
		if caps, e := f.GetRows("Diccionario"); e == nil {
			for i, c := range caps {
				if headerKey(val(c, 1)) != "tipologia" || headerKey(val(c, 2)) != "capacidad" {
					continue
				}
				for _, v := range caps[i+1:] {
					n, e := strconv.Atoi(val(v, 2))
					if e != nil || n <= 0 || val(v, 1) == "" {
						break
					}
					meta.Capacities = append(meta.Capacities, []string{val(v, 1), val(v, 2)})
				}
				break
			}
		}
	}
	if !convert {
		for _, name := range f.GetSheetList() {
			if headerKey(name) != "capacidades" && headerKey(name) != "capacidad" && headerKey(name) != headerKey("U"+meta.Unit+"_Capacidades") {
				continue
			}
			if caps, e := f.GetRows(name); e == nil {
				meta.Capacities = readCapacityTable(caps)
				if len(meta.Capacities) > 0 {
					break
				}
			}
		}
	}
	var out []Departure
	excluded := 0
	var points map[int][]string
	if !convert && s == "Salidas" {
		points, e = readInjectionPoints(f)
		if e != nil {
			return nil, meta, excluded, e
		}
	}
	for row := header + 1; it.Next(); row++ {
		r, e := it.Columns(excelize.Options{RawCellValue: true})
		if e != nil {
			return nil, meta, excluded, e
		}
		if e := checkStop(); e != nil {
			return nil, meta, excluded, e
		}
		unitColumn := 0
		if convert {
			unitColumn = cols[0]
		}
		if val(r, unitColumn) == "" {
			if hasValues(r, cols[1], cols[2], cols[3], cols[4], cols[5], cols[6]) {
				return nil, meta, excluded, sourceCellError(s, unitColumn+1, row, fmt.Errorf("unidad vacía en registro con datos"))
			}
			continue
		}
		var d Departure
		if convert {
			if strings.EqualFold(val(r, cols[3]), "FS") {
				excluded++
				continue
			}
			d = Departure{val(r, cols[0]), val(r, cols[1]), val(r, cols[2]), val(r, cols[3]), val(r, cols[4]), val(r, cols[5]), "", "", val(r, cols[6])}
			if injected(d) {
				d[injectionPoint] = val(r, cols[7])
			}
		} else {
			copy(d[:departureColumns], r)
			for k := 0; k < departureColumns; k++ {
				d[k] = strings.TrimSpace(d[k])
			}
		}
		switch strings.ToLower(d[3]) {
		case "ida":
			d[3] = "Ida"
		case "ret", "retorno":
			d[3] = "Retorno"
		default:
			return nil, meta, excluded, fmt.Errorf("%s fila %d: sentido inválido %q", s, row, d[3])
		}
		day := dayIndex(d[4])
		if day < 0 {
			return nil, meta, excluded, fmt.Errorf("tipo día inválido: %s", d[4])
		}
		d[4] = []string{"Laboral", "Sábado", "Domingo"}[day]
		d[5], e = departureTime(d[5])
		if e != nil {
			hourColumn := 6
			if convert {
				hourColumn = cols[5] + 1
			}
			return nil, meta, excluded, sourceCellError(s, hourColumn, row, e)
		}
		if d[1] == "" || d[8] == "" {
			return nil, meta, excluded, fmt.Errorf("%s fila %d incompleta", s, row)
		}
		if saved, ok := points[row]; ok {
			if e = restoreInjectionPoint(&d, saved); e != nil {
				return nil, meta, excluded, e
			}
			delete(points, row)
		}
		out = append(out, d)
	}
	if e = it.Error(); e != nil {
		return nil, meta, excluded, e
	}
	if len(points) != 0 {
		return nil, meta, excluded, fmt.Errorf("hay puntos de inicio sin fila correspondiente en Salidas")
	}
	if len(out) == 0 {
		return nil, meta, excluded, fmt.Errorf("sin salidas")
	}
	return out, meta, excluded, nil
}
func processDepartures(input, dest string, convert bool, log func(string), reference ...string) error {
	return processDepartureOutput(input, dest, convert, 0, true, log, reference...)
}
func processDepartureOutput(input, dest string, convert bool, output int, overwrite bool, log func(string), reference ...string) error {
	return processDepartureOutputWithInputs(input, dest, convert, output, overwrite, log, nil, reference...)
}
func processDepartureOutputWithInputs(input, dest string, convert bool, output int, overwrite bool, log func(string), extraInputs []string, reference ...string) error {
	a, _ := filepath.Abs(input)
	b, _ := filepath.Abs(dest)
	if strings.EqualFold(a, b) {
		return fmt.Errorf("salida igual al origen")
	}
	var all []Departure
	var embedded []Departure
	var meta AnnexMeta
	metas := map[string]AnnexMeta{}
	read := func(f *excelize.File, name string) error {
		defer f.Close()
		r, m, x, e := readDepartures(f, convert)
		if e != nil {
			return fmt.Errorf("%s: %w", name, e)
		}
		{
			if e := scanUserCodes(f, func(u, t, v string) { embedded = append(embedded, Departure{u, t, v}) }); e != nil {
				return e
			}
		}
		grouped := map[string][]Departure{}
		for _, d := range r {
			grouped[d[0]] = append(grouped[d[0]], d)
		}
		for u, rows := range grouped {
			if _, ok := metas[u]; ok {
				return fmt.Errorf("unidad repetida U%s en %s; evite mezclar anexos de la misma unidad", u, name)
			}
			um := m
			um.Unit = u
			if !convert && len(grouped) == 1 && poNumber(m.Unit) != "" && poNumber(m.Unit) != poNumber(u) {
				return fmt.Errorf("%s: unidad de cabecera %s incompatible con filas de U%s", name, m.Unit, u)
			}
			if convert {
				if len(grouped) != 1 || (m.Unit != "" && m.Unit != u) {
					return fmt.Errorf("unidad inconsistente: %s", name)
				}
			} else if len(grouped) > 1 {
				um = AnnexMeta{Unit: u}
				caps, e := f.GetRows("U" + u + "_Capacidades")
				if e != nil {
					return fmt.Errorf("U%s: faltan capacidades en %s", u, name)
				}
				um.Capacities = readCapacityTable(caps)
				for _, s := range f.GetSheetList() {
					if !strings.HasPrefix(s, "U"+u+"_") || s == "U"+u+"_Capacidades" {
						continue
					}
					um.Year, _ = f.GetCellValue(s, "D4")
					vig, _ := f.GetCellValue(s, "D5")
					p := strings.SplitN(vig, " al ", 2)
					if len(p) == 2 {
						um.From = p[0]
						um.To = p[1]
					}
					break
				}
			}
			if len(um.Capacities) == 0 {
				return fmt.Errorf("U%s: capacidades no encontradas en %s", u, name)
			}
			metas[u] = um
			meta = um
			log(fmt.Sprintf("U%s: %d salidas", u, len(rows)))
		}
		all = append(all, r...)
		log(fmt.Sprintf("%s: %d salidas, %d FS excluidos", name, len(r), x))
		return nil
	}

	if strings.EqualFold(filepath.Ext(input), ".zip") {
		e := manualArchive(input, func(entry *zip.File, name string) error {
			rd, e := entry.Open()
			if e != nil {
				return e
			}
			defer rd.Close()
			f, e := excelize.OpenReader(rd)
			if e != nil {
				return fmt.Errorf("%s: %w", name, e)
			}
			return read(f, name)
		})
		if e != nil {
			return e
		}
	} else {
		f, e := excelize.OpenFile(input)
		if e != nil {
			return e
		}
		if e = read(f, input); e != nil {
			return e
		}
	}
	if len(all) == 0 {
		return fmt.Errorf("sin anexos válidos")
	}
	if e := validateUserCodes(all, embedded, reference, recoverOfficialUsers, log); e != nil {
		return e
	}
	sort.SliceStable(all, func(i, j int) bool {
		a, b := all[i], all[j]
		for _, k := range []int{0, 1, 4, 3, 5, 8} {
			if a[k] != b[k] {
				return a[k] < b[k]
			}
		}
		return false
	})
	return saveDepartureOutputs(all, meta, metas, dest, true, output, overwrite, log, append(append([]string{input}, reference...), extraInputs...)...)
}
func saveDepartureOutputs(all []Departure, meta AnnexMeta, metas map[string]AnnexMeta, dest string, convert bool, output int, overwrite bool, log func(string), inputs ...string) error {
	logUnits(metas, log)
	reportDuplicates(all, log)
	type job struct {
		path  string
		rows  []Departure
		meta  AnnexMeta
		multi bool
	}
	var jobs []job
	if output != 1 {
		jobs = append(jobs, job{dest, all, meta, convert && len(metas) > 1})
	}
	if output != 0 {
		dir := dest
		if output == 2 {
			dir = strings.TrimSuffix(dest, filepath.Ext(dest)) + " - por unidad"
		}
		units := []string{}
		grouped := map[string][]Departure{}
		for u := range metas {
			units = append(units, u)
		}
		sort.Strings(units)
		for _, d := range all {
			grouped[d[0]] = append(grouped[d[0]], d)
		}
		for _, u := range units {
			m := metas[u]
			safe := func(s string) string {
				return strings.Map(func(r rune) rune {
					if r >= '0' && r <= '9' || r == '-' {
						return r
					}
					return -1
				}, s)
			}
			name := fmt.Sprintf("PO %s U%s - Anexo 8.xlsx", safe(m.Year), safe(u))
			jobs = append(jobs, job{filepath.Join(dir, name), grouped[u], m, false})
		}
	}
	staged := make([]stagedExport, 0, len(jobs))
	defer func() {
		for _, j := range staged {
			if j.stage != "" {
				os.Remove(j.stage)
			}
		}
	}()
	seen := map[string]bool{}
	for _, j := range jobs {
		p := strings.ToLower(filepath.Clean(j.path))
		if seen[p] {
			return fmt.Errorf("nombre de salida duplicado: %s", j.path)
		}
		seen[p] = true
		item, e := prepareExport(j.path, overwrite, inputs...)
		if e != nil {
			return e
		}
		staged = append(staged, item)
	}
	for i, j := range jobs {
		log(fmt.Sprintf("Archivo %d de %d. Generando %s", i+1, len(jobs), j.path))
		name, e := stageExport(j.path, func(p string) error {
			f := excelize.NewFile()
			defer f.Close()
			if j.multi {
				if e := writeMulti(f, j.rows, metas, log); e != nil {
					return e
				}
			} else {
				if e := writeDepartures(f, j.rows, j.meta, convert); e != nil {
					return e
				}
			}
			return saveChecked(f, p, "Salidas", j.rows, nil)
		})
		if e != nil {
			return fmt.Errorf("%s: %w", j.path, e)
		}
		staged[i].stage = name
	}
	if e := publishExports(staged); e != nil {
		return e
	}
	for _, j := range jobs {
		log("Guardado: " + j.path)
	}
	log(fmt.Sprintf("Total: %d salidas, %d archivos", len(all), len(jobs)))
	return nil
}

func writeDepartures(f *excelize.File, all []Departure, m AnnexMeta, convert bool) error {
	return writeDepartureSheets(f, all, m, convert, true, "", nil)
}
func writeDepartureSheets(f *excelize.File, all []Departure, m AnnexMeta, convert, summary bool, prefix string, log func(string)) error {
	var err error
	ck := func(e error) {
		if err == nil && e != nil {
			err = e
		}
	}
	put := func(s string, c, r int, v interface{}) {
		a, _ := excelize.CoordinatesToCellName(c, r)
		ck(f.SetCellValue(s, a, v))
	}
	style := func(bg string, bold bool, num int) int {
		id, e := f.NewStyle(&excelize.Style{Font: &excelize.Font{Family: "Arial", Size: 10, Bold: bold, Color: func() string {
			if bg == "C00000" {
				return "FFFFFF"
			}
			return "000000"
		}()}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{bg}}, Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"}, Border: []excelize.Border{{Type: "left", Color: "000000", Style: 1}, {Type: "right", Color: "000000", Style: 1}, {Type: "top", Color: "000000", Style: 1}, {Type: "bottom", Color: "000000", Style: 1}}, NumFmt: num})
		ck(e)
		return id
	}
	head := style("C00000", false, 0)
	body := style("FFFFFF", false, 0)
	green := style("92D050", false, 0)
	fmtTime := "hh:mm:ss"
	ts, e := f.NewStyle(&excelize.Style{CustomNumFmt: &fmtTime, Alignment: &excelize.Alignment{Horizontal: "center"}, Border: []excelize.Border{{Type: "left", Color: "000000", Style: 1}, {Type: "right", Color: "000000", Style: 1}, {Type: "top", Color: "000000", Style: 1}, {Type: "bottom", Color: "000000", Style: 1}}})
	ck(e)
	if summary {
		if len(all) > 1048569 {
			return fmt.Errorf("Salidas supera el límite de filas Excel")
		}
		if e := f.SetSheetName("Sheet1", "Salidas"); e != nil {
			return e
		}
		s := "Salidas"
		sw, e := f.NewStreamWriter(s)
		if e != nil {
			return e
		}
		if e = sw.SetColWidth(1, 9, 19); e != nil {
			return e
		}
		if e = sw.SetPanes(&excelize.Panes{Freeze: true, YSplit: 7, TopLeftCell: "A8", ActivePane: "bottomLeft"}); e != nil {
			return e
		}
		if e = sw.SetRow("A1", []interface{}{excelize.Cell{StyleID: head, Value: "ANEXO-PO N° 8: ITINERARIOS"}}); e != nil {
			return e
		}
		if convert {
			for i, v := range []string{m.Unit, m.Year, m.From, m.To} {
				if e = sw.SetRow(fmt.Sprintf("A%d", i+2), []interface{}{excelize.Cell{StyleID: head, Value: []string{"UNIDAD DE SERVICIO", "AÑO", "FECHA INICIO", "FECHA TÉRMINO"}[i]}, excelize.Cell{StyleID: head}, excelize.Cell{StyleID: head}, excelize.Cell{StyleID: func() int {
					if i == 2 {
						return green
					}
					return body
				}(), Value: v}}); e != nil {
					return e
				}
			}
		}
		headers := []interface{}{}
		for _, v := range []string{"Unidad", "Codigo TS", "Codigo Usuario", "Sentido", "Tipo Dia", "Hora Salida", "MH", "Periodo", "Tipo Bus"} {
			headers = append(headers, excelize.Cell{StyleID: head, Value: v})
		}
		if e = sw.SetRow("A7", headers); e != nil {
			return e
		}
		for i, d := range all {
			if e := checkStop(); e != nil {
				return e
			}
			values := make([]interface{}, departureColumns)
			for j, v := range d[:departureColumns] {
				values[j] = excelize.Cell{StyleID: body, Value: v}
			}
			t, e := time.Parse("15:04:05", d[5])
			if e != nil {
				return e
			}
			values[5] = excelize.Cell{StyleID: ts, Value: float64(t.Hour()*3600+t.Minute()*60+t.Second()) / 86400}
			if e = sw.SetRow(fmt.Sprintf("A%d", i+8), values); e != nil {
				return e
			}
		}
		if e = sw.Flush(); e != nil {
			return e
		}
		if e = writeInjectionPoints(f, all); e != nil {
			return e
		}
	}
	if !convert {
		return err
	}
	_, e = f.NewSheet(prefix + "Capacidades")
	ck(e)
	put(prefix+"Capacidades", 3, 1, "Tipo Bus")
	put(prefix+"Capacidades", 4, 1, "Capacidad")
	ck(f.SetCellStyle(prefix+"Capacidades", "C1", "D1", head))
	ck(f.SetColWidth(prefix+"Capacidades", "C", "D", 18))
	for i, c := range m.Capacities {
		put(prefix+"Capacidades", 3, i+2, c[0])
		n, e := strconv.Atoi(c[1])
		if e != nil {
			return e
		}
		put(prefix+"Capacidades", 4, i+2, n)
		ck(f.SetCellStyle(prefix+"Capacidades", fmt.Sprintf("C%d", i+2), fmt.Sprintf("D%d", i+2), body))
	}
	groups := map[string][]Departure{}
	var keys []string
	for _, d := range all {
		if _, ok := groups[d[1]]; !ok {
			keys = append(keys, d[1])
		}
		groups[d[1]] = append(groups[d[1]], d)
	}
	for _, key := range keys {
		if e := checkStop(); e != nil {
			return e
		}
		rows := groups[key]
		users := map[string]string{}
		for _, d := range rows {
			putUserCode(users, d[2])
		}
		user := ""
		if len(users) == 1 {
			for _, v := range users {
				user = v
			}
		}
		s := user
		if s == "" {
			s = "TS_" + key
		}
		s = prefix + s
		if idx, _ := f.GetSheetIndex(s); idx >= 0 {
			s = prefix + "TS_" + key
			if idx, _ := f.GetSheetIndex(s); idx >= 0 {
				return fmt.Errorf("nombre de hoja repetido %q para TS %s", s, key)
			}
		}
		if log != nil {
			log("Generando " + s)
		}
		_, e = f.NewSheet(s)
		if e != nil {
			return e
		}
		if e = writeService(f, s, rows, m, user, head, green, body, ts); e != nil {
			return e
		}
	}
	return err
}

func scanUserCodes(f *excelize.File, add func(string, string, string)) error {
	for _, s := range f.GetSheetList() {
		visible, e := f.GetSheetVisible(s)
		if e != nil {
			return e
		}
		if !visible {
			continue
		}
		if e := checkStop(); e != nil {
			return e
		}
		u, _ := f.GetCellValue(s, "D1")
		ts, _ := f.GetCellValue(s, "D2")
		usr, _ := f.GetCellValue(s, "D3")
		a1, _ := f.GetCellValue(s, "A1")
		a2, _ := f.GetCellValue(s, "A2")
		a3, _ := f.GetCellValue(s, "A3")
		if strings.Contains(headerKey(a1), "unidad") && strings.Contains(headerKey(a2), "ts") && strings.Contains(headerKey(a3), "usuario") {
			add(strings.TrimSpace(u), strings.TrimSpace(ts), strings.TrimSpace(usr))
		}
		if e := scanCodeRows(f, s, add); e != nil {
			return e
		}
	}
	return nil
}
func writeMulti(f *excelize.File, all []Departure, metas map[string]AnnexMeta, log func(string)) error {
	if e := writeDepartures(f, all, AnnexMeta{}, false); e != nil {
		return e
	}
	units := []string{}
	for u := range metas {
		units = append(units, u)
	}
	sort.Strings(units)
	grouped := map[string][]Departure{}
	for _, d := range all {
		grouped[d[0]] = append(grouped[d[0]], d)
	}
	for _, u := range units {
		log(fmt.Sprintf("Generando U%s: %d salidas", u, len(grouped[u])))
		if e := writeDepartureSheets(f, grouped[u], metas[u], true, false, "U"+u+"_", log); e != nil {
			return fmt.Errorf("U%s: %w", u, e)
		}
	}
	return nil
}
