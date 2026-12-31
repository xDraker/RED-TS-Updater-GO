// Command portable packages the tested binary without copying local timestamps
// or host-specific file attributes into the ZIP.
package main

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "uso: portable archivo.exe paquete.zip")
		os.Exit(2)
	}
	if err := pack(os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func pack(exe, destination string) error {
	f, e := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if e != nil {
		return e
	}
	z := zip.NewWriter(f)
	for _, name := range []string{exe, "SHA256SUMS.txt", "LICENSE", "AI-ASSISTANCE.md", "assets/ai-label_banner-assisted-by-ai_es.svg"} {
		if e = add(z, name); e != nil {
			break
		}
	}
	if ce := z.Close(); e == nil {
		e = ce
	}
	if ce := f.Close(); e == nil {
		e = ce
	}
	if e != nil {
		os.Remove(destination)
	}
	return e
}
func add(z *zip.Writer, name string) error {
	f, e := os.Open(name)
	if e != nil {
		return e
	}
	defer f.Close()
	h := &zip.FileHeader{Name: filepath.Base(name), Method: zip.Deflate, ModifiedDate: 33} // 1980-01-01
	w, e := z.CreateHeader(h)
	if e != nil {
		return e
	}
	_, e = io.Copy(w, f)
	return e
}
