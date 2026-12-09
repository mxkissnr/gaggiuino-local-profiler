package library

import (
	"errors"
	"strings"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/grindscale"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// #2379: the stores outside the shots that name a library grinder link it by
// id, as shot annotations do since #2328. A bean's remembered grind settings
// (knownGrindSettings) store grinderId next to the grinder name: server-owned,
// derived from the name on every save (UpsertKnownGrindSetting), backfilled at
// start and after a restore (LinkGrinderNames), and a library rename rewrites
// the stored name (UpdateGrinder). The shot defaults' grinder is the library's
// default-grinder flag since #1954; a grinder name saved before that becomes
// the flag here. Grinder maintenance tasks are keyed grinder_<id> and read the
// name from the library, recipes and imports name no grinder: nothing to link.

// backfillKnownGrindIDs gives every remembered grind setting that names a
// grinder but stores no usable grinderId the id of the library grinder of that
// name, the same name match the lookups fall back to. A name no library
// grinder carries stays without an id, so a later pass can still link it.
// Returns how many entries changed.
func backfillKnownGrindIDs(lib *Library) int {
	n := 0
	for _, bean := range lib.Beans {
		known, _ := bean["knownGrindSettings"].([]any)
		for _, raw := range known {
			k, ok := raw.(map[string]any)
			if !ok || shots.AnnotationGrinderID(k) > 0 {
				continue
			}
			name, _ := k["grinder"].(string)
			if id, ok := grindscale.GrinderID(grindscale.FindGrinder(lib.Grinders, 0, name)); ok {
				k["grinderId"] = float64(id)
				n++
			}
		}
	}
	return n
}

// renameKnownGrindGrinder writes name into every remembered grind setting that
// stores grinder id, so a renamed library grinder keeps its beans' settings.
func renameKnownGrindGrinder(beans []Entity, id int64, name string) {
	for _, bean := range beans {
		known, _ := bean["knownGrindSettings"].([]any)
		for _, raw := range known {
			if k, ok := raw.(map[string]any); ok && id > 0 && shots.AnnotationGrinderID(k) == id {
				k["grinder"] = name
			}
		}
	}
}

// adoptLegacyDefaultGrinder flags the library grinder that name names
// (trimmed, ignoring case) as the default grinder, but only while no grinder
// carries the flag. name is the shot defaults' grinder name from before #1954.
// Reports whether it flagged one.
func adoptLegacyDefaultGrinder(lib *Library, name string) bool {
	if strings.TrimSpace(name) == "" {
		return false
	}
	for _, g := range lib.Grinders {
		if d, _ := g["isDefault"].(bool); d {
			return false
		}
	}
	g := grindscale.FindGrinder(lib.Grinders, 0, name)
	if g == nil {
		return false
	}
	g["isDefault"] = true
	return true
}

// LinkGrinderNames is the #2379 pass: remembered grind settings without a
// grinder id get their library grinder's id, and a shot-defaults grinder name
// that names a library grinder becomes the default-grinder flag (the saved
// name is then cleared, as the settings card did before #2379). Idempotent;
// cmd/server runs it at every start and the backup restore after a restore.
func LinkGrinderNames(repo *Repository, shotsRepo *shots.Repository) error {
	defaults, err := shotsRepo.GetShotDefaults()
	if err != nil {
		return err
	}
	legacy, _ := defaults["grinder"].(string)
	adopted := false
	err = repo.Update(func(lib *Library) error {
		linked := backfillKnownGrindIDs(lib)
		adopted = adoptLegacyDefaultGrinder(lib, legacy)
		if linked == 0 && !adopted {
			return ErrSkipSave
		}
		return nil
	})
	if errors.Is(err, ErrSkipSave) {
		return nil
	}
	if err != nil || !adopted {
		return err
	}
	defaults["grinder"] = ""
	return shotsRepo.SaveShotDefaults(defaults)
}
