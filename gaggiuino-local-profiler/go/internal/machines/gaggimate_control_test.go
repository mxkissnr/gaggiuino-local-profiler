package machines

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

var gaggiMateSecrets = map[string]any{
	"wifiPassword": "wifi-geheim", "apPassword": "ap-geheim", "haUser": "ha-nutzer", "haPassword": "ha-geheim",
}

// mateFixture is a GaggiMate with a settings endpoint behind GLP's routes.
type mateFixture struct {
	t        *testing.T
	fake     *fakeControlGaggiMate
	registry *Registry
	mux      *http.ServeMux
	id       string

	mu       sync.Mutex
	settings map[string]any
	posts    []url.Values
	ignore   string // field the controller does not know
	code     int
}

func newMateFixture(t *testing.T) *mateFixture {
	t.Helper()
	allowLoopbackMachineHost(t)
	old := gaggiMateControlWait
	gaggiMateControlWait = 500 * time.Millisecond
	t.Cleanup(func() { gaggiMateControlWait = old })
	f := &mateFixture{t: t, fake: newFakeControlGaggiMate(), code: http.StatusOK, settings: map[string]any{
		"startupMode": "standby", "targetSteamTemp": 145.0, "clock24hFormat": true, "homekit": true, "wifiSsid": "netz",
	}}
	t.Cleanup(f.fake.Close)
	for k, v := range gaggiMateSecrets {
		f.settings[k] = v
	}
	ws := f.fake.Config.Handler
	f.fake.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/settings" {
			ws.ServeHTTP(w, r)
			return
		}
		f.serveSettings(w, r)
	})
	h, registry, _ := newTestHandlers(t)
	t.Cleanup(h.gaggimate.(*GaggiMateAdapter).live.DisconnectAll)
	f.registry = registry
	machine, err := registry.CreateMachine(MachineInput{Name: strPtr("GM"), Type: strPtr("gaggimate"), Host: strPtr(f.fake.URL)})
	if err != nil {
		t.Fatalf("CreateMachine: %v", err)
	}
	f.mux, f.id = newMux(h), strconv.FormatInt(machine.ID, 10)
	return f
}

func (f *mateFixture) serveSettings(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Method == http.MethodPost {
		_ = r.ParseForm()
		f.posts = append(f.posts, r.PostForm)
		for k := range r.PostForm {
			if k == f.ignore {
				continue
			}
			text := r.PostForm.Get(k)
			switch f.settings[k].(type) {
			case bool:
				f.settings[k] = text == "1"
			case float64:
				f.settings[k], _ = strconv.ParseFloat(text, 64)
			default:
				f.settings[k] = text
			}
		}
	}
	w.WriteHeader(f.code)
	_ = json.NewEncoder(w).Encode(f.settings)
}

func (f *mateFixture) allow() {
	f.t.Helper()
	if err := f.registry.SetMachineControlEnabled(true); err != nil {
		f.t.Fatal(err)
	}
}

func (f *mateFixture) post(path, fields string) *httptest.ResponseRecorder {
	f.t.Helper()
	return doRequest(f.mux, httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"machineId":`+f.id+fields+`}`)))
}

func (f *mateFixture) written() []url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.posts
}

func (f *mateFixture) want(rec *httptest.ResponseRecorder, code int, text string) {
	f.t.Helper()
	if rec.Code != code || !strings.Contains(rec.Body.String(), text) {
		f.t.Fatalf("answer = %d %s, want %d with %q", rec.Code, rec.Body, code, text)
	}
}

func assertNoGaggiMateSecret(t *testing.T, where, text string) {
	t.Helper()
	for key, value := range gaggiMateSecrets {
		if strings.Contains(text, key) || strings.Contains(text, value.(string)) {
			t.Fatalf("%s contains %s: %s", where, key, text)
		}
	}
}

func gmStatus(mode float64, state string, process map[string]any) map[string]any {
	return map[string]any{"tp": "evt:status", "m": mode, "sys": map[string]any{"s": state}, "process": process}
}

func TestGaggiMateControl_RefusedWhileOff(t *testing.T) {
	f := newMateFixture(t)
	f.want(f.post("/api/machine/opmode", `,"mode":"STEAM"`), http.StatusForbidden, "disabled")
	f.want(f.post("/api/machine/tare", ""), http.StatusForbidden, "disabled")
	f.want(f.post("/api/machine/settings", `,"settings":{"targetSteamTemp":140}`), http.StatusForbidden, "disabled")
	if f.fake.conns.Load() != 0 || len(f.written()) != 0 {
		t.Fatal("GLP contacted the machine although machine control is off")
	}
}

func TestGaggiMateControl_ModeReachesMachine(t *testing.T) {
	f := newMateFixture(t)
	f.allow()
	go func() {
		for i := 0; i < 200 && !f.fake.receivedType("req:change-mode"); i++ {
			time.Sleep(5 * time.Millisecond)
		}
		f.fake.setStatus(gmStatus(2, "ready", nil))
	}()
	f.want(f.post("/api/machine/opmode", `,"mode":"STEAM"`), http.StatusOK, "ok")
	frames := f.fake.framesOfType("req:change-mode")
	if len(frames) != 1 || frames[0]["mode"] != 2.0 {
		t.Fatalf("frames = %v, want one with mode 2", frames)
	}
	// The mode is already set: nothing more is sent.
	f.want(f.post("/api/machine/opmode", `,"mode":"STEAM"`), http.StatusOK, "ok")
	if n := len(f.fake.framesOfType("req:change-mode")); n != 1 {
		t.Fatalf("%d mode frames, want 1", n)
	}
}

func TestGaggiMateControl_ModeRefused(t *testing.T) {
	f := newMateFixture(t)
	f.allow()
	for _, mode := range []string{`"HOME"`, `"FLUSH"`, `2`, `null`} {
		f.want(f.post("/api/machine/opmode", `,"mode":`+mode), http.StatusBadRequest, "STANDBY")
	}
	f.want(f.post("/api/machine/opmode", ""), http.StatusBadRequest, "STANDBY")
	if f.fake.receivedType("req:change-mode") {
		t.Fatal("a refused mode was sent")
	}
	// The controller drops the frame: no success is reported.
	f.want(f.post("/api/machine/opmode", `,"mode":"STANDBY"`), http.StatusBadGateway, "did not switch")
}

func TestGaggiMateControl_BusyAndNotReady(t *testing.T) {
	f := newMateFixture(t)
	f.allow()
	f.fake.setStatus(gmStatus(1, "ready", map[string]any{"a": 1.0}))
	f.want(f.post("/api/machine/opmode", `,"mode":"STEAM"`), http.StatusConflict, "busy")
	f.want(f.post("/api/machine/tare", ""), http.StatusConflict, "busy")
	f.want(f.post("/api/machine/settings", `,"settings":{"targetSteamTemp":140}`), http.StatusConflict, "busy")

	f = newMateFixture(t)
	f.allow()
	f.fake.setStatus(gmStatus(0, "error", nil))
	f.want(f.post("/api/machine/opmode", `,"mode":"BREW_AUTO"`), http.StatusConflict, "not ready")
	if f.fake.receivedType("req:change-mode") || f.fake.receivedType("req:scale:tare") || len(f.written()) != 0 {
		t.Fatal("a refused command was sent")
	}
}

func TestGaggiMateControl_OldFirmware(t *testing.T) {
	f := newMateFixture(t)
	f.allow()
	f.fake.setVersion("v1.8.1")
	f.want(f.post("/api/machine/settings", `,"settings":{"targetSteamTemp":140}`), http.StatusConflict, "v1.9.0")
	if len(f.written()) != 0 {
		t.Fatal("settings were written to firmware that clears omitted switches")
	}
}

func TestGaggiMateControl_Tare(t *testing.T) {
	f := newMateFixture(t)
	f.allow()
	f.want(f.post("/api/machine/tare", ""), http.StatusOK, "ok")
	waitUntil(t, 2*time.Second, func() bool { return f.fake.receivedType("req:scale:tare") })
}

func TestGaggiMateSettings_NoSecretAnywhere(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	f := newMateFixture(t)
	f.allow()
	read := func() *httptest.ResponseRecorder {
		return doRequest(f.mux, httptest.NewRequest(http.MethodGet, "/api/machine/settings?machineId="+f.id, nil))
	}
	rec := read()
	f.want(rec, http.StatusOK, `"targetSteamTemp":145`)
	assertNoGaggiMateSecret(t, "read", rec.Body.String())

	rec = f.post("/api/machine/settings", `,"settings":{"targetSteamTemp":140}`)
	f.want(rec, http.StatusOK, `"targetSteamTemp":140`)
	assertNoGaggiMateSecret(t, "write", rec.Body.String())

	f.mu.Lock()
	f.code = http.StatusInternalServerError
	f.mu.Unlock()
	rec = read()
	f.want(rec, http.StatusBadGateway, "unreachable")
	assertNoGaggiMateSecret(t, "read error", rec.Body.String())
	rec = f.post("/api/machine/settings", `,"settings":{"targetSteamTemp":141}`)
	f.want(rec, http.StatusBadGateway, "500")
	assertNoGaggiMateSecret(t, "write error", rec.Body.String())
	assertNoGaggiMateSecret(t, "log", logs.String())
}

func TestGaggiMateSettings_WritesOnlyTheNamedFields(t *testing.T) {
	f := newMateFixture(t)
	f.allow()
	f.want(f.post("/api/machine/settings", `,"settings":{"clock24hFormat":false,"startupMode":"brew"}`), http.StatusOK, `"homekit":true`)
	posts := f.written()
	if len(posts) != 1 || posts[0].Encode() != "clock24hFormat=0&startupMode=brew" {
		t.Fatalf("posts = %v", posts)
	}
}

func TestGaggiMateSettings_RefusedWrites(t *testing.T) {
	f := newMateFixture(t)
	f.allow()
	for _, settings := range []string{
		`{"wifiPassword":"x"}`, `{"wifiSsid":"x"}`, `{"pid":"1,2,3"}`, `{"pressureScaling":10}`, `{"restart":true}`,
		`{"targetSteamTemp":140,"haPassword":"x"}`,
		`{"targetSteamTemp":161}`, `{"targetSteamTemp":140.5}`, `{"targetSteamTemp":"140"}`, `{"targetSteamTemp":null}`,
		`{"clock24hFormat":1}`, `{"startupMode":"steam"}`, `{}`, `null`,
	} {
		f.want(f.post("/api/machine/settings", `,"settings":`+settings), http.StatusBadRequest, "setting")
	}
	if len(f.written()) != 0 {
		t.Fatalf("refused settings were sent: %v", f.written())
	}
}

func TestGaggiMateSettings_ReportsIgnoredField(t *testing.T) {
	f := newMateFixture(t)
	f.allow()
	f.ignore = "targetSteamTemp"
	f.want(f.post("/api/machine/settings", `,"settings":{"targetSteamTemp":140}`), http.StatusBadGateway, "targetSteamTemp")
}

func TestChangeSettings_GaggiuinoUsesCategories(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	rec := doRequest(newMux(h), httptest.NewRequest(http.MethodPost, "/api/machine/settings", strings.NewReader(`{"settings":{"targetSteamTemp":140}}`)))
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("status = %d, want 501", rec.Code)
	}
}

func TestGaggiMateLive_ReportsMode(t *testing.T) {
	f := newMateFixture(t)
	f.fake.setStatus(gmStatus(2, "ready", nil))
	live := func() map[string]any {
		rec := doRequest(f.mux, httptest.NewRequest(http.MethodGet, "/api/machine/live?machineId="+f.id, nil))
		f.want(rec, http.StatusOK, `"operationModes":["BREW_AUTO","GRIND","HOT_WATER","STANDBY","STEAM"]`)
		return decodeBody(t, rec.Body.Bytes())
	}
	// Not connected yet: null, not a guessed mode.
	if state := live()["sysState"]; state != nil {
		t.Fatalf("sysState = %v before the first status, want null", state)
	}
	waitUntil(t, 2*time.Second, func() bool {
		state, _ := live()["sysState"].(map[string]any)
		return state["operationMode"] == "STEAM"
	})
}
