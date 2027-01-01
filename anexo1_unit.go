package main

import (
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"
)

// Check every explicit unit in the complete ZIP member name, including nested
// archive and folder names. Repeated matching declarations are normal in DTPM.
func annexOnePathUnit(name string) (string, error) {
	unit := ""
	for _, segment := range strings.Split(strings.ReplaceAll(name, "\\", "/"), "/") {
		for {
			m := poUnitPattern.FindStringSubmatchIndex(segment)
			if m == nil {
				break
			}
			raw := segment[m[2]:m[3]]
			u := poNumber(raw)
			if u == "" {
				return "", fmt.Errorf("unidad inválida U%s en ruta %q", raw, name)
			}
			if unit != "" && unit != u {
				return "", fmt.Errorf("unidades contradictorias U%s y U%s en ruta %q", unit, u, name)
			}
			unit = u
			// Keep the trailing separator so adjacent declarations are found.
			segment = segment[m[3]:]
		}
	}
	return unit, nil
}

func annexOneUnitLabel(label string) bool {
	switch headerKey(label) {
	case "unidad", "unidadservicio", "unidadservicios", "unidaddeservicio",
		"unidaddeservicios", "unidadnegocio", "unidaddenegocio":
		return true
	}
	return false
}

// D2 is the documented unit field in the original DTPM metadata section.
// A bare table has its actual data there, so do not mistake D2 for metadata
// when the table header is in row 1 or 2. Hidden worksheets are not evidence.
func annexOneExpectedUnit(f *excelize.File, name, table string, first int) (string, error) {
	unit, err := annexOnePathUnit(name)
	if err != nil {
		return "", err
	}
	for _, sheet := range f.GetSheetList() {
		if err := checkStop(); err != nil {
			return "", err
		}
		visible, err := f.GetSheetVisible(sheet)
		if err != nil {
			return "", err
		}
		if !visible || (sheet == table && first <= 3) {
			continue
		}
		title, err := cell(f, sheet, 1, 1, false)
		if err != nil {
			return "", err
		}
		label, err := cell(f, sheet, 1, 2, false)
		if err != nil {
			return "", err
		}
		labeled := annexOneUnitLabel(label)
		if !labeled && !strings.Contains(strings.ToUpper(title), "ANEXO") {
			continue
		}
		value, err := cell(f, sheet, 4, 2, false)
		if err != nil {
			return "", err
		}
		if value == "" {
			continue
		}
		u := poNumber(value)
		if u == "" {
			if labeled {
				return "", sourceCellError(sheet, 4, 2, fmt.Errorf("unidad de metadatos inválida %q", value))
			}
			continue
		}
		if unit != "" && unit != u {
			return "", sourceCellError(sheet, 4, 2, fmt.Errorf("unidad U%s de metadatos no coincide con U%s indicada en %q", u, unit, name))
		}
		unit = u
	}
	if unit == "" {
		return "", fmt.Errorf("unidad del Anexo 1 no identificada en ruta ni metadatos: %q", name)
	}
	return unit, nil
}
