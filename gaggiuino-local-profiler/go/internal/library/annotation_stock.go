package library

import (
	"errors"
	"strings"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// ApplyAnnotationStock books the milk and frozen-portion side effects of one
// annotation change (#1411). Everything is derived from prev and next — the
// server never trusts client-sent absolute stock values — and the whole change
// runs inside one library Update, so it lands with the annotation save that
// triggered it (cmd/server installs this through shots.SetAnnotationStockHook).
//
// Stock is floored at 0, so a booking can take less than the drink or portion
// asks for. next therefore records what was really taken (milkBookedMl,
// frozenPortionBooked), and undoing the choice gives back exactly that. An
// older annotation without a record gives back the full amount.
func ApplyAnnotationStock(repo *Repository, menu func() ([]Entity, error), prev, next map[string]any) error {
	prevDrink := annotationText(prev["drinkType"])
	nextDrink := annotationText(next["drinkType"])
	prevMilk := annotationID(prev["milkType"])
	nextMilk := annotationID(next["milkType"])
	prevPortion := annotationID(prev["frozenPortionId"])
	nextPortion := annotationID(next["frozenPortionId"])

	milkChanged := prevDrink != nextDrink || prevMilk != nextMilk
	portionChanged := prevPortion != nextPortion
	if !milkChanged && !portionChanged {
		return nil
	}

	var bookBackMl, deductMl float64
	if milkChanged {
		items, err := menu()
		if err != nil {
			return err
		}
		if prevMilk != 0 {
			bookBackMl = drinkMilkMl(items, prevDrink)
			if booked, ok := prev[milkBookedKey].(float64); ok && booked >= 0 {
				bookBackMl = booked
			}
		}
		if nextMilk != 0 {
			deductMl = drinkMilkMl(items, nextDrink)
		}
	}

	var milkBooked float64
	portionBooked := true
	err := repo.Update(func(lib *Library) error {
		changed := false
		if bookBackMl > 0 {
			if _, found := addMilkStock(lib, prevMilk, bookBackMl); found {
				changed = true
			}
		}
		if deductMl > 0 {
			if delta, found := addMilkStock(lib, nextMilk, -deductMl); found {
				changed = true
				milkBooked = -delta
			}
		}
		if portionChanged {
			if prevPortion != 0 && prev[portionBookedKey] != false {
				if _, found := addPortionRemaining(lib, prevPortion, +1); found {
					changed = true
				}
			}
			if nextPortion != 0 {
				if delta, found := addPortionRemaining(lib, nextPortion, -1); found {
					changed = true
					portionBooked = delta != 0
				}
			}
		}
		if !changed {
			return ErrSkipSave
		}
		return nil
	})
	if err != nil && !errors.Is(err, ErrSkipSave) {
		return err
	}
	if milkChanged {
		delete(next, milkBookedKey)
		if deductMl > 0 {
			next[milkBookedKey] = milkBooked
		}
	}
	if portionChanged {
		delete(next, portionBookedKey)
		if !portionBooked {
			next[portionBookedKey] = false
		}
	}
	return nil
}

// The server-owned annotation keys ApplyAnnotationStock keeps its record in.
// portionBookedKey is only stored, as false, when an empty portion was chosen.
const (
	milkBookedKey    = shots.AnnotationMilkBookedKey
	portionBookedKey = shots.AnnotationPortionBookedKey
)

// annotationText reads an annotation string field, trimming surrounding
// whitespace; any non-string value reads as "".
func annotationText(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

// annotationID reads an annotation id field; a missing, unparseable or
// non-positive value reads as 0 ("no value").
func annotationID(v any) int64 {
	id, ok := jsParseIntLoose(v)
	if !ok || id <= 0 {
		return 0
	}
	return id
}

// drinkMilkMl returns the milk a menu drink consumes, 0 when the drink is
// unknown or declares no milk.
func drinkMilkMl(menu []Entity, drinkType string) float64 {
	if drinkType == "" {
		return 0
	}
	for _, item := range menu {
		id, _ := item["id"].(string)
		if id != drinkType {
			continue
		}
		ml, ok := jsParseFloat(item["milkMl"])
		if !ok || ml <= 0 {
			return 0
		}
		return ml
	}
	return 0
}

// addMilkStock applies deltaMl to the milk's stock, floored at 0, and stamps
// updatedAt. It returns the change that really happened, and false when no milk
// has that id.
func addMilkStock(lib *Library, id int64, deltaMl float64) (float64, bool) {
	idx := findEntityIndex(lib.Milks, id)
	if idx == -1 {
		return 0, false
	}
	m := lib.Milks[idx]
	before := floatOrZero(m["stockMl"])
	stock := before + deltaMl
	if stock < 0 {
		stock = 0
	}
	m["stockMl"] = stock
	m["updatedAt"] = time.Now().UnixMilli()
	return stock - before, true
}

// addPortionRemaining applies delta to the frozen portion's remainingCount,
// clamped to [0, portionCount], mirroring the adjustFrozenPortion handler: a
// portion that reaches 0 with no thawedAt gets one stamped, and a positive
// count clears it. Portion ids are unique across beans, so every bean is
// searched. It returns the change that really happened, and false when no bean
// has the portion.
func addPortionRemaining(lib *Library, portionID, delta int64) (int64, bool) {
	for _, bean := range lib.Beans {
		p := findFrozenPortion(bean, portionID, false)
		if p == nil {
			continue
		}
		count, _ := jsParseIntLoose(p["portionCount"])
		cur, ok := jsParseIntLoose(p["remainingCount"])
		if !ok {
			cur = count
		}
		rc := min(max(cur+delta, 0), count)
		p["remainingCount"] = rc
		if rc == 0 {
			if _, thawed := p["thawedAt"]; !thawed {
				p["thawedAt"] = newID()
			}
		} else {
			delete(p, "thawedAt")
		}
		return rc - cur, true
	}
	return 0, false
}
