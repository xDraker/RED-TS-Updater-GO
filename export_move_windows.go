package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var exportMoveFileEx = syscall.NewLazyDLL("kernel32.dll").NewProc("MoveFileExW")

func exportWindowsPath(path string) (*uint16, error) {
	p, e := filepath.Abs(path)
	if e != nil {
		return nil, e
	}
	if len(p) >= 248 && !strings.HasPrefix(p, `\\?\`) && !strings.HasPrefix(p, `\\.\`) {
		if strings.HasPrefix(p, `\\`) {
			p = `\\?\UNC\` + p[2:]
		} else {
			p = `\\?\` + p
		}
	}
	return syscall.UTF16PtrFromString(p)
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
	} // MOVEFILE_REPLACE_EXISTING
	r, _, err := exportMoveFileEx.Call(uintptr(unsafe.Pointer(a)), uintptr(unsafe.Pointer(b)), flags)
	if r != 0 {
		return nil
	}
	if err == syscall.Errno(32) || err == syscall.Errno(33) {
		return fmt.Errorf("archivo abierto o bloqueado; ciérrelo y vuelva a intentar: %w", err)
	}
	return err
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
		return nil, err
	}
	f := os.NewFile(uintptr(h), path)
	defer f.Close()
	return f.Stat()
}
