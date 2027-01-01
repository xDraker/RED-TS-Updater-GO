package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

func TestOperationStopGeneration(t *testing.T) {
	var stop operationStop
	old := stop.Context()
	stop.Store(true)
	select {
	case <-old.Done():
	default:
		t.Fatal("contexto no cancelado al solicitar detención")
	}
	if !stop.Load() {
		t.Fatal("se perdió señal")
	}
	stop.Store(false)
	next := stop.Context()
	if stop.Load() || next.Err() != nil || old.Err() != context.Canceled {
		t.Fatal("cancelación contaminó la operación siguiente")
	}
	stop.Store(true)
	if next.Err() != context.Canceled {
		t.Fatal("la segunda operación no canceló")
	}
}

type cancelTransport func(*http.Request) (*http.Response, error)

func (f cancelTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type stalledPOBody struct {
	ctx     context.Context
	started chan struct{}
	calls   int
}

func (b *stalledPOBody) Read(p []byte) (int, error) {
	b.calls++
	if b.calls == 1 {
		return copy(p, "partial zip"), nil
	}
	close(b.started)
	<-b.ctx.Done()
	return 0, b.ctx.Err()
}
func (b *stalledPOBody) Close() error { return nil }

func TestCancelDownloadRemovesPartialAndPreservesCache(t *testing.T) {
	stopRequested.Store(false)
	defer stopRequested.Store(false)
	dir := t.TempDir()
	dest := filepath.Join(dir, "PO-consolidado.zip")
	if e := os.WriteFile(dest, []byte("previous valid cache"), 0600); e != nil {
		t.Fatal(e)
	}
	started := make(chan struct{})
	requests := 0
	// The real HTTPS whitelist is exercised; the transport is in memory.
	client := &http.Client{Transport: cancelTransport(func(req *http.Request) (*http.Response, error) {
		requests++
		if !poOfficial(req.URL) {
			return nil, errors.New("URL no oficial")
		}
		return &http.Response{StatusCode: 200, Body: &stalledPOBody{ctx: req.Context(), started: started}, Request: req, Header: make(http.Header), ContentLength: -1}, nil
	})}
	done := make(chan error, 1)
	go func() {
		_, _, e := downloadPOWithClient("https://www.dtpm.cl/descargas/test.zip", dir, func(string) {}, client)
		done <- e
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("no comenzó lectura bloqueada")
	}
	stopRequested.Store(true)
	select {
	case e := <-done:
		if !errors.Is(e, context.Canceled) {
			t.Fatalf("resultado %v", e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("descarga no canceló")
	}
	if requests != 1 {
		t.Fatalf("peticiones=%d", requests)
	}
	assertExportBytes(t, dest, "previous valid cache")
	assertNoExportTemps(t, dir)
	// New generation succeeds, without inheriting previous cancellation.
	stopRequested.Store(false)
	nextDir := t.TempDir()
	client.Transport = cancelTransport(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("new zip")), Request: req, Header: make(http.Header), ContentLength: 7}, nil
	})
	got, _, e := downloadPOWithClient("https://www.dtpm.cl/descargas/test.zip", nextDir, func(string) {}, client)
	if e != nil {
		t.Fatal(e)
	}
	assertExportBytes(t, got, "new zip")
	assertNoExportTemps(t, nextDir)
}
func TestCancelDiscoveryDoesNotTryAlternate(t *testing.T) {
	stopRequested.Store(false)
	defer stopRequested.Store(false)
	started := make(chan struct{})
	requests := 0
	client := &http.Client{Transport: cancelTransport(func(req *http.Request) (*http.Response, error) {
		requests++
		return &http.Response{StatusCode: 200, Body: &stalledPOBody{ctx: req.Context(), started: started}, Request: req, Header: make(http.Header), ContentLength: -1}, nil
	})}
	dir := t.TempDir()
	done := make(chan error, 1)
	go func() { _, _, e := downloadPOWithClient("", dir, func(string) {}, client); done <- e }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("sin petición")
	}
	stopRequested.Store(true)
	select {
	case e := <-done:
		if !errors.Is(e, context.Canceled) {
			t.Fatal(e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("consulta no canceló")
	}
	if requests != 1 {
		t.Fatalf("consulta alterna innecesaria después de cancelar: %d", requests)
	}
}

type stoppingReader struct{}

func (stoppingReader) Read(p []byte) (int, error) {
	stopRequested.Store(true)
	return copy(p, "data"), io.EOF
}

type stoppingWriter struct{}

func (stoppingWriter) Write(p []byte) (int, error) { stopRequested.Store(true); return len(p), nil }

type shortWriter struct{}

func (shortWriter) Write(p []byte) (int, error) { return len(p) - 1, nil }

func TestCancelableCopiesCheckAfterReadAndWrite(t *testing.T) {
	defer stopRequested.Store(false)
	stopRequested.Store(false)
	dst := new(bytes.Buffer)
	if e := poCopy(dst, stoppingReader{}, 100, nil); !errors.Is(e, context.Canceled) || dst.Len() != 0 {
		t.Fatalf("se escribió tras cancelar: %v, %d", e, dst.Len())
	}
	stopRequested.Store(false)
	if e := poCopy(stoppingWriter{}, strings.NewReader("data"), 100, nil); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	stopRequested.Store(false)
	if e := poCopy(shortWriter{}, strings.NewReader("data"), 100, nil); !errors.Is(e, io.ErrShortWrite) {
		t.Fatal(e)
	}
	stopRequested.Store(false)
	if f, e := openWorkbookReader(stoppingReader{}); !errors.Is(e, context.Canceled) || f != nil {
		t.Fatalf("Excel parcial: %v %v", f, e)
	}
}
func TestCancelableWorkbookRowsPreserveExcelizeSemantics(t *testing.T) {
	stopRequested.Store(false)
	defer stopRequested.Store(false)
	f := excelize.NewFile()
	defer f.Close()
	if e := f.SetCellValue("Sheet1", "B2", "value"); e != nil {
		t.Fatal(e)
	}
	if e := f.SetCellValue("Sheet1", "D5", 0.25); e != nil {
		t.Fatal(e)
	}
	id, e := f.NewStyle(&excelize.Style{NumFmt: 21})
	if e != nil {
		t.Fatal(e)
	}
	if e = f.SetCellStyle("Sheet1", "D5", "D5", id); e != nil {
		t.Fatal(e)
	}
	for _, opts := range []excelize.Options{{RawCellValue: true}, {RawCellValue: false}} {
		want, e := f.GetRows("Sheet1", opts)
		if e != nil {
			t.Fatal(e)
		}
		got, e := workbookRows(f, "Sheet1", opts)
		if e != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("filas %v esperadas %v (%v)", got, want, e)
		}
	}
	stopRequested.Store(true)
	if got, e := workbookRows(f, "Sheet1"); !errors.Is(e, context.Canceled) || got != nil {
		t.Fatalf("tabla parcial: %v %v", got, e)
	}
}
func TestStopAfterStageWritePreservesDestinationAndCleans(t *testing.T) {
	stopRequested.Store(false)
	defer stopRequested.Store(false)
	dir := t.TempDir()
	dest := filepath.Join(dir, "old.xlsx")
	exportFixtureWrite(t, dest, "prior")
	e := writeExport(dest, true, func(stage string) error {
		exportFixtureWrite(t, stage, "new")
		stopRequested.Store(true)
		return nil
	})
	if !errors.Is(e, context.Canceled) {
		t.Fatalf("publicación inesperada: %v", e)
	}
	assertExportBytes(t, dest, "prior")
	assertNoExportTemps(t, dir)
}
