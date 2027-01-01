package main

import (
	"fmt"
	"strings"
)

// Check Win32 path semantics without reaching a network share or opening
// a device. Extended-length drive and UNC paths remain supported.
func validateWindowsOutputPath(raw string) error {
	p := strings.ReplaceAll(raw, "/", "\\")
	if p == "" || strings.IndexByte(p, 0) >= 0 {
		return fmt.Errorf("ruta de salida vacía o inválida")
	}
	lower := strings.ToLower(p)
	isDrive := func(v string) bool {
		return len(v) >= 2 && ((v[0] >= 'A' && v[0] <= 'Z') || (v[0] >= 'a' && v[0] <= 'z')) && v[1] == ':'
	}
	if strings.HasPrefix(lower, `\\.\`) {
		return fmt.Errorf("no se permiten rutas de dispositivo de Windows")
	}
	if strings.HasPrefix(lower, `\\?\unc\`) {
		p = `\\` + p[len(`\\?\UNC\`):]
	} else if strings.HasPrefix(lower, `\\?\`) {
		p = p[len(`\\?\`):]
		if !isDrive(p) || len(p) < 3 || p[2] != '\\' {
			return fmt.Errorf("espacio de nombres de Windows no permitido")
		}
	}
	if strings.HasPrefix(p, `\\`) {
		parts := strings.Split(p[2:], "\\")
		if len(parts) < 2 || parts[0] == "" || parts[1] == "" || parts[0] == "." || parts[0] == "?" || parts[1] == "." || parts[1] == ".." {
			return fmt.Errorf("ruta UNC incompleta; indique servidor y recurso compartido")
		}
		// All components of a UNC path are checked, not silently normalized.
		p = p[2:]
	} else if isDrive(p) {
		if len(p) < 3 || p[2] != '\\' {
			return fmt.Errorf("ruta de unidad relativa; indique una ruta absoluta como C:\\carpeta")
		}
		p = p[2:]
	}
	for _, part := range strings.Split(p, "\\") {
		if part == "" || part == "." || part == ".." {
			continue
		}
		if strings.ContainsAny(part, `<>:"|?*`) {
			return fmt.Errorf("ruta de salida con carácter no permitido o flujo de datos alternativo")
		}
		for _, r := range part {
			if r < 32 {
				return fmt.Errorf("ruta de salida con carácter de control")
			}
		}
		if strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return fmt.Errorf("ruta ambigua de Windows: un componente termina en punto o espacio")
		}
		base := strings.ToUpper(strings.TrimRight(strings.SplitN(part, ".", 2)[0], " "))
		switch base {
		case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
			return fmt.Errorf("nombre de dispositivo reservado de Windows: %s", base)
		}
		if strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT") {
			switch base[3:] {
			case "1", "2", "3", "4", "5", "6", "7", "8", "9", "¹", "²", "³":
				return fmt.Errorf("nombre de dispositivo reservado de Windows: %s", base)
			}
		}
	}
	return nil
}
