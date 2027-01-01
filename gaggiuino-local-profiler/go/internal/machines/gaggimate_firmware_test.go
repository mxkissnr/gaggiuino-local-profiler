package machines

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// #2595: the version request opens the connection itself, because GLP keeps
// one only to the default machine and to a watched one.
func TestFirmwareVersion_GaggiMateOpensConnection(t *testing.T) {
	allowLoopbackMachineHost(t)
	h, registry, _ := newTestHandlers(t)
	t.Cleanup(h.gaggimate.(*GaggiMateAdapter).live.DisconnectAll)
	fake := newFakeControlGaggiMate()
	defer fake.Close()
	machine, err := registry.CreateMachine(MachineInput{
		Name: strPtr("GM"), Type: strPtr("gaggimate"), Host: strPtr(fake.URL),
	})
	if err != nil {
		t.Fatalf("CreateMachine: %v", err)
	}
	rec := doRequest(newMux(h), httptest.NewRequest(http.MethodGet, "/api/machine/firmware/version?machineId="+strconv.FormatInt(machine.ID, 10), nil))
	body := decodeBody(t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || body["installed"] != "v1.9.0" || body["latest"] != nil || body["updateAvailable"] != false {
		t.Fatalf("answer = %d %v, want 200 with installed v1.9.0, latest null, updateAvailable false", rec.Code, body)
	}
}

func TestFirmwareVersion_GaggiMateUnreachable(t *testing.T) {
	allowLoopbackMachineHost(t)
	old := gaggiMateOTAWait
	gaggiMateOTAWait = 100 * time.Millisecond
	t.Cleanup(func() { gaggiMateOTAWait = old })
	h, registry, _ := newTestHandlers(t)
	t.Cleanup(h.gaggimate.(*GaggiMateAdapter).live.DisconnectAll)
	machine, err := registry.CreateMachine(MachineInput{
		Name: strPtr("GM"), Type: strPtr("gaggimate"), Host: strPtr("http://127.0.0.1:1"),
	})
	if err != nil {
		t.Fatalf("CreateMachine: %v", err)
	}
	rec := doRequest(newMux(h), httptest.NewRequest(http.MethodGet, "/api/machine/firmware/version?machineId="+strconv.FormatInt(machine.ID, 10), nil))
	if body := decodeBody(t, rec.Body.Bytes()); rec.Code != http.StatusOK || body["installed"] != nil {
		t.Fatalf("answer = %d %v, want 200 with installed null", rec.Code, body)
	}
}

// otaFixture is a connected fake controller that reports an available update.
type otaFixture struct {
	t    *testing.T
	fake *fakeControlGaggiMate
	h    *Handlers
	mux  *http.ServeMux
	id   string
}

func newOTAFixture(t *testing.T, settings map[string]any) *otaFixture {
	t.Helper()
	allowLoopbackMachineHost(t)
	h, registry, _ := newTestHandlers(t)
	fake := newFakeControlGaggiMate()
	t.Cleanup(fake.Close)
	machine, err := registry.CreateMachine(MachineInput{
		Name: strPtr("GM"), Type: strPtr("gaggimate"), Host: strPtr(fake.URL),
	})
	if err != nil {
		t.Fatalf("CreateMachine: %v", err)
	}
	f := &otaFixture{t: t, fake: fake, h: h, mux: newMux(h), id: strconv.FormatInt(machine.ID, 10)}
	lc := h.gaggimate.(*GaggiMateAdapter).live
	t.Cleanup(lc.DisconnectAll)
	warmControlSession(t, lc, fake.URL, "v1.9.0")
	frame := map[string]any{
		"tp": "res:ota-settings", "displayVersion": "v1.9.0", "controllerVersion": "v1.9.0",
		"latestVersion": "1.10.0", "displayUpdateAvailable": true, "controllerUpdateAvailable": true,
		"channel": "latest", "updating": false,
	}
	for k, v := range settings {
		frame[k] = v
	}
	fake.push(frame)
	waitUntil(t, 2*time.Second, func() bool { return f.version()["channel"] == frame["channel"] })
	return f
}

func (f *otaFixture) do(method, path, body string) (int, map[string]any) {
	f.t.Helper()
	rec := doRequest(f.mux, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec.Code, decodeBody(f.t, rec.Body.Bytes())
}

func (f *otaFixture) version() map[string]any {
	f.t.Helper()
	_, body := f.do(http.MethodGet, "/api/machine/firmware/version?machineId="+f.id, "")
	return body
}

func (f *otaFixture) start() (int, map[string]any) {
	f.t.Helper()
	return f.do(http.MethodPost, "/api/machine/firmware/update", `{"machineId":`+f.id+`}`)
}

func (f *otaFixture) waitProgress(want map[string]any) {
	f.t.Helper()
	var code int
	var body map[string]any
	defer func() {
		if f.t.Failed() {
			f.t.Logf("last progress answer: %d %v, want %v", code, body, want)
		}
	}()
	waitUntil(f.t, 2*time.Second, func() bool {
		code, body = f.do(http.MethodGet, "/api/machine/firmware/progress?machineId="+f.id, "")
		for k, v := range want {
			if body[k] != v {
				return false
			}
		}
		return code == http.StatusOK
	})
}

func TestGaggiMateFirmware_LatestRelease(t *testing.T) {
	const releases = "https://github.com/jniebuhr/gaggimate/releases/tag/"
	for _, tc := range []struct {
		name     string
		settings map[string]any
		latest   any
		update   bool
		url      any
	}{
		{"update", nil, "v1.10.0", true, releases + "v1.10.0"},
		{"controller only", map[string]any{"displayUpdateAvailable": false}, "v1.10.0", true, releases + "v1.10.0"},
		{"up to date", map[string]any{"displayUpdateAvailable": false, "controllerUpdateAvailable": false}, "v1.10.0", false, releases + "v1.10.0"},
		{"nightly", map[string]any{"channel": "nightly"}, "v1.10.0", true, releases + "nightly"},
		{"not checked yet", map[string]any{"latestVersion": ""}, nil, false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := newOTAFixture(t, tc.settings).version()
			if body["latest"] != tc.latest || body["updateAvailable"] != tc.update || body["releaseUrl"] != tc.url {
				t.Fatalf("body = %v, want latest %v, updateAvailable %v, releaseUrl %v", body, tc.latest, tc.update, tc.url)
			}
		})
	}
}

func TestGaggiMateFirmware_UpdateRun(t *testing.T) {
	f := newOTAFixture(t, nil)
	var from, to string
	f.h.SetOnFirmwareUpdate(func(_ *Machine, a, b string) error { from, to = a, b; return nil })

	if code, body := f.start(); code != http.StatusOK {
		t.Fatalf("start = %d %v, want 200", code, body)
	}
	if from != "v1.9.0" || to != "v1.10.0" {
		t.Fatalf("maintenance log got %q -> %q, want v1.9.0 -> v1.10.0", from, to)
	}
	if code, _ := f.start(); code != http.StatusConflict {
		t.Fatalf("second start = %d, want 409", code)
	}
	f.waitProgress(map[string]any{"status": "IN_PROGRESS", "progress": 0.0})
	waitUntil(t, 2*time.Second, func() bool { return f.fake.receivedType("req:ota-start") })
	if n := len(f.fake.framesOfType("req:ota-start")); n != 1 {
		t.Fatalf("the machine got %d start frames, want 1", n)
	}

	f.fake.push(map[string]any{"tp": "evt:ota-progress", "phase": 3, "progress": 40})
	f.waitProgress(map[string]any{"status": "IN_PROGRESS", "type": "C_FW", "progress": 40.0})
	f.fake.push(map[string]any{"tp": "evt:ota-progress", "phase": 1, "progress": 7})
	f.waitProgress(map[string]any{"status": "IN_PROGRESS", "type": "D_FW", "progress": 7.0})
	f.fake.push(map[string]any{"tp": "evt:ota-progress", "phase": 4, "progress": 0})
	f.waitProgress(map[string]any{"status": "SUCCESS"})

	// The restart ends the connection: unreachable, then idle once it answers.
	f.fake.setVersion("v1.10.0")
	f.fake.dropConn()
	waitUntil(t, 2*time.Second, func() bool {
		code, _ := f.do(http.MethodGet, "/api/machine/firmware/progress?machineId="+f.id, "")
		return code == http.StatusBadGateway
	})
	waitUntil(t, 10*time.Second, func() bool { return f.version()["installed"] == "v1.10.0" })
	f.waitProgress(map[string]any{"status": "IDLE"})
}

func TestGaggiMateFirmware_FailedUpdateCanBeRepeated(t *testing.T) {
	f := newOTAFixture(t, nil)
	if code, body := f.start(); code != http.StatusOK {
		t.Fatalf("start = %d %v, want 200", code, body)
	}
	f.fake.push(map[string]any{"tp": "evt:ota-progress", "phase": 1, "progress": 55})
	f.fake.push(map[string]any{"tp": "evt:ota-progress", "phase": 5, "progress": 0})
	f.waitProgress(map[string]any{"status": "ERROR", "type": "D_FW"})
	if code, body := f.start(); code != http.StatusOK {
		t.Fatalf("start after a failure = %d %v, want 200", code, body)
	}
	f.waitProgress(map[string]any{"status": "IN_PROGRESS", "type": nil})
}

func TestGaggiMateFirmware_UpdateRefused(t *testing.T) {
	ready := map[string]any{"s": "ready"}
	for _, tc := range []struct {
		name     string
		settings map[string]any
		status   map[string]any
		want     error
	}{
		{"no update", map[string]any{"displayUpdateAvailable": false, "controllerUpdateAvailable": false}, nil, errFirmwareUpdateNone},
		{"already updating", map[string]any{"updating": true}, nil, errFirmwareUpdateRunning},
		{"old firmware", map[string]any{"displayVersion": "v1.8.1"}, nil, errFirmwareUpdateTooOld},
		{"brewing", nil, map[string]any{"tp": "evt:status", "m": 1.0, "sys": ready, "process": map[string]any{"a": 1.0}}, errFirmwareUpdateBusy},
		{"steam", nil, map[string]any{"tp": "evt:status", "m": 2.0, "sys": ready}, errFirmwareUpdateBusy},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newOTAFixture(t, tc.settings)
			if tc.status != nil {
				f.fake.setStatus(tc.status)
				lc := f.h.gaggimate.(*GaggiMateAdapter).live
				waitUntil(t, 2*time.Second, func() bool {
					s, _, _, ok := lc.controlSnapshot(f.fake.URL)
					p, _ := s["process"].(map[string]any)
					return ok && (looseFloat(s["m"]) == 2 || looseFloat(p["a"]) == 1)
				})
			}
			code, body := f.start()
			if code != http.StatusConflict || body["error"] != tc.want.Error() {
				t.Fatalf("start = %d %v, want 409 %q", code, body, tc.want)
			}
			if f.fake.receivedType("req:ota-start") {
				t.Fatal("a refused update reached the machine")
			}
		})
	}
}

func TestGaggiMateFirmware_Channel(t *testing.T) {
	f := newOTAFixture(t, nil)
	set := func(channel string) int {
		code, _ := f.do(http.MethodPut, "/api/machine/firmware/channel", `{"machineId":`+f.id+`,"channel":"`+channel+`"}`)
		return code
	}
	if code := set("beta"); code != http.StatusBadRequest {
		t.Fatalf("unknown channel = %d, want 400", code)
	}
	if code := set("nightly"); code != http.StatusOK {
		t.Fatalf("nightly = %d, want 200", code)
	}
	waitUntil(t, 2*time.Second, func() bool {
		for _, m := range f.fake.framesOfType("req:ota-settings") {
			if m["channel"] == "nightly" && m["update"] == true {
				return true
			}
		}
		return false
	})
}
