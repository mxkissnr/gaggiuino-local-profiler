package machines

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestHandlers_MachinesCRUD(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)

	// GET seeds the default machine.
	rec := doRequest(mux, httptest.NewRequest(http.MethodGet, "/api/machines", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/machines status = %d, body = %s", rec.Code, rec.Body)
	}

	// POST create. A bare private-LAN IP literal needs no DNS lookup and is
	// never dialled by a save; a blank host is refused since #2279.
	rec = doRequest(mux, httptest.NewRequest(http.MethodPost, "/api/machines", strings.NewReader(`{"name":"Kitchen","type":"gaggimate","host":"192.168.1.50"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/machines status = %d, body = %s", rec.Code, rec.Body)
	}
	created := decodeBody(t, rec.Body.Bytes())
	id := int64(created["id"].(float64))
	if created["name"] != "Kitchen" || created["isDefault"] != false {
		t.Fatalf("unexpected created machine: %+v", created)
	}

	// PUT update (partial).
	req := httptest.NewRequest(http.MethodPut, "/api/machines/"+strconv.FormatInt(id, 10), strings.NewReader(`{"name":"Renamed"}`))
	rec = doRequest(mux, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT status = %d, body = %s", rec.Code, rec.Body)
	}
	updated := decodeBody(t, rec.Body.Bytes())
	if updated["name"] != "Renamed" {
		t.Fatalf("PUT did not apply the update: %+v", updated)
	}

	// PUT on an unknown id -> 404.
	rec = doRequest(mux, httptest.NewRequest(http.MethodPut, "/api/machines/999", strings.NewReader(`{"name":"X"}`)))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("PUT unknown id status = %d, want 404", rec.Code)
	}

	// DELETE the default machine -> 400.
	rec = doRequest(mux, httptest.NewRequest(http.MethodDelete, "/api/machines/1", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("DELETE default machine status = %d, want 400, body = %s", rec.Code, rec.Body)
	}

	// DELETE the non-default machine -> 200.
	rec = doRequest(mux, httptest.NewRequest(http.MethodDelete, "/api/machines/"+strconv.FormatInt(id, 10), nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE non-default machine status = %d, body = %s", rec.Code, rec.Body)
	}

	// DELETE again -> 404 (already gone).
	rec = doRequest(mux, httptest.NewRequest(http.MethodDelete, "/api/machines/"+strconv.FormatInt(id, 10), nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("DELETE already-deleted machine status = %d, want 404", rec.Code)
	}
}

func TestHandlers_CreateMachineValidation(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)

	cases := []struct {
		name string
		body string
	}{
		{"missing name", `{"type":"gaggiuino","host":"192.168.1.50"}`},
		{"invalid type", `{"name":"X","type":"other","host":"192.168.1.50"}`},
		{"name too long", `{"name":"` + strings.Repeat("x", 101) + `","type":"gaggiuino","host":"192.168.1.50"}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := doRequest(mux, httptest.NewRequest(http.MethodPost, "/api/machines", strings.NewReader(c.body)))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400, body = %s", rec.Code, rec.Body)
			}
		})
	}
}

func TestHandlers_SetDefaultAndTestMachine(t *testing.T) {
	h, registry, _ := newTestHandlers(t)
	mux := newMux(h)

	doRequest(mux, httptest.NewRequest(http.MethodGet, "/api/machines", nil)) // seed default
	id := createUnconfiguredMachine(t, registry, "B", "gaggimate")

	rec := doRequest(mux, httptest.NewRequest(http.MethodPost, "/api/machines/"+strconv.FormatInt(id, 10)+"/default", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("set default status = %d, body = %s", rec.Code, rec.Body)
	}
	body := decodeBody(t, rec.Body.Bytes())
	if body["isDefault"] != true {
		t.Fatalf("machine not flagged default: %+v", body)
	}

	rec = doRequest(mux, httptest.NewRequest(http.MethodPost, "/api/machines/999/default", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("set default unknown id status = %d, want 404", rec.Code)
	}

	// /test always answers 200 even when unreachable (empty host).
	rec = doRequest(mux, httptest.NewRequest(http.MethodPost, "/api/machines/"+strconv.FormatInt(id, 10)+"/test", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("test status = %d, want 200, body = %s", rec.Code, rec.Body)
	}
	result := decodeBody(t, rec.Body.Bytes())
	if result["reachable"] != false {
		t.Fatalf("expected reachable=false for an empty-host machine, got %+v", result)
	}
}

func TestHandlers_SettingsProxy_CapabilityGating(t *testing.T) {
	h, registry, _ := newTestHandlers(t)
	mux := newMux(h)

	doRequest(mux, httptest.NewRequest(http.MethodGet, "/api/machines", nil)) // seed default (gaggiuino)
	id := createUnconfiguredMachine(t, registry, "GM", "gaggimate")

	rec := doRequest(mux, httptest.NewRequest(http.MethodGet, "/api/machine/settings?category=boiler&machineId="+strconv.FormatInt(id, 10), nil))
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("GaggiMate settings category status = %d, want 501, body = %s", rec.Code, rec.Body)
	}

	rec = doRequest(mux, httptest.NewRequest(http.MethodPost, "/api/machine/service-test", strings.NewReader(`{"peripheral":"PUMP","machineId":`+strconv.FormatInt(id, 10)+`}`)))
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("GaggiMate service test status = %d, want 501, body = %s", rec.Code, rec.Body)
	}

	rec = doRequest(mux, httptest.NewRequest(http.MethodGet, "/api/machine/live?machineId="+strconv.FormatInt(id, 10), nil))
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("GaggiMate live status = %d, want 501, body = %s", rec.Code, rec.Body)
	}
}

func TestHandlers_SettingsQuirkPassthrough_EndToEnd(t *testing.T) {
	allowLoopbackMachineHost(t)
	fake := newFakeGaggiuinoMachine()
	fake.settingsBody = []byte(`{"brewDeltaState":"true","dreamSteamState":"false","lcdCloseOnBrewOff":true}`)
	defer fake.Close()

	h, registry, _ := newTestHandlers(t)
	if _, err := registry.CreateMachine(MachineInput{Name: strPtr("Real"), Type: strPtr("gaggiuino"), Host: strPtr(fake.URL), Enabled: boolPtr(true)}); err != nil {
		t.Fatalf("CreateMachine: %v", err)
	}
	// Make the freshly-created machine the default so it's the one
	// resolveMachine(nil) picks — simpler than threading its id through
	// every request below.
	list, _ := registry.ListMachines()
	if _, err := registry.SetDefaultMachine(list[len(list)-1].ID); err != nil {
		t.Fatalf("SetDefaultMachine: %v", err)
	}

	mux := newMux(h)
	rec := doRequest(mux, httptest.NewRequest(http.MethodGet, "/api/machine/settings?category=boiler", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET settings status = %d, body = %s", rec.Code, rec.Body)
	}
	body := rec.Body.String()
	if !jsonContains(body, `"brewDeltaState":"true"`) || !jsonContains(body, `"dreamSteamState":"false"`) {
		t.Errorf("settings quirk fields were normalized across the HTTP handler: %s", body)
	}
	if !jsonContains(body, `"lcdCloseOnBrewOff":true`) {
		t.Errorf("a genuine boolean field was corrupted across the HTTP handler: %s", body)
	}
}

func TestHandlers_OpModeValidation(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	doRequest(mux, httptest.NewRequest(http.MethodGet, "/api/machines", nil)) // seed default (gaggiuino, unreachable)

	rec := doRequest(mux, httptest.NewRequest(http.MethodPost, "/api/machine/opmode", strings.NewReader(`{"mode":"BREW_MANUAL"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("BREW_MANUAL status = %d, want 400, body = %s", rec.Code, rec.Body)
	}

	rec = doRequest(mux, httptest.NewRequest(http.MethodPost, "/api/machine/opmode", strings.NewReader(`{"mode":99}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("out-of-range mode status = %d, want 400, body = %s", rec.Code, rec.Body)
	}

	// A structurally valid mode against an unreachable machine -> 502, not 400/501.
	rec = doRequest(mux, httptest.NewRequest(http.MethodPost, "/api/machine/opmode", strings.NewReader(`{"mode":"STEAM"}`)))
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("STEAM against unreachable machine status = %d, want 502, body = %s", rec.Code, rec.Body)
	}
}

// fakeNoProfileEditAdapter stands in for an adapter type that hasn't wired up
// profile editing — both real adapters (gaggiuino, gaggimate) now report
// ProfileEdit: true, so the 501 gate below is no longer reachable through
// either of them and needs a fake to exercise it.
type fakeNoProfileEditAdapter struct{ fakePanicAdapter }

func (fakeNoProfileEditAdapter) Capabilities() Capabilities { return Capabilities{} }

func TestHandlers_MachineProfileCreate_RequiresProfileEditSupport(t *testing.T) {
	h, registry, _ := newTestHandlers(t)
	h.gaggimate = fakeNoProfileEditAdapter{}
	mux := newMux(h)

	id := createUnconfiguredMachine(t, registry, "GM", "gaggimate")

	body := `{"name":"P","phases":[{"type":"PRESSURE"}],"machineId":` + strconv.FormatInt(id, 10) + `}`
	rec := doRequest(mux, httptest.NewRequest(http.MethodPost, "/api/machine/profile", strings.NewReader(body)))
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("create profile on GaggiMate status = %d, want 501, body = %s", rec.Code, rec.Body)
	}
}

func TestHandlers_MachineProfileCreate_ValidatesBody(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	doRequest(mux, httptest.NewRequest(http.MethodGet, "/api/machines", nil)) // seed default (gaggiuino)

	rec := doRequest(mux, httptest.NewRequest(http.MethodPost, "/api/machine/profile", strings.NewReader(`{"name":"","phases":[]}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400, body = %s", rec.Code, rec.Body)
	}
}

// TestHandlers_MachineProfileCRUD_EndToEnd closes the full loop this
// phase's task brief asked for — REST request in, over ws.go's real
// WebSocket client, against a real (fake) machine, and back out as a REST
// response — using the same fakeGaggiuinoMachine the adapter-level tests
// use, but this time driven entirely through net/http (mux.ServeHTTP),
// exactly the path a real HA-integration/Lovelace-card request takes.
func TestHandlers_MachineProfileCRUD_EndToEnd(t *testing.T) {
	allowLoopbackMachineHost(t)
	fake := newFakeGaggiuinoMachine()
	fake.restProfileCreate404 = true // force the create onto the WS path, same as the adapter-level test
	defer fake.Close()

	h, registry, _ := newTestHandlers(t)
	m, err := registry.CreateMachine(MachineInput{Name: strPtr("Real"), Type: strPtr("gaggiuino"), Host: strPtr(fake.URL), Enabled: boolPtr(true)})
	if err != nil {
		t.Fatalf("CreateMachine: %v", err)
	}
	if _, err := registry.SetDefaultMachine(m.ID); err != nil {
		t.Fatalf("SetDefaultMachine: %v", err)
	}
	mux := newMux(h)

	rec := doRequest(mux, httptest.NewRequest(http.MethodPost, "/api/machine/profile", strings.NewReader(`{"name":"Espresso","phases":[{"type":"PRESSURE"}]}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("create status = %d, body = %s", rec.Code, rec.Body)
	}
	created := decodeBody(t, rec.Body.Bytes())
	profileID := created["id"].(string)
	if created["name"] != "Espresso" {
		t.Fatalf("unexpected created profile: %+v", created)
	}

	rec = doRequest(mux, httptest.NewRequest(http.MethodPut, "/api/machine/profile/"+profileID, strings.NewReader(`{"name":"Espresso v2","phases":[{"type":"FLOW"}]}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("update status = %d, body = %s", rec.Code, rec.Body)
	}
	updated := decodeBody(t, rec.Body.Bytes())
	if updated["name"] != "Espresso v2" {
		t.Fatalf("update did not apply: %+v", updated)
	}

	rec = doRequest(mux, httptest.NewRequest(http.MethodDelete, "/api/machine/profile/"+profileID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status = %d, body = %s", rec.Code, rec.Body)
	}
	deleteResult := decodeBody(t, rec.Body.Bytes())
	if remaining, ok := deleteResult["remaining"].([]any); !ok || len(remaining) != 0 {
		t.Fatalf("expected an empty remaining list after deleting the only profile, got %+v", deleteResult)
	}
}

// TestHandlers_MachineProfileCreate_OfflineSavesLocallyReturns200 regresses
// the 2026-09-09 bug report ("Fehler beim Speichern" saving a profile while
// the machine was offline): creating a profile against an unreachable
// machine must now succeed locally (200, syncStatus pending_create) instead
// of hard-failing with 502.
func TestHandlers_MachineProfileCreate_OfflineSavesLocallyReturns200(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	doRequest(mux, httptest.NewRequest(http.MethodGet, "/api/machines", nil)) // seed default (gaggiuino, unreachable — no fake server)

	rec := doRequest(mux, httptest.NewRequest(http.MethodPost, "/api/machine/profile", strings.NewReader(`{"name":"Offline Profile","phases":[{"type":"PRESSURE"}]}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (saved locally despite unreachable machine), body = %s", rec.Code, rec.Body)
	}
	created := decodeBody(t, rec.Body.Bytes())
	if created["syncStatus"] != ProfileSyncPendingCreate {
		t.Errorf("syncStatus = %v, want %q", created["syncStatus"], ProfileSyncPendingCreate)
	}
	id, _ := created["id"].(string)
	if !strings.HasPrefix(id, "local:") {
		t.Errorf("id = %q, want a local: placeholder (never synced to the machine)", id)
	}

	// The list endpoint must fall back to this same local row when the
	// machine can't be reached to list its own profiles either.
	rec = doRequest(mux, httptest.NewRequest(http.MethodGet, "/api/machine/profiles", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d, want 200, body = %s", rec.Code, rec.Body)
	}
	list := decodeBody(t, rec.Body.Bytes())
	if list["stale"] != true {
		t.Errorf("stale = %v, want true (machine unreachable)", list["stale"])
	}
	optionsRaw, _ := list["optionsRaw"].([]any)
	if len(optionsRaw) != 1 {
		t.Fatalf("optionsRaw = %+v, want the one locally-created profile", optionsRaw)
	}
}

// TestHandlers_GetMachineProfile_OfflineFallsBackToLocalCache regresses the
// other half of the same bug: opening the editor for an EXISTING profile
// used to hard-502 with no fallback at all once the machine went
// unreachable, even though it had been fetched successfully moments
// earlier.
func TestHandlers_GetMachineProfile_OfflineFallsBackToLocalCache(t *testing.T) {
	allowLoopbackMachineHost(t)
	fake := newFakeGaggiuinoMachine()
	fake.restProfileCreate404 = true

	h, registry, _ := newTestHandlers(t)
	m, err := registry.CreateMachine(MachineInput{Name: strPtr("Real"), Type: strPtr("gaggiuino"), Host: strPtr(fake.URL), Enabled: boolPtr(true)})
	if err != nil {
		t.Fatalf("CreateMachine: %v", err)
	}
	if _, err := registry.SetDefaultMachine(m.ID); err != nil {
		t.Fatalf("SetDefaultMachine: %v", err)
	}
	mux := newMux(h)

	rec := doRequest(mux, httptest.NewRequest(http.MethodPost, "/api/machine/profile", strings.NewReader(`{"name":"Espresso","phases":[{"type":"PRESSURE"}]}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("create status = %d, body = %s", rec.Code, rec.Body)
	}
	profileID := decodeBody(t, rec.Body.Bytes())["id"].(string)

	// Take the machine offline (same "close the fake server" pattern used
	// elsewhere for unreachable-machine tests) and re-fetch the same profile.
	fake.Close()
	rec = doRequest(mux, httptest.NewRequest(http.MethodGet, "/api/machine/profile/"+profileID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (served from local cache), body = %s", rec.Code, rec.Body)
	}
	body := decodeBody(t, rec.Body.Bytes())
	if body["name"] != "Espresso" {
		t.Fatalf("cached profile = %+v, want name Espresso", body)
	}
}

// TestDecodeJSONBody_EmptyBodyKeepsDefaults and
// TestDecodeJSONBody_MalformedBodyStill400s pin decodeJSONBody's behavior
// (#901's httputil.DecodeJSONBodyInto extraction) at the unit level rather
// than through a full HTTP endpoint: this package's decodeJSONBody already
// tolerated a genuinely empty body before the #901 dedup (unlike every
// other domain's own decodeJSONBody, which all 400ed on it) -- these two
// tests prove the extraction into internal/httputil didn't change that
// behavior, without needing a working machine adapter/registry fixture
// just to reach a POST /api/machine/* handler.
func TestDecodeJSONBody_EmptyBodyKeepsDefaults(t *testing.T) {
	body := struct {
		Foo string `json:"foo"`
	}{Foo: "default"}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/x", nil)
	if !decodeJSONBody(rec, req, &body) {
		t.Fatalf("decodeJSONBody returned false for an empty body; want true (tolerant, #901)")
	}
	if body.Foo != "default" {
		t.Fatalf("body.Foo = %q, want preserved default %q", body.Foo, "default")
	}
}

func TestDecodeJSONBody_MalformedBodyStill400s(t *testing.T) {
	var body struct {
		Foo string `json:"foo"`
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader("{not valid json"))
	if decodeJSONBody(rec, req, &body) {
		t.Fatalf("decodeJSONBody returned true for malformed JSON; want false (400)")
	}
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
}

// TestHandlers_MachineProfileSavedCallback_ReportsCreateAndUpdate pins
// #1286 R1: after a profile create and a profile update have both fully
// succeeded against a reachable machine, SetOnProfileSaved's hook fires
// once with "create" and once with "update" (in that order), and never more
// than that per request.
func TestHandlers_MachineProfileSavedCallback_ReportsCreateAndUpdate(t *testing.T) {
	allowLoopbackMachineHost(t)
	fake := newFakeGaggiuinoMachine()
	fake.restProfileCreate404 = true // force the create onto the WS path, same as the adapter-level test
	defer fake.Close()

	h, registry, _ := newTestHandlers(t)
	var actions []string
	h.SetOnProfileSaved(func(action string) { actions = append(actions, action) })

	m, err := registry.CreateMachine(MachineInput{Name: strPtr("Real"), Type: strPtr("gaggiuino"), Host: strPtr(fake.URL), Enabled: boolPtr(true)})
	if err != nil {
		t.Fatalf("CreateMachine: %v", err)
	}
	if _, err := registry.SetDefaultMachine(m.ID); err != nil {
		t.Fatalf("SetDefaultMachine: %v", err)
	}
	mux := newMux(h)

	rec := doRequest(mux, httptest.NewRequest(http.MethodPost, "/api/machine/profile", strings.NewReader(`{"name":"Espresso","phases":[{"type":"PRESSURE"}]}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("create status = %d, body = %s", rec.Code, rec.Body)
	}
	if len(actions) != 1 || actions[0] != "create" {
		t.Fatalf("after create, callback actions = %v, want [create]", actions)
	}
	profileID := decodeBody(t, rec.Body.Bytes())["id"].(string)

	rec = doRequest(mux, httptest.NewRequest(http.MethodPut, "/api/machine/profile/"+profileID, strings.NewReader(`{"name":"Espresso v2","phases":[{"type":"FLOW"}]}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("update status = %d, body = %s", rec.Code, rec.Body)
	}
	if len(actions) != 2 || actions[1] != "update" {
		t.Fatalf("after update, callback actions = %v, want [create update]", actions)
	}
}

// TestHandlers_MachineProfileSavedCallback_NotOnFailure pins the other half
// of #1286 R1: a create that never reaches the machine (the offline
// local-save fallback), one rejected before any write (invalid body), and
// an update of a profile that never existed must not fire the hook at all.
func TestHandlers_MachineProfileSavedCallback_NotOnFailure(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	var actions []string
	h.SetOnProfileSaved(func(action string) { actions = append(actions, action) })
	mux := newMux(h)
	doRequest(mux, httptest.NewRequest(http.MethodGet, "/api/machines", nil)) // seed default (gaggiuino, unreachable)

	// Unreachable machine: the create is saved locally with pending_create
	// (200), not created on the machine -> no callback.
	rec := doRequest(mux, httptest.NewRequest(http.MethodPost, "/api/machine/profile", strings.NewReader(`{"name":"Offline","phases":[{"type":"PRESSURE"}]}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("offline create status = %d, body = %s", rec.Code, rec.Body)
	}
	if created := decodeBody(t, rec.Body.Bytes()); created["syncStatus"] != ProfileSyncPendingCreate {
		t.Fatalf("syncStatus = %v, want %q", created["syncStatus"], ProfileSyncPendingCreate)
	}

	// Invalid body -> 400, nothing saved -> no callback.
	rec = doRequest(mux, httptest.NewRequest(http.MethodPost, "/api/machine/profile", strings.NewReader(`{"name":"","phases":[]}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid create status = %d, want 400", rec.Code)
	}

	// Update of a profile that never existed -> 404 -> no callback.
	rec = doRequest(mux, httptest.NewRequest(http.MethodPut, "/api/machine/profile/local:999", strings.NewReader(`{"name":"X","phases":[{"type":"PRESSURE"}]}`)))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("update missing profile status = %d, want 404, body = %s", rec.Code, rec.Body)
	}

	if len(actions) != 0 {
		t.Fatalf("callback fired on failed create/update: %v", actions)
	}
}

// createUnconfiguredMachine adds a machine with an empty host straight through
// the registry: the API refuses a blank host since #2279, but an unconfigured
// machine (#718) is still a valid registry row, and it keeps these tests from
// dialling anything.
func createUnconfiguredMachine(t *testing.T, registry *Registry, name, typ string) int64 {
	t.Helper()
	m, err := registry.CreateMachine(MachineInput{Name: strPtr(name), Type: strPtr(typ), Host: strPtr("")})
	if err != nil {
		t.Fatalf("CreateMachine: %v", err)
	}
	return m.ID
}

// #2279: a blank name or host sent through POST/PUT is refused with a code
// the machine form shows at that field.
func TestHandlers_MachineSaveRequiresNameAndHost(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	doRequest(mux, httptest.NewRequest(http.MethodGet, "/api/machines", nil)) // seed the unconfigured default (#718)

	cases := []struct {
		name, method, path, body, code string
	}{
		{"create without host", http.MethodPost, "/api/machines", `{"name":"Kitchen","type":"gaggimate","host":""}`, "host_required"},
		{"create with blank host", http.MethodPost, "/api/machines", `{"name":"Kitchen","type":"gaggimate","host":"   "}`, "host_required"},
		{"create with blank name", http.MethodPost, "/api/machines", `{"name":" ","type":"gaggiuino","host":"192.168.1.50"}`, "name_required"},
		{"create without name and host", http.MethodPost, "/api/machines", `{"name":"","type":"gaggiuino","host":""}`, "name_required"},
		{"update with empty host", http.MethodPut, "/api/machines/1", `{"name":"Gaggiuino","type":"gaggimate","host":""}`, "host_required"},
		{"update with empty name", http.MethodPut, "/api/machines/1", `{"name":""}`, "name_required"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := doRequest(mux, httptest.NewRequest(c.method, c.path, strings.NewReader(c.body)))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400, body = %s", rec.Code, rec.Body)
			}
			body := decodeBody(t, rec.Body.Bytes())
			if body["code"] != c.code || body["error"] == "" {
				t.Fatalf("body = %+v, want code %q and an error message", body, c.code)
			}
		})
	}

	// A rejection that no field shows keeps the plain {error} body.
	rec := doRequest(mux, httptest.NewRequest(http.MethodPost, "/api/machines", strings.NewReader(`{"name":"X","type":"other","host":"192.168.1.50"}`)))
	if body := decodeBody(t, rec.Body.Bytes()); rec.Code != http.StatusBadRequest || body["code"] != nil {
		t.Fatalf("invalid type: status = %d, body = %+v, want 400 without code", rec.Code, body)
	}
}

// #2279/#718: a PUT that leaves host out keeps the seeded machine's empty
// host, so an unconfigured machine can still be renamed.
func TestHandlers_PartialUpdateKeepsUnconfiguredHost(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	doRequest(mux, httptest.NewRequest(http.MethodGet, "/api/machines", nil)) // seed the unconfigured default (#718)

	rec := doRequest(mux, httptest.NewRequest(http.MethodPut, "/api/machines/1", strings.NewReader(`{"name":"Renamed"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT status = %d, body = %s", rec.Code, rec.Body)
	}
	if body := decodeBody(t, rec.Body.Bytes()); body["name"] != "Renamed" || body["host"] != "" {
		t.Fatalf("PUT result = %+v, want name Renamed and an empty host", body)
	}
}

func TestHandlers_DeletePreviewCountsAndGuards(t *testing.T) {
	h, registry, sqlDB := newTestHandlers(t)
	mux := newMux(h)
	if err := registry.EnsureDefaultMachine(); err != nil {
		t.Fatalf("EnsureDefaultMachine: %v", err)
	}
	def, _ := registry.GetDefaultMachine()
	m2, err := registry.CreateMachine(MachineInput{Name: strPtr("Two"), Type: strPtr("gaggiuino"), Host: strPtr("two.local")})
	if err != nil {
		t.Fatalf("CreateMachine: %v", err)
	}
	seedMachineData(t, sqlDB, def.ID, 7)
	seedMachineData(t, sqlDB, m2.ID, m2.ID*10_000_000+7)
	if _, err := sqlDB.Exec(`INSERT INTO shots (id, timestamp, data, machine_id) VALUES (?, 2000, '{}', ?)`, m2.ID*10_000_000+8, m2.ID); err != nil {
		t.Fatalf("seeding second shot: %v", err)
	}
	if _, err := sqlDB.Exec(`INSERT INTO maintenance_log (id, ts, date, task, machine_id) VALUES (8, 2, '2026-01-02', 'descale', ?)`, m2.ID); err != nil {
		t.Fatalf("seeding second log entry: %v", err)
	}

	rec := doRequest(mux, httptest.NewRequest(http.MethodGet, "/api/machines/"+strconv.FormatInt(m2.ID, 10)+"/delete-preview", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("preview status = %d, body = %s", rec.Code, rec.Body)
	}
	if got, want := strings.TrimSpace(rec.Body.String()), `{"shots":2,"maintenanceLog":2,"profiles":1,"orders":1}`; got != want {
		t.Errorf("preview body = %s, want %s", got, want)
	}
	var shotsLeft int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM shots WHERE machine_id = ?`, m2.ID).Scan(&shotsLeft); err != nil || shotsLeft != 2 {
		t.Errorf("shots of machine %d after the preview = %d, %v; want 2 (a preview deletes nothing)", m2.ID, shotsLeft, err)
	}

	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		path := "/api/machines/" + strconv.FormatInt(def.ID, 10)
		if method == http.MethodGet {
			path += "/delete-preview"
		}
		rec = doRequest(mux, httptest.NewRequest(method, path, nil))
		if rec.Code != http.StatusBadRequest || decodeBody(t, rec.Body.Bytes())["code"] != "default_machine" {
			t.Errorf("%s %s = %d %s, want 400 with code default_machine", method, path, rec.Code, rec.Body)
		}
	}

	rec = doRequest(mux, httptest.NewRequest(http.MethodGet, "/api/machines/999/delete-preview", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("preview of unknown machine status = %d, want 404", rec.Code)
	}
}
