package main

import (
	"fmt"
	"github.com/xuri/excelize/v2"
	"time"
)

// Stream the 25-column timetable. Keep only indices into the service rows.
func writeService(f *excelize.File, s string, rows []Departure, m AnnexMeta, user string, head, green, body, ts int) error {
	sw, e := f.NewStreamWriter(s)
	if e != nil {
		return e
	}
	if e = sw.SetColWidth(1, 1, 23); e != nil {
		return e
	}
	if e = sw.SetColWidth(2, 25, 13); e != nil {
		return e
	}
	if e = sw.SetPanes(&excelize.Panes{Freeze: true, YSplit: 9, TopLeftCell: "A10", ActivePane: "bottomLeft"}); e != nil {
		return e
	}
	if e = sw.MergeCell("D5", "F5"); e != nil {
		return e
	}
	labels := []string{"UNIDAD DE NEGOCIO", "CÓDIGO TS", "CÓDIGO USUARIO", "AÑO", "VIGENCIA", "Hora de Salida"}
	for i, v := range []string{rows[0][0], rows[0][1], user, m.Year, m.From + " al " + m.To, ""} {
		line := []interface{}{labels[i], nil, nil, v}
		if i == 4 {
			line = []interface{}{labels[i], nil, nil, excelize.Cell{StyleID: green, Value: v}, excelize.Cell{StyleID: green}, excelize.Cell{StyleID: green}}
		}
		if e = sw.SetRow(fmt.Sprintf("A%d", i+1), line); e != nil {
			return e
		}
	}
	for i, label := range []string{"Dia Tipo", "Servicio", "No Salida"} {
		line := make([]interface{}, 25)
		line[0] = excelize.Cell{StyleID: head, Value: label}
		for b := 0; b < 6; b++ {
			c := 2 + b*4
			if i < 2 {
				a, _ := excelize.CoordinatesToCellName(c, i+7)
				z, _ := excelize.CoordinatesToCellName(c+3, i+7)
				if e = sw.MergeCell(a, z); e != nil {
					return e
				}
			}
			for j := 0; j < 4; j++ {
				v := ""
				if i == 2 {
					v = []string{"IDA", "TB", "RET", "TB"}[j]
				} else if j == 0 {
					v = []string{"Laboral", "Sábado", "Domingo y Festivos"}[b/2]
					if i == 1 {
						v = []string{"Diurno", "Nocturno"}[b%2]
					}
				}
				line[c-1+j] = excelize.Cell{StyleID: head, Value: v}
			}
		}
		if e = sw.SetRow(fmt.Sprintf("A%d", 7+i), line); e != nil {
			return e
		}
	}
	var blocks [12][]int
	n := 0
	for i, d := range rows {
		b := slot(d)
		if b < 0 || b >= 12 {
			return fmt.Errorf("día inválido %q", d[4])
		}
		blocks[b] = append(blocks[b], i)
		if len(blocks[b]) > n {
			n = len(blocks[b])
		}
	}
	for i := 0; i < n; i++ {
		if e = checkStop(); e != nil {
			return e
		}
		var line [25]interface{}
		line[0] = i + 1
		for b, indices := range blocks {
			c := 1 + 2*b
			line[c] = excelize.Cell{StyleID: body}
			line[c+1] = excelize.Cell{StyleID: body}
			if i >= len(indices) {
				continue
			}
			d := rows[indices[i]]
			t, e := time.Parse("15:04:05", d[5])
			if e != nil {
				return e
			}
			line[c] = excelize.Cell{StyleID: ts, Value: float64(t.Hour()*3600+t.Minute()*60+t.Second()) / 86400}
			line[c+1] = excelize.Cell{StyleID: body, Value: d[8]}
		}
		if e = sw.SetRow(fmt.Sprintf("A%d", 10+i), line[:]); e != nil {
			return e
		}
	}
	return sw.Flush()
}
