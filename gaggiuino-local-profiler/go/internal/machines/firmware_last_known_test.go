package machines

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

// #2700: a machine that is off keeps showing the firmware it reported last.
// installed stays null, because clients read it as "the machine answered".
func TestFirmwareVersion_LastKnownWhileOffline(t *testing.T) {
	allowLoopbackMachineHost(t)
	old := gaggiMateOTAWait
	gaggiMateOTAWait = 2 * time.Second
	t.Cleanup(func() { gaggiMateOTAWait = old })

	gaggiuino := newFakeGaggiuinoMachine()
	defer gaggiuino.Close()
	gaggiuino.settingsBody = []byte(`{"coreVersion":"aaa1111","frontVersion":"bbb2222"}`)
	mate := newFakeControlGaggiMate()
	defer mate.Close()

	for _, tc := range []struct {
		typ, host, installed string
		partial              bool
	}{
		{"gaggiuino", gaggiuino.URL, "aaa1111", true},
		{"gaggimate", mate.URL, "v1.9.0", false},
	} {
		t.Run(tc.typ, func(t *testing.T) {
			h, registry, sqlDB := newTestHandlers(t)
			t.Cleanup(h.gaggimate.(*GaggiMateAdapter).live.DisconnectAll)
			offline := true
			h.SetKnownUnreachable(func(int64) bool { return offline })
			machine, err := registry.CreateMachine(MachineInput{Name: strPtr("M"), Type: strPtr(tc.typ), Host: strPtr(tc.host)})
			if err != nil {
				t.Fatalf("CreateMachine: %v", err)
			}
			get := func(h *Handlers) map[string]any {
				t.Helper()
				rec := doRequest(newMux(h), httptest.NewRequest(http.MethodGet, "/api/machine/firmware/version?machineId="+strconv.FormatInt(machine.ID, 10), nil))
				body := decodeBody(t, rec.Body.Bytes())
				if rec.Code != http.StatusOK || body["installed"] != nil || body["updateAvailable"] != false {
					t.Fatalf("answer = %d %v, want 200 with installed null and no update", rec.Code, body)
				}
				return body
			}

			if got := get(h)["lastKnown"]; got != nil {
				t.Fatalf("lastKnown = %v before any reading, want null", got)
			}
			if !h.RememberFirmware(context.Background(), machine) {
				t.Fatal("RememberFirmware = false for a reachable machine")
			}
			// A new registry on the same database stands for an app restart.
			restarted := NewHandlers(NewRegistry(sqlDB), h.liveClient.hub, h.profilesRepo)
			restarted.SetKnownUnreachable(func(int64) bool { return true })
			last, _ := get(restarted)["lastKnown"].(map[string]any)
			if last["installed"] != tc.installed || last["partial"] != tc.partial || last["readAt"] == nil {
				t.Fatalf("lastKnown = %v, want %s, partial %v and a time", last, tc.installed, tc.partial)
			}

			if _, err := registry.UpdateMachine(machine.ID, MachineInput{Host: strPtr("http://192.0.2.1")}, nil); err != nil {
				t.Fatalf("UpdateMachine: %v", err)
			}
			if got := get(h)["lastKnown"]; got != nil {
				t.Fatalf("lastKnown = %v after the host changed, want null", got)
			}
		})
	}
}

// Opening the settings while the machine is on stores the version as well.
func TestFirmwareVersion_LiveAnswerIsStored(t *testing.T) {
	allowLoopbackMachineHost(t)
	h, registry, _ := newTestHandlers(t)
	releases := fakeGitHubReleases(t, nil)
	overrideReleasesAPI(t, releases.URL)
	fake := newFakeGaggiuinoMachine()
	defer fake.Close()
	fake.settingsBody = []byte(`{"coreVersion":"aaa1111"}`)
	machine, err := registry.CreateMachine(MachineInput{Name: strPtr("M"), Type: strPtr("gaggiuino"), Host: strPtr(fake.URL)})
	if err != nil {
		t.Fatalf("CreateMachine: %v", err)
	}
	rec := doRequest(newMux(h), httptest.NewRequest(http.MethodGet, "/api/machine/firmware/version?machineId="+strconv.FormatInt(machine.ID, 10), nil))
	if body := decodeBody(t, rec.Body.Bytes()); body["installed"] != "aaa1111" || body["lastKnown"] != nil {
		t.Fatalf("answer = %v, want the live version and lastKnown null", body)
	}
	last, err := registry.lastKnownFirmware(machine)
	if err != nil || last == nil || last.Installed != "aaa1111" || last.Partial {
		t.Fatalf("stored = %+v, %v, want aaa1111", last, err)
	}
}
