package main

import (
	"io"
	"os"
	"path/filepath"

	"github.com/xuri/excelize/v2"
)

// Keep Excelize's open/format semantics, with cancellable file reads and
// cleanup for partially initialized workbooks. Decoding a single XLSX part
// inside Excelize is still a safe point, not an interruptible API.
func openWorkbookReader(r io.Reader) (*excelize.File, error) {
	if e := checkStop(); e != nil {
		return nil, e
	}
	f, e := excelize.OpenReader(stoppableReader{r})
	if e == nil {
		e = checkStop()
	}
	if e != nil {
		if f != nil {
			_ = f.Close()
		}
		return nil, e
	}
	return f, nil
}
func openWorkbookFile(path string) (*excelize.File, error) {
	if e := checkStop(); e != nil {
		return nil, e
	}
	r, e := os.Open(filepath.Clean(path))
	if e != nil {
		return nil, e
	}
	f, e := openWorkbookReader(r)
	closeErr := r.Close()
	if e == nil {
		e = closeErr
	}
	if e != nil {
		if f != nil {
			_ = f.Close()
		}
		return nil, e
	}
	f.Path = path
	return f, nil
}

// Preserve GetRows' row positions, omitted trailing empty rows and options,
// while checking cancellation and propagating iterator and close errors.
// Do not turn a canceled/malformed read into a successful partial table.
func workbookRows(f *excelize.File, sheet string, opts ...excelize.Options) (result [][]string, err error) {
	if err = checkStop(); err != nil {
		return nil, err
	}
	rows, e := f.Rows(sheet)
	if e != nil {
		return nil, e
	}
	defer func() {
		if e := rows.Close(); err == nil && e != nil {
			result = nil
			err = e
		}
	}()
	result = make([][]string, 0, 64)
	current, last := 0, 0
	for {
		if err = checkStop(); err != nil {
			return nil, err
		}
		if !rows.Next() {
			break
		}
		current++
		row, e := rows.Columns(opts...)
		if e != nil {
			return nil, e
		}
		if len(row) > 0 {
			if gaps := current - last - 1; gaps > 0 {
				result = append(result, make([][]string, gaps)...)
			}
			result = append(result, row)
			last = current
		}
	}
	if e = rows.Error(); e != nil {
		return nil, e
	}
	if e = checkStop(); e != nil {
		return nil, e
	}
	return result, nil
}
