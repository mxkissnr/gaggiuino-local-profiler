package ha

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// newTestClient points a Client at a fake HA REST API — same
// GLP_HA_URL/GLP_HA_TOKEN env-var path a standalone-Docker install uses
// (#764), so NewClientFromEnv's real derivation logic is exercised rather
// than bypassed.
func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	t.Setenv("SUPERVISOR_TOKEN", "")
	t.Setenv("GLP_HA_URL", srv.URL)
	t.Setenv("GLP_HA_TOKEN", "test-token")
	return NewClientFromEnv()
}

func TestGetSwitchState(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/states/switch.machine" {
			t.Errorf("path = %s, want /api/states/switch.machine", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("Authorization = %q", got)
		}
		json.NewEncoder(w).Encode(map[string]string{"state": "on"})
	})
	on := c.GetSwitchState(context.Background(), "switch.machine")
	if on == nil || !*on {
		t.Fatalf("GetSwitchState = %v, want true", on)
	}
}

func TestGetSwitchState_NoEntity_ReturnsNil(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("should not make a request with no entity")
	})
	if got := c.GetSwitchState(context.Background(), ""); got != nil {
		t.Errorf("GetSwitchState('') = %v, want nil", got)
	}
}

func TestGetSwitchState_Disabled_ReturnsNil(t *testing.T) {
	t.Setenv("SUPERVISOR_TOKEN", "")
	t.Setenv("GLP_HA_URL", "")
	c := NewClientFromEnv()
	if got := c.GetSwitchState(context.Background(), "switch.machine"); got != nil {
		t.Errorf("GetSwitchState on a disabled client = %v, want nil", got)
	}
	if c.Enabled() {
		t.Error("Enabled() = true, want false with no token configured")
	}
}

func TestSendNotify_NonNotifyServicesSendNothing(t *testing.T) {
	var calls atomic.Int32
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusOK)
	})
	for _, service := range []string{"script.x", "light.turn_on", "notify.a/../b", "notify.Bad-Name"} {
		if err := c.SendNotify(context.Background(), service, "title", "message", "tag"); err != nil {
			t.Errorf("SendNotify(%q): %v", service, err)
		}
	}
	if got := calls.Load(); got != 0 {
		t.Errorf("requests = %d, want 0", got)
	}
}

func TestSendNotify_NotifyServiceSends(t *testing.T) {
	var gotPath string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
	})
	if err := c.SendNotify(context.Background(), "notify.mobile_app_x", "title", "message", "tag"); err != nil {
		t.Fatalf("SendNotify: %v", err)
	}
	if gotPath != "/api/services/notify/mobile_app_x" {
		t.Errorf("path = %q, want /api/services/notify/mobile_app_x", gotPath)
	}
}

func TestGetSwitchState_InvalidEntitySendsNothing(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request for %s", r.URL.Path)
	})
	if got := c.GetSwitchState(context.Background(), "switch.a/../b"); got != nil {
		t.Errorf("GetSwitchState = %v, want nil", got)
	}
}

func TestCallHaService_Success(t *testing.T) {
	var gotBody map[string]any
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/services/switch/turn_on" {
			t.Errorf("path = %s", r.URL.Path)
		}
		json.NewDecoder(r.Body).Decode(&gotBody)
		w.WriteHeader(http.StatusOK)
	})
	err := c.CallHaService(context.Background(), "switch", "turn_on", map[string]any{"entity_id": "switch.machine"})
	if err != nil {
		t.Fatalf("CallHaService: %v", err)
	}
	if gotBody["entity_id"] != "switch.machine" {
		t.Errorf("posted body = %v", gotBody)
	}
}

func TestCallHaService_Disabled_ReturnsError(t *testing.T) {
	t.Setenv("SUPERVISOR_TOKEN", "")
	t.Setenv("GLP_HA_URL", "")
	c := NewClientFromEnv()
	if err := c.CallHaService(context.Background(), "switch", "turn_on", nil); err == nil {
		t.Error("expected an error when no HA token is configured")
	}
}

func TestGetHaLanguage_CachesAndFallsBackToEnglish(t *testing.T) {
	calls := 0
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		json.NewEncoder(w).Encode(map[string]string{"language": "de-DE"})
	})
	lang := c.GetHaLanguage(context.Background())
	if lang != "de" {
		t.Fatalf("GetHaLanguage = %q, want de", lang)
	}
	c.GetHaLanguage(context.Background())
	if calls != 1 {
		t.Errorf("expected exactly one HTTP call (cached after that), got %d", calls)
	}
}

func TestGetHaLanguage_UnrecognizedFallsBackToEnglish(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"language": "zz"})
	})
	if lang := c.GetHaLanguage(context.Background()); lang != "en" {
		t.Errorf("GetHaLanguage = %q, want en for an unrecognized language", lang)
	}
}

// Only on/off are answers. HA reports "unavailable"/"unknown" while it restarts
// or the plug is offline; read as off, they stopped live polling mid-shot.
func TestGetSwitchState_OnlyOnAndOffAreKnown(t *testing.T) {
	state := ""
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"state": state})
	})
	for _, state = range []string{"unavailable", "unknown", ""} {
		if got := c.GetSwitchState(context.Background(), "switch.machine"); got != nil {
			t.Errorf("state %q = %v, want nil", state, *got)
		}
	}
	state = "off"
	if got := c.GetSwitchState(context.Background(), "switch.machine"); got == nil || *got {
		t.Errorf("state off = %v, want false", got)
	}
}

// One failed read, for example while HA restarts, must not fix the language to
// English until the next app start.
func TestGetHaLanguage_FailureIsNotCached(t *testing.T) {
	up := false
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		if !up {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"language": "de"})
	})
	if lang := c.GetHaLanguage(context.Background()); lang != "en" {
		t.Errorf("while HA is down = %q, want en", lang)
	}
	up = true
	if lang := c.GetHaLanguage(context.Background()); lang != "de" {
		t.Errorf("after HA is back = %q, want de", lang)
	}
}

func TestNotifyText_EveryLanguageHasEveryKey(t *testing.T) {
	for lang := range haSupportedLangs {
		for key, en := range notifyTextCatalog["en"] {
			text := notifyTextCatalog[lang][key]
			if text == "" || strings.Count(text, "%s") != strings.Count(en, "%s") || strings.Count(text, "%d") != strings.Count(en, "%d") {
				t.Errorf("%s/%s = %q does not match %q", lang, key, text, en)
			}
		}
	}
}
