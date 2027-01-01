package main

import (
	"strings"
	"testing"
)

func TestWindowsPathRulesPortable(t *testing.T) {
	for _, name := range []string{
		`C:\Usuarios\Operación [RED]\RED-TS-Updater.xlsx`,
		`\\santiago\G.COF\COF\Express\Operación\Briefing 05.30\RED-TS.xlsx`,
		`\\?\UNC\server\share\` + strings.Repeat("ruta larga\\", 25) + `Horarios.xlsx`,
		`\\?\C:\` + strings.Repeat("Ñandú\\", 50) + `salida.zip`,
		`.salida.xlsx`, `..\salida.zip`, `C:\carpeta\COM10.xlsx`,
		`\\server\recurso$\salida.zip`,
	} {
		if e := validateWindowsOutputPath(name); e != nil {
			t.Errorf("ruta válida %q: %v", name, e)
		}
	}
	for _, name := range []string{
		"", `C:salida.xlsx`, `C:\data\NUL.xlsx`, `C:\data\com1.TXT`,
		`C:\data\LPT².xlsx`, `C:\data\CON .xlsx`, `C:\data\aux\out.xlsx`,
		`C:\data\base.xlsx:stream`, `C:\data\temporal.\out.xlsx`, `C:\data\nombre .xlsx `,
		`\\.\PhysicalDrive0`, `\\?\GLOBALROOT\Device\HarddiskVolume1\foo.xlsx`,
		`\\?\PIPE\foo`, `\\server`, `\\server\`, `C:\data\invalido?.xlsx`,
		"C:\\data\\x\x00.xlsx",
	} {
		if e := validateWindowsOutputPath(name); e == nil {
			t.Errorf("ruta inválida admitida: %q", name)
		}
	}
}
