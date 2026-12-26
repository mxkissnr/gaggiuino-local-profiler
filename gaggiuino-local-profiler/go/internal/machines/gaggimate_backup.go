package machines

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Settings backup of a GaggiMate (#2600). The firmware has no backup document,
// so GLP builds one from GET /api/settings and the profile list, and writes it
// back the same way. Both need firmware v1.9.0, see gaggimate_control.go.

// GaggiMateBackupFormat is the format field of the document GLP builds.
const GaggiMateBackupFormat = "gaggimate-settings"

const maxGaggiMateProfileID = 64

var (
	// ErrGaggiMateSecretField reports a settings field GLP does not know whose
	// name looks like a credential. The name is safe to show, the value is not.
	ErrGaggiMateSecretField = errors.New("unknown settings field that looks like a credential")
	// ErrGaggiMateBackupInvalid reports a document GLP will not write.
	ErrGaggiMateBackupInvalid = errors.New("the backup cannot be written to a GaggiMate")
	// ErrRestoreIncomplete reports that the settings were written, but not
	// every profile.
	ErrRestoreIncomplete = errors.New("the machine did not take over every profile")
)

// gaggiMateNotBackedUp lists the settings fields that never enter a backup:
// the credentials, everything that names the network or an address the machine
// connects to, and values that report a state instead of a setting. The MQTT
// broker's address counts as part of its login: the machine keeps its own login,
// so an edited file could otherwise send it to another broker.
var gaggiMateNotBackedUp = []string{
	"wifiPassword", "apPassword", "haUser", "haPassword",
	"wifiSsid", "mdnsName", "apMode", "deviceIp",
	"homeAssistant", "haIP", "haPort", "haTopic", "smartGrindIp",
	"controllerError", "machineHardwareReady", "machineHardwareApplyPending",
	"machineHardwareError", "machineHardwareConfiguration", "steamControlsAvailable",
}

// GaggiMateCounters are the machine's maintenance counters and dates. They are
// kept in a backup, never written back, and do not count as a change: a shot
// alone must not make a new automatic backup.
var GaggiMateCounters = []string{
	"lastBackflushTime", "lastDescalingTime", "shotsSinceBackflush", "shotsSinceDescaling",
}

// secretFieldName goes by the name, so a credential added later is covered.
func secretFieldName(key string) bool {
	name := strings.ToLower(key)
	for _, part := range []string{"password", "passwd", "passphrase", "token", "secret", "credential", "apikey", "username", "hauser"} {
		if strings.Contains(name, part) {
			return true
		}
	}
	return false
}

func findSecretField(value any) (string, bool) {
	switch v := value.(type) {
	case map[string]any:
		for key, child := range v {
			if secretFieldName(key) {
				return key, true
			}
			if name, found := findSecretField(child); found {
				return name, true
			}
		}
	case []any:
		for _, child := range v {
			if name, found := findSecretField(child); found {
				return name, true
			}
		}
	}
	return "", false
}

// StripGaggiMateBackup removes the known credentials and network names from a
// backup document. A field left over that looks like a credential is an error,
// so an unknown one is never stored.
func StripGaggiMateBackup(doc map[string]any) error {
	if settings, ok := doc["settings"].(map[string]any); ok {
		for _, key := range gaggiMateNotBackedUp {
			delete(settings, key)
		}
	}
	if name, found := findSecretField(doc); found {
		return fmt.Errorf("%w: %.40q", ErrGaggiMateSecretField, name)
	}
	return nil
}

// GetSettingsBackup builds the backup document. Like the Gaggiuino's it still
// carries the machine's credentials: callers strip them before storing it.
func (a *GaggiMateAdapter) GetSettingsBackup(ctx context.Context, m *Machine) ([]byte, error) {
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return nil, err
	}
	ota, ok := a.live.waitOTAState(ctx, baseURL)
	if !ok {
		if s := a.live.peek(baseURL); s != nil && s.isConnected() {
			return nil, ErrSettingsBackupUnsupported // older firmware does not report its version
		}
		return nil, errGaggiMateNotConnected
	}
	version, _ := ota.settings["displayVersion"].(string)
	if !gaggiMateControlFirmware(version) {
		return nil, ErrSettingsBackupUnsupported
	}
	settings, err := a.readSettings(ctx, m, nil)
	if err != nil {
		return nil, err
	}
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	res, err := a.live.Request(reqCtx, baseURL, "req:profiles:list", nil)
	if err != nil {
		return nil, err
	}
	profiles, ok := res["profiles"].([]any)
	if !ok {
		return nil, errors.New("gaggimate: profile list response carries no profiles")
	}
	for _, p := range profiles {
		if profile, ok := p.(map[string]any); ok {
			delete(profile, "selected") // the choice of the moment, not a setting
		}
	}
	controller, _ := ota.settings["controllerVersion"].(string)
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(map[string]any{
		"format": GaggiMateBackupFormat, "version": 1,
		"firmware": map[string]any{"display": version, "controller": controller},
		"settings": settings, "profiles": profiles,
	}); err != nil {
		return nil, errors.New("gaggimate: encoding the settings backup failed")
	}
	if buf.Len() > MaxSettingsBackupBytes {
		return nil, ErrSettingsBackupTooLarge
	}
	return buf.Bytes(), nil
}

// gaggiMateRestore is a checked backup, ready to be written.
type gaggiMateRestore struct {
	form     url.Values
	profiles []map[string]any
}

// ValidateGaggiMateBackup reports whether body can be written to a machine.
func ValidateGaggiMateBackup(body []byte) error {
	_, err := parseGaggiMateRestore(body)
	return err
}

func parseGaggiMateRestore(body []byte) (gaggiMateRestore, error) {
	invalid := func(reason string) (gaggiMateRestore, error) {
		return gaggiMateRestore{}, fmt.Errorf("%w: %s", ErrGaggiMateBackupInvalid, reason)
	}
	var doc struct {
		Format   string            `json:"format"`
		Settings map[string]any    `json:"settings"`
		Profiles []json.RawMessage `json:"profiles"`
	}
	if err := json.Unmarshal(body, &doc); err != nil || doc.Format != GaggiMateBackupFormat {
		return invalid("not a GaggiMate settings backup")
	}
	// The firmware takes any temperature, so an edited file is checked here.
	for _, key := range []string{"targetSteamTemp", "targetWaterTemp"} {
		if value, ok := doc.Settings[key]; ok {
			if _, err := gaggiMateWritable[key].formValue(value); err != nil {
				return invalid(key + " " + err.Error())
			}
		}
	}
	out := gaggiMateRestore{form: url.Values{}}
	skip := map[string]bool{}
	for _, list := range [][]string{gaggiMateNotBackedUp, GaggiMateCounters, {"restart"}} {
		for _, key := range list {
			skip[key] = true
		}
	}
	for key, value := range doc.Settings {
		if skip[key] || secretFieldName(key) {
			continue
		}
		switch v := value.(type) {
		case bool:
			out.form.Set(key, map[bool]string{true: "1", false: "0"}[v])
		case float64:
			out.form.Set(key, strconv.FormatFloat(v, 'f', -1, 64))
		case string:
			out.form.Set(key, v)
		}
	}
	if len(out.form) == 0 {
		return invalid("it holds no settings")
	}
	for i, raw := range doc.Profiles {
		if err := validateGaggiMateProfileBody(raw); err != nil {
			return invalid(fmt.Sprintf("profile %d: %v", i+1, err))
		}
		var profile map[string]any
		if err := json.Unmarshal(raw, &profile); err != nil {
			return invalid(fmt.Sprintf("profile %d is not an object", i+1))
		}
		// The firmware uses the id as a file name without checking it.
		id, _ := profile["id"].(string)
		if id == "" || len(id) > maxGaggiMateProfileID || strings.Contains(id, "..") ||
			strings.ContainsFunc(id, func(r rune) bool { return r <= ' ' || r > '~' || r == '/' || r == '\\' }) {
			return invalid(fmt.Sprintf("profile %d has no usable id", i+1))
		}
		if _, ok := profile["type"].(string); !ok {
			return invalid(fmt.Sprintf("profile %d has no type", i+1))
		}
		out.profiles = append(out.profiles, profile)
	}
	return out, nil
}

// RestoreBusy names what keeps the machine from taking a restore: "" with busy
// false when it is idle. A state that cannot be read is an error.
func (a *GaggiMateAdapter) RestoreBusy(ctx context.Context, m *Machine) (reason string, busy bool, err error) {
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return "", false, err
	}
	ota, ok := a.live.waitOTAState(ctx, baseURL)
	if !ok {
		return "", false, errGaggiMateNotConnected
	}
	if ota.updating {
		return "firmware_update", true, nil
	}
	// A frame without the mode is only a part of the first status.
	if !a.live.waitStatus(ctx, baseURL, func(s map[string]any, _ string) bool { _, has := s["m"]; return has }) {
		return "", false, errGaggiMateNotReady
	}
	status, _, _, ok := a.live.controlSnapshot(baseURL)
	if !ok {
		return "", false, errGaggiMateNotConnected
	}
	process, _ := status["process"].(map[string]any)
	mode := looseFloat(status["m"])
	switch {
	case mode == gaggiMateModes["STEAM"]:
		return "steam", true, nil
	case gaggiMateBusy(status) && mode == gaggiMateModes["BREW_AUTO"] && looseFloat(process["u"]) != 1:
		return "brew", true, nil
	}
	// Hot water and grinding run without a process of their own.
	return "", gaggiMateBusy(status) || mode > gaggiMateModes["BREW_AUTO"] || !gaggiMateReady(status), nil
}

// RestoreSettingsBackup writes a backup: the settings in one request, which the
// machine takes or refuses as a whole, then each profile, then a restart.
// Profiles that are not in the backup stay. The credentials and the network
// are not in the document, so the machine keeps its own.
func (a *GaggiMateAdapter) RestoreSettingsBackup(ctx context.Context, m *Machine, body []byte) error {
	backup, err := parseGaggiMateRestore(body)
	if err != nil {
		return err
	}
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return err
	}
	if _, err := a.readSettings(ctx, m, backup.form); err != nil {
		var refused *machineHTTPError
		if errors.As(err, &refused) {
			return &SettingsRestoreError{Status: refused.Status, Message: restoreErrorMessage(refused.Body)}
		}
		return err
	}
	if err := a.restoreProfiles(ctx, baseURL, backup.profiles); err != nil {
		return fmt.Errorf("%w: %w", ErrRestoreIncomplete, err)
	}
	// The machine restarts while it answers, so a lost answer is the normal case.
	var refused *machineHTTPError
	if _, err := a.readSettings(ctx, m, url.Values{"restart": {"1"}}); errors.As(err, &refused) {
		return fmt.Errorf("restarting the machine after the restore: %w", err)
	}
	return nil
}

func (a *GaggiMateAdapter) restoreProfiles(ctx context.Context, baseURL string, profiles []map[string]any) error {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	send := func(reqType string, payload map[string]any) error {
		reqCtx, cancel := context.WithTimeout(ctx, profileLiveWriteTimeout)
		defer cancel()
		res, err := a.live.Request(reqCtx, baseURL, reqType, payload)
		if err != nil {
			return err
		}
		if _, failed := res["error"]; failed {
			return fmt.Errorf("the machine refused %s", reqType)
		}
		return nil
	}
	order := make([]string, 0, len(profiles))
	for _, profile := range profiles {
		id, _ := profile["id"].(string)
		if err := send("req:profiles:save", map[string]any{"profile": profile}); err != nil {
			return err
		}
		// Saving ignores the favourite mark of a profile that has an id.
		mark := "req:profiles:unfavorite"
		if looseTruthy(profile["favorite"]) {
			mark = "req:profiles:favorite"
		}
		if err := send(mark, map[string]any{"id": id}); err != nil {
			return err
		}
		order = append(order, id)
	}
	if len(order) == 0 {
		return nil
	}
	return send("req:profiles:reorder", map[string]any{"order": order})
}
