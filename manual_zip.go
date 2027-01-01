package main

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// ZIP paths are provenance only, never filesystem extraction targets.
func safeZipMember(raw string) (string, error) {
	name := strings.ReplaceAll(raw, "\\", "/")
	if strings.HasPrefix(name, "/") || strings.Contains(name, "\x00") {
		return "", fmt.Errorf("ruta ZIP no permitida: %q", raw)
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." || strings.Contains(part, ":") {
			return "", fmt.Errorf("ruta ZIP no permitida: %q", raw)
		}
	}
	clean := path.Clean(name)
	if clean == "." || clean == "" {
		return "", fmt.Errorf("ruta ZIP vacía: %q", raw)
	}
	return clean, nil
}

func walkManualExcelZIP(archive string, visit func(*zip.File, string) error) error {
	dir, e := os.MkdirTemp("", "redts-manual-zip-*")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	budget := poMaxBytes
	return poWalk(archive, "", dir, 0, &budget, visit)
}

// Keep the complete logical source path when adding local Anexo 8 workbooks
// to the temporary mixed ZIP. The downstream parser checks any declared unit.
func appendLocal8(z *zip.Writer, source, dir string, log func(string)) error {
	source = strings.TrimSpace(source)
	if source == "" {
		return nil
	}
	count := 0
	add := func(name string, rd io.Reader, size int64) error {
		if e := checkStop(); e != nil {
			return e
		}
		if size > 512<<20 {
			return fmt.Errorf("Excel demasiado grande: %s", name)
		}
		safe, e := safeZipMember(name)
		if e != nil {
			return e
		}
		count++
		w, e := z.Create(fmt.Sprintf("local/%04d/%s", count, safe))
		if e != nil {
			return e
		}
		if e = poCopy(w, rd, size, nil); e != nil {
			return e
		}
		log("Anexo local añadido: " + name)
		return nil
	}
	switch strings.ToLower(filepath.Ext(source)) {
	case ".zip":
		budget := poMaxBytes
		if e := poWalk(source, "", dir, 0, &budget, func(entry *zip.File, name string) error {
			rd, e := entry.Open()
			if e != nil {
				return e
			}
			defer rd.Close()
			return add(name, rd, int64(entry.UncompressedSize64))
		}); e != nil {
			return e
		}
	case ".xlsx", ".xlsm":
		f, e := os.Open(source)
		if e != nil {
			return e
		}
		defer f.Close()
		st, e := f.Stat()
		if e != nil {
			return e
		}
		if e = add(filepath.Base(source), f, st.Size()); e != nil {
			return e
		}
	default:
		return fmt.Errorf("Seleccione un Excel o ZIP de Anexos 8 adicionales")
	}
	if count == 0 {
		return fmt.Errorf("No se encontraron Anexos 8 adicionales en %s", source)
	}
	return nil
}
