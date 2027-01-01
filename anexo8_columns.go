package main

import (
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"
)

var annex8FieldNames = [departureColumns]string{
	"Unidad", "Código TS", "Código Usuario", "Sentido", "Tipo Día",
	"Hora Salida", "MH", "Periodo", "Tipo Bus",
}

// Use the same aliases as the Anexo 4/reference readers, translating only
// their index for Tipo Bus. MH and Periodo belong to the original Anexo 8.
func annex8Field(header string) int {
	switch headerKey(header) {
	case "mh", "mediahora":
		return 6
	case "periodo", "periodohorario":
		return 7
	}
	for k, c := range annexColumns([]string{header}) {
		if c == 0 {
			if k == 6 {
				return 8
			}
			if k == 7 {
				return -1 // Punto de inicio is separate metadata.
			}
			return k
		}
	}
	return -1
}

// Match a departure table rather than a capacity sheet or a mapping-only
// reference. Once identified, require every original Anexo 8 field uniquely.
func annex8Header(row []string) ([departureColumns]int, bool, error) {
	columns := [departureColumns]int{-1, -1, -1, -1, -1, -1, -1, -1, -1}
	count := 0
	var duplicate []string
	for i, cell := range row {
		if headerKey(cell) == "filasalidas" {
			return columns, false, nil // Inyectados auxiliary table
		}
		k := annex8Field(cell)
		if k < 0 {
			continue
		}
		if columns[k] >= 0 {
			duplicate = append(duplicate, annex8FieldNames[k])
			continue
		}
		columns[k] = i
		count++
	}
	match := count >= 6 && (columns[3] >= 0 || columns[5] >= 0)
	if !match {
		return columns, false, nil
	}
	if len(duplicate) > 0 {
		return columns, true, fmt.Errorf("encabezado duplicado de Anexo 8: %s", strings.Join(duplicate, ", "))
	}
	var missing []string
	for k, i := range columns {
		if i < 0 {
			missing = append(missing, annex8FieldNames[k])
		}
	}
	if len(missing) > 0 {
		return columns, true, fmt.Errorf("encabezado incompleto de Anexo 8: falta %s", strings.Join(missing, ", "))
	}
	return columns, true, nil
}

type annex8Table struct {
	sheet   string
	row     int // zero-based
	columns [departureColumns]int
}

// Search only the bounded header area. Streaming prevents materializing every
// worksheet in a large already-consolidated workbook simply to find a header.
func findAnnex8Table(f *excelize.File) (annex8Table, error) {
	var found annex8Table
	for _, sheet := range f.GetSheetList() {
		if err := checkStop(); err != nil {
			return found, err
		}
		if sheet == injectionSheet {
			continue
		}
		visible, err := f.GetSheetVisible(sheet)
		if err != nil {
			return found, err
		}
		if !visible {
			continue
		}
		rows, err := f.Rows(sheet)
		if err != nil {
			return found, err
		}
		err = func() error {
			defer rows.Close()
			for h := 0; h < 25 && rows.Next(); h++ {
				if err := checkStop(); err != nil {
					return err
				}
				row, err := rows.Columns(excelize.Options{RawCellValue: true})
				if err != nil {
					return err
				}
				columns, match, err := annex8Header(row)
				if !match {
					continue
				}
				if err != nil {
					return fmt.Errorf("hoja %q, fila %d: %w", sheet, h+1, err)
				}
				if found.sheet != "" {
					return fmt.Errorf("encabezado de Anexo 8 ambiguo: hoja %q fila %d y hoja %q fila %d", found.sheet, found.row+1, sheet, h+1)
				}
				found = annex8Table{sheet: sheet, row: h, columns: columns}
			}
			return rows.Error()
		}()
		if err != nil {
			return found, err
		}
	}
	if found.sheet == "" {
		return found, fmt.Errorf("encabezado de Anexo 8 no encontrado; se requiere hoja tabular con las columnas identificadas")
	}
	return found, nil
}
