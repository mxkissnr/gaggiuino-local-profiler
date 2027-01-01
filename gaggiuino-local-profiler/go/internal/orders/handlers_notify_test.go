package orders

import (
	"net/http"
	"reflect"
	"testing"
)

// #2359: the Settings -> Notifications card reads its three toggles and the
// notify device through GET /api/notify/settings and writes the toggles (never
// the device) through PUT; neither is behind the orders gate. /api/orders/settings keeps its 404 while orders are
// off: the kiosk page and the integration's order card read it as "orders off".

// TestOrdersSettings_404WhileOrdersOff pins that the gated route keeps its
// "orders off" answer (the kiosk page and the integration's order card read
// both the menu and settings 404 as the feature being off).
func TestOrdersSettings_404WhileOrdersOff(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	pointOptionsAt(t, `{"enable_orders":false}`)
	mux := newMux(h)
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		rec := doJSON(t, mux, method, "/api/orders/settings", mustMarshal(t, map[string]any{"notify_low_stock": false}))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s status = %d; want 404; body=%s", method, rec.Code, rec.Body.String())
		}
		if body := decodeBody(t, rec.Body.Bytes()); body["error"] != "orders feature not enabled" {
			t.Errorf("%s error = %v", method, body["error"])
		}
	}
}

// TestNotifySettings_WorksWhileOrdersOff pins the card's whole round trip with
// orders off: GET serves the toggles and the device, PUT stores the toggles into the
// shared blob and leaves the other keys alone.
func TestNotifySettings_WorksWhileOrdersOff(t *testing.T) {
	h, repo, _ := newTestHandlers(t)
	pointOptionsAt(t, `{"enable_orders":false}`)
	mux := newMux(h)
	if err := repo.SaveSettings(Settings{
		"enabled":              true,
		"baristaNotifyService": "notify.barista",
		"notify_new_order":     false,
	}); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}

	rec := doJSON(t, mux, http.MethodGet, "/api/notify/settings", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d; body=%s", rec.Code, rec.Body.String())
	}
	want := map[string]any{"notify_preheat_ready": true, "notify_low_stock": true, "notify_maintenance_due": true, "baristaNotifyService": "notify.barista"}
	if got := decodeBody(t, rec.Body.Bytes()); !reflect.DeepEqual(got, want) {
		t.Errorf("GET = %v; want %v (absent toggles read as on, nothing else served)", got, want)
	}

	rec = doJSON(t, mux, http.MethodPut, "/api/notify/settings", mustMarshal(t, map[string]any{
		"notify_preheat_ready": false, "notify_low_stock": false, "notify_maintenance_due": false,
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT status = %d; body=%s", rec.Code, rec.Body.String())
	}
	want = map[string]any{"notify_preheat_ready": false, "notify_low_stock": false, "notify_maintenance_due": false, "baristaNotifyService": "notify.barista"}
	if got := decodeBody(t, rec.Body.Bytes()); !reflect.DeepEqual(got, want) {
		t.Errorf("PUT = %v; want %v", got, want)
	}
	saved, err := repo.GetSettings()
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	wantSaved := Settings{
		"enabled":                true,
		"baristaNotifyService":   "notify.barista",
		"notify_new_order":       false,
		"notify_preheat_ready":   false,
		"notify_low_stock":       false,
		"notify_maintenance_due": false,
	}
	if !reflect.DeepEqual(saved, wantSaved) {
		t.Errorf("stored settings = %v; want %v (same blob, other keys kept)", saved, wantSaved)
	}
}

// TestNotifySettings_PutRejectsBadInput pins the all-or-nothing PUT: any key
// besides the three toggles (the read-only device included) or a non-boolean
// toggle answers 400 and changes nothing.
func TestNotifySettings_PutRejectsBadInput(t *testing.T) {
	h, repo, _ := newTestHandlers(t)
	pointOptionsAt(t, `{"enable_orders":false}`)
	mux := newMux(h)
	before := Settings{"enabled": false, "baristaNotifyService": "notify.barista", "notify_low_stock": true}
	if err := repo.SaveSettings(before); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	cases := map[string]string{
		"enabled (turns orders on)":  `{"enabled":true}`,
		"broadcast recipients":       `{"broadcastRecipients":["notify.x"]}`,
		"an order toggle":            `{"notify_new_order":false}`,
		"string toggle":              `{"notify_low_stock":"no"}`,
		"number toggle":              `{"notify_preheat_ready":0}`,
		"maintenance as a string":    `{"notify_maintenance_due":"no"}`,
		"null toggle":                `{"notify_low_stock":null}`,
		"a valid device (read-only)": `{"baristaNotifyService":"notify.mobile_app_pixel"}`,
		"clearing the device":        `{"baristaNotifyService":null}`,
		"other HA domain as device":  `{"baristaNotifyService":"light.turn_on"}`,
		"toggle plus a device":       `{"notify_low_stock":false,"baristaNotifyService":"notify.x"}`,
		"good key with a bad one":    `{"notify_low_stock":false,"enabled":true}`,
		"not a JSON object":          `[true]`,
	}
	for name, body := range cases {
		rec := doJSON(t, mux, http.MethodPut, "/api/notify/settings", []byte(body))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d; want 400; body=%s", name, rec.Code, rec.Body.String())
		}
	}
	saved, err := repo.GetSettings()
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	if !reflect.DeepEqual(saved, before) {
		t.Errorf("stored settings = %v; want unchanged %v", saved, before)
	}
}
