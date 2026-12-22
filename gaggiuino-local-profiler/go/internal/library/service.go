package library

import (
	"errors"
	"log"
	"strings"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/grindscale"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/img"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// This file holds the library methods the REST handlers actually call:
// getBeansInfo, computeGrinderWearStats, upsertKnownGrindSetting, setBeanImage.
// The remaining pieces (maintenance, migrate*, checkLowStockNotify,
// resolveBeanForAnnotation/findBeanByName) are not implemented — see doc.go.
// computeBeanRemaining/getActiveBeans/getActiveMilks/deductMilkByName live in
// orders_support.go; geocoding lives in geo.go.

// GetBeansInfo returns lightweight bean metadata for GET
// /api/library/beans-info, a contract glp-integration's proxy and
// glp-lovelace-card both consume directly, so field names/nullability here
// must match byte-for-byte.
func GetBeansInfo(lib Library, doseRows []shots.AnnotatedDose) []Entity {
	out := make([]Entity, 0, len(lib.Beans))
	for _, bean := range lib.Beans {
		bag := currentBag(bean, doseRows, lib.Beans)
		var roastDate any
		if bag != nil {
			if v, _ := bag["roastDate"].(string); v != "" {
				roastDate = v
			}
		}
		if roastDate == nil {
			roastDate = strOrNull(bean, "roastDate")
		}
		var flavors any
		if fl, ok := bean["flavors"].([]any); ok && len(fl) > 0 {
			flavors = fl
		}
		category, _ := bean["category"].(string)
		if category == "" {
			category = "normal"
		}
		out = append(out, Entity{
			"id":        bean["id"],
			"name":      bean["name"],
			"roaster":   strOrNull(bean, "roaster"),
			"origin":    strOrNull(bean, "origin"),
			"variety":   strOrNull(bean, "variety"),
			"species":   strOrNull(bean, "species"),
			"category":  category,
			"process":   strOrNull(bean, "process"),
			"flavors":   flavors,
			"roastType": strOrNull(bean, "roastType"),
			"hasImage":  boolOf(bean["image"]),
			"roastDate": roastDate,
			"decaf":     boolOf(bean["decaf"]),
		})
	}
	return out
}

// parseJSDate parses `new Date(str).getTime()` for the two string shapes
// burrsResetAt/purchaseDate ever actually hold: a plain "YYYY-MM-DD" date
// (from the grinder create/update routes' own 10-char truncation) or a full
// ISO timestamp (from POST .../reset-burrs' `new Date().toISOString()`).
// ok=false mirrors JS's NaN result for anything else — every "since burrs"
// comparison below then always evaluates false for it, same as a NaN
// comparison in JS, rather than this package guessing a fallback timestamp.
func parseJSDate(s string) (ms int64, ok bool) {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UnixMilli(), true
		}
	}
	return 0, false
}

// ComputeGrinderWearStats returns shots/grams ground on this grinder since
// its last burr swap (or purchase), matched by the shot's grinder id, else by
// its annotated grinder name, case-insensitive. shotsRepo is internal/shots'
// Repository — the shots domain doesn't expose a Service for this
// cross-domain read, so this package talks to its Repository directly rather
// than through a Service.
func ComputeGrinderWearStats(shotsRepo *shots.Repository, grinder Entity) (shotsSinceBurrs int, gramsSinceBurrs float64, err error) {
	uses, err := shotsRepo.GrinderUses()
	if err != nil {
		return 0, 0, err
	}
	s, g := ComputeGrinderWearFromUses(uses, grinder)
	return s, g, nil
}

// GrinderUsesSince counts the uses after sinceMs whose grinder matches and sums
// their doses, unrounded. It is the one fold over GrinderUse rows: burr wear and
// the maintenance task counters differ only in their since date and matcher.
func GrinderUsesSince(uses []shots.GrinderUse, sinceMs int64, match func(u shots.GrinderUse) bool) (count int, grams float64) {
	for _, u := range uses {
		if !match(u) || u.Timestamp*1000 <= sinceMs {
			continue
		}
		count++
		if dose, ok := jsParseFloat(u.Dose); ok {
			grams += dose
		}
	}
	return count, grams
}

// GrinderMatch matches a shot's grinder use to the library grinder id/name
// (#2328): by id when the shot stores one, else by name, ignoring case.
func GrinderMatch(id int64, name string) func(u shots.GrinderUse) bool {
	name = lowerOrEmpty(name)
	return func(u shots.GrinderUse) bool {
		if u.GrinderID > 0 {
			return u.GrinderID == id
		}
		return lowerOrEmpty(u.Grinder) == name
	}
}

// ComputeGrinderWearFromUses folds one grinder's burr wear over the
// history's GrinderUse rows (internal/shots.Repository.GrinderUses).
// Enriching every grinder for GET /api/library used to call
// ComputeGrinderWearStats per grinder, scanning the whole shot history per
// grinder (#951); the call sites load the rows once and fold every grinder
// through this. The rows replace a full hydrate of every shot (#1616).
func ComputeGrinderWearFromUses(uses []shots.GrinderUse, grinder Entity) (shotsSinceBurrs int, gramsSinceBurrs float64) {
	name, _ := grinder["name"].(string)

	var resetTs int64
	resetValid := true
	if resetStr, _ := grinder["burrsResetAt"].(string); resetStr != "" {
		ms, ok := parseJSDate(resetStr)
		if !ok {
			resetValid = false // unparseable -> NaN comparison -> never matches, see parseJSDate
		} else {
			resetTs = ms
		}
	}
	if !resetValid {
		return 0, 0
	}

	id, _ := idOf(grinder, "id")
	shotsSinceBurrs, grams := GrinderUsesSince(uses, resetTs, GrinderMatch(id, name))
	return shotsSinceBurrs, roundTo1(grams)
}

// roundTo1 implements `Math.round(gramsSinceBurrs * 10) / 10` — grams ground
// is never negative in practice (parseFloat(dose)||0, doses are non-negative),
// so plain round-half-up (matching Math.round's own tie-breaking) is enough.
func roundTo1(f float64) float64 {
	return float64(int64(f*10+0.5)) / 10
}

// lowerOrEmpty is a Unicode-case-folding-aware lower-casing (like JS's
// toLowerCase()), unlike a plain A-Z byte-range fold, which left non-ASCII
// grinder names (e.g. "Éureka", "Mühle") comparing unequal to themselves
// (#901).
func lowerOrEmpty(s string) string {
	return strings.ToLower(s)
}

// UpsertKnownGrindSetting remembers the winning (grinder, grindSetting) combo
// for a bean, newest first, capped at 10 (#310, Guided Dial-In). When a
// library grinder carries the name, the entry stores that grinder's id next to
// the name (#2379, server-owned like a shot's grinderId), and it replaces the
// bean's entry for the same grinder: by id, else by name ignoring case.
// Returns (bean, false) when beanID doesn't match any bean.
func UpsertKnownGrindSetting(lib *Library, beanID int64, grinder, grindSetting string) (Entity, bool) {
	g := grindscale.FindGrinder(lib.Grinders, 0, grinder)
	for i, bean := range lib.Beans {
		id, ok := idOf(bean, "id")
		if !ok || id != beanID {
			continue
		}
		existing, _ := bean["knownGrindSettings"].([]any)
		filtered := make([]any, 0, len(existing))
		for _, e := range existing {
			em, _ := e.(Entity)
			emID := annotationID(em["grinderId"])
			emName, _ := em["grinder"].(string)
			if onGrinder(emID, emName, g, grinder) {
				continue
			}
			filtered = append(filtered, e)
		}
		entry := Entity{"grinder": grinder, "grindSetting": grindSetting, "updatedAt": time.Now().UnixMilli()}
		if gid, ok := grindscale.GrinderID(g); ok {
			entry["grinderId"] = float64(gid)
		}
		updated := append([]any{entry}, filtered...)
		if len(updated) > 10 {
			updated = updated[:10]
		}
		bean["knownGrindSettings"] = updated
		lib.Beans[i] = bean
		return bean, true
	}
	return nil, false
}

// ToggleBeanActive handles the POST .../toggle-active flip (#578):
// `bean.enabled === false ? true : false` — anything other than the exact
// boolean false (including absent/undefined) flips to false. Exported (unlike
// this file's other helpers) so other packages can drive the same
// enabled/disabled flag through the same read-mutate-save round trip its REST
// counterpart (handlers_beans.go's toggleBeanActive) uses, rather than
// reimplementing the flip. found is false when id matches no bean, mirroring
// the REST handler's 404. lib is the same already-read (and, on success,
// already-saved) Library this function fetched internally — callers that need
// the rest of the library alongside the toggled bean reuse it instead of
// issuing their own extra GetLibrary call.
func ToggleBeanActive(repo *Repository, id int64) (bean Entity, lib Library, found bool, err error) {
	err = repo.Update(func(l *Library) error {
		idx := findEntityIndex(l.Beans, id)
		if idx == -1 {
			return ErrSkipSave
		}
		b := l.Beans[idx]
		if v, isBool := b["enabled"].(bool); isBool && !v {
			b["enabled"] = true
		} else {
			b["enabled"] = false
		}
		l.Beans[idx] = b
		bean = b
		lib = *l
		found = true
		return nil
	})
	if errors.Is(err, ErrSkipSave) {
		return nil, Library{}, false, nil
	}
	if err != nil {
		return nil, Library{}, false, err
	}
	return bean, lib, true, nil
}

// BeanImageHook, when set by cmd/server at startup, is invoked once after a
// bean's downloaded photo has been stored on a fresh library read (see
// SetBeanImage). It lets the server announce the image write that happened
// after the create/update HTTP response already published its own
// data-changed event. nil (the default, and in every test that doesn't set
// it) makes the call a no-op.
var BeanImageHook func(beanID int64)

// beanImageRetryDelay is a var so tests do not wait.
var beanImageRetryDelay = 15 * time.Second

// SetBeanImage runs fire-and-forget after a bean create with an `imageUrl`
// field — it downloads the image into memory first, then records its extension
// on a FRESH read of the library (not the `lib` object the create handler
// already saved), because the bean may have been edited/deleted by the time
// this finishes. Called from a goroutine on the bean create path.
//
// The image is only written, and BeanImageHook only fired, when the bean still
// exists and has no image of its own: a photo the user uploaded while this
// download was in flight must never be overwritten.
func SetBeanImage(repo *Repository, imageDir string, beanID int64, imageURL string) {
	data, contentType := downloadBeanImage(imageURL)
	if data == nil && isAllowedImageURL(normalizeImageURL(imageURL)) {
		time.Sleep(beanImageRetryDelay) // one more try: most failures are a short outage
		data, contentType = downloadBeanImage(imageURL)
	}
	if data == nil {
		return
	}
	storedExt := ""
	err := repo.Update(func(lib *Library) error {
		idx := findEntityIndex(lib.Beans, beanID)
		if idx == -1 {
			return ErrSkipSave // bean deleted before the download finished
		}
		bean := lib.Beans[idx]
		if existing, _ := bean["image"].(string); existing != "" {
			return ErrSkipSave // the user's own photo wins
		}
		ext, ok := img.Save(imageDir, "", beanID, data, contentType, img.ModeUpload)
		if !ok {
			return ErrSkipSave
		}
		bean["image"] = ext
		// A shop's product photo is never a sticker cut-out, even a
		// transparent PNG (#1884).
		bean["imageSticker"] = false
		lib.Beans[idx] = bean
		storedExt = ext
		return nil
	})
	if err != nil && !errors.Is(err, ErrSkipSave) {
		if storedExt != "" {
			img.Delete(imageDir, beanID, storedExt, "")
		}
		log.Printf("library: setBeanImage: updating library for bean %d: %v", beanID, err)
		return
	}
	if storedExt == "" {
		return
	}
	if BeanImageHook != nil {
		BeanImageHook(beanID)
	}
}
