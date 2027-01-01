package machines

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func putMachine(mux *http.ServeMux, body, remote string) int {
	r := httptest.NewRequest(http.MethodPut, "/api/machines/1", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.RemoteAddr = remote
	if strings.HasPrefix(remote, "172.30.32.2:") {
		r.Header.Set("X-Ingress-Path", "/api/hassio_ingress/x")
	}
	return doRequest(mux, r).Code
}

func TestSwitchEntity_OnlyOneEntityID(t *testing.T) {
	h, registry, _ := newTestHandlers(t)
	if err := registry.EnsureDefaultMachine(); err != nil {
		t.Fatal(err)
	}
	mux := newMux(h)
	for entity, want := range map[string]int{
		"switch.coffee": 200, "": 200, "all": 400, "switch.a, switch.b": 400, "switch.a/../b": 400, "switch.": 400,
	} {
		if got := putMachine(mux, `{"switchEntity":"`+entity+`"}`, "192.168.1.9:1"); got != want {
			t.Errorf("switchEntity %q: status = %d, want %d", entity, got, want)
		}
	}
}

func TestSwitchEntity_ChangeNeedsIngressUnderSupervisor(t *testing.T) {
	t.Setenv("SUPERVISOR_TOKEN", "tok")
	h, registry, _ := newTestHandlers(t)
	if err := registry.EnsureDefaultMachine(); err != nil {
		t.Fatal(err)
	}
	mux := newMux(h)
	const lan, ingress = "192.168.1.9:1", "172.30.32.2:1"
	for _, step := range []struct {
		body, remote string
		want         int
	}{
		{`{"switchEntity":"switch.coffee"}`, lan, 403},
		{`{"switchEntity":"switch.coffee"}`, ingress, 200},
		{`{"name":"Bar","switchEntity":"switch.coffee"}`, lan, 200}, // unchanged value
		{`{"name":"Bar"}`, lan, 200},
		{`{"switchEntity":"switch.other"}`, lan, 403},
		{`{"switchEntity":""}`, lan, 403},
	} {
		if got := putMachine(mux, step.body, step.remote); got != step.want {
			t.Errorf("%s from %s: status = %d, want %d", step.body, step.remote, got, step.want)
		}
	}
	m, err := registry.GetMachine(1)
	if err != nil || m == nil || m.SwitchEntity == nil || *m.SwitchEntity != "switch.coffee" {
		t.Errorf("stored machine = %+v (%v), want switch.coffee", m, err)
	}
	r := httptest.NewRequest(http.MethodPost, "/api/machines", strings.NewReader(`{"name":"B","type":"gaggiuino","host":"192.168.1.5","switchEntity":"switch.x"}`))
	r.Header.Set("Content-Type", "application/json")
	if got := doRequest(mux, r).Code; got != 403 {
		t.Errorf("create from the LAN with a switch entity: status = %d, want 403", got)
	}
}

func TestRestoreMachines_DropsInvalidSwitchEntity(t *testing.T) {
	bad := "all"
	got := restorableMachines([]Machine{{ID: 1, Name: "A", Type: "gaggiuino", Host: "192.168.1.5", SwitchEntity: &bad}})
	if len(got) != 1 || got[0].switchEntity != nil {
		t.Errorf("restorableMachines = %+v, want the machine without its switch entity", got)
	}
}

func TestMachineHTTPError_HidesBody(t *testing.T) {
	if s := (&machineHTTPError{Status: 500, Body: "internal page"}).Error(); strings.Contains(s, "internal page") {
		t.Errorf("Error() = %q leaks the response body", s)
	}
}
