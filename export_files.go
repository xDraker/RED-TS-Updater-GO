package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type stagedExport struct {
	path, stage, backup string
	before, after       os.FileInfo
}

func exportIdentity(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("el destino no es un archivo regular: %s", path)
	}
	return snapshotExport(path, info)
}

func protectExportInputs(path string, inputs ...string) error {
	dest, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	current, err := exportIdentity(dest)
	if err != nil {
		return err
	}
	for _, input := range inputs {
		input = strings.TrimSpace(input)
		if input == "" || strings.HasPrefix(strings.ToLower(input), "https://") {
			continue
		}
		p, err := filepath.Abs(input)
		if err != nil {
			return err
		}
		if dest == p || runtime.GOOS == "windows" && strings.EqualFold(dest, p) {
			return fmt.Errorf("la salida no puede sobrescribir un archivo de entrada: %s", path)
		}
		if current != nil {
			src, err := os.Stat(p)
			if err == nil && src.Mode().IsRegular() {
				src, err = snapshotExport(p, src)
			}
			if err == nil && os.SameFile(current, src) {
				return fmt.Errorf("la salida corresponde a un archivo de entrada: %s", path)
			}
			if err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	return nil
}

func stageExport(path string, write func(string) error) (string, error) {
	if err := checkStop(); err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".redts-*"+filepath.Ext(path))
	if err != nil {
		return "", err
	}
	stage := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			os.Remove(stage)
		}
	}()
	if err = tmp.Close(); err != nil {
		return "", err
	}
	if err = write(stage); err != nil {
		return "", err
	}
	f, err := os.OpenFile(stage, os.O_RDWR, 0)
	if err != nil {
		return "", err
	}
	err = f.Sync()
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return "", err
	}
	ok = true
	return stage, nil
}

// Set once by the desktop entry point. Library and test callers default to refusal.
var confirmReplacement func(string) bool

func prepareExport(path string, overwrite bool, inputs ...string) (stagedExport, error) {
	j := stagedExport{path: path}
	if err := protectExportInputs(path, inputs...); err != nil {
		return j, err
	}
	info, err := exportIdentity(path)
	if err == nil && info != nil && !overwrite {
		if confirmReplacement == nil || !confirmReplacement(path) {
			err = fmt.Errorf("destino existente, no se reemplazó: %s", path)
		}
	}
	j.before = info
	return j, err
}

func sameExport(a, b os.FileInfo) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

func (j stagedExport) verifyDestination() error {
	now, err := exportIdentity(j.path)
	if err != nil {
		return err
	}
	if !sameExport(j.before, now) {
		return fmt.Errorf("el destino cambió desde que comenzó la exportación: %s", j.path)
	}
	return nil
}

func backupExport(j stagedExport) (string, error) {
	return stageExport(j.path, func(p string) error {
		in, err := os.Open(j.path)
		if err != nil {
			return err
		}
		defer in.Close()
		actual, err := in.Stat()
		if err != nil {
			return err
		}
		if !sameExport(j.before, actual) {
			return fmt.Errorf("el destino cambió: %s", j.path)
		}
		out, err := os.OpenFile(p, os.O_WRONLY|os.O_TRUNC, 0600)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, in)
		if e := out.Close(); err == nil {
			err = e
		}
		return err
	})
}

func writeExport(path string, overwrite bool, write func(string) error, inputs ...string) error {
	j, err := prepareExport(path, overwrite, inputs...)
	if err != nil {
		return err
	}
	j.stage, err = stageExport(path, write)
	if err != nil {
		return err
	}
	defer os.Remove(j.stage)
	return publishExports([]stagedExport{j})
}

// Each file is published in one filesystem operation. Multiple paths do not
// form a filesystem transaction: roll back completed moves on detected failure.
func publishExports(jobs []stagedExport) error {
	defer func() {
		for _, j := range jobs {
			if j.backup != "" {
				os.Remove(j.backup)
			}
		}
	}()
	for i := range jobs {
		j := &jobs[i]
		if err := checkStop(); err != nil {
			return err
		}
		if err := j.verifyDestination(); err != nil {
			return err
		}
		var err error
		j.after, err = exportIdentity(j.stage)
		if err != nil {
			return err
		}
		if j.after == nil {
			return fmt.Errorf("falta el archivo preparado: %s", j.path)
		}
		if len(jobs) > 1 && j.before != nil {
			j.backup, err = backupExport(*j)
			if err != nil {
				return err
			}
		}
	}
	journal, e := beginRecovery(jobs)
	if e != nil {
		return fmt.Errorf("registro de recuperación: %w", e)
	}
	keepJournal := false
	defer func() {
		if journal != "" && !keepJournal {
			os.Remove(journal)
		}
	}()
	for i, j := range jobs {
		err := checkStop()
		if err == nil {
			err = j.verifyDestination()
		}
		if err == nil {
			err = moveExport(j.stage, j.path, j.before != nil)
		}
		if err != nil {
			var rollback []error
			for k := i - 1; k >= 0; k-- {
				done := &jobs[k]
				actual, e := exportIdentity(done.path)
				if e == nil && !sameExport(done.after, actual) {
					e = fmt.Errorf("el archivo publicado cambió")
				}
				if e == nil {
					if done.backup != "" {
						e = moveExport(done.backup, done.path, true)
					} else {
						e = os.Remove(done.path)
					}
				}
				if e != nil {
					detail := ""
					if done.backup != "" {
						detail = "; copia original en " + done.backup
						done.backup = ""
					}
					rollback = append(rollback, fmt.Errorf("%s: %v%s", done.path, e, detail))
				}
			}
			if len(rollback) > 0 {
				keepJournal = true
				return fmt.Errorf("no se pudo publicar %s: %v. Restauración incompleta. Revise %s: %w", j.path, err, journal, errors.Join(rollback...))
			}
			return fmt.Errorf("no se pudo publicar %s: %w", j.path, err)
		}
	}
	return nil
}
