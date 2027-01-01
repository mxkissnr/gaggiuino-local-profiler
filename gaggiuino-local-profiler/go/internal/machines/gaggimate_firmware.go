package machines

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Firmware updates of a GaggiMate (#2598). The machine looks for releases
// itself and reports the result in res:ota-settings; GLP makes no release
// lookup of its own. All frames used here exist since firmware v1.9.0.

const gaggiMateReleasesURL = "https://github.com/jniebuhr/gaggimate/releases/tag/"

// phase values of evt:ota-progress. 0 is idle, 2 is unused by the firmware.
const (
	gaggiMateOTADisplay    = 1
	gaggiMateOTAController = 3
	gaggiMateOTAFinished   = 4
	gaggiMateOTAFailed     = 5
)

var (
	errFirmwareUpdateBusy    = errors.New("the machine is busy; stop the current process first")
	errFirmwareUpdateRunning = errors.New("a firmware update is already running")
	errFirmwareUpdateNone    = errors.New("the machine reports no available update")
	errFirmwareUpdateTooOld  = errors.New("the update from GLP needs GaggiMate firmware v1.9.0 or newer")
)

// gaggiMateOTA is what the controller last said about its firmware. settings
// is the res:ota-settings frame, nil until the first one of a connection.
type gaggiMateOTA struct {
	settings map[string]any
	updating bool
	phase    int
	stage    int // last flashing phase, names the failed step
	progress float64
}

func (o *gaggiMateOTA) applySettings(msg map[string]any) {
	o.settings = msg
	o.updating = looseTruthy(msg["updating"])
}

func (o *gaggiMateOTA) applyProgress(msg map[string]any) {
	o.phase = int(looseFloat(msg["phase"]))
	o.progress = looseFloat(msg["progress"])
	switch o.phase {
	case gaggiMateOTADisplay, gaggiMateOTAController:
		o.stage = o.phase
		o.updating = true
	case gaggiMateOTAFinished, gaggiMateOTAFailed:
		o.updating = false
	}
}

func (o gaggiMateOTA) updateAvailable() bool {
	return looseTruthy(o.settings["displayUpdateAvailable"]) || looseTruthy(o.settings["controllerUpdateAvailable"])
}

// gaggiMateOTAWait bounds how long a version request waits for a connection it
// had to open. A var so tests can shorten it.
var gaggiMateOTAWait = 3 * time.Second

// otaState returns the firmware state of the controller and opens the live
// session when none runs: only the default machine and a watched one have a
// permanent session. ok is false while the controller has not answered yet.
func (c *gaggiMateLiveClient) otaState(baseURL string) (gaggiMateOTA, bool) {
	s := c.session(baseURL)
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.connected || s.ota.settings == nil {
		return gaggiMateOTA{}, false
	}
	return s.ota, true
}

// waitOTAState is otaState for a session that may just have been opened.
func (c *gaggiMateLiveClient) waitOTAState(ctx context.Context, baseURL string) (gaggiMateOTA, bool) {
	ctx, cancel := context.WithTimeout(ctx, gaggiMateOTAWait)
	defer cancel()
	for {
		if ota, ok := c.otaState(baseURL); ok {
			return ota, true
		}
		select {
		case <-ctx.Done():
			return gaggiMateOTA{}, false
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// FirmwareInfo is the FirmwareVersion answer for a GaggiMate; every version is
// null when the machine does not answer. knownOffline skips the attempt.
func (a *GaggiMateAdapter) FirmwareInfo(ctx context.Context, m *Machine, knownOffline bool) map[string]any {
	info := map[string]any{
		"installed": nil, "installedFrontend": nil, "latest": nil,
		"updateAvailable": false, "partial": false, "releaseUrl": nil, "channel": nil,
	}
	if knownOffline {
		return info
	}
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return info
	}
	ota, ok := a.live.waitOTAState(ctx, baseURL)
	if !ok {
		return info
	}
	if v, _ := ota.settings["displayVersion"].(string); v != "" {
		info["installed"] = v
	}
	channel, _ := ota.settings["channel"].(string)
	if validGaggiMateChannel(channel) {
		info["channel"] = channel
	}
	// The firmware strips the leading "v" from the latest version only.
	if latest, _ := ota.settings["latestVersion"].(string); latest != "" {
		tag := "v" + strings.TrimPrefix(latest, "v")
		info["latest"] = tag
		info["updateAvailable"] = ota.updateAvailable()
		if channel == "nightly" {
			tag = "nightly"
		}
		info["releaseUrl"] = gaggiMateReleasesURL + url.PathEscape(tag)
	}
	return info
}

// GetFirmwareProgress translates evt:ota-progress into the Gaggiuino progress
// format. The machine restarts after an update; until it has answered again the
// error reads as "unreachable" to the poller, never as finished.
func (a *GaggiMateAdapter) GetFirmwareProgress(ctx context.Context, m *Machine) (json.RawMessage, error) {
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return nil, err
	}
	ota, ok := a.live.otaState(baseURL)
	if !ok {
		return nil, errGaggiMateNotConnected
	}
	out := map[string]any{"status": "IDLE", "progress": 0}
	switch {
	case ota.updating:
		out["status"], out["progress"] = "IN_PROGRESS", ota.progress
	case ota.phase == gaggiMateOTAFinished:
		out["status"], out["progress"] = "SUCCESS", 100
	case ota.phase == gaggiMateOTAFailed:
		out["status"] = "ERROR"
	}
	switch ota.stage {
	case gaggiMateOTADisplay:
		out["type"] = "D_FW"
	case gaggiMateOTAController:
		out["type"] = "C_FW"
	}
	return json.Marshal(out)
}

// TriggerFirmwareUpdate starts the update of controller and display. The
// firmware does not check whether it is idle and sends no response, so both
// checks happen here.
func (a *GaggiMateAdapter) TriggerFirmwareUpdate(ctx context.Context, m *Machine) (json.RawMessage, error) {
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return nil, err
	}
	status, version, _, ok := a.live.controlSnapshot(baseURL)
	ota, otaOK := a.live.otaState(baseURL)
	if !ok || !otaOK {
		return nil, errGaggiMateNotConnected
	}
	if !gaggiMateControlFirmware(version) {
		return nil, errFirmwareUpdateTooOld
	}
	if ota.updating {
		return nil, errFirmwareUpdateRunning
	}
	if !ota.updateAvailable() {
		return nil, errFirmwareUpdateNone
	}
	// Only standby (0) and an idle brew mode (1) are safe: steam and hot water
	// heat or pump without an active process.
	process, _ := status["process"].(map[string]any)
	if looseFloat(status["m"]) > 1 || looseFloat(process["a"]) == 1 {
		return nil, errFirmwareUpdateBusy
	}
	s := a.live.peek(baseURL)
	if s == nil {
		return nil, errGaggiMateNotConnected
	}
	// A second request must not slip in before the machine reports progress,
	// and the result of an earlier run must not be read as this one's.
	s.mu.Lock()
	if s.ota.updating {
		s.mu.Unlock()
		return nil, errFirmwareUpdateRunning
	}
	s.ota.updating, s.ota.phase, s.ota.stage, s.ota.progress = true, 0, 0, 0
	s.mu.Unlock()
	if err := a.live.controlSend(ctx, baseURL, map[string]any{"tp": "req:ota-start"}); err != nil {
		s.mu.Lock()
		s.ota.updating = false
		s.mu.Unlock()
		return nil, err
	}
	return json.RawMessage(`{"success":true,"message":"update started"}`), nil
}

func validGaggiMateChannel(channel string) bool {
	return channel == "latest" || channel == "nightly"
}

// SetFirmwareChannel stores the release channel on the machine, which then
// looks for updates again on its own.
func (a *GaggiMateAdapter) SetFirmwareChannel(ctx context.Context, m *Machine, channel string) error {
	baseURL, err := BaseURLFor(ctx, m)
	if err != nil {
		return err
	}
	if _, ok := a.live.waitOTAState(ctx, baseURL); !ok {
		return errGaggiMateNotConnected
	}
	return a.live.controlSend(ctx, baseURL, map[string]any{"tp": "req:ota-settings", "update": true, "channel": channel})
}

// setFirmwareChannel serves PUT /api/machine/firmware/channel. A Gaggiuino
// keeps its channel in the system settings instead.
func (h *Handlers) setFirmwareChannel(w http.ResponseWriter, r *http.Request) {
	var body struct {
		MachineID *int64 `json:"machineId"`
		Channel   string `json:"channel"`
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
		writeError(w, http.StatusNotImplemented, fmt.Sprintf("%s machines keep the release channel in their system settings", machine.Type))
		return
	}
	if !validGaggiMateChannel(body.Channel) {
		writeError(w, http.StatusBadRequest, "channel must be latest or nightly")
		return
	}
	if err := mate.SetFirmwareChannel(r.Context(), machine, body.Channel); err != nil {
		writeFirmwareError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// writeFirmwareError answers a refused update with 409 and its reason; every
// other error is a machine that did not answer.
func writeFirmwareError(w http.ResponseWriter, err error) {
	for _, refused := range []error{errFirmwareUpdateBusy, errFirmwareUpdateRunning, errFirmwareUpdateNone, errFirmwareUpdateTooOld} {
		if errors.Is(err, refused) {
			writeError(w, http.StatusConflict, refused.Error())
			return
		}
	}
	writeError(w, http.StatusBadGateway, err.Error())
}
