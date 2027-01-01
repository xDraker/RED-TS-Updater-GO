package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

func auxIdentity(r Row) string {
	if u := poNumber(r[0]); u != "" {
		r[0] = u
	}
	return r.key()
}

type auxCell struct {
	col, row, style int
	value           string
	kind            excelize.CellType
	rich            []excelize.RichTextRun
}

// Reassociate row-specific auxiliary values before rewriting the operational
// table. Only identical operational identities are safe, not row positions
// or a proposed transfer to another unit. Complex references must not be
// silently shifted; the caller leaves the existing output intact on error.
func preserveAuxiliary(f *excelize.File, s string, old, rows []Row) error {
	rr, e := workbookRows(f,s, excelize.Options{RawCellValue: true})
	if e != nil {
		return e
	}
	width := 7
	for _, r := range rr {
		if len(r) > width {
			width = len(r)
		}
	}
	// Excel may include style-only cells or blank linked cells in the used
	// range even when GetRows omits those trailing cells.
	dimension, e := f.GetSheetDimension(s)
	if e != nil {
		return e
	}
	if dimension != "" {
		parts := strings.Split(dimension, ":")
		col, _, err := excelize.CellNameToCoordinates(parts[len(parts)-1])
		if err != nil {
			return err
		}
		if col > width {
			width = col
		}
	}
	comments, e := f.GetComments(s)
	if e != nil {
		return e
	}
	for _, c := range comments {
		col, _, e := excelize.CellNameToCoordinates(c.Cell)
		if e != nil {
			return e
		}
		if col > width {
			width = col
		}
	}
	if width <= 7 {
		return nil
	}
	previous := map[int]string{}
	positions := map[string]int{}
	i := 0
	for j := 2; j < len(rr); j++ {
		if val(rr[j], 0) == "" {
			continue
		}
		if i >= len(old) {
			return fmt.Errorf("tabla base incoherente al vincular columnas auxiliares")
		}
		key := auxIdentity(old[i])
		i++
		if _, exists := positions[key]; exists {
			return fmt.Errorf("identidad auxiliar ambigua en hoja %q fila %d", s, j+1)
		}
		previous[j+1] = key
		positions[key] = j + 1
	}
	if i != len(old) {
		return fmt.Errorf("tabla base incoherente al vincular columnas auxiliares")
	}
	next := map[string]int{}
	nextAt := map[int]string{}
	for j, r := range rows {
		key := auxIdentity(r)
		if _, exists := next[key]; exists {
			return fmt.Errorf("identidad auxiliar ambigua en salida: %v", r[:5])
		}
		next[key] = j + 3
		nextAt[j+3] = key
	}
	reordered := false
	for row, key := range previous {
		if next[key] != row {
			reordered = true
			break
		}
	}
	changed := reordered
	for row, key := range nextAt {
		if previous[row] != key {
			changed = true
			break
		}
	}
	if !changed {
		return nil
	}
	limit := len(rr)
	if len(rows)+2 > limit {
		limit = len(rows) + 2
	}
	if int64(limit-2)*int64(width-7) > 2000000 {
		return fmt.Errorf("hoja %q: rango auxiliar demasiado amplio para un traslado seguro", s)
	}
	for _, c := range comments {
		col, row, e := excelize.CellNameToCoordinates(c.Cell)
		if e != nil {
			return e
		}
		if col >= 8 && row >= 3 && row <= limit && previous[row] != nextAt[row] {
			return fmt.Errorf("hoja %q %s: comentario auxiliar sin traslado seguro", s, c.Cell)
		}
	}
	merges, e := f.GetMergeCells(s)
	if e != nil {
		return e
	}
	for _, m := range merges {
		_, r1, e := excelize.CellNameToCoordinates(m.GetStartAxis())
		if e != nil {
			return e
		}
		c2, r2, e := excelize.CellNameToCoordinates(m.GetEndAxis())
		if e != nil {
			return e
		}
		if c2 >= 8 && r2 >= 3 && r1 <= limit {
			return fmt.Errorf("hoja %q %s: celdas auxiliares combinadas; traslado no seguro", s, m.GetStartAxis())
		}
	}
	var snapshots []auxCell
	var clear []string
	for row := 3; row <= limit; row++ {
		if e := checkStop(); e != nil {
			return e
		}
		same := previous[row] == nextAt[row]
		for col := 8; col <= width; col++ {
			axis, _ := excelize.CoordinatesToCellName(col, row)
			formula, e := f.GetCellFormula(s, axis)
			if e != nil {
				return e
			}
			// A formula can reference a different operational row even if its own
			// cell stays put. Reject structural changes rather than guess references.
			if formula != "" && (reordered || !same) {
				return fmt.Errorf("hoja %q %s: fórmula auxiliar; reordenamiento no seguro", s, axis)
			}
			if same {
				continue
			}
			link, _, e := f.GetCellHyperLink(s, axis)
			if e != nil {
				return e
			}
			if link {
				return fmt.Errorf("hoja %q %s: hipervínculo auxiliar; traslado no seguro", s, axis)
			}
			value, e := f.GetCellValue(s, axis, excelize.Options{RawCellValue: true})
			if e != nil {
				return e
			}
			style, e := f.GetCellStyle(s, axis)
			if e != nil {
				return e
			}
			if value == "" && style == 0 {
				continue
			}
			target := next[previous[row]]
			if value != "" && target == 0 {
				return fmt.Errorf("hoja %q %s: dato auxiliar sin correspondencia exacta de unidad y servicio", s, axis)
			}
			if target != 0 {
				kind, e := f.GetCellType(s, axis)
				if e != nil {
					return e
				}
				if value != "" && (kind == excelize.CellTypeError || kind == excelize.CellTypeDate || kind == excelize.CellTypeFormula) {
					return fmt.Errorf("hoja %q %s: tipo auxiliar no admite traslado seguro", s, axis)
				}
				var rich []excelize.RichTextRun
				if kind == excelize.CellTypeSharedString || kind == excelize.CellTypeInlineString {
					rich, e = f.GetCellRichText(s, axis)
					if e != nil {
						return e
					}
				}
				snapshots = append(snapshots, auxCell{col: col, row: target, style: style, value: value, kind: kind, rich: rich})
			}
			clear = append(clear, axis)
		}
	}
	for _, axis := range clear {
		if e := f.SetCellValue(s, axis, ""); e != nil {
			return e
		}
		if e := f.SetCellStyle(s, axis, axis, 0); e != nil {
			return e
		}
	}
	for _, c := range snapshots {
		axis, _ := excelize.CoordinatesToCellName(c.col, c.row)
		if c.value != "" {
			switch {
			case len(c.rich) > 0:
				e = f.SetCellRichText(s, axis, c.rich)
			case c.kind == excelize.CellTypeBool:
				v := strings.EqualFold(c.value, "true") || c.value == "1"
				e = f.SetCellBool(s, axis, v)
			case c.kind == excelize.CellTypeNumber || c.kind == excelize.CellTypeUnset:
				if _, err := strconv.ParseFloat(c.value, 64); err != nil {
					return fmt.Errorf("hoja %q %s: valor numérico auxiliar inválido", s, axis)
				}
				e = f.SetCellDefault(s, axis, c.value)
			default:
				e = f.SetCellStr(s, axis, c.value)
			}
			if e != nil {
				return e
			}
		}
		if e = f.SetCellStyle(s, axis, axis, c.style); e != nil {
			return e
		}
	}
	return nil
}
