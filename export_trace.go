package main

import (
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

const departureTraceSheet = "Control itinerarios"

type traceSource struct {
	unit, archive, member, annex, from, to, validity string
	departures, fs, recovered                        int
}
type departureTrace struct {
	mode, coverage string
	expected       []string
	references     []string
	sources        map[string]traceSource
	omitted        []traceSource
}

// Report local filenames rather than full paths containing user names or
// machine/network details. Relative ZIP member paths are retained separately.
func traceFilename(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "No informado"
	}
	return path.Base(strings.ReplaceAll(name, "\\", "/"))
}

func poTraceOrigin(input poInput) string {
	if input.source != "" {
		return input.source
	}
	return traceFilename(input.archive)
}

func traceUnitList(units []string) string {
	if len(units) == 0 {
		return "No declaradas"
	}
	return "U" + strings.Join(units, ", U")
}

func traceReferenceNames(refs []string) []string {
	out := []string{}
	for _, ref := range refs {
		if strings.TrimSpace(ref) != "" {
			out = append(out, traceFilename(ref))
		}
	}
	return out
}
func traceRecovered(rows []Departure) map[string]int {
	n := map[string]int{}
	for _, d := range rows {
		if d[2] == "" {
			n[d[0]]++
		}
	}
	return n
}

// Only counts recovered rows after validateUserCodes has succeeded; a blank
// that cannot be resolved already stops the export.
func (t *departureTrace) setRecovered(n map[string]int) {
	for u, c := range n {
		if s, ok := t.sources[u]; ok {
			s.recovered = c
			t.sources[u] = s
		}
	}
}

func newTraceSource(unit, archive, member, annex string, m AnnexMeta, count, fs int) traceSource {
	validity := m.validityNotice
	if validity == "" {
		validity = "Vigencia no confirmada en los metadatos del origen"
	}
	return traceSource{unit: unit, archive: archive, member: member, annex: annex, from: m.From, to: m.To, validity: validity, departures: count, fs: fs}
}

func departureTraceRows(trace departureTrace, rows []Departure, scope string) [][]string {
	units := []string{}
	counts := map[string]int{}
	for _, d := range rows {
		if counts[d[0]] == 0 {
			units = append(units, d[0])
		}
		counts[d[0]]++
	}
	sortPOUnits(units)
	totalFS, recovered := 0, 0
	for _, u := range units {
		totalFS += trace.sources[u].fs
		recovered += trace.sources[u].recovered
	}
	result := [][]string{
		{"CONTROL DE ITINERARIOS – RED-TS"},
		{"Modalidad", trace.mode}, {"Alcance de este archivo", scope}, {"Cobertura del proceso", trace.coverage},
		{"Nómina esperada del proceso", traceUnitList(trace.expected)}, {"Unidades de este archivo", traceUnitList(units)},
		{"Salidas exportadas", strconv.Itoa(len(rows))}, {"Filas FS excluidas de las fuentes de estas unidades", strconv.Itoa(totalFS)},
		{"Códigos Usuario recuperados en salidas de estas unidades", strconv.Itoa(recovered)},
		{"Advertencia", "Vigencia documental; no certifica operación actual ni horarios reales."},
		{"Referencias aportadas (no acredita uso individual)", strings.Join(trace.references, ", ")},
		{"Unidad", "Anexo de origen", "Desde (original)", "Hasta (original)", "Salidas exportadas", "FS excluidas", "Códigos recuperados", "Archivo de origen", "Ruta dentro del ZIP", "Estado de vigencia"},
	}
	for _, u := range units {
		s, ok := trace.sources[u]
		if !ok {
			s = traceSource{unit: u, archive: "No informado", annex: "No informado", validity: "Vigencia no confirmada"}
		}
		result = append(result, []string{u, s.annex, s.from, s.to, strconv.Itoa(counts[u]), strconv.Itoa(s.fs), strconv.Itoa(s.recovered), s.archive, s.member, s.validity})
	}
	if len(trace.omitted) > 0 {
		result = append(result, []string{}, []string{"Anexos no utilizados (no aplicables en la selección documentada)"}, []string{"Unidad", "Anexo de origen", "Archivo de origen", "Ruta dentro del ZIP", "Motivo"})
		for _, s := range trace.omitted {
			if scope != "Consolidado" && counts[s.unit] == 0 {
				continue
			}
			result = append(result, []string{s.unit, s.annex, s.archive, s.member, "Anexo no aplicable según regla U2–U5 / demás unidades"})
		}
	}
	return result
}

func writeDepartureTrace(f *excelize.File, report [][]string) error {
	if _, e := f.NewSheet(departureTraceSheet); e != nil {
		return e
	}
	for i, r := range report {
		if e := checkStop(); e != nil {
			return e
		}
		if len(r) == 0 {
			continue
		}
		if e := f.SetSheetRow(departureTraceSheet, fmt.Sprintf("A%d", i+1), &r); e != nil {
			return e
		}
	}
	header, e := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Color: "FFFFFF"}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"4472C4"}}})
	if e != nil {
		return e
	}
	for _, cell := range []string{"A1", "A12:J12"} {
		a, b, _ := strings.Cut(cell, ":")
		if b == "" {
			b = a
		}
		if e = f.SetCellStyle(departureTraceSheet, a, b, header); e != nil {
			return e
		}
	}
	for i, w := range []float64{52, 45, 19, 19, 21, 17, 22, 46, 64, 72} {
		col, _ := excelize.ColumnNumberToName(i + 1)
		if e = f.SetColWidth(departureTraceSheet, col, col, w); e != nil {
			return e
		}
	}
	return nil
}

func validateDepartureTrace(f *excelize.File, want [][]string) error {
	rr, e := workbookRows(f,departureTraceSheet, excelize.Options{RawCellValue: true})
	if e != nil {
		return e
	}
	if len(rr) != len(want) {
		return fmt.Errorf("cantidad de filas de Control itinerarios no coincide")
	}
	for i, row := range want {
		if e := checkStop(); e != nil {
			return e
		}
		if len(rr[i]) > len(row) {
			return fmt.Errorf("fila %d de Control itinerarios contiene columnas adicionales", i+1)
		}
		for j, v := range row {
			if val(rr[i], j) != strings.TrimSpace(string([]rune(v))) {
				return fmt.Errorf("fila %d columna %d de Control itinerarios no coincide", i+1, j+1)
			}
		}
	}
	return nil
}

type anexo1Trace struct{ origin, base, coverage string }

func traceAnexo1Cells(trace anexo1Trace, old, rows []Row, sources []Source) map[string]string {
	result := map[string]string{
		"A8": "ZIP de origen", "B8": trace.origin, "A9": "Cobertura", "B9": trace.coverage,
		"A16": "Excel base", "B16": trace.base, "A17": "Las fechas documentales no acreditan vigencia actual.",
	}
	units := []string{}
	before, after, received := map[string]int{}, map[string]int{}, map[string]int{}
	add := func(u string) {
		if _, ok := after[u]; !ok {
			after[u] = 0
			units = append(units, u)
		}
	}
	for _, r := range old {
		u := poNumber(r[0])
		add(u)
		before[u]++
	}
	for _, r := range rows {
		u := poNumber(r[0])
		add(u)
		after[u]++
	}
	for _, s := range sources {
		u := poNumber(s.Unit)
		add(u)
		received[u] = s.Count
	}
	sortPOUnits(units)
	start := 22 + len(sources)
	for j, v := range []string{"Unidad", "Registros anteriores", "Registros del nuevo Anexo 1", "Registros exportados", "Procedencia"} {
		cell, _ := excelize.CoordinatesToCellName(j+1, start)
		result[cell] = v
	}
	for i, u := range units {
		origin := "Conservado desde Excel base; vigencia no confirmada"
		if _, ok := received[u]; ok {
			origin = "Nuevo Anexo 1"
		}
		vals := []string{u, strconv.Itoa(before[u]), strconv.Itoa(received[u]), strconv.Itoa(after[u]), origin}
		for j, v := range vals {
			cell, _ := excelize.CoordinatesToCellName(j+1, start+i+1)
			result[cell] = v
		}
	}
	return result
}

func annotateAnexo1(f *excelize.File, values map[string]string) error {
	for axis, value := range values {
		if e := checkStop(); e != nil {
			return e
		}
		if e := f.SetCellValue("Control actualización", axis, value); e != nil {
			return e
		}
	}
	return f.SetColWidth("Control actualización", "F", "F", 65)
}

func validateAnexo1Trace(f *excelize.File, values map[string]string) error {
	for axis, want := range values {
		if e := checkStop(); e != nil {
			return e
		}
		got, e := f.GetCellValue("Control actualización", axis)
		if e != nil {
			return e
		}
		if strings.TrimSpace(got) != strings.TrimSpace(string([]rune(want))) {
			return fmt.Errorf("Control actualización %s no coincide con la trazabilidad", axis)
		}
	}
	return nil
}
