package importer

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// This file holds the import provider settings blob stored under
// kv.key = 'import_settings' (same kv pattern as internal/shots'
// ShotDefaults).

// Settings is the import provider settings blob shape.
type Settings struct {
	DisabledProviders    []string `json:"disabledProviders"`
	CustomShopifyDomains []string `json:"customShopifyDomains"`
}

// Repository is the kv-backed import-settings store.
type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

func defaultSettings() Settings {
	return Settings{DisabledProviders: []string{}, CustomShopifyDomains: []string{}}
}

// GetSettings returns the defaults on a missing row or malformed JSON; each
// array is coerced to [] when not an array.
func (r *Repository) GetSettings() Settings {
	var value string
	err := r.db.QueryRow(`SELECT value FROM kv WHERE key = 'import_settings'`).Scan(&value)
	if err != nil {
		return defaultSettings()
	}
	var saved struct {
		DisabledProviders    json.RawMessage `json:"disabledProviders"`
		CustomShopifyDomains json.RawMessage `json:"customShopifyDomains"`
	}
	if err := json.Unmarshal([]byte(value), &saved); err != nil {
		return defaultSettings()
	}
	out := defaultSettings()
	var a []string
	if json.Unmarshal(saved.DisabledProviders, &a) == nil && a != nil {
		out.DisabledProviders = a
	}
	a = nil
	if json.Unmarshal(saved.CustomShopifyDomains, &a) == nil && a != nil {
		out.CustomShopifyDomains = a
	}
	return out
}

// SaveSettings does an INSERT OR REPLACE of the JSON blob verbatim.
func (r *Repository) SaveSettings(s Settings) error {
	b, err := json.Marshal(s)
	if err != nil {
		return fmt.Errorf("importer: encoding settings: %w", err)
	}
	if _, err := r.db.Exec(`INSERT OR REPLACE INTO kv (key, value) VALUES ('import_settings', ?)`, string(b)); err != nil {
		return fmt.Errorf("importer: saving settings: %w", err)
	}
	return nil
}

// domainRe validates a custom Shopify domain.
var domainRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)

var schemePrefixRe = regexp.MustCompile(`(?i)^https?://`)

// normalizeCustomDomain normalizes a custom-domain entry from POST
// /api/import/settings: strip a leading scheme, cut at the first '/' with a
// plain index lookup (not a regex — CodeQL js/polynomial-redos), strip a
// leading "www.", validate against domainRe. Returns "" for a rejected entry.
func normalizeCustomDomain(d string) string {
	withoutScheme := schemePrefixRe.ReplaceAllString(strings.ToLower(strings.TrimSpace(d)), "")
	host := withoutScheme
	if i := strings.IndexByte(withoutScheme, '/'); i != -1 {
		host = withoutScheme[:i]
	}
	host = strings.TrimPrefix(host, "www.")
	if domainRe.MatchString(host) {
		return host
	}
	return ""
}

// mergeSettings applies the valid entries of a decoded settings body to s:
// known provider ids and at most 20 distinct well-formed domains.
func mergeSettings(s Settings, body map[string]any) Settings {
	if arr, ok := body["disabledProviders"].([]any); ok {
		valid := map[string]bool{}
		for _, p := range builtinProviders {
			valid[p.id] = true
		}
		out := []string{}
		for _, v := range arr {
			if id, ok := v.(string); ok && valid[id] {
				out = append(out, id)
			}
		}
		s.DisabledProviders = out
	}

	if arr, ok := body["customShopifyDomains"].([]any); ok {
		seen := map[string]bool{}
		out := []string{}
		for _, v := range arr {
			d, ok := v.(string)
			if !ok {
				continue
			}
			host := normalizeCustomDomain(d)
			if host == "" || seen[host] {
				continue
			}
			seen[host] = true
			out = append(out, host)
		}
		if len(out) > 20 {
			out = out[:20]
		}
		s.CustomShopifyDomains = out
	}
	return s
}

// RestoreSettings stores a backup's import settings under the same rules as
// POST /api/import/settings, replacing the current ones.
func (r *Repository) RestoreSettings(body map[string]any) error {
	return r.SaveSettings(mergeSettings(defaultSettings(), body))
}
