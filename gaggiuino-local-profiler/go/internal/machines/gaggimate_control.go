package machines

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Operation mode, scale tare and settings of a GaggiMate (#2599). Everything
// that changes the machine sits behind the opt-in machine control and needs
// firmware v1.9.0: older firmware switches off every on/off setting that a
// settings write does not name.

// gaggiMateModes maps the accepted mode names to the firmware's numbers. The
// names are the Gaggiuino ones where both machines have the mode.
var gaggiMateModes = map[string]float64{
	"STANDBY": 0, "BREW_AUTO": 1, "STEAM": 2, "HOT_WATER": 3, "GRIND": 4,
}

// LiveState is the GET /api/machine/live answer for a GaggiMate: its mode by
// name, null while the machine is not connected, and the modes it accepts.
func (a *GaggiMateAdapter) LiveState(ctx context.Context, m *Machine) (map[string]any, error) {
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return nil, err
	}
	live := map[string]any{
		"sensorSnap": nil, "sysState": nil,
		"operationModes": slices.Sorted(maps.Keys(gaggiMateModes)),
	}
	a.live.session(baseURL)
	if status, _, _, ok := a.live.controlSnapshot(baseURL); ok {
		if number, has := status["m"]; has {
			for name, n := range gaggiMateModes {
				if n == looseFloat(number) {
					live["sysState"] = map[string]any{"operationMode": name}
				}
			}
		}
	}
	return live, nil
}

var (
	errGaggiMateBusy       = errors.New("the machine is busy; stop the current process first")
	errGaggiMateNotReady   = errors.New("the machine is not ready")
	errGaggiMateModeKept   = errors.New("the machine did not switch the mode")
	errGaggiMateSettings   = errors.New("the machine's settings could not be read")
	errGaggiMateCategories = errors.New("a GaggiMate has no settings categories")
)

// gaggiMateControlWait bounds the wait for a just opened connection and for
// the mode to arrive in evt:status. A var so tests can shorten it.
var gaggiMateControlWait = 3 * time.Second

func gaggiMateBusy(status map[string]any) bool {
	process, _ := status["process"].(map[string]any)
	return looseFloat(process["a"]) == 1
}

// gaggiMateReady reads sys.s. An absent sys counts as ready (older or short
// frames), a present one with another state does not.
func gaggiMateReady(status map[string]any) bool {
	sys, ok := status["sys"].(map[string]any)
	if !ok {
		return true
	}
	s, _ := sys["s"].(string)
	return s == "ready"
}

// waitStatus polls the live status until done accepts it.
func (c *gaggiMateLiveClient) waitStatus(ctx context.Context, baseURL string, done func(status map[string]any, version string) bool) bool {
	ctx, cancel := context.WithTimeout(ctx, gaggiMateControlWait)
	defer cancel()
	for {
		if status, version, _, ok := c.controlSnapshot(baseURL); ok && done(status, version) {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// openControl passes the opt-in gate and returns the machine's base URL and
// status while no process runs. It opens the connection when none exists,
// because GLP keeps one only to the default machine and to a watched one.
func (a *GaggiMateAdapter) openControl(ctx context.Context, reg *Registry, m *Machine) (string, map[string]any, error) {
	if reg == nil || !reg.MachineControlEnabled() {
		return "", nil, ErrMachineControlDisabled
	}
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return "", nil, err
	}
	a.live.session(baseURL)
	a.live.waitStatus(ctx, baseURL, func(_ map[string]any, version string) bool { return version != "" })
	if _, err := ControlStateFor(reg, a, m); err != nil {
		return "", nil, err
	}
	status, _, _, ok := a.live.controlSnapshot(baseURL)
	if !ok {
		return "", nil, ErrMachineControlUnavailable
	}
	if gaggiMateBusy(status) {
		return "", nil, errGaggiMateBusy
	}
	return baseURL, status, nil
}

// SwitchMode sets the operation mode. The firmware stops a running process
// for it, ignores it while it is not ready and sends no answer, so the first
// two are refused here and the result is read from the status.
func (a *GaggiMateAdapter) SwitchMode(ctx context.Context, reg *Registry, m *Machine, mode float64) error {
	baseURL, status, err := a.openControl(ctx, reg, m)
	if err != nil {
		return err
	}
	if looseFloat(status["m"]) == mode {
		return nil
	}
	if !gaggiMateReady(status) {
		return errGaggiMateNotReady
	}
	if err := a.live.controlSend(ctx, baseURL, map[string]any{"tp": "req:change-mode", "mode": mode}); err != nil {
		return err
	}
	if !a.live.waitStatus(ctx, baseURL, func(s map[string]any, _ string) bool { return looseFloat(s["m"]) == mode }) {
		return errGaggiMateModeKept
	}
	return nil
}

// TareScale tares the scale. It is refused during a process, because a shot
// that stops by weight would run too long.
func (a *GaggiMateAdapter) TareScale(ctx context.Context, reg *Registry, m *Machine) error {
	baseURL, _, err := a.openControl(ctx, reg, m)
	if err != nil {
		return err
	}
	return a.live.controlSend(ctx, baseURL, map[string]any{"tp": "req:scale:tare"})
}

// ── Settings ─────────────────────────────────────────────────────────────

// gaggiMateSetting is the accepted value of one writable setting: a boolean,
// one of values, or an integer from min to max.
type gaggiMateSetting struct {
	boolean  bool
	values   []string
	min, max float64
}

const (
	secondsPerDay = 86400
	maxCount      = 10000
)

// gaggiMateWritable lists every setting GLP writes. Network, hardware and
// calibration values stay out: a wrong one can cut the connection or damage
// the machine. The firmware itself checks hardly any of the ranges.
var gaggiMateWritable = map[string]gaggiMateSetting{
	"startupMode":              {values: []string{"brew", "standby"}},
	"targetSteamTemp":          {min: 20, max: 160}, // MAX_TEMP of the firmware
	"targetWaterTemp":          {min: 20, max: 100},
	"flushDuration":            {min: 0, max: 60}, // 0 = hold to flush
	"standbyTimeout":           {min: 0, max: secondsPerDay},
	"autowakeupEnabled":        {boolean: true},
	"mainBrightness":           {min: 1, max: 16},
	"standbyBrightness":        {min: 0, max: 16},
	"standbyBrightnessTimeout": {min: 1, max: secondsPerDay},
	"themeMode":                {min: 0, max: 1},
	"clock24hFormat":           {boolean: true},
	"warnWaterLevel":           {min: 0, max: 2},
	"warnFlush":                {min: 0, max: 2},
	"warnSteamSwitch":          {min: 0, max: 2},
	"warnScaleConnected":       {min: 0, max: 2},
	"warnScaleBattery":         {min: 0, max: 2},
	"warnTemperature":          {min: 0, max: 2},
	"warnBackflush":            {min: 0, max: 2},
	"warnDescaling":            {min: 0, max: 2},
	"backflushIntervalDays":    {min: 0, max: maxCount},
	"backflushIntervalShots":   {min: 0, max: maxCount},
	"descalingIntervalWeeks":   {min: 0, max: maxCount},
	"descalingIntervalShots":   {min: 0, max: maxCount},
}

// formValue renders v the way the firmware's form parser reads it.
func (s gaggiMateSetting) formValue(v any) (string, error) {
	switch {
	case s.boolean:
		b, ok := v.(bool)
		if !ok {
			return "", errors.New("must be true or false")
		}
		if b {
			return "1", nil
		}
		return "0", nil
	case s.values != nil:
		str, _ := v.(string)
		if !slices.Contains(s.values, str) {
			return "", fmt.Errorf("must be one of %s", strings.Join(s.values, ", "))
		}
		return str, nil
	default:
		n, ok := v.(float64)
		if !ok || n != math.Trunc(n) || n < s.min || n > s.max {
			return "", fmt.Errorf("must be a whole number from %.0f to %.0f", s.min, s.max)
		}
		return strconv.Itoa(int(n)), nil
	}
}

// gaggiMateSettingsForm checks a settings write and renders it as a form.
func gaggiMateSettingsForm(settings map[string]any) (url.Values, error) {
	if len(settings) == 0 {
		return nil, errors.New("settings must name at least one setting")
	}
	form := url.Values{}
	for key, value := range settings {
		setting, ok := gaggiMateWritable[key]
		if !ok {
			return nil, fmt.Errorf("setting %q cannot be written", key)
		}
		text, err := setting.formValue(value)
		if err != nil {
			return nil, fmt.Errorf("setting %q %w", key, err)
		}
		form.Set(key, text)
	}
	return form, nil
}

// redactGaggiMateSettings removes the credentials, which the firmware sends in
// plain text.
func redactGaggiMateSettings(settings map[string]any) {
	for key := range settings {
		if secretFieldName(key) {
			delete(settings, key)
		}
	}
}

// settingsRequest reads the settings, or writes form when it is not nil, and
// returns the machine's settings without credentials.
func (a *GaggiMateAdapter) settingsRequest(ctx context.Context, m *Machine, form url.Values) (map[string]any, error) {
	settings, err := a.readSettings(ctx, m, form)
	if err != nil {
		return nil, err
	}
	redactGaggiMateSettings(settings)
	return settings, nil
}

// readSettings is settingsRequest with the credentials still in the answer. No
// error text carries a part of it.
func (a *GaggiMateAdapter) readSettings(ctx context.Context, m *Machine, form url.Values) (map[string]any, error) {
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	method, body := http.MethodGet, io.Reader(nil)
	if form != nil {
		method, body = http.MethodPost, strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, baseURL+"/api/settings", body)
	if err != nil {
		return nil, err
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, &machineHTTPError{Status: resp.StatusCode, Body: string(snippet)}
	}
	var settings map[string]any
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxMachineResponseBytes)).Decode(&settings); err != nil || settings == nil {
		return nil, errGaggiMateSettings
	}
	return settings, nil
}

// GetSettings returns all settings; a GaggiMate has no categories.
func (a *GaggiMateAdapter) GetSettings(ctx context.Context, m *Machine, category string) (json.RawMessage, error) {
	if category != "" {
		return nil, errGaggiMateCategories
	}
	settings, err := a.settingsRequest(ctx, m, nil)
	if err != nil {
		return nil, err
	}
	return json.Marshal(settings)
}

// ChangeSettings writes the settings in form and leaves the others alone. The
// firmware ignores a field it does not know, so the answer is compared.
func (a *GaggiMateAdapter) ChangeSettings(ctx context.Context, reg *Registry, m *Machine, want map[string]any, form url.Values) (map[string]any, error) {
	if _, _, err := a.openControl(ctx, reg, m); err != nil {
		return nil, err
	}
	got, err := a.settingsRequest(ctx, m, form)
	if err != nil {
		return nil, err
	}
	var kept []string
	for key, value := range want {
		if got[key] != value {
			kept = append(kept, key)
		}
	}
	if len(kept) > 0 {
		slices.Sort(kept)
		return nil, fmt.Errorf("the machine did not take over: %s", strings.Join(kept, ", "))
	}
	return got, nil
}

// changeSettings serves POST /api/machine/settings. A Gaggiuino is written
// per category instead.
func (h *Handlers) changeSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		MachineID *int64         `json:"machineId"`
		Settings  map[string]any `json:"settings"`
	}
	if !decodeJSONBody(w, r, &body) {
		return
	}
	machine, adapter, ok := h.resolveWithAdapter(w, r, body.MachineID, true)
	if !ok {
		return
	}
	mate, ok := adapter.(*GaggiMateAdapter)
	if !ok {
		writeError(w, http.StatusNotImplemented, fmt.Sprintf("%s machines are written per settings category", machine.Type))
		return
	}
	form, err := gaggiMateSettingsForm(body.Settings)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	settings, err := mate.ChangeSettings(r.Context(), h.registry, machine, body.Settings, form)
	if err != nil {
		// A transport error names the machine's host (#1762).
		var transport *url.Error
		if errors.As(err, &transport) {
			slog.Warn("writing machine settings failed", "machineId", machine.ID, "err", err)
			writeError(w, http.StatusBadGateway, "machine unreachable")
			return
		}
		writeControlError(w, machine, err)
		return
	}
	writeJSON(w, http.StatusOK, settings)
}
