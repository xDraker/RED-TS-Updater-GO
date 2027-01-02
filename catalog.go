package main

import (
	"archive/zip"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/xuri/excelize/v2"
)

const catalogSheet = "Catalogo sentidos"
const catalogFile = "Catalogo servicios-sentidos.xlsx"
const catalogVersion = "1"

var catalogHeaders = []string{"Unidad", "Código TS", "Código Usuario", "Sentido", "Nombre Servicio", "Inicio Sentido", "Vigencia Desde", "Vigencia Hasta", "Fuente", "Tipo Trazado", "Estado", "Detalle", "Versión Catálogo"}
var catalogCode = regexp.MustCompile("^[A-Z0-9]+$")

type catalogIdentity struct{ unit, ts, user string }
type catalogKey struct {
	catalogIdentity
	direction string
}
type catalogRow [13]string
type catalogEvidence struct {
	names, origins       map[string]string
	habitual, incomplete bool
}
type catalogFicha struct {
	name, ida, ret, from, to string
}

func catalogText(s string) string { return strings.ToUpper(strings.Join(strings.Fields(s), " ")) }
func catalogMissing(s string) bool {
	switch catalogText(s) {
	case "", "-", "--", "—", "N/A", "NO APLICA":
		return true
	}
	return false
}
func catalogID(unit, ts, user string) (catalogIdentity, error) {
	id := catalogIdentity{poNumber(unit), strings.ToUpper(strings.TrimSpace(ts)), strings.ToUpper(strings.TrimSpace(user))}
	if id.unit == "" || !catalogCode.MatchString(id.ts) || !catalogCode.MatchString(id.user) {
		return id, fmt.Errorf("identidad Unidad/TS/Usuario inválida")
	}
	return id, nil
}
func catalogDirection(s string) (string, error) {
	switch catalogText(s) {
	case "IDA":
		return "Ida", nil
	case "RET", "RETORNO", "REGRESO":
		return "Retorno", nil
	}
	return "", fmt.Errorf("sentido no reconocido")
}
func catalogDate(f *excelize.File, s string, row int, col string, label ...string) (string, error) {
	l, e := f.GetCellValue(s, fmt.Sprintf("A%d", row))
	if e != nil {
		return "", e
	}
	ok := false
	for _, v := range label {
		if headerKey(l) == v {
			ok = true
		}
	}
	if !ok {
		return "", nil
	}
	axis := fmt.Sprintf("%s%d", col, row)
	// Only literal published data, never a formula or external-link cache.
	formula, e := f.GetCellFormula(s, axis)
	if e != nil {
		return "", e
	}
	if formula != "" {
		return "", nil
	}
	d, has, e := publishedDate(f, s, axis)
	if e != nil {
		return "", e
	}
	if !has {
		return "", nil
	}
	return d.Format("2006-01-02"), nil
}
func catalogDates(f *excelize.File, s, col string) (string, string, error) {
	from, e := catalogDate(f, s, 4, col, "fechainicio", "fechadeinicio", "vigenciadesde")
	if e != nil {
		return "", "", e
	}
	to, e := catalogDate(f, s, 5, col, "fechatermino", "fechadetermino", "fechafin", "vigenciahasta")
	if e != nil {
		return "", "", e
	}
	if from != "" && to != "" && to < from {
		return "", "", fmt.Errorf("vigencia invertida")
	}
	return from, to, nil
}
func catalogFichas(f *excelize.File, unit string) (map[catalogIdentity][]catalogFicha, error) {
	out := map[catalogIdentity][]catalogFicha{}
	for _, s := range f.GetSheetList() {
		if e := checkStop(); e != nil {
			return nil, e
		}
		if strings.EqualFold(strings.TrimSpace(s), "Trazados") {
			continue
		}
		labels := []string{"unidad", "codigousuario", "codigots", "nombredelservicio", "iniciodelserviciodeida", "iniciodelservicioderegreso"}
		vals := make([]string, 6)
		matched := true
		for i, label := range labels {
			row := i + 6
			str, e := f.GetCellValue(s, fmt.Sprintf("A%d", row))
			if e != nil {
				return nil, e
			}
			h := headerKey(str)
			if (i == 0 && !strings.HasPrefix(h, label)) || (i > 0 && h != label) {
				matched = false
				break
			}
			axis := fmt.Sprintf("C%d", row)
			formula, e := f.GetCellFormula(s, axis)
			if e != nil {
				return nil, e
			}
			if formula != "" {
				matched = false
				break
			}
			vals[i], e = f.GetCellValue(s, axis)
			if e != nil {
				return nil, e
			}
			vals[i] = strings.TrimSpace(vals[i])
		}
		if !matched {
			continue
		}
		id, e := catalogID(vals[0], vals[2], vals[1])
		if e != nil {
			return nil, fmt.Errorf("ficha con identidad inválida")
		}
		if id.unit != unit {
			return nil, fmt.Errorf("unidad de ficha incompatible con Anexo 2")
		}
		from, to, e := catalogDates(f, s, "C")
		if e != nil {
			return nil, e
		}
		out[id] = append(out[id], catalogFicha{vals[3], vals[4], vals[5], from, to})
	}
	return out, nil
}
func catalogColumns(row []string) ([7]int, bool, error) {
	keys := []string{"unidad", "codigots", "codigousuario", "sentido", "nombreservicio", "iniciosentido", "tipotrazado"}
	cols := [7]int{-1, -1, -1, -1, -1, -1, -1}
	duplicates := false
	for i, v := range row {
		for j, k := range keys {
			if headerKey(v) == k {
				if cols[j] >= 0 {
					duplicates = true
				}
				cols[j] = i
			}
		}
	}
	if cols[0] < 0 || cols[1] < 0 || cols[2] < 0 || cols[3] < 0 {
		return cols, false, nil
	}
	if duplicates {
		return cols, true, fmt.Errorf("encabezado Anexo 2 duplicado")
	}
	for _, i := range cols {
		if i < 0 {
			return cols, true, fmt.Errorf("encabezado Anexo 2 incompleto")
		}
	}
	return cols, true, nil
}
func readCatalog(f *excelize.File, unit, source string) ([]catalogRow, error) {
	sheet := ""
	for _, s := range f.GetSheetList() {
		if strings.EqualFold(strings.TrimSpace(s), "Trazados") {
			if sheet != "" {
				return nil, fmt.Errorf("Trazados ambiguo")
			}
			sheet = s
		}
	}
	if sheet == "" {
		return nil, fmt.Errorf("falta hoja Trazados")
	}
	rows, e := workbookRows(f, sheet)
	if e != nil {
		return nil, e
	}
	at := -1
	var cols [7]int
	for i, r := range rows {
		if i >= 24 {
			break
		}
		c, found, e := catalogColumns(r)
		if e != nil {
			return nil, e
		}
		if found {
			if at >= 0 {
				return nil, fmt.Errorf("encabezado Trazados ambiguo")
			}
			at = i
			cols = c
		}
	}
	if at < 0 {
		return nil, fmt.Errorf("encabezado Trazados no encontrado")
	}
	from, to, e := catalogDates(f, sheet, "D")
	if e != nil {
		return nil, e
	}
	meta, e := f.GetCellValue(sheet, "D2")
	if e != nil {
		return nil, e
	}
	if meta != "" && poNumber(meta) != unit {
		return nil, fmt.Errorf("unidad de metadatos incompatible con Anexo 2")
	}
	fichas, e := catalogFichas(f, unit)
	if e != nil {
		return nil, e
	}
	evidence := map[catalogKey]*catalogEvidence{}
	users := map[[2]string]map[string]bool{}
	for _, r := range rows[at+1:] {
		if e := checkStop(); e != nil {
			return nil, e
		}
		empty := true
		for _, c := range cols {
			if val(r, c) != "" {
				empty = false
			}
		}
		if empty {
			continue
		}
		id, e := catalogID(val(r, cols[0]), val(r, cols[1]), val(r, cols[2]))
		if e != nil {
			return nil, e
		}
		if id.unit != unit {
			return nil, fmt.Errorf("unidad de fila incompatible con Anexo 2")
		}
		dir, e := catalogDirection(val(r, cols[3]))
		if e != nil {
			return nil, e
		}
		key := catalogKey{id, dir}
		ev := evidence[key]
		if ev == nil {
			ev = &catalogEvidence{names: map[string]string{}, origins: map[string]string{}}
			evidence[key] = ev
		}
		tsKey := [2]string{id.unit, id.ts}
		if users[tsKey] == nil {
			users[tsKey] = map[string]bool{}
		}
		users[tsKey][id.user] = true
		typ := catalogText(val(r, cols[6]))
		if typ != "HABITUAL" {
			continue
		}
		ev.habitual = true
		name, origin := val(r, cols[4]), val(r, cols[5])
		if catalogMissing(name) || catalogMissing(origin) {
			ev.incomplete = true
			continue
		}
		ev.names[catalogText(name)] = name
		ev.origins[catalogText(origin)] = origin
	}
	if len(evidence) == 0 {
		return nil, fmt.Errorf("sin servicios-sentidos en Anexo 2")
	}
	result := make([]catalogRow, 0, len(evidence))
	for key, ev := range evidence {
		r := catalogRow{key.unit, key.ts, key.user, key.direction, "", "", from, to, source, "", "SIN CONFIRMAR", "", catalogVersion}
		conflict := func(detail string) { r[10] = "CONFLICTO"; r[11] = detail; r[4] = ""; r[5] = "" }
		if !ev.habitual {
			r[11] = "No existe trazado HABITUAL publicado"
		} else {
			r[9] = "HABITUAL"
			switch {
			case len(users[[2]string{key.unit, key.ts}]) != 1:
				conflict("Unidad/TS aparece con más de un Código Usuario")
			case len(ev.names) > 1 || len(ev.origins) > 1:
				conflict("Nombre o inicio de sentido HABITUAL contradictorio")
			case ev.incomplete || len(ev.names) != 1 || len(ev.origins) != 1:
				r[11] = "Nombre o inicio de sentido incompleto"
			case len(fichas[key.catalogIdentity]) > 1:
				conflict("Más de una ficha con la identidad exacta")
			case len(fichas[key.catalogIdentity]) == 0:
				r[11] = "No existe ficha individual inequívoca"
			default:
				ficha := fichas[key.catalogIdentity][0]
				terminal := ficha.ida
				if key.direction == "Retorno" {
					terminal = ficha.ret
				}
				if (from != "" && ficha.from != "" && from != ficha.from) || (to != "" && ficha.to != "" && to != ficha.to) {
					conflict("Vigencia contradictoria entre Trazados y ficha")
				} else {
					if r[6] == "" && from == "" && to == "" {
						r[6], r[7] = ficha.from, ficha.to
					}
					if _, ok := ev.origins[catalogText(terminal)]; !ok || catalogMissing(terminal) {
						if catalogMissing(terminal) {
							r[11] = "Cabezal no informado en ficha"
						} else {
							conflict("Inicio Sentido no coincide con ficha")
						}
					} else if _, ok := ev.names[catalogText(ficha.name)]; !ok || catalogMissing(ficha.name) {
						conflict("Nombre Servicio no coincide con ficha")
					} else if r[6] == "" || r[7] == "" || r[7] < r[6] || ficha.from == "" || ficha.to == "" {
						r[11] = "Vigencia documental incompleta"
					} else {
						for _, v := range ev.names {
							r[4] = v
						}
						for _, v := range ev.origins {
							r[5] = v
						}
						r[10] = "CONFIRMADO"
						r[11] = "Trazado HABITUAL y ficha coinciden; verificar fecha consultada"
						if key.direction == "Ida" && catalogMissing(ficha.ret) && evidence[catalogKey{key.catalogIdentity, "Retorno"}] == nil {
							r[11] = "Sólo Ida publicada en Anexo 2 y ficha sin regreso; no acredita circularidad"
						}
					}
				}
			}
		}
		result = append(result, r)
	}
	sort.Slice(result, func(i, j int) bool {
		for k := 0; k < 4; k++ {
			if result[i][k] != result[j][k] {
				return result[i][k] < result[j][k]
			}
		}
		return false
	})
	return result, nil
}
func writeCatalog(dest string, rows []catalogRow, overwrite bool, inputs ...string) error {
	return writeExport(dest, overwrite, func(p string) error {
		f := excelize.NewFile()
		defer f.Close()
		if e := f.SetSheetName("Sheet1", catalogSheet); e != nil {
			return e
		}
		if e := f.SetSheetRow(catalogSheet, "A1", &catalogHeaders); e != nil {
			return e
		}
		for i, r := range rows {
			if e := checkStop(); e != nil {
				return e
			}
			values := r[:]
			if e := f.SetSheetRow(catalogSheet, fmt.Sprintf("A%d", i+2), &values); e != nil {
				return e
			}
		}
		return saveCheckedWorkbook(f, p, func(reopened *excelize.File) error {
			actual, e := workbookRows(reopened, catalogSheet)
			if e != nil {
				return e
			}
			if len(actual) != len(rows)+1 {
				return fmt.Errorf("cantidad de filas del catálogo cambió")
			}
			for i, want := range append([]catalogRow{catalogRow(catalogHeaders)}, rows...) {
				for j, v := range want {
					if val(actual[i], j) != v {
						return fmt.Errorf("catálogo reabierto difiere: fila %d columna %d", i+1, j+1)
					}
				}
			}
			return nil
		})
	}, inputs...)
}
func processCatalogInput(input poInput, dest, dir string, overwrite bool, log func(string)) error {
	var rows []catalogRow
	present, seen := map[string]bool{}, map[string]bool{}
	budget := poMaxBytes
	e := poWalk(input.archive, "", dir, 0, &budget, func(z *zip.File, name string) error {
		if u := poUnit(name); u != "" {
			seen[u] = true
		}
		if poAnnex(name) != 2 {
			return nil
		}
		u, e := annexOnePathUnit(name)
		if e != nil {
			return e
		}
		if u == "" {
			return fmt.Errorf("Anexo 2 sin unidad identificada")
		}
		if present[u] {
			return fmt.Errorf("Anexo 2 duplicado U%s", u)
		}
		rd, e := z.Open()
		if e != nil {
			return e
		}
		f, e := openWorkbookReader(rd)
		rd.Close()
		if e != nil {
			return e
		}
		defer f.Close()
		part, e := readCatalog(f, u, poTraceOrigin(input)+" | "+traceFilename(name))
		if e != nil {
			return fmt.Errorf("U%s: %w", u, e)
		}
		present[u] = true
		rows = append(rows, part...)
		log(fmt.Sprintf("U%s: %d registros catálogo", u, len(part)))
		return nil
	}, input.observeDeclaredUnit(seen))
	if e != nil {
		return e
	}
	if e = checkPOCoverage(input.expected, seen, present, func(string) int { return 2 }, func(string) bool { return true }); e != nil {
		return e
	}
	if len(rows) == 0 {
		return fmt.Errorf("sin Anexos 2")
	}
	sort.Slice(rows, func(i, j int) bool {
		for k := 0; k < 4; k++ {
			if rows[i][k] != rows[j][k] {
				return rows[i][k] < rows[j][k]
			}
		}
		return false
	})
	counts := map[string]int{}
	for _, r := range rows {
		counts[r[10]]++
	}
	log(fmt.Sprintf("Catálogo: %d confirmados, %d conflictos, %d sin confirmar. Vigencia documental; compruebe fecha de trabajo.", counts["CONFIRMADO"], counts["CONFLICTO"], counts["SIN CONFIRMAR"]))
	return writeCatalog(dest, rows, overwrite, input.archive)
}
