package main

import (
	"archive/zip"
	"fmt"
	"sort"
)

type poChoice struct {
	Name, Unit string
	Annex      int
}

func listPOChoices(archive, dir string) ([]poChoice, error) {
	var choices []poChoice
	seen := map[string]bool{}
	budget := poMaxBytes
	err := poWalk(archive, "", dir, 0, &budget, func(_ *zip.File, name string) error {
		u, a := poUnit(name), poAnnex(name)
		if u == "" || a != poExpected(u) {
			return nil
		}
		if seen[name] {
			return fmt.Errorf("miembro duplicado: %s", name)
		}
		seen[name] = true
		choices = append(choices, poChoice{name, u, a})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(choices, func(i, j int) bool { return choices[i].Name < choices[j].Name })
	return choices, nil
}

func eligiblePOChoice(c poChoice, tab int, include8 bool) bool {
	return tab == 1 && c.Annex == 8 || tab == 2 && (c.Annex == 4 || include8 && c.Annex == 8)
}
