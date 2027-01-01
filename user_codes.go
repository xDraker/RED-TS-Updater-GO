package main

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/xuri/excelize/v2"
)

type userCodeKey struct{ unit, ts string }

// Keep raw spelling as the value; compare codes without case differences.
type userCodeIndex map[userCodeKey]map[string]string

func putUserCode(options map[string]string, raw string) {
	code := strings.TrimSpace(raw)
	if code == "" {
		return
	}
	key := strings.ToUpper(code)
	if old, exists := options[key]; !exists || code < old {
		options[key] = code
	}
}

func userKey(unit, ts string) userCodeKey {
	return userCodeKey{strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(unit)), "U"), strings.ToUpper(strings.TrimSpace(ts))}
}

func (codes userCodeIndex) add(unit, ts, code string) {
	k := userKey(unit, ts)
	code = strings.TrimSpace(code)
	if k.unit == "" || k.ts == "" || code == "" {
		return
	}
	if codes[k] == nil {
		codes[k] = map[string]string{}
	}
	putUserCode(codes[k], code)
}

func (codes userCodeIndex) readReferences(refs []string) error {
	for _, path := range refs {
		if path == "" {
			continue
		}
		if strings.EqualFold(filepath.Ext(path), ".zip") {
			if err := scanArchivedUserCodes(path, false, codes.add); err != nil {
				return err
			}
			continue
		}
		f, err := openWorkbookFile(path)
		if err != nil {
			return err
		}
		err = scanUserCodes(f, codes.add)
		f.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

type userCodeIssue struct {
	userCodeKey
	departures int
	candidates []string
}

type userCodeBlock struct {
	issues      []userCodeIssue
	recoveryErr error
}

func (b *userCodeBlock) Error() string {
	msg := fmt.Sprintf("No se exportaron horarios: %d servicios sin Código Usuario único", len(b.issues))
	if b.recoveryErr != nil {
		msg += fmt.Sprintf(". No se pudo comprobar el PO vigente: %v", b.recoveryErr)
	}
	return msg
}

// Validate every operative row against all available evidence before any output.
// Preserve supplied codes; fill blanks only when there is exactly one option.
func validateUserCodes(rows, embedded []Departure, refs []string, fallback func(userCodeIndex, func(string)) error, log func(string)) error {
	codes := make(userCodeIndex)
	for _, source := range [][]Departure{rows, embedded} {
		for _, d := range source {
			if err := checkStop(); err != nil {
				return err
			}
			codes.add(d[0], d[1], d[2])
		}
	}
	if err := codes.readReferences(refs); err != nil {
		return err
	}
	var recoveryErr error
	for _, d := range rows {
		if err := checkStop(); err != nil {
			return err
		}
		if fallback != nil && strings.TrimSpace(d[2]) == "" && len(codes[userKey(d[0], d[1])]) == 0 {
			log("Buscando equivalencias faltantes en Anexos 1 y 3 del PO vigente")
			recoveryErr = fallback(codes, log)
			if errors.Is(recoveryErr, context.Canceled) {
				return recoveryErr
			}
			break
		}
	}

	issues := map[userCodeKey]userCodeIssue{}
	filled := 0
	for i, d := range rows {
		if err := checkStop(); err != nil {
			return err
		}
		key := userKey(d[0], d[1])
		options := codes[key]
		if len(options) == 1 {
			if strings.TrimSpace(d[2]) == "" {
				for _, code := range options {
					rows[i][2] = code
				}
				filled++
			}
			continue
		}
		issue, exists := issues[key]
		if !exists {
			issue.userCodeKey = key
			for _, code := range options {
				issue.candidates = append(issue.candidates, code)
			}
			sort.Strings(issue.candidates)
		}
		issue.departures++
		issues[key] = issue
	}
	log(fmt.Sprintf("Códigos recuperados: %d salidas", filled))
	if len(issues) == 0 {
		return nil
	}
	block := &userCodeBlock{recoveryErr: recoveryErr}
	for _, issue := range issues {
		block.issues = append(block.issues, issue)
	}
	sort.Slice(block.issues, func(i, j int) bool {
		a, b := block.issues[i], block.issues[j]
		if a.unit != b.unit {
			return a.unit < b.unit
		}
		return a.ts < b.ts
	})
	return block
}

func recoverOfficialUsers(codes userCodeIndex, log func(string)) error {
	dir, err := os.MkdirTemp("", "redts-codes-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	archive, err := poDownload("", dir, log)
	if err != nil {
		return err
	}
	// Don't use incomplete evidence if an official archive could not be read.
	pending := make(userCodeIndex)
	if err := scanArchivedUserCodes(archive, true, pending.add); err != nil {
		return err
	}
	for key, candidates := range pending {
		for _, code := range candidates {
			codes.add(key.unit, key.ts, code)
		}
	}
	return nil
}

func scanArchivedUserCodes(path string, onlyMappings bool, add func(string, string, string)) error {
	dir, err := os.MkdirTemp("", "redts-ref-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	budget := poMaxBytes
	return poWalk(path, "", dir, 0, &budget, func(entry *zip.File, name string) error {
		if annex := poAnnex(name); onlyMappings && annex != 1 && annex != 3 {
			return nil
		}
		if entry.UncompressedSize64 > 512<<20 {
			return fmt.Errorf("Excel demasiado grande: %s", name)
		}
		r, err := entry.Open()
		if err != nil {
			return err
		}
		defer r.Close()
		f, err := openWorkbookReader(r)
		if err != nil {
			return err
		}
		defer f.Close()
		return scanUserCodes(f, add)
	})
}

// Save only a diagnostic workbook, next to the destination selected in the GUI.
// This is deliberately outside ZIP and integrated PO staging directories.
func reportBlockedUserCodes(err error, destination string) error {
	var block *userCodeBlock
	if !errors.As(err, &block) {
		return err
	}
	path, reportErr := saveUserCodeReport(block, filepath.Dir(destination))
	if reportErr != nil {
		return fmt.Errorf("%w. No se pudo guardar Control códigos: %v", err, reportErr)
	}
	return fmt.Errorf("%w. Informe: %s", err, path)
}

func saveUserCodeReport(block *userCodeBlock, dir string) (string, error) {
	f := excelize.NewFile()
	defer f.Close()
	const sheet = "Control códigos"
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return "", err
	}
	header := []interface{}{"Unidad", "Código TS", "Salidas del servicio", "Estado", "Códigos encontrados"}
	if err := f.SetSheetRow(sheet, "A1", &header); err != nil {
		return "", err
	}
	for i, issue := range block.issues {
		state := "Código faltante"
		if len(issue.candidates) > 1 {
			state = "Equivalencias contradictorias"
		}
		values := []interface{}{issue.unit, issue.ts, issue.departures, state, strings.Join(issue.candidates, ", ")}
		if err := f.SetSheetRow(sheet, fmt.Sprintf("A%d", i+2), &values); err != nil {
			return "", err
		}
	}
	if err := f.SetColWidth(sheet, "A", "E", 32); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	out, err := os.CreateTemp(dir, "Control códigos - *.xlsx")
	if err != nil {
		return "", err
	}
	path := out.Name()
	writeErr := f.Write(out)
	if err := errors.Join(writeErr, out.Close()); err != nil {
		os.Remove(path)
		return "", err
	}
	return path, nil
}
