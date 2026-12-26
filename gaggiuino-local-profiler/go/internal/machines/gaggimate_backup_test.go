package machines

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func mateProfile(id string, favorite bool) map[string]any {
	return map[string]any{
		"id": id, "label": "Profile " + id, "type": "pro", "temperature": 93.5, "favorite": favorite, "selected": true,
		"phases": []any{map[string]any{"name": "Brew", "phase": "brew", "valve": 1.0, "duration": 28.0, "pump": 100.0}},
	}
}

type mateBackupFixture struct {
	*mateFixture
	a *GaggiMateAdapter
	m *Machine
}

func newMateBackupFixture(t *testing.T) *mateBackupFixture {
	f := newMateFixture(t)
	old := gaggiMateOTAWait
	gaggiMateOTAWait = 500 * time.Millisecond
	t.Cleanup(func() { gaggiMateOTAWait = old })
	a := newTestGaggiMateAdapter(t)
	a.live.idleTimeout = time.Minute
	f.fake.profiles = []map[string]any{mateProfile("a1", true), mateProfile("b2", false)}
	return &mateBackupFixture{mateFixture: f, a: a, m: &Machine{ID: 1, Type: "gaggimate", Host: f.fake.URL}}
}

func (f *mateBackupFixture) backup() []byte {
	f.t.Helper()
	raw, err := f.a.GetSettingsBackup(context.Background(), f.m)
	if err != nil {
		f.t.Fatalf("GetSettingsBackup: %v", err)
	}
	return raw
}

func (f *mateBackupFixture) stripped() []byte {
	f.t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(f.backup(), &doc); err != nil {
		f.t.Fatal(err)
	}
	if err := StripGaggiMateBackup(doc); err != nil {
		f.t.Fatal(err)
	}
	raw, _ := json.Marshal(doc)
	return raw
}

func TestGaggiMateBackup_HoldsSettingsAndProfilesButNoCredential(t *testing.T) {
	f := newMateBackupFixture(t)
	f.settings["mdnsName"], f.settings["deviceIp"], f.settings["shotsSinceBackflush"] = "mate-host", "192.0.2.9", 12.0
	raw := f.stripped()
	for _, secret := range []string{"wifi-geheim", "ap-geheim", "ha-nutzer", "ha-geheim", "netz", "mate-host", "192.0.2.9", "selected"} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("the backup contains %q", secret)
		}
	}
	var doc struct {
		Format   string
		Firmware map[string]string
		Settings map[string]any
		Profiles []map[string]any
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Format != GaggiMateBackupFormat || doc.Firmware["display"] != "v1.9.0" {
		t.Errorf("format %q, firmware %v", doc.Format, doc.Firmware)
	}
	if doc.Settings["targetSteamTemp"] != 145.0 || doc.Settings["shotsSinceBackflush"] != 12.0 {
		t.Errorf("settings = %v", doc.Settings)
	}
	if len(doc.Profiles) != 2 || doc.Profiles[1]["id"] != "b2" || doc.Profiles[0]["phases"] == nil {
		t.Errorf("profiles = %v", doc.Profiles)
	}
}

func TestGaggiMateBackup_LongProfileListIsRead(t *testing.T) {
	f := newMateBackupFixture(t)
	big := mateProfile("big", false)
	big["description"] = strings.Repeat("x", 40<<10) // over the WebSocket library's 32 KiB default
	f.fake.profiles = append(f.fake.profiles, big)
	if raw := f.backup(); len(raw) < 40<<10 {
		t.Errorf("backup has %d bytes, the long list is missing", len(raw))
	}
	big["description"] = strings.Repeat("x", MaxSettingsBackupBytes)
	if _, err := f.a.GetSettingsBackup(context.Background(), f.m); !errors.Is(err, ErrSettingsBackupTooLarge) {
		t.Errorf("err = %v, want ErrSettingsBackupTooLarge", err)
	}
}

func TestStripGaggiMateBackup_StopsAtAnUnknownCredential(t *testing.T) {
	for _, doc := range []map[string]any{
		{"settings": map[string]any{"mqttToken": "geheim"}},
		{"settings": map[string]any{"cloud": map[string]any{"apiKey": "geheim"}}},
		{"profiles": []any{map[string]any{"userPassword": "geheim"}}},
	} {
		err := StripGaggiMateBackup(doc)
		if !errors.Is(err, ErrGaggiMateSecretField) || strings.Contains(err.Error(), "geheim") {
			t.Errorf("%v: err = %v", doc, err)
		}
	}
}

func TestGaggiMateBackup_NeedsFirmware190(t *testing.T) {
	for _, version := range []string{"v1.8.1", ""} {
		f := newMateBackupFixture(t)
		f.fake.setVersion(version)
		if _, err := f.a.GetSettingsBackup(context.Background(), f.m); !errors.Is(err, ErrSettingsBackupUnsupported) {
			t.Errorf("version %q: err = %v, want ErrSettingsBackupUnsupported", version, err)
		}
	}
}

func TestGaggiMateRestore_WritesSettingsProfilesAndRestarts(t *testing.T) {
	f := newMateBackupFixture(t)
	f.settings["maxPumpPower"], f.settings["shotsSinceBackflush"] = 87.5, 12.0
	// An edited file names what the machine must keep.
	body := []byte(strings.Replace(string(f.stripped()), `"settings":{`, `"settings":{"haIP":"192.0.2.1","haPort":1883,`+
		`"homeAssistant":true,"haTopic":"x","smartGrindIp":"192.0.2.2","wifiSsid":"x","restart":true,`, 1))
	if !strings.Contains(string(body), "192.0.2.1") {
		t.Fatal("the edited fields are missing")
	}
	f.settings["targetSteamTemp"], f.settings["clock24hFormat"], f.settings["maxPumpPower"] = 120.0, false, 100.0

	if err := f.a.RestoreSettingsBackup(context.Background(), f.m, body); err != nil {
		t.Fatalf("RestoreSettingsBackup: %v", err)
	}
	posts := f.written()
	if len(posts) != 2 || posts[1].Get("restart") != "1" || len(posts[1]) != 1 {
		t.Fatalf("posts = %v, want the settings and then the restart alone", posts)
	}
	if got := posts[0]; got.Get("targetSteamTemp") != "145" || got.Get("clock24hFormat") != "1" ||
		got.Get("maxPumpPower") != "87.5" || got.Get("startupMode") != "standby" {
		t.Errorf("settings form = %v", got)
	}
	for _, key := range []string{"wifiSsid", "wifiPassword", "apPassword", "haUser", "haPassword",
		"homeAssistant", "haIP", "haPort", "haTopic", "smartGrindIp", "shotsSinceBackflush", "restart"} {
		if posts[0].Has(key) {
			t.Errorf("the restore wrote %q", key)
		}
	}
	saves := f.fake.framesOfType("req:profiles:save")
	if len(saves) != 2 || saves[0]["profile"].(map[string]any)["id"] != "a1" {
		t.Errorf("saved profiles = %v", saves)
	}
	if fav := f.fake.framesOfType("req:profiles:favorite"); len(fav) != 1 || fav[0]["id"] != "a1" {
		t.Errorf("favorite = %v", fav)
	}
	if un := f.fake.framesOfType("req:profiles:unfavorite"); len(un) != 1 || un[0]["id"] != "b2" {
		t.Errorf("unfavorite = %v", un)
	}
	if order := f.fake.framesOfType("req:profiles:reorder"); len(order) != 1 || !reflect.DeepEqual(order[0]["order"], []any{"a1", "b2"}) {
		t.Errorf("reorder = %v", order)
	}
	if f.fake.receivedType("req:profiles:delete") {
		t.Error("the restore deleted a profile")
	}
}

func TestGaggiMateRestore_Failures(t *testing.T) {
	t.Run("refused settings change nothing else", func(t *testing.T) {
		f := newMateBackupFixture(t)
		body := f.stripped()
		f.code = http.StatusConflict
		var refused *SettingsRestoreError
		if err := f.a.RestoreSettingsBackup(context.Background(), f.m, body); !errors.As(err, &refused) || refused.Status != http.StatusConflict {
			t.Fatalf("err = %v, want SettingsRestoreError 409", err)
		}
		if f.fake.receivedType("req:profiles:save") || len(f.written()) != 1 {
			t.Error("the restore went on after the refusal")
		}
	})
	t.Run("a refused profile is reported and does not restart", func(t *testing.T) {
		f := newMateBackupFixture(t)
		body := f.stripped()
		f.fake.refuse = "req:profiles:save"
		if err := f.a.RestoreSettingsBackup(context.Background(), f.m, body); !errors.Is(err, ErrRestoreIncomplete) {
			t.Fatalf("err = %v, want ErrRestoreIncomplete", err)
		}
		if len(f.written()) != 1 {
			t.Error("the machine was restarted after an incomplete restore")
		}
	})
}

func TestValidateGaggiMateBackup(t *testing.T) {
	doc := func(change func(settings, profile map[string]any)) []byte {
		settings, profile := map[string]any{"targetSteamTemp": 145}, mateProfile("a1", true)
		change(settings, profile)
		b, _ := json.Marshal(map[string]any{"format": GaggiMateBackupFormat, "version": 1, "settings": settings, "profiles": []any{profile}})
		return b
	}
	if err := ValidateGaggiMateBackup(doc(func(_, _ map[string]any) {})); err != nil {
		t.Fatalf("a good backup was refused: %v", err)
	}
	bad := map[string][]byte{
		"gaggiuino":     []byte(`{"format":"gaggiuino-settings","version":1}`),
		"steam 300":     doc(func(s, _ map[string]any) { s["targetSteamTemp"] = 300 }),
		"no settings":   doc(func(s, _ map[string]any) { delete(s, "targetSteamTemp") }),
		"path in id":    doc(func(_, p map[string]any) { p["id"] = "../settings" }),
		"numeric id":    doc(func(_, p map[string]any) { p["id"] = 4 }),
		"no type":       doc(func(_, p map[string]any) { delete(p, "type") }),
		"no phases":     doc(func(_, p map[string]any) { p["phases"] = []any{} }),
		"200 degrees":   doc(func(_, p map[string]any) { p["temperature"] = 200 }),
		"not a profile": []byte(`{"format":"gaggimate-settings","settings":{"homekit":true},"profiles":[null]}`),
	}
	for name, body := range bad {
		if err := ValidateGaggiMateBackup(body); !errors.Is(err, ErrGaggiMateBackupInvalid) {
			t.Errorf("%s: err = %v, want ErrGaggiMateBackupInvalid", name, err)
		}
	}
}

func TestGaggiMateRestoreBusy(t *testing.T) {
	running := func(u float64) map[string]any { return map[string]any{"a": 1.0, "s": "brew", "u": u} }
	cases := []struct {
		name   string
		status map[string]any
		ota    map[string]any
		reason string
		busy   bool
	}{
		{name: "idle", status: map[string]any{"m": 1.0}},
		{name: "standby", status: map[string]any{"m": 0.0}},
		{name: "brewing", status: map[string]any{"m": 1.0, "process": running(0)}, reason: "brew", busy: true},
		{name: "flushing", status: map[string]any{"m": 1.0, "process": running(1)}, busy: true},
		{name: "steam mode", status: map[string]any{"m": 2.0}, reason: "steam", busy: true},
		{name: "hot water", status: map[string]any{"m": 3.0}, busy: true},
		{name: "starting up", status: map[string]any{"m": 1.0, "sys": map[string]any{"s": "init"}}, busy: true},
		{name: "updating", status: map[string]any{"m": 1.0}, ota: map[string]any{"tp": "evt:ota-progress", "phase": 1, "progress": 5}, reason: "firmware_update", busy: true},
	}
	reasons := []string{"brew", "steam", "firmware_update", ""}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newMateBackupFixture(t)
			tc.status["tp"] = "evt:status"
			f.fake.setStatus(tc.status)
			if tc.ota != nil {
				warmControlSession(t, f.a.live, f.fake.URL, "v1.9.0")
				f.fake.push(tc.ota)
				waitUntil(t, 2*time.Second, func() bool { ota, _ := f.a.live.otaState(f.fake.URL); return ota.updating })
			}
			reason, busy, err := f.a.RestoreBusy(context.Background(), f.m)
			if err != nil || reason != tc.reason || busy != tc.busy || !slices.Contains(reasons, reason) {
				t.Errorf("got (%q, %v, %v), want (%q, %v)", reason, busy, err, tc.reason, tc.busy)
			}
		})
	}
	t.Run("unreachable", func(t *testing.T) {
		f := newMateBackupFixture(t)
		f.fake.Close()
		if _, _, err := f.a.RestoreBusy(context.Background(), f.m); err == nil {
			t.Error("an unreachable machine counts as idle")
		}
	})
}
