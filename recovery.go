package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// This file is a recovery aid, never an instruction to overwrite a user's file.
// An interrupted publication can leave a mix of previous and new destinations.
type recoveryEntry struct {
	Destination string
	Prepared    string
	Previous    string
}

func beginRecovery(jobs []stagedExport) (string, error) {
	if len(jobs) < 2 {
		return "", nil
	}
	dir := filepath.Dir(jobs[0].path)
	entries := make([]recoveryEntry, len(jobs))
	for i, j := range jobs {
		for _, pair := range []struct {
			src string
			dst *string
		}{{j.path, &entries[i].Destination}, {j.stage, &entries[i].Prepared}, {j.backup, &entries[i].Previous}} {
			if pair.src != "" {
				p, e := filepath.Abs(pair.src)
				if e != nil {
					return "", e
				}
				*pair.dst = p
			}
		}
	}
	f, e := os.CreateTemp(dir, ".redts-recovery-*.json")
	if e != nil {
		return "", e
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	e = enc.Encode(entries)
	if e == nil {
		e = f.Sync()
	}
	if ce := f.Close(); e == nil {
		e = ce
	}
	if e != nil {
		os.Remove(f.Name())
		return "", e
	}
	return f.Name(), nil
}
