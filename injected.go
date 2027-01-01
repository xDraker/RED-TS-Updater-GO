package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

const injectionSheet = "Inyectados"

func injected(d Departure) bool {
	return strings.HasSuffix(strings.ToUpper(d[1]), "Y") && strings.HasSuffix(strings.ToUpper(d[2]), "Y")
}

// Anexo 3 contains parameters of the base service. In the official PO
// conversion, omit just that base mapping when every Anexo 4 departure for
// the same unit and TS explicitly identifies the same Y service and its start.
// A conflicting operative code, unknown point or a third code is not waived.
func applicablePOParameters(rows, parameters []Departure, log func(string)) []Departure {
	readings := make(map[userCodeKey]string)
	for _, d := range rows {
		k := userKey(d[0], d[1])
		if poExpected(k.unit) != 4 || !strings.HasSuffix(k.ts, "Y") {
			continue
		}
		code := ""
		if injected(d) && d[injectionPoint] != "" {
			code = strings.ToUpper(d[2])
		}
		if old, ok := readings[k]; ok && old != code {
			code = ""
		}
		readings[k] = code
	}
	kept := make([]Departure, 0, len(parameters))
	omitted := make(map[userCodeKey]Departure)
	for _, d := range parameters {
		k := userKey(d[0], d[1])
		y := readings[k]
		if y != "" && strings.EqualFold(d[2], strings.TrimSuffix(y, "Y")) {
			omitted[k] = d
			continue
		}
		kept = append(kept, d)
	}
	// Iterate the departure order to avoid unstable diagnostic order.
	for _, d := range rows {
		k := userKey(d[0], d[1])
		if base, ok := omitted[k]; ok {
			log(fmt.Sprintf("U%s TS %s: se conserva inyectado %s de Anexo 4; %s es servicio base de Anexo 3", k.unit, k.ts, d[2], base[2]))
			delete(omitted, k)
		}
	}
	return kept
}

var injectionHeader = []string{"Fila Salidas", "Unidad", "Código TS", "Código Usuario", "Sentido", "Tipo Día", "Hora Salida", "Punto de inicio"}

func writeInjectionPoints(f *excelize.File, rows []Departure) error {
	n := 1
	for i, d := range rows {
		if d[injectionPoint] == "" {
			continue
		}
		if n == 1 {
			if _, e := f.NewSheet(injectionSheet); e != nil {
				return e
			}
			if e := f.SetSheetRow(injectionSheet, "A1", &injectionHeader); e != nil {
				return e
			}
		}
		n++
		data := []string{strconv.Itoa(i + 8), d[0], d[1], d[2], d[3], d[4], d[5], d[injectionPoint]}
		if e := f.SetSheetRow(injectionSheet, fmt.Sprintf("A%d", n), &data); e != nil {
			return e
		}
	}
	return nil
}

func readInjectionPoints(f *excelize.File) (map[int][]string, error) {
	idx, e := f.GetSheetIndex(injectionSheet)
	if e != nil || idx < 0 {
		return nil, e
	}
	rows, e := workbookRows(f,injectionSheet)
	if e != nil {
		return nil, e
	}
	if len(rows) < 1 || strings.Join(rows[0], "\x00") != strings.Join(injectionHeader, "\x00") {
		return nil, fmt.Errorf("encabezado no reconocido en %s", injectionSheet)
	}
	result := make(map[int][]string)
	for i, r := range rows[1:] {
		row, err := strconv.Atoi(val(r, 0))
		if len(r) != len(injectionHeader) || err != nil || row < 8 || val(r, 7) == "" || result[row] != nil {
			return nil, fmt.Errorf("fila %d inválida en %s", i+2, injectionSheet)
		}
		result[row] = r
	}
	return result, nil
}

func restoreInjectionPoint(d *Departure, saved []string) error {
	if !injected(*d) || strings.Join(d[:6], "\x00") != strings.Join(saved[1:7], "\x00") {
		return fmt.Errorf("el punto de inicio de %s no coincide con la salida de la fila %s", injectionSheet, saved[0])
	}
	d[injectionPoint] = saved[7]
	return nil
}
