//go:build !windows

package main

import "os"

func moveExport(src, dst string, replace bool) error {
	if replace {
		return os.Rename(src, dst)
	}
	// Staging and destination are on the same filesystem. The caller cleans the
	// staging link; publishing with Link cannot clobber a newly created file.
	return os.Link(src, dst)
}

func snapshotExport(_ string, info os.FileInfo) (os.FileInfo, error) { return info, nil }
