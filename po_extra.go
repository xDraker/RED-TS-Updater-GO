package main

import (
	"archive/zip"
	"fmt"
	"github.com/xuri/excelize/v2"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

func updatePO1(base, dest string, log func(string)) error {
	return processPO1WithReplace("", dest, true, log, base)
}
func processPO1(source, dest string, log func(string), bases ...string) error {
	return processPO1WithReplace(source, dest, true, log, bases...)
}
func processPO1WithReplace(source, dest string, overwrite bool, log func(string), bases ...string) error {
	dir, e := os.MkdirTemp("", "redts-po1-*")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	input, e := preparePOInput(source, dir, nil, log)
	if e != nil {
		return e
	}
	return processPO1Input(input, dest, dir, overwrite, log, bases...)
}
func processPO1Input(input poInput, dest, dir string, overwrite bool, log func(string), bases ...string) error {
	archive := input.archive
	var rows []Row
	var sources []Source
	seen := map[string]bool{}
	found := map[string]bool{}
	budget := poMaxBytes
	e := poWalk(archive, "", dir, 0, &budget, func(z *zip.File, name string) error {
		u := poUnit(name)
		if u != "" {
			seen[u] = true
		}
		if poAnnex(name) != 1 {
			return nil
		}
		if z.UncompressedSize64 > 512<<20 {
			return fmt.Errorf("Excel demasiado grande: %s", name)
		}
		rr, src, e := readAnnex(z)
		if e != nil {
			return fmt.Errorf("%s: %w", name, e)
		}
		if e = validateUnit(name, &src, rr, found); e != nil {
			return e
		}
		sources = append(sources, src)
		rows = append(rows, rr...)
		log(fmt.Sprintf("U%s: %d registros", src.Unit, len(rr)))
		return nil
	}, input.observeDeclaredUnit(seen))
	if e != nil {
		return e
	}
	if e := checkPOCoverage(input.expected, seen, found, func(string) int { return 1 }, func(string) bool { return true }); e != nil {
		return e
	}
	logUnits(found, log)
	if len(rows) == 0 {
		return fmt.Errorf("sin Anexos 1")
	}
	if len(input.expected) > 0 {
		log("Cobertura de Anexos 1 verificada contra la nómina esperada.")
	}
	if _, e = index(rows); e != nil {
		return e
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, _ := strconv.Atoi(rows[i][0])
		b, _ := strconv.Atoi(rows[j][0])
		if a != b {
			return a < b
		}
		return rows[i].key() < rows[j].key()
	})
	if len(bases) > 0 {
		base := bases[0]
		a, _ := filepath.Abs(base)
		b, _ := filepath.Abs(dest)
		if strings.EqualFold(a, b) {
			return fmt.Errorf("la salida no puede sobrescribir el Excel base")
		}
		f, e := excelize.OpenFile(base)
		if e != nil {
			return e
		}
		defer f.Close()
		if len(f.GetSheetList()) == 0 {
			return fmt.Errorf("base sin hojas")
		}
		sheet := f.GetSheetList()[0]
		old, e := readRows(f, sheet, 3, false)
		if e != nil {
			return e
		}
		for _, r := range old {
			if !found[poNumber(r[0])] {
				rows = append(rows, r)
			}
		}
		sort.SliceStable(rows, func(i, j int) bool {
			a, _ := strconv.Atoi(rows[i][0])
			b, _ := strconv.Atoi(rows[j][0])
			if a != b {
				return a < b
			}
			return rows[i].key() < rows[j].key()
		})
		changes, e := compare(old, rows)
		if e != nil {
			return e
		}
		if e = writeOutput(f, sheet, old, rows, sources, changes); e != nil {
			return e
		}
		return writeExport(dest, overwrite, func(p string) error { return saveChecked(f, p, sheet, nil, rows) }, append([]string{archive}, bases...)...)
	}
	f := excelize.NewFile()
	defer f.Close()
	s := "Horarios RED-Transantiago"
	if e = f.SetSheetName("Sheet1", s); e != nil {
		return e
	}
	if e = f.SetSheetRow(s, "A2", &[]string{"Unidad de Servicio", "Código Usuario Servicio", "Sentido", "Tipo Día", "Tramo Horario", "Hora Inicio Servicio", "Hora Término Servicio"}); e != nil {
		return e
	}
	if e = writeOutput(f, s, nil, rows, sources, nil); e != nil {
		return e
	}
	borders := []excelize.Border{{Type: "left", Color: "000000", Style: 1}, {Type: "right", Color: "000000", Style: 1}, {Type: "top", Color: "000000", Style: 1}, {Type: "bottom", Color: "000000", Style: 1}}
	style := func(bg string, bold bool, white bool, wrap bool, hour bool) (int, error) {
		st := excelize.Style{Font: &excelize.Font{Family: "Arial", Size: 11, Bold: bold, Color: "000000"}, Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: wrap}, Border: borders}
		if white {
			st.Font.Color = "FFFFFF"
		}
		if bg != "" {
			st.Fill = excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{bg}}
		}
		if hour {
			fmt := "hh:mm:ss"
			st.CustomNumFmt = &fmt
		}
		return f.NewStyle(&st)
	}
	title, e := style("FF0000", true, true, false, false)
	if e != nil {
		return e
	}
	head, e := style("D9D9D9", true, false, true, false)
	if e != nil {
		return e
	}
	body, e := style("", false, false, false, false)
	if e != nil {
		return e
	}
	hours, e := style("", false, false, false, true)
	if e != nil {
		return e
	}
	if e = f.SetCellValue(s, "A1", "Horarios de Operación: RED Movilidad - Transantiago (Anexo N°1 DTPM)"); e != nil {
		return e
	}
	if e = f.SetCellValue(s, "B1", time.Now().Format("02-01-2006")+" | Descarga PO vigente"); e != nil {
		return e
	}
	last := len(rows) + 2
	for _, v := range []struct {
		a, b string
		id   int
	}{{"A1", "A1", title}, {"B1", "B1", head}, {"A2", "G2", head}, {"A3", fmt.Sprintf("E%d", last), body}, {"F3", fmt.Sprintf("G%d", last), hours}} {
		if e = f.SetCellStyle(s, v.a, v.b, v.id); e != nil {
			return e
		}
	}
	for i, r := range rows {
		if e = checkStop(); e != nil {
			return e
		}
		for j := 5; j < 7; j++ {
			v := normalizeTime(r[j], true)
			t, err := time.Parse("15:04:05", v)
			if err != nil {
				return fmt.Errorf("hora inválida %q", r[j])
			}
			cell, _ := excelize.CoordinatesToCellName(j+1, i+3)
			if e = f.SetCellValue(s, cell, float64(t.Hour()*3600+t.Minute()*60+t.Second())/86400); e != nil {
				return e
			}
		}
	}
	for i, w := range []float64{75.33203125, 30.5546875, 11.44140625, 11.44140625, 11.44140625, 11.44140625, 17} {
		c, _ := excelize.ColumnNumberToName(i + 1)
		if e = f.SetColWidth(s, c, c, w); e != nil {
			return e
		}
	}
	if e = f.SetRowHeight(s, 2, 27.6); e != nil {
		return e
	}
	if e = f.SetCellValue("Control actualización", "A3", "Sin Excel base: no se compararon versiones"); e != nil {
		return e
	}
	if e = f.SetCellValue("Control actualización", fmt.Sprintf("A%d", 20+len(sources)), "Consolidación inicial de Anexos 1; sin comparación histórica. Horas Excel."); e != nil {
		return e
	}
	if e = f.DeleteSheet("Cambios"); e != nil {
		return e
	}
	return writeExport(dest, overwrite, func(p string) error { return saveChecked(f, p, s, nil, rows) }, append([]string{archive}, bases...)...)
}
func compressedOutput(dest string, overwrite bool, run func(string) error, inputs ...string) error {
	return writeExport(dest, overwrite, func(p string) error {
		dir, e := os.MkdirTemp("", "redts-output-*")
		if e != nil {
			return e
		}
		defer os.RemoveAll(dir)
		if e = run(dir); e != nil {
			return e
		}
		f, e := os.OpenFile(p, os.O_WRONLY|os.O_TRUNC, 0600)
		if e != nil {
			return e
		}
		z := zip.NewWriter(f)
		e = filepath.Walk(dir, func(path string, info os.FileInfo, e error) error {
			if e != nil {
				return e
			}
			if info.IsDir() {
				return nil
			}
			if e = checkStop(); e != nil {
				return e
			}
			rel, e := filepath.Rel(dir, path)
			if e != nil {
				return e
			}
			w, e := z.Create(filepath.ToSlash(rel))
			if e != nil {
				return e
			}
			r, e := os.Open(path)
			if e != nil {
				return e
			}
			defer r.Close()
			return poCopy(w, r, info.Size(), nil)
		})
		ce := z.Close()
		fe := f.Close()
		if e != nil {
			return e
		}
		if ce != nil {
			return ce
		}
		if fe != nil {
			return fe
		}
		return verifyArchive(p)
	}, inputs...)
}
