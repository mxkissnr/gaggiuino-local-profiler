package library

import (
	"errors"
	"math"
	"sort"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// This file holds the library methods the orders domain needs (getActiveBeans,
// getActiveMilks, deductMilkByName, computeBeanRemaining) — needed by
// internal/orders/service.go for GET /api/orders/active-beans,
// GET /api/orders/active-milks, and the milk-stock deduction
// OrderService.completeOrder runs. Kept in this package (not orders' own) for
// the same reason ComputeGrinderWearStats lives in service.go: only this
// package has direct Repository access to the `library` table.

// ComputeBeanRemaining returns the bean's remaining stock, with beanId-first
// with name-fallback matching, FIFO-across-tracked-bags accumulation and
// double-round. It is the single source of the "remaining" value: the
// bean-returning endpoints attach its result as remainingG, which the SPA
// reads directly, and the SSR/achievements/orders low-stock paths call it too.
//
// "Tracked bags" are every bag with a positive stock_g (falling back to
// the bean's own stock for the last bag when it has none of its own, for bags
// predating per-bag stock tracking) — not just the single last/active bag
// a simpler model assumed. A dose is attributed to whichever bag was open at
// the shot's timestamp (Bean.BagAt) and only counts against the total when
// that bag is itself tracked; there's no per-bag clamp, so a dose recorded
// against one tracked bag's period can still draw down a later tracked bag's
// stock in the running total (true FIFO).
//
// The canonical cases live in testdata/bean_remaining_cases.json, loaded by
// TestComputeBeanRemaining_SharedFixture here — add new behaviour there
// first (#1122).
func ComputeBeanRemaining(bean Entity, doseRows []shots.AnnotatedDose, allBeans []Entity) (int64, bool) {
	b := ReadBean(bean)
	doses := dosesOf(b, doseRows, allBeans)
	var consumed float64
	if len(b.Bags) == 0 {
		if !b.TracksStock() {
			return 0, false
		}
		for _, row := range doses {
			consumed += *row.Dose
		}
		return mathRoundInt(*b.StockG - float64(mathRoundInt(consumed))), true
	}

	var totalStock float64
	for _, bag := range b.Bags {
		if bag.tracked() {
			totalStock += *bag.StockG
		}
	}
	if totalStock == 0 {
		return 0, false
	}
	for _, row := range doses {
		if b.Bags[b.BagAt(row.Timestamp*1000)].tracked() {
			consumed += *row.Dose
		}
	}
	// Two separate rounds, not one round of the difference: the consumption
	// first, as the bags show it.
	return max(mathRoundInt(totalStock-float64(mathRoundInt(consumed))), 0), true
}

// dosesOf returns the doses drawn from bean: by bean id while the library
// still holds that bean, else by the coffee name, ignoring case.
func dosesOf(bean Bean, doseRows []shots.AnnotatedDose, allBeans []Entity) []shots.AnnotatedDose {
	known := make(map[int64]bool, len(allBeans))
	for _, b := range allBeans {
		if id, ok := idOf(b, "id"); ok {
			known[id] = true
		}
	}
	name := lowerOrEmpty(bean.Name)
	var out []shots.AnnotatedDose
	for _, row := range doseRows {
		if row.Dose == nil || *row.Dose == 0 {
			continue
		}
		if row.BeanID != nil && known[*row.BeanID] {
			if *row.BeanID != bean.ID {
				continue
			}
		} else if lowerOrEmpty(row.Coffee) != name {
			continue
		}
		out = append(out, row)
	}
	return out
}

// mathRoundInt implements JS's Math.round as an int64 result: round-half-up
// (ties round toward +Infinity), unlike Go's math.Round (round-half-away-
// from-zero). Doses and stock are never negative in practice (parseFloat
// (dose)||0, stock_g is a non-negative field), so this only needs to be
// correct for that domain, same scope as service.go's roundTo1.
func mathRoundInt(f float64) int64 {
	if f >= 0 {
		return int64(f + 0.5)
	}
	return -int64(-f + 0.5)
}

// PricePerGram is the EUR price per gram of the bag that was in use at shotMs;
// ok is false without a price or a bag weight.
func PricePerGram(bean Entity, shotMs int64) (float64, bool) {
	b := ReadBean(bean)
	i := b.BagAt(shotMs)
	if i == -1 {
		return 0, false
	}
	price := b.Bags[i].PricePerGram()
	return price, price > 0
}

func strOf(v any) string {
	s, _ := v.(string)
	return s
}

func lowerOrEmptyAny(v any) string {
	return lowerOrEmpty(strOf(v))
}

// GetActiveBeans returns stock-tracked beans still in stock (remaining > 0)
// and not manually disabled, shaped for the order card.
func GetActiveBeans(lib Library, doseRows []shots.AnnotatedDose) []Entity {
	out := make([]Entity, 0, len(lib.Beans))
	for _, bean := range lib.Beans {
		remaining, ok := ComputeBeanRemaining(bean, doseRows, lib.Beans)
		// `bean.enabled !== false` — a strict inequality check against the literal
		// boolean false, not sanitizeEnabled's broader "falsy-ish" coercion (which
		// also treats the strings 'false'/'0' and the number 0 as disabled):
		// getActiveBeans() uses the narrower check, and bean.enabled is already
		// normalized to a real boolean by sanitizeEnabled at every write path, so the
		// two only diverge for a hand-edited DB row — matched exactly here anyway.
		if !ok || remaining <= 0 || bean["enabled"] == false {
			continue
		}
		origins, _ := bean["origins"].([]any)
		if len(origins) == 0 {
			origins = []any{}
			if code := strOf(bean["origin"]); code != "" {
				origins = []any{Entity{"code": code}}
			}
		}
		out = append(out, Entity{
			"id":        bean["id"],
			"name":      bean["name"],
			"roaster":   strOrNull(bean, "roaster"),
			"decaf":     boolOf(bean["decaf"]),
			"remaining": remaining,
			"notes":     strOrNull(bean, "notes"),
			"origin":    strOrNull(bean, "origin"),
			"process":   strOrNull(bean, "process"),
			"variety":   strOrNull(bean, "variety"),
			"species":   strOrNull(bean, "species"),
			"category":  categoryOrDefault(bean),
			"origins":   origins,
		})
	}
	return out
}

func categoryOrDefault(bean Entity) string {
	c := strOf(bean["category"])
	if c == "" {
		return "normal"
	}
	return c
}

// GetActiveMilks returns milks with positive stock, shaped for the order
// card.
func GetActiveMilks(lib Library) []Entity {
	out := make([]Entity, 0, len(lib.Milks))
	for _, m := range lib.Milks {
		stockMl, _ := jsParseFloat(m["stockMl"])
		if !(stockMl > 0) {
			continue
		}
		out = append(out, Entity{
			"id":        m["id"],
			"name":      m["name"],
			"emoji":     strOrNull(m, "emoji"),
			"remaining": stockMl,
		})
	}
	return out
}

// MilkIDByName returns the id of the named milk (case-insensitive), 0 when there
// is none.
func MilkIDByName(repo *Repository, name string) int64 {
	lib, err := repo.GetLibrary()
	if err != nil {
		return 0
	}
	for _, m := range lib.Milks {
		if lowerOrEmptyAny(m["name"]) == lowerOrEmpty(name) {
			return annotationID(m["id"])
		}
	}
	return 0
}

// DeductMilkByName deducts ml from the named milk: case-insensitive name
// match, clamped at 0, no-op if no match or the deduction amount isn't
// positive. Returns (Entity, true) for the updated milk on success.
func DeductMilkByName(repo *Repository, name string, ml float64) (Entity, bool, error) {
	if name == "" || !(ml > 0) {
		return nil, false, nil
	}
	key := lowerOrEmpty(name)
	var milk Entity
	err := repo.Update(func(lib *Library) error {
		idx := -1
		for i, m := range lib.Milks {
			if lowerOrEmptyAny(m["name"]) == key {
				idx = i
				break
			}
		}
		if idx == -1 {
			return ErrSkipSave
		}
		milk = lib.Milks[idx]
		stockMl, _ := jsParseFloat(milk["stockMl"])
		newStock := stockMl - ml
		if newStock < 0 {
			newStock = 0
		}
		milk["stockMl"] = newStock
		milk["updatedAt"] = time.Now().UnixMilli()
		lib.Milks[idx] = milk
		return nil
	})
	if errors.Is(err, ErrSkipSave) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return milk, true, nil
}

// BagStatus is one bag's computed (never persisted) queue position and
// consumption after replaying every dose matching its bean, in sortOrder.
type BagStatus struct {
	BagID      int64
	ConsumedG  int64
	RemainingG int64
	Current    bool
}

// SimulateBagQueue is the single source of truth for "which bag is
// current" and "how much has each bag consumed" — replaces the old
// bags[len-1]/most-recently-opened convention with a manually-orderable
// queue (see #sortOrder rework). Tracked bags (finite, non-negative
// stock_g — the trailing bag falls back to bean.stock_g exactly like
// ComputeBeanRemaining, for beans predating per-bag stock tracking) are
// sorted by effectiveSortOrder ascending. Every matching dose (chronological
// order) is drawn from the queue head; once a bag's stock_g is exhausted the
// head advances to the next bag and the remainder of that same dose is
// drawn from it too — this is what makes a shot that empties the current
// bag mid-pull correctly spill its overflow onto the next one. Untracked
// bags (no stock_g ever set) are omitted entirely: we don't know their
// capacity, so we can't say anything about their consumption or make them
// current.
//
// A dose from a frozen portion is drawn from the portion's own bag, wherever
// that is in the queue (#2607). Those doses go first, so the queue cannot use up
// a bag its portions still need; only what the bag cannot cover joins the queue.
//
// frozenPortions is deliberately NOT subtracted from a bag's available
// stock here: freezing only pauses a portion's freshness clock, so stock_g
// stays the bag's total gram count regardless of how much of it is frozen.
func SimulateBagQueue(bean Entity, doseRows []shots.AnnotatedDose, allBeans []Entity) []BagStatus {
	b := ReadBean(bean)
	type qEntry struct {
		id     int64
		sort   int64
		stockG float64
	}
	var queue []qEntry
	portionBag := map[int64]int64{}
	for _, bag := range b.Bags {
		for _, p := range bag.Portions {
			portionBag[p.ID] = bag.ID
		}
		if bag.StockG != nil && *bag.StockG >= 0 {
			queue = append(queue, qEntry{bag.ID, bag.SortOrder, *bag.StockG})
		}
	}
	if len(queue) == 0 {
		return nil
	}
	sort.SliceStable(queue, func(i, j int) bool { return queue[i].sort < queue[j].sort })

	rows := dosesOf(b, doseRows, allBeans)
	sort.Slice(rows, func(i, j int) bool { return rows[i].Timestamp < rows[j].Timestamp })

	consumed := make([]float64, len(queue))
	head := 0
	left := make([]float64, len(rows))
	for r, row := range rows {
		left[r] = *row.Dose
		bagID, ok := portionBag[row.FrozenPortionID]
		if !ok || row.FrozenPortionID == 0 {
			continue
		}
		for i := range queue {
			if queue[i].id == bagID {
				take := math.Min(left[r], queue[i].stockG-consumed[i])
				consumed[i] += take
				left[r] -= take
				break
			}
		}
	}
	for _, remainingDose := range left {
		for remainingDose > 0 && head < len(queue) {
			avail := queue[head].stockG - consumed[head]
			if avail < 0 {
				avail = 0
			}
			take := remainingDose
			if avail < take {
				take = avail
			}
			consumed[head] += take
			remainingDose -= take
			if consumed[head] >= queue[head].stockG {
				head++
			} else {
				break
			}
		}
	}
	// A bag manually zeroed out (stock_g set to exactly its own consumedG,
	// or created with stock_g:0 outright — "Als leer markieren"/"Bestand
	// anpassen" to 0) is exhausted from the moment it's saved, whether or
	// not another dose ever gets logged against it. The advance-head check
	// above only fires from inside the dose-processing loop, so a bag that
	// starts (or ends up) exhausted with no further matching doses to
	// trigger it would otherwise sit stuck at `head` forever, still
	// reporting current:true. Sweep past every already-exhausted bag once
	// more after the replay, independent of whether any dose touched it.
	for head < len(queue) && consumed[head] >= queue[head].stockG {
		head++
	}
	out := make([]BagStatus, len(queue))
	for i, e := range queue {
		roundedConsumed := mathRoundInt(consumed[i])
		// Two separate rounds, not one round of the difference:
		// Math.round(Math.max(0, Math.round(stockG) - Math.round(consumed))).
		// Same "round consumption first, then subtract" rule as
		// ComputeBeanRemaining, so a bag's remainingG agrees with the
		// bean-level value the stock line reads.
		rem := mathRoundInt(e.stockG) - roundedConsumed
		if rem < 0 {
			rem = 0
		}
		out[i] = BagStatus{
			BagID:      e.id,
			ConsumedG:  roundedConsumed,
			RemainingG: rem,
			Current:    i == head,
		}
	}
	return out
}

// decorateBeanStatus returns a copy of bean with computed, non-persisted
// status fields attached — the bean-level counterpart of getLibrary's
// existing withWearEntity grinder decoration. bean-level remainingG mirrors
// ComputeBeanRemaining (attribution-independent, so it's correct regardless
// of queue order); consumedG is the sum of SimulateBagQueue's per-bag
// consumption. Every bag gets consumedG/remainingG/current attached so the
// frontend never has to replay doseRows itself — only bags SimulateBagQueue
// could resolve (tracked ones) get these fields; untracked bags are left
// untouched.
func decorateBeanStatus(bean Entity, doseRows []shots.AnnotatedDose, allBeans []Entity) Entity {
	out := make(Entity, len(bean)+2)
	for k, v := range bean {
		out[k] = v
	}
	if remaining, ok := ComputeBeanRemaining(bean, doseRows, allBeans); ok {
		out["remainingG"] = remaining
	}
	if frozen := frozenGrams(ReadBean(bean)); frozen > 0 {
		out["frozenG"] = frozen
	}
	statuses := SimulateBagQueue(bean, doseRows, allBeans)
	if len(statuses) == 0 {
		return out
	}
	statusByID := make(map[int64]BagStatus, len(statuses))
	var totalConsumed int64
	for _, s := range statuses {
		statusByID[s.BagID] = s
		totalConsumed += s.ConsumedG
	}
	out["consumedG"] = totalConsumed
	bags := bagsOf(bean)
	newBags := make([]any, len(bags))
	for i, raw := range bags {
		bg, ok := raw.(Entity)
		if !ok {
			newBags[i] = raw
			continue
		}
		id, hasID := idOf(bg, "id")
		st, found := statusByID[id]
		if !hasID || !found {
			newBags[i] = bg
			continue
		}
		nb := make(Entity, len(bg)+3)
		for k, v := range bg {
			nb[k] = v
		}
		nb["consumedG"] = st.ConsumedG
		nb["remainingG"] = st.RemainingG
		nb["current"] = st.Current
		newBags[i] = nb
	}
	out["bags"] = newBags
	if split, ok := splitFreezerStock(ReadBean(bean), statusByID); ok {
		out["looseG"] = split.LooseG
		out["loosePct"] = split.LoosePct
		out["frozenPct"] = split.FrozenPct
		out["fullBags"] = split.FullBags
	}
	return out
}

// freezerStock splits the stock of a bean with frozen portions (#2610, #2698).
type freezerStock struct {
	LooseG    float64 // grams outside the freezer, rounded to 0.1 g
	LoosePct  float64 // LooseG as a share of the original weight
	FrozenPct float64 // the frozen grams as a share of the original weight
	FullBags  int     // bags with stock that are neither current nor frozen from
}

// splitFreezerStock reports false when nothing of a tracked bag is frozen.
// Freezing does not take a portion out of the bag's stock, only the shot does,
// so loose is counted per bag and portions of an empty bag do not shrink
// another one. The split covers the current bag and every bag with portions in
// the freezer; used-up bags are left out, untouched ones only count as full.
func splitFreezerStock(bean Bean, statusByID map[int64]BagStatus) (freezerStock, bool) {
	var out freezerStock
	var loose, frozen, original float64
	for _, bag := range bean.Bags {
		status, tracked := statusByID[bag.ID]
		if !tracked {
			continue
		}
		grams, _ := bag.Frozen()
		if grams <= 0 && !status.Current {
			if status.RemainingG > 0 {
				out.FullBags++
			}
			continue
		}
		frozen += grams
		loose += max(0, float64(status.RemainingG)-grams)
		original += float64(status.ConsumedG + status.RemainingG)
	}
	if frozen <= 0 {
		return freezerStock{}, false
	}
	// More can be frozen than a bag has left, so the bar never exceeds 100 %.
	original = max(original, loose+frozen)
	out.LooseG = roundTenth(loose)
	out.LoosePct = roundTenth(loose / original * 100)
	out.FrozenPct = roundTenth(frozen / original * 100)
	return out, true
}

func roundTenth(v float64) float64 { return math.Round(v*10) / 10 }

// frozenGrams is the bean's stock still in the freezer (#2293) over all bags,
// rounded to 0.1 g.
func frozenGrams(bean Bean) float64 {
	var total float64
	for _, bag := range bean.Bags {
		grams, _ := bag.Frozen()
		total += grams
	}
	return roundTenth(total)
}

// currentBag returns the bag this bean is being drawn from right now — the
// one SimulateBagQueue marks Current after replaying every matching dose in
// queue order. That is the same definition the UI reads (decorateBeanStatus
// attaches `current` per bag), so the Go call sites that must act on the bag
// actually in use (freeze, reorder, the bean-level roastDate/stock_g sync)
// agree with what the user sees. The old resolveCurrentBagSimple guessed by
// "lowest sortOrder bag with a positive stock_g", which kept treating an
// already-emptied past bag as current.
//
// When the bean has no tracked bag at all (SimulateBagQueue returns no
// statuses — every bag untracked), there is no queue to reason about, so fall
// back to the array-last bag (activeBag, the old convention) to keep freezing
// on an untracked bean attaching somewhere sensible.
//
// When there are tracked bags but none is current (the queue has run past its
// end — every tracked bag is empty), return nil: no bag is being drawn from,
// and the caller decides its own fallback (freeze keeps the array-last one;
// UpdateBean writes into no bag).
func currentBag(bean Entity, doseRows []shots.AnnotatedDose, allBeans []Entity) Entity {
	statuses := SimulateBagQueue(bean, doseRows, allBeans)
	if len(statuses) == 0 {
		return activeBag(bean)
	}
	currentID := int64(0)
	found := false
	for _, s := range statuses {
		if s.Current {
			currentID = s.BagID
			found = true
			break
		}
	}
	if !found {
		return nil
	}
	for _, raw := range bagsOf(bean) {
		bg, ok := raw.(Entity)
		if !ok {
			continue
		}
		if id, ok := idOf(bg, "id"); ok && id == currentID {
			return bg
		}
	}
	return nil
}

// CurrentBag is currentBag's exported entry point for internal/mcp's library
// tools, so the assistant's list_beans/get_library report the same current bag
// the app does.
func CurrentBag(bean Entity, doseRows []shots.AnnotatedDose, allBeans []Entity) Entity {
	return currentBag(bean, doseRows, allBeans)
}
