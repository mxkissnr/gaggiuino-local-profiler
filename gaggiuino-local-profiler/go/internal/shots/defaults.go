package shots

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"sync/atomic"
)

// This file implements per-install shot defaults (#654): values auto-prefilled
// into a new shot's annotation panel, stored as one JSON blob under
// kv.key = 'shot_defaults'.

// shotDefaultsZero is the default shot-defaults set: every field unset.
func shotDefaultsZero() map[string]any {
	return map[string]any{
		"drinkType":    nil,
		"coffee":       nil,
		"beanId":       nil,
		"basketId":     nil,
		"puckScreenId": nil,
		"grinder":      "",
		"dose":         nil,
	}
}

// shotDefaultsResolver brings the stored defaults in step with the library.
// cmd/server installs it: this package can't import internal/library, the
// same injection as SetBeanSource.
var shotDefaultsResolver atomic.Pointer[func(defaults map[string]any) error]

// SetShotDefaultsResolver installs the resolver; nil serves the defaults as stored.
func SetShotDefaultsResolver(fn func(defaults map[string]any) error) {
	if fn == nil {
		shotDefaultsResolver.Store(nil)
		return
	}
	shotDefaultsResolver.Store(&fn)
}

// resolvedShotDefaults is GetShotDefaults with the library's current names and
// without entries that left it. The stored row stays as it is, so a bean
// restored from the trash is the default again. A failing library read serves
// the stored defaults.
func (r *Repository) resolvedShotDefaults() (map[string]any, error) {
	defaults, err := r.GetShotDefaults()
	if err != nil {
		return nil, err
	}
	if fn := shotDefaultsResolver.Load(); fn != nil {
		if err := (*fn)(defaults); err != nil {
			log.Printf("shots: checking the shot defaults against the library: %v", err)
		}
	}
	return defaults, nil
}

// GetShotDefaults returns the defaults merged with whatever's stored, falling
// back to the defaults whole-sale on a missing row or malformed stored JSON.
func (r *Repository) GetShotDefaults() (map[string]any, error) {
	var value string
	err := r.db.QueryRow(`SELECT value FROM kv WHERE key = 'shot_defaults'`).Scan(&value)
	if err == sql.ErrNoRows {
		return shotDefaultsZero(), nil
	}
	if err != nil {
		return nil, fmt.Errorf("shots: reading shot defaults: %w", err)
	}
	var stored map[string]any
	if err := json.Unmarshal([]byte(value), &stored); err != nil {
		return shotDefaultsZero(), nil
	}
	out := shotDefaultsZero()
	for k, v := range stored {
		out[k] = v
	}
	return out, nil
}

func (r *Repository) SaveShotDefaults(defaults map[string]any) error {
	b, err := json.Marshal(defaults)
	if err != nil {
		return fmt.Errorf("shots: encoding shot defaults: %w", err)
	}
	if _, err := r.db.Exec(`INSERT OR REPLACE INTO kv (key, value) VALUES ('shot_defaults', ?)`, string(b)); err != nil {
		return fmt.Errorf("shots: saving shot defaults: %w", err)
	}
	return nil
}

// SanitizeShotDefaultsForRestore validates an untrusted shot_defaults blob
// (e.g. one carried in a restored backup bundle) and field-picks the known
// keys exactly the way POST /api/shots/defaults does, returning ok=false
// when it fails shotDefaultsSchema's checks so the caller can leave the
// stored defaults untouched. SaveShotDefaults itself does no validation, and
// a restored bundle is untrusted input, so the restore path must go through
// here rather than calling SaveShotDefaults directly.
func SanitizeShotDefaultsForRestore(body map[string]any) (map[string]any, bool) {
	if issues := ValidateShotDefaults(body); len(issues) > 0 {
		return nil, false
	}
	return shotDefaultsFromBody(body), true
}
