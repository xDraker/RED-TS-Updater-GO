package main

import (
	"fmt"
	"github.com/xuri/excelize/v2"
	"strconv"
	"time"
)

func writeOutput(f *excelize.File, s string, old, rows []Row, sources []Source, changes []Change) error {
	if e := preserveAuxiliary(f, s, old, rows); e != nil {
		return e
	}
	var err error
	check := func(e error) {
		if err == nil && e != nil {
			err = e
		}
	}
	set := func(sheet string, c, r int, v interface{}) {
		a, _ := excelize.CoordinatesToCellName(c, r)
		check(f.SetCellValue(sheet, a, v))
	}
	styles := make([]int, 7)
	for c := 1; c <= 7; c++ {
		a, _ := excelize.CoordinatesToCellName(c, 3)
		id, e := f.GetCellStyle(s, a)
		check(e)
		if e != nil {
			return e
		}
		if c >= 6 {
			st, e := f.GetStyle(id)
			if e != nil {
				return e
			}
			st.NumFmt = 49
			st.CustomNumFmt = nil
			id, e = f.NewStyle(st)
			if e != nil {
				return e
			}
		}
		styles[c-1] = id
	}
	rr, e := workbookRows(f,s)
	if e != nil {
		return e
	}
	for r := 3; r <= len(rr); r++ {
		if e := checkStop(); e != nil {
			return e
		}
		for c := 1; c <= 7; c++ {
			set(s, c, r, "")
		}
	}
	for i, r := range rows {
		if e := checkStop(); e != nil {
			return e
		}
		for j, v := range r {
			a, _ := excelize.CoordinatesToCellName(j+1, i+3)
			check(f.SetCellStyle(s, a, a, styles[j]))
			if j == 0 || j == 1 || j == 4 {
				if n, e := strconv.ParseInt(v, 10, 64); e == nil && strconv.FormatInt(n, 10) == v {
					set(s, j+1, i+3, n)
					continue
				}
			}
			set(s, j+1, i+3, v)
		}
	}
	set(s, 2, 1, "Actualizado al "+time.Now().Format("02-01-2006")+" | Anexos N°1")
	check(f.AutoFilter(s, fmt.Sprintf("A2:G%d", len(rows)+2), nil))
	check(f.SetPanes(s, &excelize.Panes{Freeze: true, YSplit: 2, TopLeftCell: "A3", ActivePane: "bottomLeft"}))
	for i, w := range []float64{16, 22, 14, 14, 14, 16, 16} {
		c, _ := excelize.ColumnNumberToName(i + 1)
		check(f.SetColWidth(s, c, c, w))
	}
	header, e := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Color: "FFFFFF"}, Fill: excelize.Fill{Type: "pattern", Color: []string{"4472C4"}, Pattern: 1}})
	if e != nil {
		return e
	}
	for _, name := range []string{"Control actualización", "Cambios"} {
		if idx, _ := f.GetSheetIndex(name); idx >= 0 {
			check(f.DeleteSheet(name))
		}
		_, e := f.NewSheet(name)
		check(e)
	}
	control := "Control actualización"
	ch := "Cambios"
	line := func(sheet string, r int, vs ...interface{}) {
		for i, v := range vs {
			set(sheet, i+1, r, v)
		}
	}
	line(control, 1, "CONTROL DE ACTUALIZACIÓN – RED-TS")
	check(f.MergeCell(control, "A1", "E1"))
	check(f.SetCellStyle(control, "A1", "E1", header))
	for i, v := range []struct {
		n string
		v int
	}{{"Registros versión anterior", len(old)}, {"Registros versión actualizada", len(rows)}, {"Diferencia neta", len(rows) - len(old)}, {"Archivos fuente procesados", len(sources)}, {"Diferencias detectadas", len(changes)}} {
		line(control, i+3, v.n, v.v)
	}
	line(control, 10, "Resumen de diferencias")
	check(f.SetCellStyle(control, "A10", "B10", header))
	for i, k := range []string{"Horario modificado", "Cambio de unidad", "Cambio de unidad y horario", "Registro nuevo", "Registro retirado"} {
		n := 0
		for _, c := range changes {
			if c.Kind == k {
				n++
			}
		}
		line(control, 11+i, k, n)
	}
	line(control, 18, "Unidad", "Vigencia desde", "Vigencia hasta", "Registros", "Archivo fuente", "Estado de vigencia")
	check(f.SetCellStyle(control, "A18", "F18", header))
	for i, v := range sources {
		line(control, 19+i, v.Unit, v.From, v.To, v.Count, v.File, v.validityNotice)
	}
	line(control, 20+len(sources), "Unidades ausentes del ZIP conservadas; código usuario de columna C; horas como texto.")
	check(f.SetColWidth(control, "A", "A", 38))
	check(f.SetColWidth(control, "B", "D", 20))
	check(f.SetColWidth(control, "E", "E", 58))
	check(f.SetColWidth(control, "F", "F", 65))
	line(ch, 1, "Tipo de cambio", "Unidad (o traslado)", "Código Usuario Servicio", "Sentido", "Tipo Día", "Tramo Horario", "Hora inicio anterior", "Hora término anterior", "Hora inicio nueva", "Hora término nueva")
	check(f.SetCellStyle(ch, "A1", "J1", header))
	for i, c := range changes {
		if e := checkStop(); e != nil {
			return e
		}
		r := c.New
		if r == nil {
			r = c.Old
		}
		u := r[0]
		a, b, d, e := "", "", "", ""
		if c.Old != nil {
			a, b = c.Old[5], c.Old[6]
		}
		if c.New != nil {
			d, e = c.New[5], c.New[6]
		}
		if c.Old != nil && c.New != nil && c.Old[0] != c.New[0] {
			u = c.Old[0] + " → " + c.New[0]
		}
		line(ch, i+2, c.Kind, u, r[1], r[2], r[3], r[4], a, b, d, e)
	}
	check(f.SetColWidth(ch, "A", "J", 24))
	check(f.AutoFilter(ch, fmt.Sprintf("A1:J%d", len(changes)+1), nil))
	check(f.SetPanes(ch, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"}))
	return err
}
