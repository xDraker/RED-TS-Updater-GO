package main

import (
	"github.com/xuri/excelize/v2"
	"testing"
)

func TestActualAnnexHeaders(t *testing.T) {
	for _, withUser := range []bool{false, true} {
		f := excelize.NewFile()
		h := []interface{}{"UNIDAD DE SERVICIO", "ESCENARIO", "BUS_LOGICO"}
		v := []interface{}{"10", "PO", "1"}
		if withUser {
			h = append(h, "CORRELATIVO")
			v = append(v, "1")
		}
		h = append(h, "CODIGO TS SERVICIO")
		v = append(v, "1041")
		if withUser {
			h = append(h, "SERVICIO_USUARIO")
			v = append(v, "401")
		}
		h = append(h, "SENTIDO", "TIPO_DIA", "TIPO_EVENTO", "HORA_INICIO", "PERIODO_INICIO", "HORA_FIN", "PERIODO_FIN", "DURACION", "PUNTO_INICIO", "PUNTO_FIN", "DISTANCIA (KM)", "TIPO_BUS")
		v = append(v, "Ida", "Laboral", "C01", 0.25, 0.25, 0.3, 0.3, 0.05, "A", "B", 10, "A2D")
		if e := f.SetSheetRow("Sheet1", "A7", &h); e != nil {
			t.Fatal(e)
		}
		if e := f.SetSheetRow("Sheet1", "A8", &v); e != nil {
			t.Fatal(e)
		}
		rows, _, _, e := readDepartures(f, true)
		f.Close()
		if e != nil {
			t.Fatal(e)
		}
		if len(rows) != 1 || rows[0][1] != "1041" || rows[0][5] != "06:00:00" {
			t.Fatal(rows)
		}
		if withUser && rows[0][2] != "401" {
			t.Fatal(rows)
		}
		if !withUser && rows[0][2] != "" {
			t.Fatal(rows)
		}
	}
}
