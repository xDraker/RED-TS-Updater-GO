package main

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

// TestPortableCriticalPO checks C02 and C03 through the actual portable GUI.
// The fixtures are synthetic and the download path is never used.
func TestPortableCriticalPO(t *testing.T) {
	exe := os.Getenv("REDTS_SMOKE_EXE")
	if exe == "" {
		t.Skip("set REDTS_SMOKE_EXE to the built Windows executable")
	}
	a8 := poFixture(t, "4", "TEST-TS", "TEST-A", false)
	good := criticalAnnex1(t, "05:30:01")
	bad := criticalAnnex1(t, "NO_ES_HORA")
	for _, tc := range []struct {
		name, declared string
		files          map[string][]byte
		fragments      []string
		wantA1         bool
	}{
		{"unidad_ausente", "U4,U5", map[string][]byte{"U4/Anexo 8.xlsx": a8}, []string{"ERROR:", "U5"}, false},
		{"anexo_ausente", "U4", map[string][]byte{"U4/Anexo 1.xlsx": good}, []string{"ERROR:", "U4", "Anexo 8"}, false},
		{"zip_bloqueado", "U4", map[string][]byte{"U4/Anexo 8.xlsx": a8}, []string{"ERROR:", "no se pudo publicar"}, false},
		{"zip_parcial", "", map[string][]byte{"U4/Anexo 8.xlsx": a8}, nil, false},
		{"hora_invalida", "U4", map[string][]byte{"U4/Anexo 1.xlsx": bad}, []string{"ERROR:", "Anexo 1.xlsx", "Horarios", "G2", "NO_ES_HORA"}, true},
		{"hora_con_segundos", "U4", map[string][]byte{"U4/Anexo 1.xlsx": good}, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src, dst := filepath.Join(dir, "po local.zip"), filepath.Join(dir, "salida.zip")
			writeCodeFixture(t, src, poTestZip(t, tc.files))
			old := poTestZip(t, map[string][]byte{"anterior.txt": []byte("conservar")})
			writeCodeFixture(t, dst, old)
			if tc.name == "zip_bloqueado" {
				defer lockExport(t, dst)()
			}
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			app := exec.CommandContext(ctx, exe)
			if err := app.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = app.Process.Kill(); _ = app.Wait() }()
			pid := uint32(app.Process.Pid)
			root := smokeWait(t, ctx, "ventana principal", func() uintptr { return smokeFindWindow(pid, "REDTSUpdaterV2", 0) })
			smokeClick(t, root, 204)
			process, _, _ := user.NewProc("GetDlgItem").Call(root, 104)
			smokeWait(t, ctx, "pestaña PO DTPM", func() uintptr {
				if smokeText(process) == "DESCARGAR Y PROCESAR PO" {
					return process
				}
				return 0
			})
			smokeClick(t, root, 301)
			if tc.wantA1 {
				smokeClick(t, root, 306)
			} else {
				smokeClick(t, root, 305)
			}
			expectedField, _, _ := user.NewProc("GetDlgItem").Call(root, 309)
			if expectedField == 0 {
				t.Fatal("no se encontró el campo de unidades esperadas")
			}
			var paths []uintptr
			for _, edit := range smokeInputEdits(root) {
				if edit != expectedField {
					paths = append(paths, edit)
				}
			}
			if len(paths) != 3 {
				t.Fatalf("campos de ruta encontrados: %d", len(paths))
			}
			smokeSet(t, paths[0], src)
			smokeSet(t, paths[2], dst)
			smokeSet(t, expectedField, tc.declared)
			smokeClick(t, root, 104)
			prompt := smokeWait(t, ctx, "confirmación de reemplazo", func() uintptr { return smokeFindWindow(pid, "#32770", root) })
			if got := smokeDialogText(prompt); !strings.Contains(got, "reemplazar archivos de salida") {
				t.Fatalf("confirmación: %q", got)
			}
			smokeClick(t, prompt, 6)
			result := smokeWait(t, ctx, "resultado", func() uintptr {
				h := smokeFindWindow(pid, "#32770", root)
				if h == prompt {
					return 0
				}
				return h
			})
			summary := smokeDialogText(result)
			t.Logf("EXE: %s", summary)
			got, err := os.ReadFile(dst)
			if err != nil {
				t.Fatal(err)
			}
			if len(tc.fragments) > 0 {
				for _, piece := range tc.fragments {
					if !strings.Contains(summary, piece) {
						t.Fatalf("resultado %q sin %q", summary, piece)
					}
				}
				assertNoExportTemps(t, dir)
				if !bytes.Equal(got, old) {
					t.Fatal("modificó el ZIP anterior")
				}
				return
			}
			if !strings.Contains(summary, "Actualización completada") || bytes.Equal(got, old) {
				t.Fatalf("exportación no completada: %q", summary)
			}
			if !tc.wantA1 {
				smokeReadExport(t, dst, "")
				return
			}
			criticalCheckAnnex1(t, got)
		})
	}
}

func criticalAnnex1(t *testing.T, start string) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	const s = "Horarios"
	if err := f.SetSheetName("Sheet1", s); err != nil {
		t.Fatal(err)
	}
	if err := f.SetSheetRow(s, "A1", &[]string{"Unidad de Negocio", "Código TS Servicio", "Código Usuario Servicio", "Sentido", "Tipo Día", "Tramo Horario", "Hora Inicio", "Hora Término"}); err != nil {
		t.Fatal(err)
	}
	if err := f.SetSheetRow(s, "A2", &[]string{"4", "TEST-TS", "TEST-A", "Ida", "Laboral", "1", start, "00:40:09"}); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func criticalCheckAnnex1(t *testing.T, b []byte) {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	if len(z.File) != 1 || z.File[0].Name != "Horarios RED-TS.xlsx" {
		t.Fatalf("contenidos de salida: %v", z.File)
	}
	r, err := z.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	f, err := excelize.OpenReader(r)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sheet := f.GetSheetList()[0]
	for cell, want := range map[string]string{"F3": "05:30:01", "G3": "00:40:09"} {
		if got, err := f.GetCellValue(sheet, cell); err != nil || got != want {
			t.Fatalf("%s=%q, esperado %q: %v", cell, got, want, err)
		}
	}
}
