package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var exportMoveFileEx = syscall.NewLazyDLL("kernel32.dll").NewProc("MoveFileExW")

func validateExportPath(path string) error {
	if e := validateWindowsOutputPath(path); e != nil {
		return e
	}
	abs, e := filepath.Abs(path)
	if e != nil {
		return describeExportError(e)
	}
	return validateWindowsOutputPath(abs)
}

func windowsExportPathString(path string) (string, error) {
	if e := validateExportPath(path); e != nil {
		return "", e
	}
	p, e := filepath.Abs(path)
	if e != nil {
		return "", describeExportError(e)
	}
	if len(utf16.Encode([]rune(p))) >= 248 && !strings.HasPrefix(p, `\\?\`) {
		if strings.HasPrefix(p, `\\`) {
			p = `\\?\UNC\` + p[2:]
		} else {
			p = `\\?\` + p
		}
	}
	return p, nil
}
func exportWindowsPath(path string) (*uint16, error) {
	p, e := windowsExportPathString(path)
	if e != nil {
		return nil, e
	}
	return syscall.UTF16PtrFromString(p)
}

type exportWindowsError struct {
	hint  string
	cause error
}

func (e *exportWindowsError) Error() string { return e.hint + ": " + e.cause.Error() }
func (e *exportWindowsError) Unwrap() error { return e.cause }

// Preserve the Windows error for programmatic callers while explaining the
// action a normal, non-administrator user can take. Never bypass policy.
func describeExportError(err error) error {
	if err == nil {
		return nil
	}
	var classified *exportWindowsError
	if errors.As(err, &classified) {
		return err
	}
	var code syscall.Errno
	if !errors.As(err, &code) {
		return err
	}
	var hint string
	switch code {
	case 5:
		hint = "acceso denegado; compruebe permisos o seleccione una carpeta autorizada"
	case 32, 33:
		hint = "archivo abierto o bloqueado; ciérrelo y vuelva a intentar"
	case 3, 51, 53, 64, 67, 121, 1231:
		hint = "ruta o recurso de red no disponible; compruebe la conexión y el destino"
	case 39, 112:
		hint = "espacio insuficiente; libere espacio o seleccione otra carpeta"
	case 123, 161, 206:
		hint = "nombre o longitud de ruta no admitida; revise el destino"
	case 17:
		hint = "no se pudo mover en el mismo volumen; seleccione un destino válido"
	default:
		return err
	}
	return &exportWindowsError{hint: hint, cause: err}
}

func moveExport(src, dst string, replace bool) error {
	a, err := exportWindowsPath(src)
	if err != nil {
		return err
	}
	b, err := exportWindowsPath(dst)
	if err != nil {
		return err
	}
	flags := uintptr(8) // MOVEFILE_WRITE_THROUGH; never copy across volumes.
	if replace {
		flags |= 1
	}
	r, _, err := exportMoveFileEx.Call(uintptr(unsafe.Pointer(a)), uintptr(unsafe.Pointer(b)), flags)
	if r != 0 {
		return nil
	}
	return describeExportError(err)
}

// Retrieve the ID now, not lazily by name after the file has been moved.
// Request only metadata access, so a reader that denies writes is still detected.
func snapshotExport(path string, _ os.FileInfo) (os.FileInfo, error) {
	p, err := exportWindowsPath(path)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(p, 0, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return nil, describeExportError(err)
	}
	f := os.NewFile(uintptr(h), path)
	defer f.Close()
	return f.Stat()
}
