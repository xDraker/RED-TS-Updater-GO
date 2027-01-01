package main

import (
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// The published Dec 12 archive is covered by the DTPM's PO 2026 index
// (01/01/2026 to 31/12/2026), verified separately from any ZIP members.
const po2026RosterSource = "https://www.dtpm.cl/index.php/programas-de-operaciones/programas-de-operacion-2026-vigente-entre-el-01-01-2026-y-31-12-2026"

func officialPOInventory(address string) []string {
	u, err := url.Parse(address)
	if err != nil || !poOfficial(u) || u.Path != "/descargas/poss26/PO-vigente_12Dic2026.zip" || u.RawQuery != "" {
		return nil
	}
	return []string{"2", "3", "4", "5", "8", "9", "10", "11", "12", "13", "14", "15", "16", "18", "19"}
}

type poInput struct {
	archive  string
	expected []string
	source   string
}

// In full mode, a unit folder or non-Excel annex is also evidence of that
// unit's presence, but never a substitute for its required Excel annex.
func (input poInput) observeDeclaredUnit(seen map[string]bool) func(string) {
	declared := map[string]bool{}
	for _, unit := range input.expected {
		declared[unit] = true
	}
	return func(name string) {
		if len(declared) > 0 {
			if u := poUnit(name); declared[u] {
				seen[u] = true
			}
		}
	}
}

func parsePOInventory(value string) ([]string, error) {
	tokens := strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\r' || r == '\n'
	})
	if len(tokens) == 0 && strings.TrimSpace(value) != "" {
		return nil, fmt.Errorf("indique unidades esperadas separadas por comas, por ejemplo U2,U8")
	}
	return validatePOInventory(tokens)
}

func validatePOInventory(tokens []string) ([]string, error) {
	var units []string
	seen := map[string]bool{}
	for _, token := range tokens {
		u := poNumber(token)
		if u == "" {
			return nil, fmt.Errorf("unidad esperada inválida: %q (ejemplo: U2,U8)", token)
		}
		if seen[u] {
			return nil, fmt.Errorf("unidad esperada repetida: U%s", u)
		}
		seen[u] = true
		units = append(units, u)
	}
	sortPOUnits(units)
	return units, nil
}

func sortPOUnits(units []string) {
	sort.Slice(units, func(i, j int) bool {
		a, _ := strconv.Atoi(units[i])
		b, _ := strconv.Atoi(units[j])
		return a < b
	})
}

func preparePOInput(source, dir string, declared []string, log func(string)) (poInput, error) {
	expected, err := validatePOInventory(declared)
	if err != nil {
		return poInput{}, err
	}
	source = strings.TrimSpace(source)
	archive := source
	var publishedSource string
	if source == "" || strings.HasPrefix(strings.ToLower(source), "https://") {
		var address string
		archive, address, err = downloadPO(source, dir, log)
		if err != nil {
			return poInput{}, err
		}
		publishedSource = address
		if official := officialPOInventory(address); len(official) > 0 {
			if len(expected) > 0 && strings.Join(expected, ",") != strings.Join(official, ",") {
				return poInput{}, fmt.Errorf("la nómina declarada no coincide con la nómina oficial del PO de diciembre 2026")
			}
			expected = official
			log("Nómina DTPM 2026 verificada: " + po2026RosterSource)
		} else if len(expected) == 0 {
			log("ADVERTENCIA: cobertura del PO no verificada; no hay nómina oficial reconocida para este ZIP. Use una nómina independiente en la pestaña PO DTPM para comprobar todas las unidades.")
		}
	} else if len(expected) == 0 {
		log("ZIP local en modo parcial: se validan las unidades presentes; no se verifica la cobertura del PO completo.")
	}
	if len(expected) > 0 {
		log("Nómina esperada: U" + strings.Join(expected, ", U"))
	}
	return poInput{archive: archive, expected: expected, source: publishedSource}, nil
}

// Partial mode still checks units that appear. Full mode additionally checks
// the independent roster, so an absent unit cannot make itself invisible.
func checkPOCoverage(expected []string, seen, present map[string]bool, annex func(string) int, include func(string) bool) error {
	required := map[string]bool{}
	for _, u := range expected {
		if include(u) {
			required[u] = true
		}
	}
	units := map[string]bool{}
	for u := range required {
		units[u] = true
	}
	for u := range seen {
		if include(u) {
			units[u] = true
		}
	}
	for u := range present {
		if include(u) {
			units[u] = true
		}
	}
	order := make([]string, 0, len(units))
	for u := range units {
		order = append(order, u)
	}
	sortPOUnits(order)
	var absent, missing, unexpected []string
	for _, u := range order {
		label := fmt.Sprintf("U%s (Anexo %d)", u, annex(u))
		switch {
		case len(expected) > 0 && !required[u] && present[u]:
			unexpected = append(unexpected, "U"+u)
		case required[u] && !seen[u] && !present[u]:
			absent = append(absent, label)
		case !present[u]:
			missing = append(missing, label)
		}
	}
	var errors []string
	if len(absent) > 0 {
		errors = append(errors, "unidades ausentes: "+strings.Join(absent, ", "))
	}
	if len(missing) > 0 {
		errors = append(errors, "faltan anexos requeridos en unidades presentes: "+strings.Join(missing, ", "))
	}
	if len(unexpected) > 0 {
		errors = append(errors, "unidades no declaradas: "+strings.Join(unexpected, ", "))
	}
	if len(errors) > 0 {
		return fmt.Errorf("cobertura PO: %s", strings.Join(errors, "; "))
	}
	return nil
}
