package backup

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/importer"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
)

func ingress(r *http.Request) *http.Request {
	r.RemoteAddr = "172.30.32.2:1"
	r.Header.Set("X-Ingress-Path", "/api/hassio_ingress/x")
	return r
}

// The caller chooses the passphrase, so under the Supervisor only an Ingress
// request may get the broker login.
func TestPostBackup_MqttLoginOnlyForOwner(t *testing.T) {
	t.Setenv("SUPERVISOR_TOKEN", "tok")
	h, deps, _ := newTestHandlers(t)
	if err := saveMqttSettings(deps.DB, map[string]any{"host": "broker", "username": "u", "password": "pw"}); err != nil {
		t.Fatal(err)
	}
	for _, owner := range []bool{false, true} {
		small, err := deps.gatherSmallSections("passphrase", owner)
		if err != nil {
			t.Fatal(err)
		}
		_, hasLogin := DecryptSecrets(small["secrets"].(*EncryptedSecrets), "passphrase")["mqtt"]
		if hasLogin != owner {
			t.Errorf("owner %v: MQTT login included = %v", owner, hasLogin)
		}
		r := httptest.NewRequest(http.MethodPost, "/api/backup", bytes.NewReader([]byte(`{"passphrase":"passphrase"}`)))
		want := "omitted"
		if owner {
			r, want = ingress(r), ""
		}
		rec := httptest.NewRecorder()
		newMux(h).ServeHTTP(rec, r)
		if got := rec.Header().Get("X-GLP-Mqtt-Login"); rec.Code != http.StatusOK || got != want {
			t.Errorf("owner %v: status %d, X-GLP-Mqtt-Login = %q, want %q", owner, rec.Code, got, want)
		}
	}
}

func TestPostRestore_LANKeepsSwitchEntity(t *testing.T) {
	t.Setenv("SUPERVISOR_TOKEN", "tok")
	h, deps, _ := newTestHandlers(t)
	if err := deps.Registry.EnsureDefaultMachine(); err != nil {
		t.Fatal(err)
	}
	mine := "switch.coffee"
	if _, err := deps.Registry.UpdateMachine(1, machines.MachineInput{SwitchEntity: &mine}, nil); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{
		"glp_backup": true, "shots": []any{}, "sections": []any{"machines"},
		"machines": []any{map[string]any{"id": 1, "name": "M", "type": "gaggiuino", "host": "192.168.1.5", "switchEntity": "switch.garage", "isDefault": true, "enabled": true}},
	})
	for _, step := range []struct {
		owner bool
		want  string
	}{{false, "switch.coffee"}, {true, "switch.garage"}} {
		r := httptest.NewRequest(http.MethodPost, "/api/restore", bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if step.owner {
			r = ingress(r)
		}
		rec := httptest.NewRecorder()
		newMux(h).ServeHTTP(rec, r)
		m, err := deps.Registry.GetMachine(1)
		if rec.Code != http.StatusOK || err != nil || m.SwitchEntity == nil || *m.SwitchEntity != step.want {
			t.Errorf("owner %v: status %d (%s), machine %+v, want %s", step.owner, rec.Code, rec.Body, m, step.want)
		}
	}
}

func TestPostRestore_OneAtATime(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	h.restoring.Lock()
	defer h.restoring.Unlock()
	if rec := doJSON(t, newMux(h), http.MethodPost, "/api/restore", []byte(`{}`)); rec.Code != http.StatusConflict {
		t.Errorf("status = %d, want 409", rec.Code)
	}
}

func TestApplyKVSettings_ValidatesImportSettings(t *testing.T) {
	h, deps, _ := newTestHandlers(t)
	if err := h.applyKVSettings(map[string]any{"import_settings": map[string]any{
		"disabledProviders":    []any{"no-such-provider"},
		"customShopifyDomains": []any{"https://www.Shop.example.com/x", "not a domain", "localhost"},
	}}); err != nil {
		t.Fatal(err)
	}
	got := importer.NewRepository(deps.DB).GetSettings()
	if len(got.DisabledProviders) != 0 || len(got.CustomShopifyDomains) != 1 || got.CustomShopifyDomains[0] != "shop.example.com" {
		t.Errorf("restored import settings = %+v", got)
	}
}
