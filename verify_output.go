package main

import (
	"archive/zip"
	"fmt"
	"github.com/xuri/excelize/v2"
	"io"
	"strings"
)

func verifyArchive(path string) error {
	z, e := zip.OpenReader(path)
	if e != nil {
		return e
	}
	defer z.Close()
	if len(z.File) == 0 {
		return fmt.Errorf("ZIP de salida vacío")
	}
	seen := map[string]bool{}
	for _, entry := range z.File {
		if e = checkStop(); e != nil {
			return e
		}
		if seen[entry.Name] {
			return fmt.Errorf("miembro repetido %s", entry.Name)
		}
		seen[entry.Name] = true
		r, e := entry.Open()
		if e != nil {
			return e
		}
		e = poCopy(io.Discard, r, int64(entry.UncompressedSize64), nil)
		ce := r.Close()
		if e != nil {
			return fmt.Errorf("%s: %w", entry.Name, e)
		}
		if ce != nil {
			return ce
		}
	}
	return nil
}

func saveChecked(f *excelize.File, path, sheet string, departures []Departure, services []Row) error {
	if e := checkStop(); e != nil {
		return e
	}
	if e := f.SaveAs(path); e != nil {
		return e
	}
	if e := checkStop(); e != nil {
		return e
	}
	if e := verifyArchive(path); e != nil {
		return fmt.Errorf("integridad del libro: %w", e)
	}
	g, e := excelize.OpenFile(path)
	if e != nil {
		return e
	}
	defer g.Close()
	if departures != nil {
		points, e := readInjectionPoints(g)
		if e != nil {
			return e
		}
		for i, d := range departures {
			if d[injectionPoint] == "" {
				continue
			}
			saved, ok := points[i+8]
			if !ok {
				return fmt.Errorf("falta punto de inicio en fila %d", i+8)
			}
			if e = restoreInjectionPoint(&d, saved); e != nil {
				return e
			}
			if d[injectionPoint] != departures[i][injectionPoint] {
				return fmt.Errorf("punto de inicio modificado en fila %d", i+8)
			}
			delete(points, i+8)
		}
		if len(points) > 0 {
			return fmt.Errorf("puntos de inicio adicionales en el libro")
		}
	}
	if len(g.GetSheetList()) != len(f.GetSheetList()) {
		return fmt.Errorf("cantidad de hojas incorrecta")
	}
	for _, s := range f.GetSheetList() {
		if idx, e := g.GetSheetIndex(s); e != nil || idx < 0 {
			return fmt.Errorf("falta hoja %q", s)
		}
	}
	it, e := g.Rows(sheet)
	if e != nil {
		return e
	}
	defer it.Close()
	offset, n := 2, len(services)
	if departures != nil {
		offset, n = 7, len(departures)
	}
	count := 0
	for r := 1; it.Next(); r++ {
		if e = checkStop(); e != nil {
			return e
		}
		if r <= offset {
			continue
		}
		cells, e := it.Columns(excelize.Options{RawCellValue: true})
		if e != nil {
			return e
		}
		if count >= n {
			if strings.TrimSpace(strings.Join(cells, "")) != "" {
				return fmt.Errorf("%s fila %d inesperada", sheet, r)
			}
			continue
		}
		var want []string
		if departures != nil {
			want = departures[count][:departureColumns]
		} else {
			want = services[count][:]
		}
		for j, v := range want {
			got := val(cells, j)
			if j == 5 || departures == nil && j == 6 {
				got, e = departureTime(got)
				if e != nil {
					return e
				}
			}
			if got != v {
				return fmt.Errorf("validación de %s fila %d columna %d: esperaba %q, obtuvo %q", sheet, r, j+1, v, got)
			}
		}
		count++
	}
	if e = it.Error(); e != nil {
		return e
	}
	if count != n {
		return fmt.Errorf("%s: se esperaban %d filas y se leyeron %d", sheet, n, count)
	}
	return nil
}
