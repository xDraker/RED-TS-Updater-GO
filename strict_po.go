package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func integratedPO(source, reference, dest string, output int, overwrite, compress bool, products [2]bool, log func(string), declarations ...[]string) error {
	return integratedPOProducts(source, reference, dest, output, overwrite, compress, [3]bool{products[0], products[1], false}, log, declarations...)
}

func integratedPOProducts(source, reference, dest string, output int, overwrite, compress bool, products [3]bool, log func(string), declarations ...[]string) error {
	if !products[0] && !products[1] && !products[2] {
		return fmt.Errorf("seleccione al menos un producto")
	}
	source = strings.TrimSpace(source)
	dir, e := os.MkdirTemp("", "redts-integral-*")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	var expected []string
	if len(declarations) > 0 {
		expected = declarations[0]
	}
	input, e := preparePOInput(source, dir, expected, log)
	if e != nil {
		return e
	}
	a, _ := filepath.Abs(input.archive)
	b, _ := filepath.Abs(dest)
	if strings.EqualFold(a, b) {
		return fmt.Errorf("salida igual al ZIP de origen")
	}
	run := func(target string) error {
		if products[0] {
			log("Generando horarios RED/TS")
			if e := processPO1Input(input, filepath.Join(target, "Horarios RED-TS.xlsx"), dir, false, log); e != nil {
				return e
			}
		}
		if products[1] {
			log("Generando Anexos 8")
			p := filepath.Join(target, "Anexos 8 consolidado.xlsx")
			if output == 1 {
				p = filepath.Join(target, "Anexos 8 por unidad")
			}
			if e := processPOInput(input, reference, p, dir, output, overwrite, false, log); e != nil {
				return e
			}
		}
		if products[2] {
			log("Generando catálogo de servicios-sentidos (Anexo 2)")
			if e := processCatalogInput(input, filepath.Join(target, catalogFile), dir, false, log); e != nil {
				return e
			}
		}
		return nil
	}
	if compress {
		return compressedOutput(dest, overwrite, run, input.archive, reference)
	}
	if e := validateExportPath(dest); e != nil {
		return e
	}
	if _, e := os.Stat(dest); e == nil {
		return fmt.Errorf("la carpeta de salida ya existe: %s; elija otro nombre", dest)
	} else if !os.IsNotExist(e) {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(dest), 0755); e != nil {
		return describeExportError(e)
	}
	stage, e := os.MkdirTemp(filepath.Dir(dest), "redts-integral-*")
	if e != nil {
		return e
	}
	defer os.RemoveAll(stage)
	if e = run(stage); e != nil {
		return e
	}
	if e = checkStop(); e != nil {
		return e
	}
	return describeExportError(os.Rename(stage, dest))
}
