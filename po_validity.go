package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

func publishedDate(f *excelize.File, s, axis string) (time.Time, bool, error) {
	raw, e := f.GetCellValue(s, axis, excelize.Options{RawCellValue: true})
	if e != nil {
		return time.Time{}, false, e
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false, nil
	}
	kind, e := f.GetCellType(s, axis)
	if e != nil {
		return time.Time{}, false, e
	}
	// An Excel date serial is independent of the locale-dependent displayed
	// string. Respect the workbook's date system and never reinterpret it.
	if kind == excelize.CellTypeNumber || kind == excelize.CellTypeUnset {
		styleID, e := f.GetCellStyle(s, axis)
		if e != nil {
			return time.Time{}, false, e
		}
		style, e := f.GetStyle(styleID)
		if e != nil {
			return time.Time{}, false, e
		}
		dateStyle := style.NumFmt >= 14 && style.NumFmt <= 17 || style.NumFmt == 22 || style.NumFmt >= 27 && style.NumFmt <= 36 || style.NumFmt >= 50 && style.NumFmt <= 58
		if style.CustomNumFmt != nil {
			pattern := strings.ToLower(*style.CustomNumFmt)
			dateStyle = strings.Contains(pattern, "d") && (strings.Contains(pattern, "m") || strings.Contains(pattern, "y"))
		}
		if n, e := strconv.ParseFloat(raw, 64); dateStyle && e == nil && n >= 1 && n <= 120000 {
			props, e := f.GetWorkbookProps()
			if e != nil {
				return time.Time{}, false, e
			}
			dt, e := excelize.ExcelDateToTime(n, props.Date1904 != nil && *props.Date1904)
			if e != nil {
				return time.Time{}, false, e
			}
			return dt, true, nil
		}
	}
	// Text dates with an explicit four-digit year can be compared without
	// inventing a century or guessing Excel's month/day display convention.
	for _, layout := range []string{"2006-01-02", "2/1/2006", "2-1-2006", "2006/01/02", "2006-01-02T15:04:05Z07:00"} {
		if dt, e := time.Parse(layout, raw); e == nil {
			return dt, true, nil
		}
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool { return r == '/' || r == '-' })
	if len(parts) == 3 && (len(parts[0]) == 4 || len(parts[2]) == 4) {
		numeric := true
		for _, part := range parts {
			if _, e := strconv.Atoi(part); e != nil {
				numeric = false
			}
		}
		if numeric {
			return time.Time{}, false, fmt.Errorf("fecha de vigencia inválida: %q", raw)
		}
	}
	return time.Time{}, false, nil
}

// Only labelled validity fields are evidence. Do not silently fill gaps
// from the filename, download time or another annex. Keep original strings.
func publishedValidity(f *excelize.File, s string) (string, error) {
	a, e := f.GetCellValue(s, "A4")
	if e != nil {
		return "", e
	}
	b, e := f.GetCellValue(s, "A5")
	if e != nil {
		return "", e
	}
	fromLabel, toLabel := headerKey(a), headerKey(b)
	fromOK := fromLabel == "fechainicio" || fromLabel == "fechadeinicio" || fromLabel == "vigenciadesde"
	toOK := toLabel == "fechatermino" || toLabel == "fechadetermino" || toLabel == "fechafin" || toLabel == "fechadefin" || toLabel == "vigenciahasta"
	if !fromOK || !toOK {
		return "vigencia no confirmada: campos de fecha no identificados", nil
	}
	from, hasFrom, e := publishedDate(f, s, "D4")
	if e != nil {
		return "", fmt.Errorf("hoja %q D4: %w", s, e)
	}
	to, hasTo, e := publishedDate(f, s, "D5")
	if e != nil {
		return "", fmt.Errorf("hoja %q D5: %w", s, e)
	}
	if !hasFrom || !hasTo {
		return "vigencia no confirmada: falta una fecha inequívoca de origen", nil
	}
	if to.Before(from) {
		return "", fmt.Errorf("hoja %q D4/D5: vigencia invertida (%s a %s)", s, from.Format("2006-01-02"), to.Format("2006-01-02"))
	}
	return "vigencia publicada: " + from.Format("2006-01-02") + " a " + to.Format("2006-01-02") + " (no acredita vigencia actual)", nil
}
