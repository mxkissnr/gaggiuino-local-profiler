package mqtt

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
)

// This file implements the #608 Settings-page WebSocket/MQTT live-transport
// toggle plus the broker connection details, stored under kv.key =
// 'mqtt_settings'.
//
// No schema migration is needed: it is a row in the existing kv table
// (go/internal/db/db.go), exactly like 'import_settings' and 'shot_defaults'.

// TransportKind is the live-data transport selector (renamed from a bare
// `transport` string to avoid colliding with transport.go's Transport dispatch
// type).
type TransportKind string

const (
	TransportWebSocket TransportKind = "websocket"
	TransportMQTT      TransportKind = "mqtt"
)

// Settings is the defaults-merged settings shape.
type Settings struct {
	Transport TransportKind `json:"transport"`
	Host      string        `json:"host"`
	Port      int           `json:"port"`
	Username  string        `json:"username"`
	Password  string        `json:"password"`
	Prefix    string        `json:"prefix"`
	TLS       bool          `json:"tls"`
}

func defaultSettings() Settings {
	return Settings{Transport: TransportWebSocket, Host: "", Port: 1883, Username: "", Password: "", Prefix: "gaggiuino"}
}

// SettingsView is the redacted shape GET/POST /api/mqtt/settings actually
// serialise to the client (#1050): Settings itself keeps a real Password
// field because it round-trips through kv (json.Marshal in SaveSettings,
// json.Unmarshal in GetSettings) and every internal consumer (client.go's
// connect, handlers.go's applyToMachine) needs the real value — only the
// HTTP response redacts it, down to a bool, the same "never echo a secret
// back" rule backup/bundle.go's plaintext export already follows for this
// exact field.
type SettingsView struct {
	Transport   TransportKind `json:"transport"`
	Host        string        `json:"host"`
	Port        int           `json:"port"`
	Username    string        `json:"username"`
	HasPassword bool          `json:"hasPassword"`
	Prefix      string        `json:"prefix"`
	TLS         bool          `json:"tls"`
	Connection  string        `json:"connection"`
}

// redact builds the client-facing view of s with the given connection state.
func redact(s Settings, connection string) SettingsView {
	return SettingsView{
		Transport:   s.Transport,
		Host:        s.Host,
		Port:        s.Port,
		Username:    s.Username,
		HasPassword: s.Password != "",
		Prefix:      s.Prefix,
		TLS:         s.TLS,
		Connection:  connection,
	}
}

// Repository is the kv-backed mqtt-settings store.
type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

// GetSettings spread-merges the defaults with whatever's stored (a missing key
// keeps its default), falling back to the defaults whole-sale on a missing row
// or malformed JSON.
func (r *Repository) GetSettings() Settings {
	out := defaultSettings()
	var value string
	if err := r.db.QueryRow(`SELECT value FROM kv WHERE key = 'mqtt_settings'`).Scan(&value); err != nil {
		return out
	}
	// Decode onto the defaults so an absent field keeps its default.
	if err := json.Unmarshal([]byte(value), &out); err != nil {
		return defaultSettings()
	}
	return out
}

// SaveSettings persists s and returns the stored value. s carries every field
// (the POST handler applies the schema defaults before calling), so the merge
// is a full replace.
func (r *Repository) SaveSettings(s Settings) (Settings, error) {
	b, err := json.Marshal(s)
	if err != nil {
		return Settings{}, fmt.Errorf("mqtt: encoding settings: %w", err)
	}
	if _, err := r.db.Exec(`INSERT OR REPLACE INTO kv (key, value) VALUES ('mqtt_settings', ?)`, string(b)); err != nil {
		return Settings{}, fmt.Errorf("mqtt: saving settings: %w", err)
	}
	return s, nil
}

// MergeCredentials applies next's connection details and decides whether the
// stored password may be reused. A password only belongs to the broker it was
// configured for: when next names a different host or port and carries no
// password of its own, the stored password is dropped (and the stored username
// is kept only when next sends one). Re-submitting the same broker without a
// password keeps the stored one, matching the Settings UI, which never gets the
// real password back from GET.
func MergeCredentials(current, next Settings) Settings {
	if next.Password != "" {
		return next
	}
	// Turning TLS off would send the stored password in clear text.
	if SameBroker(current, next) && (next.TLS || !current.TLS) {
		next.Password = current.Password
		return next
	}
	next.Password = ""
	return next
}

// SameBroker reports whether a and b name the same broker. DNS names are
// case-insensitive and a user may pad a typed host, so both sides are trimmed
// and folded.
func SameBroker(a, b Settings) bool {
	return a.Port == b.Port && strings.EqualFold(strings.TrimSpace(a.Host), strings.TrimSpace(b.Host))
}
