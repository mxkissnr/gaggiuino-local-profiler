package machines

import (
	"encoding/json"
	"fmt"
	"regexp"
)

// Machine is the registry row shape — the JSON shape returned by every
// /api/machines* endpoint (see openapi.yaml's Machine schema).
type Machine struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"` // "gaggiuino" | "gaggimate" | TypeOther

	// Host is the raw, unvalidated address as stored in the registry —
	// never use it directly to open a connection. BaseURLFor (registry.go)
	// is the one sanctioned path from a Machine to something you actually
	// dial: it re-runs assertMachineHost's SSRF guard on every call, and
	// every Adapter method already goes through it. See doc.go's "Machine.Host
	// is registry-facade-only (#989)" section for why this is a doc comment
	// and not an enforced check.
	Host           string  `json:"host"`
	SwitchEntity   *string `json:"switchEntity"`
	Theme          *Theme  `json:"theme"`
	HasWaterSensor bool    `json:"hasWaterSensor"`
	IsDefault      bool    `json:"isDefault"`
	Enabled        bool    `json:"enabled"`
	CreatedAt      int64   `json:"createdAt"`
}

// TypeOther is a machine whose firmware sends its shots to GLP (#2602,
// internal/ingest). GLP never connects to it, so its host is always empty,
// which keeps the poller, the sync and every other caller away from it.
const TypeOther = "other"

// Theme is the machines.theme JSON contract documented in
// internal/db's schema comment: either {preset:"<key>"} or
// {a:"#rrggbb",b:"#rrggbb"}. The fields are omitempty so an unset variant
// is left out of the JSON instead of appearing as "".
type Theme struct {
	Preset string `json:"preset,omitempty"`
	A      string `json:"a,omitempty"`
	B      string `json:"b,omitempty"`
}

// MachineInput is the request body shape for POST /api/machines and
// PUT /api/machines/{id}. Pointer fields distinguish "omitted" (nil, only
// meaningful for PUT's partial update — keep the existing value) from "sent
// as empty/false" (non-nil, apply it) — POST additionally requires
// Name/Type/Host to be non-nil (validated below, matching the POST
// schema's required fields).
type MachineInput struct {
	Name           *string `json:"name"`
	Type           *string `json:"type"`
	Host           *string `json:"host"`
	SwitchEntity   *string `json:"switchEntity"`
	Theme          *Theme  `json:"theme"`
	HasWaterSensor *bool   `json:"hasWaterSensor"`
	Enabled        *bool   `json:"enabled"`
}

const maxNameLen = 100
const maxHostLen = 255
const maxSwitchEntityLen = 200

// switchEntityRe accepts exactly one entity id. Home Assistant also takes
// "all" and comma-separated lists as entity_id, which must never get there.
var switchEntityRe = regexp.MustCompile(`^[a-z0-9_]+\.[a-z0-9_]+$`)

// validSwitchEntity reports whether s is one entity id, or empty (none set).
func validSwitchEntity(s string) bool {
	return s == "" || (len(s) <= maxSwitchEntityLen && switchEntityRe.MatchString(s))
}

// validate applies the field-level checks: 1-100 chars for name, one of
// "gaggiuino"/"gaggimate"/"other" for type, at most 255 chars for host (empty
// allowed, #718), a single entity id for switchEntity, and validateTheme for
// theme. requireCore gates the POST-only "name/type/host must be present"
// rule the PUT partial shape doesn't have.
func (m MachineInput) validate(requireCore bool) error {
	if requireCore {
		if m.Name == nil || m.Type == nil || m.Host == nil {
			return fmt.Errorf("name, type and host are required")
		}
	}
	if m.Name != nil {
		if len(*m.Name) < 1 || len(*m.Name) > maxNameLen {
			return fmt.Errorf("name must be 1-%d characters", maxNameLen)
		}
	}
	if m.Type != nil && *m.Type != "gaggiuino" && *m.Type != "gaggimate" && *m.Type != TypeOther {
		return fmt.Errorf("type must be \"gaggiuino\", \"gaggimate\" or \"other\"")
	}
	if m.Host != nil && len(*m.Host) > maxHostLen {
		return fmt.Errorf("host must be at most %d characters", maxHostLen)
	}
	if m.SwitchEntity != nil && !validSwitchEntity(*m.SwitchEntity) {
		return fmt.Errorf("switchEntity must be a single entity id of at most %d characters, like switch.coffee_machine", maxSwitchEntityLen)
	}
	if m.Theme != nil {
		if err := validateTheme(*m.Theme); err != nil {
			return err
		}
	}
	return nil
}

// validateTheme requires exactly one of {preset} or {a,b} (both hex
// colors). Unknown keys are ignored (MachineInput's JSON decoding
// doesn't reject them, a minor, deliberately-accepted looseness since an
// extra unknown key in a theme object has no code path in this app that
// could act on it either way).
func validateTheme(t Theme) error {
	hasPreset := t.Preset != ""
	hasColors := t.A != "" || t.B != ""
	if hasPreset && hasColors {
		return fmt.Errorf("theme must be either a preset or a/b colors, not both")
	}
	if hasPreset {
		if !isThemePresetKey(t.Preset) {
			return fmt.Errorf("unknown theme preset: %s", t.Preset)
		}
		return nil
	}
	if hasColors {
		if !isHexColor(t.A) || !isHexColor(t.B) {
			return fmt.Errorf("theme a/b must be #rrggbb hex colors")
		}
		return nil
	}
	// Neither set: an explicitly-empty {} theme object. Reject it rather
	// than silently accepting a theme object that resolveTheme() would
	// treat as "no theme set" anyway.
	return fmt.Errorf("theme must set either preset or a/b colors")
}

func isHexColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for _, c := range s[1:] {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

// themeJSON marshals a *Theme back to the machines.theme TEXT column
// contract (nil -> NULL).
func themeJSON(t *Theme) (*string, error) {
	if t == nil {
		return nil, nil
	}
	b, err := json.Marshal(t)
	if err != nil {
		return nil, err
	}
	s := string(b)
	return &s, nil
}

func parseTheme(raw *string) *Theme {
	if raw == nil || *raw == "" {
		return nil
	}
	var t Theme
	if err := json.Unmarshal([]byte(*raw), &t); err != nil {
		return nil // #601: a hand-edited/corrupt row never breaks the registry
	}
	return &t
}
