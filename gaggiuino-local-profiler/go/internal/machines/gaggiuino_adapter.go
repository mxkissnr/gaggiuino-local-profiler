package machines

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines/proto"
)

// GaggiuinoAdapter is the Gaggiuino machine adapter: REST calls (net/http)
// for status/shot-history/profile-list/settings/firmware, plus ws.go's
// WebSocket client for the machine capabilities that have no REST
// equivalent (profile update/delete, opmode/tare/service-test/
// save-settings/save-active-profile), plus live.go's persistent live-cache
// reads.
type GaggiuinoAdapter struct {
	live *gaggiuinoLiveClient
}

func NewGaggiuinoAdapter(live *gaggiuinoLiveClient) *GaggiuinoAdapter {
	return &GaggiuinoAdapter{live: live}
}

var _ Adapter = (*GaggiuinoAdapter)(nil)

func (a *GaggiuinoAdapter) GetStatus(ctx context.Context, m *Machine) (Status, error) {
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return Status{}, err
	}
	raw, err := httpGetBytes(ctx, baseURL+"/api/system/status", 3*time.Second)
	if err != nil {
		return Status{}, err
	}

	var obj map[string]any
	var arr []map[string]any
	if err := json.Unmarshal(raw, &arr); err == nil && len(arr) > 0 {
		obj = arr[0]
	} else if err := json.Unmarshal(raw, &obj); err != nil {
		return Status{}, fmt.Errorf("decoding machine status: %w", err)
	}

	weight := looseFloat(obj["weight"])
	steamOn := looseTruthy(obj["steamSwitchState"])
	brewing := looseTruthy(obj["brewSwitchState"])
	return Status{
		Reachable:         true,
		Temperature:       looseFloat(obj["temperature"]),
		TargetTemperature: looseFloat(obj["targetTemperature"]),
		Pressure:          looseFloat(obj["pressure"]),
		Weight:            &weight,
		Brewing:           brewing,
		SteamOn:           &steamOn,
		ProfileID:         looseIntPtr(obj["profileId"]),
		ProfileName:       looseStringPtr(obj["profileName"]),
		Raw:               json.RawMessage(raw),
	}, nil
}

func (a *GaggiuinoAdapter) ListProfiles(ctx context.Context, m *Machine) ([]ProfileSummary, error) {
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return nil, err
	}
	raw, err := httpGetBytes(ctx, baseURL+"/api/profiles/all", 5*time.Second)
	if err != nil {
		return nil, err
	}
	var profiles []ProfileSummary
	if err := json.Unmarshal(raw, &profiles); err != nil {
		return nil, fmt.Errorf("gaggiuino: decoding profile list: %w", err)
	}
	return profiles, nil
}

// parseGaggiuinoProfileID parses a profile id for the Gaggiuino REST/WS API,
// which only accepts unsigned 32-bit integers.
func parseGaggiuinoProfileID(id string) (uint32, error) {
	u64, err := strconv.ParseUint(id, 10, 32)
	if err != nil || u64 > math.MaxUint32 {
		return 0, fmt.Errorf("invalid Gaggiuino profile id %q: expected non-negative integer", id)
	}
	return uint32(u64), nil
}

// GetProfile tries newer firmware's REST GET /api/profile/{id} first
// (cheaper — one HTTP request vs a WS handshake), falling back to the
// WebSocket path on any failure, the known-working baseline for every
// firmware version.
func (a *GaggiuinoAdapter) GetProfile(ctx context.Context, m *Machine, id string) (json.RawMessage, error) {
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return nil, err
	}
	profileID, err := parseGaggiuinoProfileID(id)
	if err != nil {
		return nil, err
	}
	if raw, err := httpGetBytes(ctx, fmt.Sprintf("%s/api/profile/%d", baseURL, profileID), 5*time.Second); err == nil {
		return json.RawMessage(raw), nil
	}
	profile, err := wsGetProfileByID(ctx, baseURL, profileID)
	if err != nil {
		return nil, err
	}
	return json.Marshal(profile)
}

// CreateProfile uses the same try-REST-first/fall-back-to-WS pattern as
// GetProfile — newer firmware's POST /api/profile is create-only (an id in
// the body is ignored, #580). The REST body carries enum names, see
// gaggiuinoRESTProfileBody (#2167).
func (a *GaggiuinoAdapter) CreateProfile(ctx context.Context, m *Machine, profile ProfileInput) (ProfileSummary, error) {
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return ProfileSummary{}, err
	}
	if body, err := gaggiuinoRESTProfileBody(profile); err == nil {
		raw, err := httpPostBytes(ctx, baseURL+"/api/profile", body, 5*time.Second)
		if err == nil {
			var created ProfileSummary
			if json.Unmarshal(raw, &created) == nil && created.ID != "" {
				return created, nil
			}
			if json.Valid(raw) {
				err = errors.New("the machine's answer names no profile id")
			}
			// Anything but JSON is a firmware without this route answering with
			// a page: nothing was created.
		}
		if err != nil && !createNotStarted(err) {
			return ProfileSummary{}, fmt.Errorf("%s: %w", CreateUnconfirmed, err)
		}
	}
	// The names the machine has now tell the new profile from an older one with
	// the same name; without the list the highest id is taken.
	before := map[string]bool{}
	if existing, err := a.ListProfiles(ctx, m); err == nil {
		for _, p := range existing {
			before[p.ID] = true
		}
	}
	saved, err := wsCreateProfile(ctx, baseURL, profile, before)
	if err != nil {
		return ProfileSummary{}, err
	}
	return ProfileSummary{ID: strconv.Itoa(int(saved.ID)), Name: saved.Name}, nil
}

// CreateUnconfirmed starts the error of a create whose request went out without
// a usable answer: the machine may hold the profile. Sending it again could
// leave a duplicate, so the profile sync looks for it on the machine first.
const CreateUnconfirmed = "profile create not confirmed"

// createNotStarted reports whether a failed REST create certainly left nothing
// on the machine: it answered with an error status, or was never reached.
func createNotStarted(err error) bool {
	var status *machineHTTPError
	var op *net.OpError
	return errors.As(err, &status) || (errors.As(err, &op) && op.Op == "dial")
}

// gaggiuinoRESTProfileBody is the body for the firmware's REST
// POST /api/profile (#2167). The REST API reads and writes phase types and
// curves as enum names ("FLOW", "INSTANT"), the shape GET /api/profile/{id}
// returns; ProfileInput's default JSON has the protobuf numbers, which the
// firmware does not read (it falls back to PRESSURE and EASE_IN_OUT). Only
// this body uses names; the WebSocket path keeps the numbers. A value with
// no name is an error, so CreateProfile falls back to the WebSocket create.
func gaggiuinoRESTProfileBody(p ProfileInput) ([]byte, error) {
	// The outer field wins over the embedded field with the same JSON name,
	// so only type and curve change; every other key stays as before.
	type restTransition struct {
		*TransitionInput
		Curve *string `json:"curve"`
	}
	type restPhase struct {
		PhaseInput
		Type   string          `json:"type"`
		Target *restTransition `json:"target"`
	}
	type restProfile struct {
		ProfileInput
		Phases []restPhase `json:"phases"`
	}
	phases := make([]restPhase, len(p.Phases))
	for i, ph := range p.Phases {
		typeName, ok := ph.Type.Name()
		if !ok {
			return nil, fmt.Errorf("phases[%d]: phase type %d has no REST name", i, ph.Type)
		}
		phases[i] = restPhase{PhaseInput: ph, Type: typeName}
		if ph.Target == nil {
			continue
		}
		target := &restTransition{TransitionInput: ph.Target}
		if ph.Target.Curve != nil {
			curveName, ok := ph.Target.Curve.Name()
			if !ok {
				return nil, fmt.Errorf("phases[%d]: curve %d has no REST name", i, *ph.Target.Curve)
			}
			target.Curve = &curveName
		}
		phases[i].Target = target
	}
	return json.Marshal(restProfile{ProfileInput: p, Phases: phases})
}

// UpdateProfile is WebSocket-only (#580 live-verified there is no REST
// update equivalent).
func (a *GaggiuinoAdapter) UpdateProfile(ctx context.Context, m *Machine, profile ProfileInput) (ProfileSummary, error) {
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return ProfileSummary{}, err
	}
	saved, err := wsUpdateProfile(ctx, baseURL, profile)
	if err != nil {
		return ProfileSummary{}, err
	}
	return ProfileSummary{ID: strconv.Itoa(int(saved.ID)), Name: saved.Name}, nil
}

// DeleteProfile is WebSocket-only.
func (a *GaggiuinoAdapter) DeleteProfile(ctx context.Context, m *Machine, id string) ([]ProfileSummary, error) {
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return nil, err
	}
	profileID, err := parseGaggiuinoProfileID(id)
	if err != nil {
		return nil, err
	}
	remaining, err := wsDeleteProfile(ctx, baseURL, profileID)
	if err != nil {
		return nil, err
	}
	out := make([]ProfileSummary, len(remaining))
	for i, p := range remaining {
		out[i] = ProfileSummary{ID: strconv.Itoa(int(p.ID)), Name: p.Name}
	}
	return out, nil
}

func (a *GaggiuinoAdapter) SelectProfile(ctx context.Context, m *Machine, id string) error {
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return err
	}
	profileID, err := parseGaggiuinoProfileID(id)
	if err != nil {
		return err
	}
	_, err = httpPostBytes(ctx, fmt.Sprintf("%s/api/profile-select/%d", baseURL, profileID), nil, 5*time.Second)
	return err
}

func (a *GaggiuinoAdapter) Capabilities() Capabilities {
	t := true
	return Capabilities{
		ProfileEdit: true, BrewStart: false, Preheat: &t, Volumetric: &t, History: true,
		NativeMaintenanceLog: true, SettingsProxy: true,
	}
}

// ── #1639 machine-native service log ────────────────────────────────────

// ServiceLog is the Gaggiuino firmware's own service log (#578) — the
// machine-side counterpart to GLP's maintenance tracking, re-implemented in
// #1639. Only the two timestamps GLP also tracks are modeled; a zero time
// means the machine has never recorded that service (the firmware sends
// 0 for "never"). The machine's `shotsSince*` counters are deliberately
// ignored: GLP keeps computing those from its own shot history.
type ServiceLog struct {
	LastDescale   time.Time
	LastBackflush time.Time
}

// ErrServiceLogUnsupported reports that the machine's firmware has no
// /api/maintenance endpoint (HTTP 404 — an older build): callers should treat
// machine-native maintenance sync as unavailable on this machine rather than
// as a transport failure.
var ErrServiceLogUnsupported = errors.New("machine firmware has no service log")

// GetServiceLog reads the machine's native service log (#1639), via the same
// guarded machine HTTP helper GetSettings uses. A 404 (older firmware) maps
// to ErrServiceLogUnsupported.
func (a *GaggiuinoAdapter) GetServiceLog(ctx context.Context, m *Machine) (ServiceLog, error) {
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return ServiceLog{}, err
	}
	raw, err := httpGetBytes(ctx, baseURL+"/api/maintenance", 5*time.Second)
	if err != nil {
		var httpErr *machineHTTPError
		if errors.As(err, &httpErr) && httpErr.Status == http.StatusNotFound {
			return ServiceLog{}, ErrServiceLogUnsupported
		}
		return ServiceLog{}, err
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return ServiceLog{}, fmt.Errorf("gaggiuino: decoding service log: %w", err)
	}
	return ServiceLog{
		LastDescale:   epochSecondsToTime(obj["lastDescaleTimestamp"]),
		LastBackflush: epochSecondsToTime(obj["lastBackflushTimestamp"]),
	}, nil
}

// epochSecondsToTime converts one of the service log's epoch-second
// timestamp fields to a UTC time.Time, returning the zero time for 0 (never),
// a missing field, or any non-numeric value.
func epochSecondsToTime(v any) time.Time {
	var sec int64
	switch t := v.(type) {
	case float64:
		if t <= 0 || t > float64(math.MaxInt64) {
			return time.Time{}
		}
		sec = int64(t)
	case int64:
		sec = t
	case int:
		sec = int64(t)
	default:
		return time.Time{}
	}
	if sec <= 0 {
		return time.Time{}
	}
	return time.Unix(sec, 0).UTC()
}

// ── #1878 machine settings backup ───────────────────────────────────────

// MaxSettingsBackupBytes is the machine's own restore limit (256 KiB), so a
// larger document could never be restored and is not worth storing.
const MaxSettingsBackupBytes = 256 << 10

// ErrSettingsBackupUnsupported reports that the machine's firmware has no
// /api/settings/backup endpoint (HTTP 404 — firmware older than main-8aaf6f0).
var ErrSettingsBackupUnsupported = errors.New("machine firmware has no settings backup")

// ErrSettingsBackupTooLarge reports that the machine's settings backup exceeds
// the size the machine itself accepts on restore.
var ErrSettingsBackupTooLarge = errors.New("machine settings backup is larger than 256 KiB")

// GetSettingsBackup fetches the machine's full settings backup document
// (#1878). Gaggiuino-only and deliberately not on the Adapter interface, same
// as GetServiceLog: only the Gaggiuino firmware serves this endpoint. The body
// holds the machine's Wi-Fi and MQTT secrets, so callers must strip them
// before storing it and must never log it. A 404 maps to
// ErrSettingsBackupUnsupported.
func (a *GaggiuinoAdapter) GetSettingsBackup(ctx context.Context, m *Machine) ([]byte, error) {
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return nil, err
	}
	body, err := httpGetBytesCapped(ctx, baseURL+"/api/settings/backup", 10*time.Second, MaxSettingsBackupBytes+1)
	if err != nil {
		var httpErr *machineHTTPError
		if errors.As(err, &httpErr) {
			if httpErr.Status == http.StatusNotFound {
				return nil, ErrSettingsBackupUnsupported
			}
			// The response body is dropped on purpose: it could carry part of
			// the backup, which contains the machine's secrets.
			return nil, fmt.Errorf("machine settings backup: machine responded %d", httpErr.Status)
		}
		return nil, err
	}
	if len(body) > MaxSettingsBackupBytes {
		return nil, ErrSettingsBackupTooLarge
	}
	return body, nil
}

// SettingsRestoreError reports that the machine answered a settings restore
// with a non-2xx status (#1878). Message is the machine's own "error" text
// when its answer was a short JSON object carrying one, else "". Error()
// leaves Message out, so logging the error never repeats machine text; the
// rest of the answer is dropped because it could echo the posted document,
// which holds the machine's secrets.
type SettingsRestoreError struct {
	Status  int
	Message string
}

func (e *SettingsRestoreError) Error() string {
	return fmt.Sprintf("machine refused the settings restore (status %d)", e.Status)
}

// RestoreSettingsBackup posts a complete settings backup document to the
// machine, which applies it, Wi-Fi block included, and restarts (#1878).
// The request shape is the one the machine's own web UI uses on
// main-8aaf6f0 (POST /api/settings/backup, application/json, 1 byte to
// 256 KiB); the success answer is undocumented, so any 2xx counts as
// accepted and its body is ignored. body carries the machine's secrets:
// callers must never log or store it. A transport error can also mean the
// machine took the document and restarted before answering, so callers must
// not retry automatically. Gaggiuino-only and not on the Adapter interface,
// same as GetSettingsBackup.
func (a *GaggiuinoAdapter) RestoreSettingsBackup(ctx context.Context, m *Machine, body []byte) error {
	if len(body) == 0 {
		return errors.New("machine settings restore: empty document")
	}
	if len(body) > MaxSettingsBackupBytes {
		return ErrSettingsBackupTooLarge
	}
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return err
	}
	_, err = httpPostBytes(ctx, baseURL+"/api/settings/backup", body, 30*time.Second)
	if err != nil {
		var httpErr *machineHTTPError
		if errors.As(err, &httpErr) {
			return &SettingsRestoreError{Status: httpErr.Status, Message: restoreErrorMessage(httpErr.Body)}
		}
	}
	return err
}

// restoreErrorMessage reads the "error" string of the machine's JSON error
// answer. snippet is errorSnippet's first 200 bytes, so a longer answer no
// longer parses and gives "".
func restoreErrorMessage(snippet string) string {
	var answer struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(snippet), &answer); err != nil {
		return ""
	}
	return answer.Error
}

// ── #597 settings/control proxy ─────────────────────────────────────────

// GetSettings: category "" (the caller's `category == nil` case) reads the
// all-categories endpoint.
func (a *GaggiuinoAdapter) GetSettings(ctx context.Context, m *Machine, category string) (json.RawMessage, error) {
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return nil, err
	}
	path := "/api/settings"
	if category != "" {
		path = "/api/settings/" + category
	}
	raw, err := httpGetBytes(ctx, baseURL+path, 5*time.Second)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(raw), nil
}

// UpdateSettings forwards the exact request body bytes handlers.go read off
// the client request, unmodified — see http.go's httpPostBytes doc comment
// for why (the bool-as-string settings quirk, doc.go).
func (a *GaggiuinoAdapter) UpdateSettings(ctx context.Context, m *Machine, category string, payload json.RawMessage) (json.RawMessage, error) {
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return nil, err
	}
	raw, err := httpPostBytes(ctx, baseURL+"/api/settings/"+category, payload, 5*time.Second)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(raw), nil
}

func (a *GaggiuinoAdapter) SaveSettings(ctx context.Context, m *Machine) error {
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return err
	}
	return wsSaveSettings(ctx, baseURL)
}

func (a *GaggiuinoAdapter) SetOperationMode(ctx context.Context, m *Machine, mode proto.OperationMode) error {
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return err
	}
	return wsSetOperationMode(ctx, baseURL, mode)
}

func (a *GaggiuinoAdapter) Tare(ctx context.Context, m *Machine) error {
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return err
	}
	return wsTare(ctx, baseURL)
}

func (a *GaggiuinoAdapter) ServiceTest(ctx context.Context, m *Machine, peripheral proto.ServiceTestPeripheral) error {
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return err
	}
	_, err = wsServiceTest(ctx, baseURL, peripheral)
	return err
}

func (a *GaggiuinoAdapter) SaveActiveProfile(ctx context.Context, m *Machine) error {
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return err
	}
	return wsSaveActiveProfile(ctx, baseURL)
}

func (a *GaggiuinoAdapter) GetFirmwareProgress(ctx context.Context, m *Machine) (json.RawMessage, error) {
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return nil, err
	}
	raw, err := httpGetBytes(ctx, baseURL+"/api/firmware/progress", 5*time.Second)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(raw), nil
}

func (a *GaggiuinoAdapter) TriggerFirmwareUpdate(ctx context.Context, m *Machine) (json.RawMessage, error) {
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return nil, err
	}
	raw, err := httpPostBytes(ctx, baseURL+"/api/firmware/update-all", nil, 5*time.Second)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(raw), nil
}

// GetLiveSensorSnapshot/GetLiveSystemState are the adapter's synchronous
// cache reads (see live.go — no I/O happens directly here). Like every
// other adapter method, the base URL goes through BaseURLFor — NOT the
// unguarded normalizeBaseURL — so these two live-cache reads run through
// the same SSRF check (assertMachineHost) as every outbound call this
// adapter makes; a machine record with a blocked host must be rejected
// here too, not just on its REST/WS control-plane methods (#901 code
// review — these two previously bypassed the guard entirely).
func (a *GaggiuinoAdapter) GetLiveSensorSnapshot(ctx context.Context, m *Machine) (*proto.SensorStateSnapshotDto, error) {
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return nil, err
	}
	return a.live.GetLiveSensorSnapshot(baseURL), nil
}

func (a *GaggiuinoAdapter) GetLiveSystemState(ctx context.Context, m *Machine) (*proto.SystemStateDto, error) {
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return nil, err
	}
	return a.live.GetLiveSystemState(baseURL), nil
}
