package main

import (
	"fmt"
	"github.com/xuri/excelize/v2"
	"strings"
)

var annex4Names = [8]string{"Unidad", "Código TS", "Código Usuario", "Sentido", "Tipo Día", "Hora Inicio", "Tipo Bus", "Punto Inicio"}
var annex4Required = []int{0, 1, 3, 4, 5, 6}

func annex4Header(r []string) ([8]int, bool, error) {
	cols := [8]int{-1, -1, -1, -1, -1, -1, -1, -1}
	var duplicate []string
	for i, h := range r {
		for k, v := range annexColumns([]string{h}) {
			if v != 0 {
				continue
			}
			if cols[k] >= 0 {
				duplicate = append(duplicate, annex4Names[k])
			} else {
				cols[k] = i
			}
		}
	}
	n := 0
	var missing []string
	for _, k := range annex4Required {
		if cols[k] < 0 {
			missing = append(missing, annex4Names[k])
		} else {
			n++
		}
	}
	// A network-arcs sheet may include unit, TS, direction and day.
	// It is not a departure table unless it also identifies time or bus type.
	if n < 4 || (cols[5] < 0 && cols[6] < 0) {
		return cols, false, nil
	}
	if len(duplicate) > 0 {
		return cols, true, fmt.Errorf("encabezado duplicado de Anexo 4: %s", strings.Join(duplicate, ", "))
	}
	if len(missing) > 0 {
		return cols, true, fmt.Errorf("encabezado incompleto de Anexo 4: falta %s", strings.Join(missing, ", "))
	}
	return cols, true, nil
}

type annex4Table struct {
	sheet   string
	row     int
	columns [8]int
}

func findAnnex4Table(f *excelize.File) (annex4Table, error) {
	var found annex4Table
	for _, s := range f.GetSheetList() {
		if e := checkStop(); e != nil {
			return found, e
		}
		if s == injectionSheet {
			continue
		}
		visible, e := f.GetSheetVisible(s)
		if e != nil {
			return found, e
		}
		if !visible {
			continue
		}
		rr, e := f.Rows(s)
		if e != nil {
			return found, e
		}
		e = func() error {
			defer rr.Close()
			for i := 0; i < 25 && rr.Next(); i++ {
				if e := checkStop(); e != nil {
					return e
				}
				r, e := rr.Columns(excelize.Options{RawCellValue: true})
				if e != nil {
					return e
				}
				cols, match, e := annex4Header(r)
				if !match {
					continue
				}
				if e != nil {
					return fmt.Errorf("hoja %q fila %d: %w", s, i+1, e)
				}
				if found.sheet != "" {
					return fmt.Errorf("encabezado de Anexo 4 ambiguo: hoja %q fila %d y hoja %q fila %d", found.sheet, found.row+1, s, i+1)
				}
				found = annex4Table{s, i, cols}
			}
			return rr.Error()
		}()
		if e != nil {
			return found, e
		}
	}
	if found.sheet == "" {
		return found, fmt.Errorf("encabezado de Anexo 4 no encontrado en hojas visibles")
	}
	return found, nil
}
