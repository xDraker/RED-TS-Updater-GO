package main

import (
	"archive/zip"
	"fmt"
	"github.com/xuri/excelize/v2"
	"os"
	"strings"
)

func manualArchive(path string, visit func(*zip.File, string) error) error {
	dir, e := os.MkdirTemp("", "redts-manual-*")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	budget := poMaxBytes
	return poWalk(path, "", dir, 0, &budget, visit)
}

func validateUnit(name string, src *Source, rows []Row, seen map[string]bool) error {
	if len(rows) == 0 {
		return fmt.Errorf("%s: sin registros", name)
	}
	u := poNumber(rows[0][0])
	if u == "" {
		return fmt.Errorf("%s: unidad inválida %q", name, rows[0][0])
	}
	for _, part := range strings.Split(name, "/") {
		if v := poUnit(part); v != "" && v != u {
			return fmt.Errorf("%s: ruta U%s incompatible con filas U%s", name, v, u)
		}
	}
	if v := poNumber(src.Unit); v != "" && v != u {
		return fmt.Errorf("%s: unidad de cabecera U%s incompatible con U%s", name, v, u)
	}
	if seen[u] {
		return fmt.Errorf("Anexo 1 duplicado U%s en %s", u, name)
	}
	for i, r := range rows {
		if poNumber(r[0]) != u {
			return fmt.Errorf("%s: unidad de fila incompatible en registro %d (%s, esperaba U%s)", name, i+1, r[0], u)
		}
		rows[i][0] = u
	}
	seen[u] = true
	src.Unit = u
	src.File = name
	return nil
}

func hasValues(r []string, columns ...int) bool {
	for _, c := range columns {
		if val(r, c) != "" {
			return true
		}
	}
	return false
}

// Extra columns are outside our schema. Never detach notes or formulas from a service.
func protectTemplate(f *excelize.File, s string, rr [][]string, rows []Row) error {
	for i := 2; i < len(rr); i++ {
		if e := checkStop(); e != nil {
			return e
		}
		if len(rr[i]) <= 7 {
			continue
		}
		same := i-2 < len(rows)
		if same {
			for c, v := range rows[i-2][:5] {
				if val(rr[i], c) != v {
					same = false
					break
				}
			}
		}
		if !same {
			return fmt.Errorf("%s fila %d: datos fuera de A:G podrían cambiar de servicio. Use una copia sin columnas auxiliares", s, i+1)
		}
	}
	for name, marker := range map[string]string{"Cambios": "Tipo de cambio", "Control actualización": "CONTROL DE ACTUALIZACIÓN – RED-TS"} {
		if n, e := f.GetSheetIndex(name); e != nil {
			return e
		} else if n >= 0 {
			v, e := f.GetCellValue(name, "A1")
			if e != nil {
				return e
			}
			if v != marker {
				return fmt.Errorf("la hoja %q contiene datos ajenos al informe. Renómbrela en una copia", name)
			}
		}
	}
	return nil
}

// Inspect only the first 25 rows of each visible sheet before choosing the table.
func departureTable(f *excelize.File, convert bool) (string, int, error) {
	selected := ""
	header := 0
	for _, s := range f.GetSheetList() {
		if strings.EqualFold(s, injectionSheet) {
			continue
		}
		visible, e := f.GetSheetVisible(s)
		if e != nil {
			return "", 0, e
		}
		if !visible {
			continue
		}
		it, e := f.Rows(s)
		if e != nil {
			return "", 0, e
		}
		err := func() error {
			defer it.Close()
			for i := 1; i <= 25 && it.Next(); i++ {
				if e := checkStop(); e != nil {
					return e
				}
				r, e := it.Columns()
				if e != nil {
					return e
				}
				c := annexColumns(r)
				if c[3] < 0 || c[5] < 0 || c[4] < 0 {
					continue
				}
				if convert && (c[0] < 0 || c[1] < 0 || c[6] < 0) {
					continue
				}
				if !convert && headerKey(val(r, c[5])) != "horasalida" && headerKey(val(r, c[5])) != "horadesalida" {
					continue
				}
				for j, h := range r {
					for k, col := range annexColumns([]string{h}) {
						if col == 0 && c[k] != j {
							return fmt.Errorf("%s fila %d: encabezado duplicado %q", s, i, h)
						}
					}
				}
				if !convert {
					for k, pos := range []int{0, 1, 2, 3, 4, 5, 8} {
						if c[k] != pos {
							return fmt.Errorf("%s fila %d: columnas de Anexo 8 fuera de orden o incompletas. Revise Unidad, TS, Usuario, Sentido, Día, Hora y Tipo Bus", s, i)
						}
					}
					if headerKey(val(r, 6)) != "mh" || headerKey(val(r, 7)) != "periodo" {
						return fmt.Errorf("%s fila %d: se esperan MH y Periodo en G y H", s, i)
					}
				}
				if selected != "" {
					return fmt.Errorf("tabla de salidas ambigua en %q y %q, fila %d", selected, s, i)
				}
				selected = s
				header = i
			}
			return it.Error()
		}()
		if err != nil {
			return "", 0, err
		}
	}
	if selected == "" {
		return "", 0, fmt.Errorf("encabezado de Anexo no encontrado en hojas visibles")
	}
	return selected, header, nil
}

func reportDuplicates(rows []Departure, log func(string)) {
	// Input is sorted by service, direction, day, time and bus type.
	count := 0
	seen := map[[4]string]bool{}
	for i, d := range rows {
		if i > 0 {
			p := rows[i-1]
			if d[0] != p[0] || d[1] != p[1] || d[3] != p[3] || d[4] != p[4] || d[5] != p[5] || d[8] != p[8] {
				clear(seen)
			}
		}
		key := [4]string{d[2], d[6], d[7], d[9]}
		if seen[key] {
			count++
			if count <= 5 {
				log(fmt.Sprintf("Coincidencia U%s TS %s %s %s %s", d[0], d[1], d[3], d[4], d[5]))
			}
		}
		seen[key] = true
	}
	if count > 0 {
		log(fmt.Sprintf("ADVERTENCIA: %d salidas idénticas adicionales conservadas. Revise expediciones simultáneas.", count))
	}
}

func logUnits[T any](units map[string]T, log func(string)) {
	list := make([]string, 0, len(units))
	for u := range units {
		list = append(list, u)
	}
	sortPOUnits(list)
	if len(list) > 0 {
		log("Unidades procesadas: U" + strings.Join(list, ", U"))
	}
}

func scanCodeRows(f *excelize.File, s string, add func(string, string, string)) error {
	it, e := f.Rows(s)
	if e != nil {
		return e
	}
	defer it.Close()
	found := false
	status := -1
	var c [8]int
	for i := 0; it.Next(); i++ {
		if e = checkStop(); e != nil {
			return e
		}
		if !found && i >= 25 {
			break
		}
		r, e := it.Columns(excelize.Options{RawCellValue: true})
		if e != nil {
			return e
		}
		if !found {
			c = annexColumns(r)
			if c[0] < 0 || c[1] < 0 || c[2] < 0 {
				continue
			}
			for j, h := range r {
				if headerKey(h) == "estadodelservicio" {
					status = j
					break
				}
			}
			found = true
			continue
		}
		if !strings.EqualFold(val(r, status), "Eliminado") {
			add(val(r, c[0]), val(r, c[1]), val(r, c[2]))
		}
	}
	return it.Error()
}
