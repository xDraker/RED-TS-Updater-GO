package main

import (
	"fmt"
	"time"

	"github.com/xuri/excelize/v2"
)

// Emit each itinerary in ascending row order. The previous cell-by-cell path
// kept every styled empty slot and populated cell in Excelize's in-memory
// worksheet model until SaveAs. Streaming preserves the same 25-column grid,
// metadata, merges, widths, formats and freeze pane without that cell model.
func writeItineraryStream(f *excelize.File, sheet string, rows []Departure, meta AnnexMeta, head, body, night, green, timeStyle int, users map[string]string) error {
	if _, err := f.NewSheet(sheet); err != nil {
		return err
	}
	// Configure column ranges before opening the streaming writer. This keeps
	// the original two non-overlapping, ordered column ranges (A and B:Y).
	if err := f.SetColWidth(sheet, "A", "A", 23); err != nil {
		return err
	}
	if err := f.SetColWidth(sheet, "B", "Y", 13); err != nil {
		return err
	}
	sw, err := f.NewStreamWriter(sheet)
	if err != nil {
		return err
	}
	if err = sw.SetPanes(&excelize.Panes{Freeze: true, YSplit: 9, TopLeftCell: "A10", ActivePane: "bottomLeft"}); err != nil {
		return err
	}
	user := ""
	if len(users) == 1 {
		for _, v := range users {
			user = v
		}
	}
	metadata := []string{rows[0][0], rows[0][1], user, meta.Year, meta.From + " al " + meta.To}
	labels := []string{"UNIDAD DE NEGOCIO", "CÓDIGO TS", "CÓDIGO USUARIO", "AÑO", "VIGENCIA"}
	for i, v := range metadata {
		line := []interface{}{labels[i], nil, nil, v}
		if i == 4 {
			line[3] = excelize.Cell{StyleID: green, Value: v}
			line = append(line, excelize.Cell{StyleID: green}, excelize.Cell{StyleID: green})
		}
		if err = sw.SetRow(fmt.Sprintf("A%d", i+1), line); err != nil {
			return err
		}
	}
	if err = sw.MergeCell("D5", "F5"); err != nil {
		return err
	}
	if err = sw.SetRow("A6", []interface{}{"Hora de Salida"}); err != nil {
		return err
	}
	for row := 7; row <= 9; row++ {
		line := make([]interface{}, 25)
		for i := range line {
			line[i] = excelize.Cell{StyleID: head}
		}
		line[0] = excelize.Cell{StyleID: head, Value: []string{"Dia Tipo", "Servicio", "No Salida"}[row-7]}
		for b := 0; b < 6; b++ {
			idx := 1 + b*4
			switch row {
			case 7:
				line[idx] = excelize.Cell{StyleID: head, Value: []string{"Laboral", "Sábado", "Domingo y Festivos"}[b/2]}
			case 8:
				line[idx] = excelize.Cell{StyleID: head, Value: []string{"Diurno", "Nocturno"}[b%2]}
			case 9:
				for j, v := range []string{"IDA", "TB", "RET", "TB"} {
					line[idx+j] = excelize.Cell{StyleID: head, Value: v}
				}
			}

		}
		if err = sw.SetRow(fmt.Sprintf("A%d", row), line); err != nil {
			return err
		}
	}
	for b := 0; b < 6; b++ {
		for row := 7; row <= 8; row++ {
			a, _ := excelize.CoordinatesToCellName(2+b*4, row)
			z, _ := excelize.CoordinatesToCellName(5+b*4, row)
			if err = sw.MergeCell(a, z); err != nil {
				return err
			}
		}
	}
	// Store indices rather than duplicating ten strings per departure.
	var blocks [12][]int
	max := 0
	for i, d := range rows {
		if err = checkStop(); err != nil {
			return err
		}
		b := slot(d)
		if b < 0 || b >= len(blocks) {
			return fmt.Errorf("franja inválida en itinerario %q", sheet)
		}
		blocks[b] = append(blocks[b], i)
		if len(blocks[b]) > max {
			max = len(blocks[b])
		}
	}
	line := make([]interface{}, 25)
	for i := 0; i < max; i++ {
		if err = checkStop(); err != nil {
			return err
		}
		line[0] = i + 1
		for b, block := range blocks {
			idx := 1 + b*2
			style := body
			if b%4 >= 2 {
				style = night
			}
			line[idx] = excelize.Cell{StyleID: style}
			line[idx+1] = excelize.Cell{StyleID: style}
			if i < len(block) {
				d := rows[block[i]]
				clock, err := time.Parse("15:04:05", d[5])
				if err != nil {
					return err
				}
				line[idx] = excelize.Cell{StyleID: timeStyle, Value: float64(clock.Hour()*3600+clock.Minute()*60+clock.Second()) / 86400}
				line[idx+1] = excelize.Cell{StyleID: style, Value: d[8]}
			}
		}
		if err = sw.SetRow(fmt.Sprintf("A%d", i+10), line); err != nil {
			return err
		}
	}
	return sw.Flush()
}
