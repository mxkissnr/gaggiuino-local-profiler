package machines

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/httputil"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines/proto"
)

// This file is the #597 Gaggiuino settings/control proxy (settings
// read/write, opmode/tare/service-test, active-profile persistence,
// firmware OTA, live sensor/system state). Every route here is gated by
// requireSettingsProxySupport.

var gaggiuinoSettingsCategories = map[string]bool{
	"boiler": true, "system": true, "display": true, "scales": true, "led": true, "theme": true,
}

func (h *Handlers) registerControlRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/machine/settings", h.getSettings)
	// Registered before the /{category} route below so this exact path
	// always wins — Go's ServeMux already prefers the more specific
	// literal pattern regardless of registration order (see
	// shots/handlers.go's header comment on the same non-issue), but
	// registered in this order for readability.
	mux.HandleFunc("POST /api/machine/settings", h.changeSettings)
	mux.HandleFunc("POST /api/machine/settings/save", h.saveSettings)
	mux.HandleFunc("POST /api/machine/settings/{category}", h.updateSettings)

	mux.HandleFunc("POST /api/machine/opmode", h.setOperationMode)
	mux.HandleFunc("POST /api/machine/tare", h.tare)
	mux.HandleFunc("POST /api/machine/service-test", h.serviceTest)

	mux.HandleFunc("POST /api/machine/profile/save", h.saveActiveProfile)

	mux.HandleFunc("GET /api/machine/firmware/progress", h.firmwareProgress)
	mux.HandleFunc("POST /api/machine/firmware/update", h.triggerFirmwareUpdate)
	mux.HandleFunc("GET /api/machine/firmware/version", h.firmwareVersion)
	mux.HandleFunc("PUT /api/machine/firmware/channel", h.setFirmwareChannel)

	mux.HandleFunc("GET /api/machine/live", h.machineLive)
}

// resolveWithAdapter performs the repeated resolve-machine + get-adapter
// pair every route in this file (and handlers_profiles.go, machine_control.go)
// opens with. valid is false when a machineId was given but could not be
// parsed (see queryMachineID); an explicit id that names no machine is
// ErrUnknownMachine. Both are rejected on mutating requests -- only GET keeps
// the old lenient "fall back to the default machine" behavior, because the
// frontend still sends machineId=all to some GET routes.
func (h *Handlers) resolveWithAdapter(w http.ResponseWriter, r *http.Request, machineID *int64, valid bool) (*Machine, Adapter, bool) {
	lenient := r.Method == http.MethodGet
	if !valid {
		if !lenient {
			writeError(w, http.StatusBadRequest, "Invalid machineId")
			return nil, nil, false
		}
		machineID = nil
	}
	machine, err := h.registry.ResolveMachine(machineID)
	if errors.Is(err, ErrUnknownMachine) {
		if lenient {
			machine, err = h.registry.GetDefaultMachine()
		} else {
			writeError(w, http.StatusNotFound, "Unknown machine")
			return nil, nil, false
		}
	}
	if err != nil {
		internalError(w, err)
		return nil, nil, false
	}
	adapter, err := h.GetAdapter(machine)
	if err != nil {
		writeAdapterError(w, err)
		return nil, nil, false
	}
	return machine, adapter, true
}

// writeAdapterError answers a request that needs a connection to the machine.
func writeAdapterError(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrNoConnection) {
		writeError(w, http.StatusNotImplemented, err.Error())
		return
	}
	internalError(w, err)
}

func (h *Handlers) getSettings(w http.ResponseWriter, r *http.Request) {
	machineID, valid := queryMachineID(r)
	machine, adapter, ok := h.resolveWithAdapter(w, r, machineID, valid)
	if !ok {
		return
	}
	category := r.URL.Query().Get("category")
	// A GaggiMate answers without a category only (#2599).
	_, mate := adapter.(*GaggiMateAdapter)
	if !(mate && category == "") && !requireSettingsProxySupport(w, adapter, machine) {
		return
	}
	if category != "" && !gaggiuinoSettingsCategories[category] && category != "versions" {
		writeError(w, http.StatusBadRequest, "unknown settings category: "+category)
		return
	}
	if h.machineKnownOffline(machine.ID) {
		// #1762: the poller already knows the machine is unreachable, so skip the
		// ~5s adapter timeout and answer at once. The generic message keeps the
		// machine's host out of the response body.
		writeError(w, http.StatusBadGateway, "machine offline")
		return
	}
	settings, err := adapter.GetSettings(r.Context(), machine, category)
	if err != nil {
		// The adapter error embeds the machine's host (and possibly the full URL),
		// so log it server-side and answer with a generic message (#1762).
		slog.Warn("reading machine settings failed", "machineId", machine.ID, "category", category, "err", err)
		writeError(w, http.StatusBadGateway, "machine unreachable")
		return
	}
	// #1431/#2231: the machine's MQTT password and its visualizer/profiler
	// tokens (system and each Cafe Mode user's) must never reach the browser.
	// Every category is redacted, so a token in a new place is covered too.
	settings = RedactSettings(settings)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(settings)
}

func (h *Handlers) saveSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		MachineID *int64 `json:"machineId"`
	}
	if !decodeJSONBody(w, r, &body) {
		return
	}
	machine, adapter, ok := h.resolveWithAdapter(w, r, body.MachineID, true)
	if !ok {
		return
	}
	if !requireSettingsProxySupport(w, adapter, machine) {
		return
	}
	if err := adapter.SaveSettings(r.Context(), machine); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handlers) updateSettings(w http.ResponseWriter, r *http.Request) {
	rawBody, ok := readRawJSONBody(w, r)
	if !ok {
		return
	}
	machineID, rawBody := takeMachineID(rawBody)
	machine, adapter, ok := h.resolveWithAdapter(w, r, machineID, true)
	if !ok {
		return
	}
	if !requireSettingsProxySupport(w, adapter, machine) {
		return
	}
	category := r.PathValue("category")
	if !gaggiuinoSettingsCategories[category] {
		writeError(w, http.StatusBadRequest, "unknown or read-only settings category: "+category)
		return
	}
	if err := ValidateSettingsPayload(rawBody); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if category == "system" || category == "display" {
		// #1431/#2231: the browser never receives the machine's secrets
		// (RedactSettings), so a form it posts back lacks them. Put the
		// machine's current values back before forwarding, so a save never
		// wipes a password or token; a display write is also merged over the
		// machine's current display settings, so it never drops homeUsers.
		prepared, err := prepareSettingsWrite(category, rawBody, func() ([]byte, error) {
			return adapter.GetSettings(r.Context(), machine, category)
		})
		if errors.Is(err, errInvalidSettingsPayload) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		rawBody = prepared
	}
	result, err := adapter.UpdateSettings(r.Context(), machine, category, rawBody)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	// #1431/#2231: the machine's own POST response echoes the applied
	// settings, secrets included; redact them before forwarding to the browser.
	result = RedactSettings(result)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(result)
}

func (h *Handlers) setOperationMode(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Mode      json.RawMessage `json:"mode"`
		MachineID *int64          `json:"machineId"`
	}
	if !decodeJSONBody(w, r, &body) {
		return
	}
	machine, adapter, ok := h.resolveWithAdapter(w, r, body.MachineID, true)
	if !ok {
		return
	}
	if mate, ok := adapter.(*GaggiMateAdapter); ok {
		var name string
		_ = json.Unmarshal(body.Mode, &name)
		number, known := gaggiMateModes[name]
		if !known {
			writeError(w, http.StatusBadRequest, "invalid mode: a GaggiMate knows STANDBY, BREW_AUTO, STEAM, HOT_WATER and GRIND")
			return
		}
		if err := mate.SwitchMode(r.Context(), h.registry, machine, number); err != nil {
			writeControlError(w, machine, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	if !requireSettingsProxySupport(w, adapter, machine) {
		return
	}
	var mode proto.OperationMode
	if len(body.Mode) > 0 {
		if err := json.Unmarshal(body.Mode, &mode); err != nil {
			writeError(w, http.StatusBadRequest, "invalid mode: "+err.Error())
			return
		}
	}
	if err := ValidateOperationMode(mode); err != nil {
		writeError(w, http.StatusBadRequest, "invalid mode: "+err.Error())
		return
	}
	if err := adapter.SetOperationMode(r.Context(), machine, mode); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handlers) tare(w http.ResponseWriter, r *http.Request) {
	var body struct {
		MachineID *int64 `json:"machineId"`
	}
	if !decodeJSONBody(w, r, &body) {
		return
	}
	machine, adapter, ok := h.resolveWithAdapter(w, r, body.MachineID, true)
	if !ok {
		return
	}
	if mate, ok := adapter.(*GaggiMateAdapter); ok {
		if err := mate.TareScale(r.Context(), h.registry, machine); err != nil {
			writeControlError(w, machine, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	if !requireSettingsProxySupport(w, adapter, machine) {
		return
	}
	if err := adapter.Tare(r.Context(), machine); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handlers) serviceTest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Peripheral proto.ServiceTestPeripheral `json:"peripheral"`
		MachineID  *int64                      `json:"machineId"`
	}
	if !decodeJSONBody(w, r, &body) {
		return
	}
	machine, adapter, ok := h.resolveWithAdapter(w, r, body.MachineID, true)
	if !ok {
		return
	}
	if !requireSettingsProxySupport(w, adapter, machine) {
		return
	}
	if err := ValidateServiceTestPeripheral(body.Peripheral); err != nil {
		writeError(w, http.StatusBadRequest, "invalid peripheral: "+err.Error())
		return
	}
	if err := adapter.ServiceTest(r.Context(), machine, body.Peripheral); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handlers) saveActiveProfile(w http.ResponseWriter, r *http.Request) {
	var body struct {
		MachineID *int64 `json:"machineId"`
	}
	if !decodeJSONBody(w, r, &body) {
		return
	}
	machine, adapter, ok := h.resolveWithAdapter(w, r, body.MachineID, true)
	if !ok {
		return
	}
	if !requireSettingsProxySupport(w, adapter, machine) {
		return
	}
	if err := adapter.SaveActiveProfile(r.Context(), machine); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handlers) firmwareProgress(w http.ResponseWriter, r *http.Request) {
	machineID, valid := queryMachineID(r)
	machine, adapter, ok := h.resolveWithAdapter(w, r, machineID, valid)
	if !ok {
		return
	}
	progress, err := adapter.GetFirmwareProgress(r.Context(), machine)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(progress)
}

func (h *Handlers) triggerFirmwareUpdate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		MachineID  *int64 `json:"machineId"`
		SkipBackup bool   `json:"skipBackup"`
	}
	if !decodeJSONBody(w, r, &body) {
		return
	}
	machine, adapter, ok := h.resolveWithAdapter(w, r, body.MachineID, true)
	if !ok {
		return
	}
	// #1878: settings backup before the update. Fail closed: an error or a
	// panic in the hook means there is no backup, so the update does not
	// start. skipBackup is the user's explicit override; the hook still
	// refuses while another backup or restore of this machine runs.
	if h.beforeFirmwareUpdate != nil {
		var hookErr error
		if httputil.SafeCall("machines: pre-update settings backup", func() {
			hookErr = h.beforeFirmwareUpdate(r.Context(), machine, body.SkipBackup)
		}) {
			hookErr = errors.New("pre-update settings backup panicked")
		}
		if hookErr != nil {
			writePreUpdateError(w, hookErr)
			return
		}
	}
	// #1136 follow-up: resolve the installed/target version BEFORE triggering
	// the update -- a successful trigger reboots the machine, so after that
	// call neither `versions` nor `system` can be read reliably. Only done
	// when a maintenance-log hook is wired, and entirely best-effort: any
	// error or panic inside the lookup degrades to an empty string for that
	// side and never touches the update or this response.
	var from, to string
	if h.onFirmwareUpdate != nil {
		httputil.SafeCall("machines: firmware update version lookup", func() {
			from, to = h.firmwareFromTo(r.Context(), machine, adapter)
		})
	}
	result, err := adapter.TriggerFirmwareUpdate(r.Context(), machine)
	if err != nil {
		writeFirmwareError(w, err)
		return
	}
	// #1136: record the update in the machine's maintenance log. Only on
	// success (the failure path above already returned), and never let the
	// hook change this response -- its error is logged, and a panic inside
	// it is contained by SafeCall.
	if h.onFirmwareUpdate != nil {
		var cbErr error
		httputil.SafeCall("machines: firmware update maintenance log", func() {
			cbErr = h.onFirmwareUpdate(machine, from, to)
		})
		if cbErr != nil {
			slog.Warn("firmware update: maintenance log callback failed", "err", cbErr)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(result)
}

// writePreUpdateError answers a firmware update that the pre-update settings
// backup stopped (#1878). The hook's error is never echoed, because it can
// carry the machine host; the texts are fixed.
func writePreUpdateError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrPreUpdateBusy):
		writeJSON(w, http.StatusConflict, map[string]string{
			"error": "Another settings backup or restore of this machine is running",
			"code":  "operation_running",
		})
	case errors.Is(err, ErrPreUpdateUnreachable):
		writeJSON(w, http.StatusBadGateway, map[string]string{
			"error": "The machine did not answer",
			"code":  "machine_unreachable",
		})
	default:
		writeJSON(w, http.StatusBadGateway, map[string]string{
			"error": "The settings backup before the update failed, so the update was not started",
			"code":  "pre_update_backup_failed",
		})
	}
}

// installedVersions reads the controller (coreVersion) and frontend
// (frontVersion) firmware hashes from the machine's `versions` settings
// (#2229). An absent or empty frontVersion yields nil, so older firmware that
// does not report it behaves exactly as before.
func installedVersions(raw json.RawMessage) (core, front *string) {
	var versions struct {
		CoreVersion  *string `json:"coreVersion"`
		FrontVersion *string `json:"frontVersion"`
	}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &versions)
	}
	if versions.FrontVersion != nil && *versions.FrontVersion == "" {
		versions.FrontVersion = nil
	}
	return versions.CoreVersion, versions.FrontVersion
}

// firmwareFromTo best-effort resolves the version being replaced (from: the
// machine's installed `versions`.coreVersion, plus the frontVersion when a
// half-finished update left it on another hash, #2229) and the version it is updating
// to (to: the latest release on the machine's `system`.releaseChannel),
// mirroring the reads firmwareVersion above already does. Both reads are
// wrapped in SafeCall and swallow every error/panic, so a missing or
// unreachable machine simply yields an empty side rather than affecting the
// update; to stays empty when the release lookup fails or reports nothing.
func (h *Handlers) firmwareFromTo(ctx context.Context, machine *Machine, adapter Adapter) (from, to string) {
	if mate, ok := adapter.(*GaggiMateAdapter); ok {
		info := mate.FirmwareInfo(ctx, machine, false)
		from, _ = info["installed"].(string)
		to, _ = info["latest"].(string)
		return from, to
	}
	var versionsRaw json.RawMessage
	httputil.SafeCall("machines: firmware update from-version fetch", func() {
		versionsRaw, _ = adapter.GetSettings(ctx, machine, "versions")
	})
	core, front := installedVersions(versionsRaw)
	if core != nil {
		from = *core
		if from != "" && front != nil && *front != from {
			from += " (frontend " + *front + ")"
		}
	}

	var systemRaw json.RawMessage
	httputil.SafeCall("machines: firmware update system-settings fetch", func() {
		systemRaw, _ = adapter.GetSettings(ctx, machine, "system")
	})
	var system map[string]any
	if len(systemRaw) > 0 {
		_ = json.Unmarshal(systemRaw, &system)
	}
	channel := ParseReleaseChannel(system["releaseChannel"])
	httputil.SafeCall("machines: firmware update latest-release lookup", func() {
		latest, err := h.firmware.GetLatestFirmwareRelease(ctx, channel)
		if err == nil && latest != nil {
			to = latest.Hash
		}
	})
	return from, to
}

// errMachineOffline marks the firmwareVersion fast path where the poller already
// knows the machine is unreachable (#1572). It only exists to drive the handler
// into its existing "settings fetches failed" branch; it is never surfaced to
// the client, which sees the ordinary unknown-version 200.
var errMachineOffline = errors.New("machine known offline")

// firmwareVersion serves GET /api/machine/firmware/version (#620).
func (h *Handlers) firmwareVersion(w http.ResponseWriter, r *http.Request) {
	machineID, valid := queryMachineID(r)
	machine, adapter, ok := h.resolveWithAdapter(w, r, machineID, valid)
	if !ok {
		return
	}
	if mate, ok := adapter.(*GaggiMateAdapter); ok {
		writeJSON(w, http.StatusOK, h.withLastKnownFirmware(machine, mate.FirmwareInfo(r.Context(), machine, h.machineKnownOffline(machine.ID))))
		return
	}
	if !requireSettingsProxySupport(w, adapter, machine) {
		return
	}
	var versionsRaw, systemRaw json.RawMessage
	var versionsErr, systemErr error
	var versionsPanicked bool
	if h.machineKnownOffline(machine.ID) {
		// #1572: the poller already knows this machine is unreachable, so skip
		// both live settings fetches and fall through to the existing
		// versionsErr branch below. That branch already writes exactly the
		// "unknown" response (installed/latest null, updateAvailable false)
		// this endpoint gives when the settings reads fail.
		versionsErr = errMachineOffline
		systemErr = errMachineOffline
	} else {
		// The "versions" and "system" settings reads are independent (#901 code
		// review), so fetch them concurrently instead of paying two round-trips
		// back to back.
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			if httputil.SafeCall("machines: firmware version fetch", func() {
				versionsRaw, versionsErr = adapter.GetSettings(r.Context(), machine, "versions")
			}) {
				versionsErr = fmt.Errorf("internal error fetching versions settings")
				versionsPanicked = true
			}
		}()
		go func() {
			defer wg.Done()
			if httputil.SafeCall("machines: firmware version fetch", func() {
				systemRaw, systemErr = adapter.GetSettings(r.Context(), machine, "system")
			}) {
				systemErr = fmt.Errorf("internal error fetching system settings")
			}
		}()
		wg.Wait()
	}
	// #1037: a recovered panic is a genuine backend bug, not a routine
	// offline machine -- keep surfacing that as 502 (see
	// TestFirmwareVersion_PanicDuringSettingsFetchReturns502).
	//
	// #1046: every other `versions` fetch failure (the ordinary case: the
	// machine's host is simply unreachable) used to also 502 here, back when
	// this endpoint only ever fired from an explicit "open Edit form" click.
	// #1046 moved the call onto every Gaggiuino row's automatic list-render
	// load, so an offline machine now hits this on every Settings open --
	// same tolerant-of-unreachable shape testMachine() (handlers_registry.go)
	// already uses for "Verbindung testen", degrading to a 200 with nulled-
	// out fields instead of a 502 the browser itself logs as a console error
	// regardless of any client-side .catch().
	if versionsErr != nil {
		if versionsPanicked {
			writeError(w, http.StatusBadGateway, versionsErr.Error())
			return
		}
		slog.Warn("firmware version: versions settings fetch failed, reporting unknown", "err", versionsErr)
		writeJSON(w, http.StatusOK, h.withLastKnownFirmware(machine, map[string]any{
			"installed": nil, "installedFrontend": nil, "latest": nil,
			"updateAvailable": false, "partial": false, "releaseUrl": nil,
		}))
		return
	}
	installed, front := installedVersions(versionsRaw)
	var system map[string]any
	if systemErr != nil {
		slog.Warn("firmware version: system settings fetch failed, using default release channel", "err", systemErr)
	} else {
		_ = json.Unmarshal(systemRaw, &system)
	}

	channel := ParseReleaseChannel(system["releaseChannel"])
	latest, err := h.firmware.GetLatestFirmwareRelease(r.Context(), channel)
	if err != nil {
		slog.Warn("firmware version: latest-release lookup failed, reporting installed version only", "err", err)
		latest = nil
	}

	// #2229: a half-finished update leaves the controller on the new hash and
	// the frontend on the old one. Either part behind the latest release is an
	// available update, and two different hashes mark the split state.
	hasCore := installed != nil && *installed != ""
	partial := hasCore && front != nil && *front != *installed
	updateAvailable := hasCore && latest != nil &&
		(*installed != latest.Hash || (front != nil && *front != latest.Hash))
	resp := map[string]any{
		"installed":         nullOr(installed),
		"installedFrontend": nullOr(front),
		"latest":            nil,
		"updateAvailable":   updateAvailable,
		"partial":           partial,
		"releaseUrl":        nil,
	}
	if latest != nil {
		resp["latest"] = latest.Hash
		resp["releaseUrl"] = latest.ReleaseURL
	}
	writeJSON(w, http.StatusOK, h.withLastKnownFirmware(machine, resp))
}

func nullOr(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

// machineLive serves GET /api/machine/live: latest cached live sensor/
// system-state pushes from the machine's persistent WebSocket session
// (live.go) — null until the first push arrives.
func (h *Handlers) machineLive(w http.ResponseWriter, r *http.Request) {
	machineID, valid := queryMachineID(r)
	machine, adapter, ok := h.resolveWithAdapter(w, r, machineID, valid)
	if !ok {
		return
	}
	if mate, ok := adapter.(*GaggiMateAdapter); ok {
		live, err := mate.LiveState(r.Context(), machine)
		if err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, live)
		return
	}
	if !requireSettingsProxySupport(w, adapter, machine) {
		return
	}
	sensorSnap, err := adapter.GetLiveSensorSnapshot(r.Context(), machine)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	sysState, err := adapter.GetLiveSystemState(r.Context(), machine)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sensorSnap": sensorSnap,
		"sysState":   sysState,
	})
}
