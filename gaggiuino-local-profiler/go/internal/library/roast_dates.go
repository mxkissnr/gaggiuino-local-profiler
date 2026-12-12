package library

import (
	"errors"
	"fmt"
	"strings"
)

// isoRoastDate rewrites a readable non-ISO roast date ("12.06.2026") as
// YYYY-MM-DD (#2426). An empty, already-ISO or unreadable value comes back
// unchanged with changed false, so no user text is lost.
func isoRoastDate(raw string) (iso string, changed bool) {
	s := strings.TrimSpace(raw)
	if s == "" || (len(s) == 10 && roastDateISORe.MatchString(s)) {
		return raw, false
	}
	year, month, day, ok := parseRoastDate(s)
	if !ok {
		return raw, false
	}
	return fmt.Sprintf("%04d-%02d-%02d", year, int(month), day), true
}

// normalizeRoastDateField rewrites e["roastDate"] in place; 1 when it changed.
func normalizeRoastDateField(e Entity) int {
	s, _ := e["roastDate"].(string)
	iso, changed := isoRoastDate(s)
	if !changed {
		return 0
	}
	e["roastDate"] = iso
	return 1
}

// NormalizeRoastDates is the #2426 pass over every bean and bag roast date.
// Idempotent; cmd/server runs it at every start and the backup restore after
// a restore. Returns how many dates it rewrote.
func NormalizeRoastDates(repo *Repository) (int, error) {
	n := 0
	err := repo.Update(func(lib *Library) error {
		n = 0
		for _, bean := range lib.Beans {
			n += normalizeRoastDateField(bean)
			bags, _ := bean["bags"].([]any)
			for _, raw := range bags {
				if bag, ok := raw.(Entity); ok {
					n += normalizeRoastDateField(bag)
				}
			}
		}
		if n == 0 {
			return ErrSkipSave
		}
		return nil
	})
	if errors.Is(err, ErrSkipSave) {
		return 0, nil
	}
	return n, err
}
