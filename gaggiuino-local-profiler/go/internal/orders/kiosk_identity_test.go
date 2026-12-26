package orders

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/auth"
)

// The kiosk key may place an order, but not choose who gets notified or whose
// order it is; the full token still may.
func TestPlaceOrder_KioskCannotSetRecipient(t *testing.T) {
	h, repo, _ := newTestHandlers(t)
	kiosk, err := auth.LoadKioskKeyStore(filepath.Join(t.TempDir(), auth.KioskKeyFileName))
	if err != nil {
		t.Fatal(err)
	}
	key, err := kiosk.Get()
	if err != nil {
		t.Fatal(err)
	}
	menu, err := repo.GetMenu()
	if err != nil || len(menu) == 0 {
		t.Fatalf("menu: %v (%d items)", err, len(menu))
	}
	item, _ := menu[0]["name"].(string)
	srv := auth.RequireToken("full-token", nil, kiosk)(newMux(h))
	for credential, want := range map[string][2]any{
		key:          {"", nil},
		"full-token": {"user-1", "notify.mobile_app_x"},
	} {
		r := httptest.NewRequest(http.MethodPost, "/api/orders", strings.NewReader(
			`{"item":"`+item+`","customer":"Guest","notifyService":"notify.mobile_app_x","haUserId":"user-1"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-GLP-Token", credential)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, r)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d (body %s)", rec.Code, rec.Body)
		}
		order := decodeBody(t, rec.Body.Bytes())
		if order["haUserId"] != want[0] || order["notifyService"] != want[1] {
			t.Errorf("haUserId = %v, notifyService = %v, want %v", order["haUserId"], order["notifyService"], want)
		}
	}
}

// The guest kiosk key must not read finished orders beyond the live queue.
func TestListOrders_KioskGetsNoHistory(t *testing.T) {
	h, _, sqlDB := newTestHandlers(t)
	kiosk, err := auth.LoadKioskKeyStore(filepath.Join(t.TempDir(), auth.KioskKeyFileName))
	if err != nil {
		t.Fatal(err)
	}
	key, err := kiosk.Get()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.Exec(`INSERT INTO orders (id, data) VALUES ('old', '{"id":"old","status":"done","customer":"BETA","createdAt":1700000000000,"completedAt":1700000000000}')`); err != nil {
		t.Fatal(err)
	}
	srv := auth.RequireToken("full-token", nil, kiosk)(newMux(h))
	for credential, want := range map[string]int{key: 0, "full-token": 1} {
		r := httptest.NewRequest(http.MethodGet, "/api/orders?history=1", nil)
		r.Header.Set("X-GLP-Token", credential)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, r)
		if got := len(decodeBodyArray(t, rec.Body.Bytes())); got != want {
			t.Errorf("orders = %d, want %d (status %d)", got, want, rec.Code)
		}
	}
}

// #2627: the guest tablet learns whether orders are open, not who is notified.
func TestSettings_KioskGetsOnlyEnabled(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	kiosk, err := auth.LoadKioskKeyStore(filepath.Join(t.TempDir(), auth.KioskKeyFileName))
	if err != nil {
		t.Fatal(err)
	}
	key, err := kiosk.Get()
	if err != nil {
		t.Fatal(err)
	}
	if err := h.repo.SaveSettings(Settings{"enabled": true, "baristaNotifyService": "mobile_app_phone", "broadcastRecipients": []any{"mobile_app_tablet"}}); err != nil {
		t.Fatal(err)
	}
	srv := auth.RequireToken("full-token", nil, kiosk)(newMux(h))
	for credential, want := range map[string]int{key: 1, "full-token": 3} {
		r := httptest.NewRequest(http.MethodGet, "/api/orders/settings", nil)
		r.Header.Set("X-GLP-Token", credential)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, r)
		body := decodeBody(t, rec.Body.Bytes())
		if rec.Code != http.StatusOK || len(body) != want || body["enabled"] != true {
			t.Errorf("status %d, body %v; want 200 with %d fields and enabled", rec.Code, body, want)
		}
	}
}
