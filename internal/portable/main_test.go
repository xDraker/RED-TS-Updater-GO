package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStableMember(t *testing.T) {
	p := filepath.Join(t.TempDir(), "test.exe")
	if e := os.WriteFile(p, []byte("test"), 0600); e != nil {
		t.Fatal(e)
	}
	build := func() []byte {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		if e := add(z, p); e != nil {
			t.Fatal(e)
		}
		if e := z.Close(); e != nil {
			t.Fatal(e)
		}
		return b.Bytes()
	}
	first := build()
	stamp := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if e := os.Chtimes(p, stamp, stamp); e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(first, build()) {
		t.Fatal("cambió el ZIP al modificar la fecha del archivo")
	}
}
