package library

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func doJSON(t *testing.T, mux *http.ServeMux, method, path string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body != nil {
		r = httptest.NewRequest(method, path, bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, r)
	return rec
}

func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}

// ── GET /api/library, /api/library/beans-info ──────────────────────────────

func TestGetLibrary_EmptyInstall(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	rec := doJSON(t, mux, http.MethodGet, "/api/library", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body=%s", rec.Code, rec.Body.String())
	}
	body := decodeBody(t, rec.Body.Bytes())
	for _, key := range []string{"beans", "grinders", "recipes", "milks", "baskets", "puckScreens"} {
		v, ok := body[key]
		if !ok {
			t.Fatalf("missing key %q", key)
		}
		arr, ok := v.([]any)
		if !ok || len(arr) != 0 {
			t.Errorf("expected %q to be an empty array, got %+v", key, v)
		}
	}
}

func TestGetBeansInfo_EmptyInstall(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	rec := doJSON(t, mux, http.MethodGet, "/api/library/beans-info", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body=%s", rec.Code, rec.Body.String())
	}
	arr := decodeBodyArray(t, rec.Body.Bytes())
	if len(arr) != 0 {
		t.Errorf("expected empty array, got %+v", arr)
	}
}

// ── Beans ───────────────────────────────────────────────────────────────

func TestBean_CreateRequiresName(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	rec := doJSON(t, mux, http.MethodPost, "/api/library/bean", mustMarshal(t, map[string]any{}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
}

// TestBean_CreateRequiresName_EmptyBody guards against a regression: a
// genuinely empty request body (no bytes at all, distinct from
// TestBean_CreateRequiresName's literal `{}` above) must still 400 with
// "name required" -- httputil.DecodeJSONBody's io.EOF tolerance must not let
// the required-field check get skipped just because there was nothing to
// parse.
func TestBean_CreateRequiresName_EmptyBody(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	rec := doJSON(t, mux, http.MethodPost, "/api/library/bean", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 for a bodyless create; body=%s", rec.Code, rec.Body.String())
	}
}

// TestBean_Update_NoBodyIsNotAnError guards the flip side: PUT
// /api/library/bean/{id} is a partial-update merge with no required
// fields, so a genuinely empty body must tolerate as {} (a no-op update)
// rather than 400ing on it -- see maintenance's
// TestTaskDone_NoBodyIsNotAnError (#901) for the original instance of this
// bug and httputil.DecodeJSONBody's doc comment for the shared fix.
func TestBean_Update_NoBodyIsNotAnError(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)

	rec := doJSON(t, mux, http.MethodPost, "/api/library/bean", mustMarshal(t, map[string]any{"name": "Kenya AA"}))
	bean := decodeBody(t, rec.Body.Bytes())
	id := int64(bean["id"].(float64))

	rec = doJSON(t, mux, http.MethodPut, "/api/library/bean/"+itoa(id), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 for a bodyless update; body=%s", rec.Code, rec.Body.String())
	}
	updated := decodeBody(t, rec.Body.Bytes())
	if updated["name"] != "Kenya AA" {
		t.Fatalf("unexpected bean after bodyless update: %+v", updated)
	}
}

// TestBean_SaveRejectsOutOfRangeFields covers #2277: a bean field the
// sanitizer would drop is refused with 400 and a code the form marks at the
// field, on create and on update, and nothing is written.
func TestBean_SaveRejectsOutOfRangeFields(t *testing.T) {
	cases := []struct {
		key  string
		bad  any
		code string
	}{
		{"altitude_m", 5000.0, "altitude_range"},
		{"altitude_m", -1.0, "altitude_range"},
		{"price_eur", -5.0, "price_range"},
		{"price_eur", "500.01", "price_range"},
		{"brewTempC", 120.0, "brew_temp_range"},
		{"brewTempC", "79.5", "brew_temp_range"},
		{"brewTimeS", 301.0, "brew_time_range"},
		{"brewTimeS", "abc", "brew_time_range"},
		{"brewRatio", "abc", "brew_ratio_format"},
		{"brewRatio", "2:1", "brew_ratio_format"},
		{"brewRatio", "1:0", "brew_ratio_format"},
		{"brewRatio", "1:200", "brew_ratio_format"},
		{"brewRatio", 2.0, "brew_ratio_format"},
	}
	for _, tc := range cases {
		t.Run(tc.key+"="+fmt.Sprint(tc.bad), func(t *testing.T) {
			h, repo, _ := newTestHandlers(t)
			mux := newMux(h)
			rec := doJSON(t, mux, http.MethodPost, "/api/library/bean", mustMarshal(t, map[string]any{"name": "Bad", tc.key: tc.bad}))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("create status = %d, want 400; body=%s", rec.Code, rec.Body.String())
			}
			if got := decodeBody(t, rec.Body.Bytes())["code"]; got != tc.code {
				t.Fatalf("create code = %v, want %s", got, tc.code)
			}
			if lib, _ := repo.GetLibrary(); len(lib.Beans) != 0 {
				t.Fatalf("a rejected create stored a bean: %+v", lib.Beans)
			}

			rec = doJSON(t, mux, http.MethodPost, "/api/library/bean", mustMarshal(t, map[string]any{"name": "Good", "notes": "before"}))
			id := int64(decodeBody(t, rec.Body.Bytes())["id"].(float64))
			rec = doJSON(t, mux, http.MethodPut, "/api/library/bean/"+itoa(id), mustMarshal(t, map[string]any{"notes": "after", tc.key: tc.bad}))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("update status = %d, want 400; body=%s", rec.Code, rec.Body.String())
			}
			if got := decodeBody(t, rec.Body.Bytes())["code"]; got != tc.code {
				t.Fatalf("update code = %v, want %s", got, tc.code)
			}
			lib, _ := repo.GetLibrary()
			if len(lib.Beans) != 1 || lib.Beans[0]["notes"] != "before" {
				t.Fatalf("a rejected update changed the bean: %+v", lib.Beans)
			}
		})
	}
}

// TestBean_SaveKeepsLimitsAndClears covers the other side of #2277: values
// at the limits are stored as sent, and null or a blank string still clears
// a field.
func TestBean_SaveKeepsLimitsAndClears(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	rec := doJSON(t, mux, http.MethodPost, "/api/library/bean", mustMarshal(t, map[string]any{
		"name": "Edges", "altitude_m": 3000.0, "price_eur": "0", "brewTempC": 80.0,
		"brewTimeS": "300", "brewRatio": " 1 : 2.2 ",
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("create status = %d; body=%s", rec.Code, rec.Body.String())
	}
	bean := decodeBody(t, rec.Body.Bytes())
	if bean["altitude_m"] != 3000.0 || bean["price_eur"] != 0.0 || bean["brewTempC"] != 80.0 || bean["brewTimeS"] != 300.0 || bean["brewRatio"] != "1 : 2.2" {
		t.Fatalf("limit values not stored as sent: %+v", bean)
	}
	id := int64(bean["id"].(float64))
	rec = doJSON(t, mux, http.MethodPut, "/api/library/bean/"+itoa(id), mustMarshal(t, map[string]any{
		"altitude_m": "", "price_eur": nil, "brewTempC": "", "brewTimeS": nil, "brewRatio": "",
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("clearing update status = %d; body=%s", rec.Code, rec.Body.String())
	}
	cleared := decodeBody(t, rec.Body.Bytes())
	if cleared["altitude_m"] != nil || cleared["price_eur"] != nil || cleared["brewTempC"] != nil || cleared["brewTimeS"] != nil || cleared["brewRatio"] != "" {
		t.Fatalf("blank values did not clear: %+v", cleared)
	}
}

// ── Rate limiting ───────────────────────────────────────────────────────

func TestCreateBean_RateLimited(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	var last *httptest.ResponseRecorder
	for i := 0; i < 31; i++ {
		last = doJSON(t, mux, http.MethodPost, "/api/library/bean", mustMarshal(t, map[string]any{"name": "x"}))
	}
	if last.Code != http.StatusTooManyRequests {
		t.Fatalf("31st create status = %d, want 429; body=%s", last.Code, last.Body.String())
	}
	body := decodeBody(t, last.Body.Bytes())
	if body["error"] != "Rate limit exceeded" {
		t.Errorf("error = %v, want 'Rate limit exceeded'", body["error"])
	}
}

// TestPostBeanImage_RateLimited proves the dedicated image:<ip> feature
// limit (#1056, imageRateLimitPerMin) shared by every library entity's
// POST .../image route. rateLimitImage runs before the entity lookup, so
// this drives it against a nonexistent bean id (404) and never pays a real
// decode/encode pass: the first imageRateLimitPerMin requests pass the
// limiter, the next one 429s.
func TestPostBeanImage_RateLimited(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)

	post := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/library/bean/999999/image", bytes.NewReader(makeJPEG(t, 4, 4)))
		req.Header.Set("Content-Type", "image/jpeg")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	for i := 0; i < imageRateLimitPerMin; i++ {
		if rec := post(); rec.Code != http.StatusNotFound {
			t.Fatalf("request %d: status = %d, want 404 (limiter not yet tripped); body=%s", i, rec.Code, rec.Body.String())
		}
	}
	if rec := post(); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("request %d: status = %d, want 429", imageRateLimitPerMin, rec.Code)
	}
}

func itoa(id int64) string {
	return strconv.FormatInt(id, 10)
}

func TestBean_CreateUpdateDeleteLifecycle(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)

	rec := doJSON(t, mux, http.MethodPost, "/api/library/bean", mustMarshal(t, map[string]any{
		"name": "Kenya AA", "roaster": "Test Roasters", "origin": "KE", "stock_g": 250, "decaf": false,
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("create status = %d; body=%s", rec.Code, rec.Body.String())
	}
	bean := decodeBody(t, rec.Body.Bytes())
	if bean["name"] != "Kenya AA" || bean["origin"] != "KE" {
		t.Fatalf("unexpected created bean: %+v", bean)
	}
	if bean["stock_g"] != float64(250) {
		t.Errorf("stock_g = %v, want 250", bean["stock_g"])
	}
	bags, ok := bean["bags"].([]any)
	if !ok || len(bags) != 1 {
		t.Fatalf("expected exactly one bag, got %+v", bean["bags"])
	}
	id := int64(bean["id"].(float64))

	// GET beans-info should now surface it.
	rec = doJSON(t, mux, http.MethodGet, "/api/library/beans-info", nil)
	info := decodeBodyArray(t, rec.Body.Bytes())
	if len(info) != 1 || info[0]["name"] != "Kenya AA" || info[0]["origin"] != "KE" {
		t.Fatalf("unexpected beans-info: %+v", info)
	}

	// Update: partial, only roaster changes.
	rec = doJSON(t, mux, http.MethodPut, "/api/library/bean/"+itoa(id), mustMarshal(t, map[string]any{"roaster": "New Roasters"}))
	if rec.Code != http.StatusOK {
		t.Fatalf("update status = %d; body=%s", rec.Code, rec.Body.String())
	}
	updated := decodeBody(t, rec.Body.Bytes())
	if updated["roaster"] != "New Roasters" || updated["name"] != "Kenya AA" {
		t.Fatalf("unexpected updated bean: %+v", updated)
	}

	// stock_g: 0 collapses to null (JS `parseFloat(v) || null` quirk).
	rec = doJSON(t, mux, http.MethodPut, "/api/library/bean/"+itoa(id), mustMarshal(t, map[string]any{"stock_g": 0}))
	updated = decodeBody(t, rec.Body.Bytes())
	if updated["stock_g"] != nil {
		t.Errorf("stock_g after PUT 0 = %v, want nil", updated["stock_g"])
	}

	// toggle-active flips enabled.
	rec = doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(id)+"/toggle-active", nil)
	toggled := decodeBody(t, rec.Body.Bytes())
	if toggled["enabled"] != false {
		t.Errorf("enabled after first toggle = %v, want false", toggled["enabled"])
	}
	rec = doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(id)+"/toggle-active", nil)
	toggled = decodeBody(t, rec.Body.Bytes())
	if toggled["enabled"] != true {
		t.Errorf("enabled after second toggle = %v, want true", toggled["enabled"])
	}

	// known-grind
	rec = doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(id)+"/known-grind",
		mustMarshal(t, map[string]any{"grinder": "Niche Zero", "grindSetting": "22"}))
	if rec.Code != http.StatusOK {
		t.Fatalf("known-grind status = %d; body=%s", rec.Code, rec.Body.String())
	}
	kg := decodeBody(t, rec.Body.Bytes())
	settings, _ := kg["knownGrindSettings"].([]any)
	if len(settings) != 1 {
		t.Fatalf("expected one known grind setting, got %+v", kg["knownGrindSettings"])
	}

	// delete
	rec = doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(id)+"/delete", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status = %d; body=%s", rec.Code, rec.Body.String())
	}
	deleteResp := decodeBody(t, rec.Body.Bytes())
	if deleteResp["ok"] != true {
		t.Errorf("delete response = %+v", deleteResp)
	}
	rec = doJSON(t, mux, http.MethodGet, "/api/library/beans-info", nil)
	info = decodeBodyArray(t, rec.Body.Bytes())
	if len(info) != 0 {
		t.Errorf("expected library empty after delete, got %+v", info)
	}
}

func TestBean_UpdateNotFound(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	rec := doJSON(t, mux, http.MethodPut, "/api/library/bean/999999", mustMarshal(t, map[string]any{"name": "x"}))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body=%s", rec.Code, rec.Body.String())
	}
}

func TestBean_UpdateInvalidIDIsNotFound(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	rec := doJSON(t, mux, http.MethodPut, "/api/library/bean/not-a-number", mustMarshal(t, map[string]any{"name": "x"}))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (invalid id treated as no-match, not 400); body=%s", rec.Code, rec.Body.String())
	}
}

// TestBean_ToggleActiveInvalidIDIsNotFound mirrors
// TestBean_UpdateInvalidIDIsNotFound for toggle-active: a malformed {id}
// against a healthy DB is a 404, same as a well-formed id matching no bean.
func TestBean_ToggleActiveInvalidIDIsNotFound(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	rec := doJSON(t, mux, http.MethodPost, "/api/library/bean/not-a-number/toggle-active", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body=%s", rec.Code, rec.Body.String())
	}
}

// TestBean_ToggleActive_DBErrorOutranksInvalidID guards against a #901
// review regression: toggleBeanActive briefly 404'd a malformed {id} before
// ever touching the DB, so a genuine DB outage could hide behind a
// false-negative 404 whenever the request also happened to carry a
// malformed id. The pre-#901 handler (and internal/library.ToggleBeanActive,
// which this handler now calls) always reads the library first — a DB error
// must still surface as 500 regardless of whether the id is well-formed.
func TestBean_ToggleActive_DBErrorOutranksInvalidID(t *testing.T) {
	h, _, sqlDB := newTestHandlers(t)
	mux := newMux(h)
	if err := sqlDB.Close(); err != nil {
		t.Fatalf("closing db to simulate an outage: %v", err)
	}
	rec := doJSON(t, mux, http.MethodPost, "/api/library/bean/not-a-number/toggle-active", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500 (DB error must outrank a malformed id); body=%s", rec.Code, rec.Body.String())
	}
}

func createTestBean(t *testing.T, mux *http.ServeMux, extra map[string]any) (int64, map[string]any) {
	t.Helper()
	body := map[string]any{"name": "Test Bean"}
	for k, v := range extra {
		body[k] = v
	}
	rec := doJSON(t, mux, http.MethodPost, "/api/library/bean", mustMarshal(t, body))
	if rec.Code != http.StatusOK {
		t.Fatalf("create bean status = %d; body=%s", rec.Code, rec.Body.String())
	}
	bean := decodeBody(t, rec.Body.Bytes())
	return int64(bean["id"].(float64)), bean
}

// TestNewBag_RestockCallbackReportsWasEmpty pins #1286 R2: newBag drives the
// restock badge through SetOnBeanRestocked, reporting whether the bean had
// no remaining stock before the new bag was added — the
// `computeBeanRemaining() !== null && <= 0` check computed on the pre-push
// snapshot. A bean with stock left reports false; a tracked bean a logged
// dose has consumed to zero reports true.
func TestNewBag_RestockCallbackReportsWasEmpty(t *testing.T) {
	h, _, sqlDB := newTestHandlers(t)
	mux := newMux(h)
	var got []bool
	h.SetOnBeanRestocked(func(wasEmpty bool) { got = append(got, wasEmpty) })

	// A bean with stock left: adding a bag is not a restock.
	stockedID, _ := createTestBean(t, mux, map[string]any{"name": "Stocked Bean", "stock_g": 300})
	if rec := doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(stockedID)+"/new-bag",
		mustMarshal(t, map[string]any{"stock_g": 250})); rec.Code != http.StatusOK {
		t.Fatalf("new-bag (stocked) status = %d; body=%s", rec.Code, rec.Body.String())
	}
	if len(got) != 1 || got[0] {
		t.Fatalf("restock callback after a stocked new-bag = %v, want [false]", got)
	}

	// A tracked bean whose stock a logged dose has consumed to zero: restock.
	emptyID, _ := createTestBean(t, mux, map[string]any{"name": "Empty Bean", "stock_g": 100})
	if _, err := sqlDB.Exec(
		`INSERT INTO shots (id,timestamp,duration,profile_name,data,machine_id) VALUES (7,1700000000,30,'Default','{}',1)`); err != nil {
		t.Fatalf("insert shot: %v", err)
	}
	if _, err := sqlDB.Exec(
		`INSERT INTO annotations (shot_id,data) VALUES (7,'{"coffee":"Empty Bean","dose":100}')`); err != nil {
		t.Fatalf("insert annotation: %v", err)
	}
	if rec := doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(emptyID)+"/new-bag",
		mustMarshal(t, map[string]any{"stock_g": 250})); rec.Code != http.StatusOK {
		t.Fatalf("new-bag (empty) status = %d; body=%s", rec.Code, rec.Body.String())
	}
	if len(got) != 2 || !got[1] {
		t.Fatalf("restock callback after an empty new-bag = %v, want [false true]", got)
	}
}

func TestBean_BagFreezeThawAdjustLifecycle(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	id, _ := createTestBean(t, mux, map[string]any{"stock_g": 300, "roastDate": "2026-08-01"})

	// new-bag
	rec := doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(id)+"/new-bag",
		mustMarshal(t, map[string]any{"roastDate": "2026-08-15", "stock_g": 250}))
	if rec.Code != http.StatusOK {
		t.Fatalf("new-bag status = %d; body=%s", rec.Code, rec.Body.String())
	}
	bean := decodeBody(t, rec.Body.Bytes())
	bags, _ := bean["bags"].([]any)
	if len(bags) != 2 {
		t.Fatalf("expected 2 bags after new-bag, got %d", len(bags))
	}

	// freeze-portions
	rec = doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(id)+"/freeze-portions",
		mustMarshal(t, map[string]any{"portionCount": 5, "portionWeight_g": 18.5}))
	if rec.Code != http.StatusOK {
		t.Fatalf("freeze-portions status = %d; body=%s", rec.Code, rec.Body.String())
	}
	bean = decodeBody(t, rec.Body.Bytes())
	bags, _ = bean["bags"].([]any)
	// Freeze attaches to the queue's CURRENT bag, not the array-last one:
	// bag[1] was just zeroed to stock_g=0 above (empty/past), so bag[0]
	// (still stock_g=300, lower sortOrder) is current per
	// currentBag — this is the whole point of the sortOrder
	// rework replacing the old "always the last-pushed bag" convention.
	curBag, _ := bags[0].(map[string]any)
	fps, _ := curBag["frozenPortions"].([]any)
	if len(fps) != 1 {
		t.Fatalf("expected one frozen-portion batch, got %+v", curBag["frozenPortions"])
	}
	portion, _ := fps[0].(map[string]any)
	portionID := int64(portion["id"].(float64))
	if portion["remainingCount"] != float64(5) {
		t.Errorf("remainingCount = %v, want 5", portion["remainingCount"])
	}

	// thaw-portion: thaw 2 of 5
	rec = doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(id)+"/thaw-portion",
		mustMarshal(t, map[string]any{"portionId": portionID, "count": 2}))
	if rec.Code != http.StatusOK {
		t.Fatalf("thaw-portion status = %d; body=%s", rec.Code, rec.Body.String())
	}
	bean = decodeBody(t, rec.Body.Bytes())
	bags, _ = bean["bags"].([]any)
	curBag, _ = bags[0].(map[string]any)
	fps, _ = curBag["frozenPortions"].([]any)
	portion, _ = fps[0].(map[string]any)
	if portion["remainingCount"] != float64(3) {
		t.Errorf("remainingCount after thaw = %v, want 3", portion["remainingCount"])
	}
	if _, thawed := portion["thawedAt"]; thawed {
		t.Errorf("batch should not be fully thawed yet")
	}

	// adjust-frozen-portion: set remainingCount to 0 -> thawedAt set
	rec = doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(id)+"/adjust-frozen-portion",
		mustMarshal(t, map[string]any{"portionId": portionID, "remainingCount": 0}))
	if rec.Code != http.StatusOK {
		t.Fatalf("adjust-frozen-portion status = %d; body=%s", rec.Code, rec.Body.String())
	}
	bean = decodeBody(t, rec.Body.Bytes())
	bags, _ = bean["bags"].([]any)
	curBag, _ = bags[0].(map[string]any)
	fps, _ = curBag["frozenPortions"].([]any)
	portion, _ = fps[0].(map[string]any)
	if _, thawed := portion["thawedAt"]; !thawed {
		t.Errorf("expected thawedAt to be set once remainingCount reaches 0")
	}

	// delete-bag: cannot delete the last remaining bag
	firstBag, _ := bags[0].(map[string]any)
	firstBagID := int64(firstBag["id"].(float64))
	secondBag, _ := bags[1].(map[string]any)
	secondBagID := int64(secondBag["id"].(float64))
	rec = doJSON(t, mux, http.MethodDelete, "/api/library/bean/"+itoa(id)+"/bag/"+itoa(firstBagID), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete-bag status = %d; body=%s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, mux, http.MethodDelete, "/api/library/bean/"+itoa(id)+"/bag/"+itoa(secondBagID), nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 deleting the last bag, got %d; body=%s", rec.Code, rec.Body.String())
	}
}

// TestBean_NewBagJoinsBackOfQueue_DoesNotBecomeCurrent verifies the core
// behavior change of the sortOrder rework: adding a bag while the current
// one still has stock must NOT make the new bag current (the old
// "bags[len-1] is always active" convention did exactly that).
func TestBean_NewBagJoinsBackOfQueue_DoesNotBecomeCurrent(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	id, _ := createTestBean(t, mux, map[string]any{"stock_g": 300, "roastDate": "2026-08-01"})
	rec := doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(id)+"/new-bag",
		mustMarshal(t, map[string]any{"roastDate": "2026-08-15", "stock_g": 250}))
	if rec.Code != http.StatusOK {
		t.Fatalf("new-bag status = %d; body=%s", rec.Code, rec.Body.String())
	}
	bean := decodeBody(t, rec.Body.Bytes())
	bags, _ := bean["bags"].([]any)
	first, _ := bags[0].(map[string]any)
	second, _ := bags[1].(map[string]any)
	if first["current"] != true {
		t.Fatalf("first bag current = %v, want true (still has stock)", first["current"])
	}
	if second["current"] != false {
		t.Fatalf("second (newly added) bag current = %v, want false", second["current"])
	}
	if second["sortOrder"] != float64(1) {
		t.Fatalf("second bag sortOrder = %v, want 1 (appended after first bag's 0)", second["sortOrder"])
	}
	// The bean-level display fields must still reflect the bag actually
	// being drawn from (first), not the new, not-yet-current second bag —
	// see writeEnrichedBean/newBag's currentBag guard.
	if bean["roastDate"] != "2026-08-01" {
		t.Fatalf("bean roastDate = %v, want 2026-08-01 (the still-current first bag's), not the new bag's 2026-08-15", bean["roastDate"])
	}
	if bean["stock_g"] != float64(300) {
		t.Fatalf("bean stock_g = %v, want 300 (the still-current first bag's), not the new bag's 250", bean["stock_g"])
	}
}

// TestBean_NewBagBecomesCurrentWhenNoOtherBagHasStock is the flip side of
// the test above: when every existing bag is already exhausted (or there
// are none), the new bag IS immediately current, and the bean-level
// display fields must sync to it.
func TestBean_NewBagBecomesCurrentWhenNoOtherBagHasStock(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	// batchNumber: "B0" marks this as a real (already-used) bag rather than the
	// #1540 placeholder that "Save and add bag" would otherwise fill in place;
	// stock_g: 0 -> the initial bag has nothing left, so it's not "current".
	id, _ := createTestBean(t, mux, map[string]any{"stock_g": 0, "roastDate": "2026-08-01", "batchNumber": "B0"})
	rec := doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(id)+"/new-bag",
		mustMarshal(t, map[string]any{"roastDate": "2026-08-15", "stock_g": 250}))
	if rec.Code != http.StatusOK {
		t.Fatalf("new-bag status = %d; body=%s", rec.Code, rec.Body.String())
	}
	bean := decodeBody(t, rec.Body.Bytes())
	bags, _ := bean["bags"].([]any)
	second, _ := bags[1].(map[string]any)
	if second["current"] != true {
		t.Fatalf("second (newly added) bag current = %v, want true (first bag has no stock left)", second["current"])
	}
	if bean["roastDate"] != "2026-08-15" {
		t.Fatalf("bean roastDate = %v, want 2026-08-15 (the new bag is now current)", bean["roastDate"])
	}
	if bean["stock_g"] != float64(250) {
		t.Fatalf("bean stock_g = %v, want 250 (the new bag is now current)", bean["stock_g"])
	}
}

// TestBean_NewBagReplacesUntouchedPlaceholder pins #1540: a bean created with
// only a roast date gets a single placeholder bag from the bean form. The
// first real bag the user adds ("Save and add bag") must fill that placeholder
// in place — one bag, carrying the roast date entered for the bean plus the
// requested stock/batch — instead of appending a second, empty bag that
// orphaned the age badge.
func TestBean_NewBagReplacesUntouchedPlaceholder(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	id, created := createTestBean(t, mux, map[string]any{"roastDate": "2026-09-30"})
	if bags, _ := created["bags"].([]any); len(bags) != 1 {
		t.Fatalf("fresh bean bags = %d, want 1 placeholder", len(bags))
	}

	rec := doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(id)+"/new-bag",
		mustMarshal(t, map[string]any{"stock_g": 250, "batchNumber": "B1"}))
	if rec.Code != http.StatusOK {
		t.Fatalf("new-bag status = %d; body=%s", rec.Code, rec.Body.String())
	}
	bean := decodeBody(t, rec.Body.Bytes())
	bags, _ := bean["bags"].([]any)
	if len(bags) != 1 {
		t.Fatalf("bags after new-bag = %d, want 1 (placeholder filled in place)", len(bags))
	}
	bag, _ := bags[0].(map[string]any)
	if bag["roastDate"] != "2026-09-30" {
		t.Fatalf("bag roastDate = %v, want 2026-09-30 (the placeholder's, since the request had none)", bag["roastDate"])
	}
	if bag["stock_g"] != float64(250) {
		t.Fatalf("bag stock_g = %v, want 250", bag["stock_g"])
	}
	if bag["batchNumber"] != "B1" {
		t.Fatalf("bag batchNumber = %v, want B1", bag["batchNumber"])
	}
	if bean["roastDate"] != "2026-09-30" {
		t.Fatalf("bean roastDate = %v, want 2026-09-30 (synced from the now-current bag)", bean["roastDate"])
	}
}

// TestBean_NewBagPlaceholderTakesRequestRoastDate is the companion to the test
// above: when the "Save and add bag" request carries its own roast date, that
// date wins over the placeholder's.
func TestBean_NewBagPlaceholderTakesRequestRoastDate(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	id, _ := createTestBean(t, mux, map[string]any{"roastDate": "2026-09-30"})

	rec := doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(id)+"/new-bag",
		mustMarshal(t, map[string]any{"roastDate": "2026-10-01", "stock_g": 250}))
	if rec.Code != http.StatusOK {
		t.Fatalf("new-bag status = %d; body=%s", rec.Code, rec.Body.String())
	}
	bean := decodeBody(t, rec.Body.Bytes())
	bags, _ := bean["bags"].([]any)
	if len(bags) != 1 {
		t.Fatalf("bags after new-bag = %d, want 1", len(bags))
	}
	bag, _ := bags[0].(map[string]any)
	if bag["roastDate"] != "2026-10-01" {
		t.Fatalf("bag roastDate = %v, want 2026-10-01 (from the request)", bag["roastDate"])
	}
	if bean["roastDate"] != "2026-10-01" {
		t.Fatalf("bean roastDate = %v, want 2026-10-01", bean["roastDate"])
	}
}

// TestBean_NewBagAppendsWhenSingleBagHasStock guards the unchanged append path:
// a single bag that already tracks stock is a real bag, so a new bag stacks
// behind it rather than replacing it.
func TestBean_NewBagAppendsWhenSingleBagHasStock(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	id, created := createTestBean(t, mux, map[string]any{"stock_g": 250, "roastDate": "2026-09-30"})
	if bags, _ := created["bags"].([]any); len(bags) != 1 {
		t.Fatalf("fresh bean bags = %d, want 1", len(bags))
	}

	rec := doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(id)+"/new-bag",
		mustMarshal(t, map[string]any{"stock_g": 250}))
	if rec.Code != http.StatusOK {
		t.Fatalf("new-bag status = %d; body=%s", rec.Code, rec.Body.String())
	}
	bags, _ := decodeBody(t, rec.Body.Bytes())["bags"].([]any)
	if len(bags) != 2 {
		t.Fatalf("bags after new-bag = %d, want 2 (a stock-tracked bag is not a placeholder)", len(bags))
	}
}

// TestBean_NewBagAppendsWhenPlaceholderHasRecordedDose guards the other half
// of the placeholder check: a bag with no stock of its own is still a real bag
// once a dose has been logged against the bean, so a new bag appends.
func TestBean_NewBagAppendsWhenPlaceholderHasRecordedDose(t *testing.T) {
	h, _, sqlDB := newTestHandlers(t)
	mux := newMux(h)
	id, _ := createTestBean(t, mux, map[string]any{"roastDate": "2026-09-30"})
	if _, err := sqlDB.Exec(
		`INSERT INTO shots (id,timestamp,duration,profile_name,data,machine_id) VALUES (11,1700000000,30,'Default','{}',1)`); err != nil {
		t.Fatalf("insert shot: %v", err)
	}
	if _, err := sqlDB.Exec(
		`INSERT INTO annotations (shot_id,data) VALUES (11,?)`,
		`{"coffee":"Test Bean","beanId":`+itoa(id)+`,"dose":18}`); err != nil {
		t.Fatalf("insert annotation: %v", err)
	}

	rec := doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(id)+"/new-bag",
		mustMarshal(t, map[string]any{"stock_g": 250}))
	if rec.Code != http.StatusOK {
		t.Fatalf("new-bag status = %d; body=%s", rec.Code, rec.Body.String())
	}
	bags, _ := decodeBody(t, rec.Body.Bytes())["bags"].([]any)
	if len(bags) != 2 {
		t.Fatalf("bags after new-bag = %d, want 2 (a bag a dose was logged against is not a placeholder)", len(bags))
	}
}

// TestBean_UpdateBag_RouteIsRegistered guards a regression where updateBag
// (handlers_beans.go) existed and was fully implemented but was never
// registered on the mux — every PUT to /api/library/bean/{id}/bag/{bagId}
// 404'd with Go's default "404 page not found" (not the app's own JSON
// 404), silently breaking stock-adjust, mark-empty, and the bag-edit
// pencil button all at once, discovered via the latter. Goes through the
// real mux (newMux), not a direct handler call, specifically so a missing
// route registration can't hide behind the test.
func TestBean_UpdateBag_RouteIsRegistered(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	id, bean := createTestBean(t, mux, map[string]any{"stock_g": 300, "roastDate": "2026-08-01"})
	bags, _ := bean["bags"].([]any)
	firstBag, _ := bags[0].(map[string]any)
	bagID := int64(firstBag["id"].(float64))

	rec := doJSON(t, mux, http.MethodPut, "/api/library/bean/"+itoa(id)+"/bag/"+itoa(bagID),
		mustMarshal(t, map[string]any{"roastDate": "2026-08-20", "stock_g": 280, "batchNumber": "B-42"}))
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT bag status = %d; body=%s", rec.Code, rec.Body.String())
	}
	updated := decodeBody(t, rec.Body.Bytes())
	updatedBags, _ := updated["bags"].([]any)
	updatedBag, _ := updatedBags[0].(map[string]any)
	if updatedBag["roastDate"] != "2026-08-20" {
		t.Errorf("roastDate = %v, want 2026-08-20", updatedBag["roastDate"])
	}
	if updatedBag["stock_g"] != float64(280) {
		t.Errorf("stock_g = %v, want 280", updatedBag["stock_g"])
	}
	if updatedBag["batchNumber"] != "B-42" {
		t.Errorf("batchNumber = %v, want B-42", updatedBag["batchNumber"])
	}
}

// TestBean_UpdateBag_NullPriceClearsRatherThanRejects guards a regression
// found live alongside the missing-route bug above: the bag-edit form
// sends price_eur: null (not an omitted key) when the field is left blank
// — validateBagFloatField's !present check alone doesn't catch a present-
// but-null value, so it fell through to jsParseFloat(nil), which is
// "not ok", and the whole PUT 400'd as "invalid price_eur" even though
// clearing an optional price is exactly the same "nothing to see here"
// case an omitted key already handles correctly.
func TestBean_UpdateBag_NullPriceClearsRatherThanRejects(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	id, bean := createTestBean(t, mux, map[string]any{"stock_g": 300, "roastDate": "2026-08-01"})
	bags, _ := bean["bags"].([]any)
	firstBag, _ := bags[0].(map[string]any)
	bagID := int64(firstBag["id"].(float64))

	rec := doJSON(t, mux, http.MethodPut, "/api/library/bean/"+itoa(id)+"/bag/"+itoa(bagID),
		mustMarshal(t, map[string]any{"roastDate": "", "stock_g": 298, "price_eur": nil, "batchNumber": "X"}))
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT bag with price_eur:null status = %d; body=%s", rec.Code, rec.Body.String())
	}
}

// TestBean_ReorderBags_ClientOrderWinsAndCurrentStaysProtected covers the
// reorder-bags endpoint: two never-touched upcoming bags get reordered by
// the client, and the still-current first bag's queue position must not be
// disturbed by that reorder (see reorderBags' baseline-above-current logic).
func TestBean_ReorderBags_ClientOrderWinsAndCurrentStaysProtected(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	id, _ := createTestBean(t, mux, map[string]any{"stock_g": 300, "roastDate": "2026-08-01"})
	for _, sg := range []int{200, 250} {
		rec := doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(id)+"/new-bag",
			mustMarshal(t, map[string]any{"stock_g": sg}))
		if rec.Code != http.StatusOK {
			t.Fatalf("new-bag status = %d; body=%s", rec.Code, rec.Body.String())
		}
	}
	rec := doJSON(t, mux, http.MethodGet, "/api/library", nil)
	lib := decodeBody(t, rec.Body.Bytes())
	libBeans, _ := lib["beans"].([]any)
	var bean map[string]any
	for _, raw := range libBeans {
		b, _ := raw.(map[string]any)
		if int64(b["id"].(float64)) == id {
			bean = b
			break
		}
	}
	if bean == nil {
		t.Fatalf("bean %d not found in GET /api/library response", id)
	}
	bags, _ := bean["bags"].([]any)
	if len(bags) != 3 {
		t.Fatalf("len(bags) = %d, want 3", len(bags))
	}
	b1, _ := bags[0].(map[string]any)
	b2, _ := bags[1].(map[string]any)
	b3, _ := bags[2].(map[string]any)
	b1ID, b2ID, b3ID := int64(b1["id"].(float64)), int64(b2["id"].(float64)), int64(b3["id"].(float64))

	// Reverse the upcoming pair's order: b3 before b2.
	rec = doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(id)+"/reorder-bags",
		mustMarshal(t, map[string]any{"bagIds": []any{b3ID, b2ID}}))
	if rec.Code != http.StatusOK {
		t.Fatalf("reorder-bags status = %d; body=%s", rec.Code, rec.Body.String())
	}
	bean = decodeBody(t, rec.Body.Bytes())
	bags, _ = bean["bags"].([]any)
	byID := make(map[int64]map[string]any, 3)
	for _, raw := range bags {
		bg, _ := raw.(map[string]any)
		byID[int64(bg["id"].(float64))] = bg
	}
	if byID[b1ID]["current"] != true {
		t.Fatalf("bag1 current = %v, want true (untouched by reorder)", byID[b1ID]["current"])
	}
	if byID[b3ID]["sortOrder"].(float64) >= byID[b2ID]["sortOrder"].(float64) {
		t.Fatalf("sortOrder after reorder: b3=%v b2=%v; want b3 < b2", byID[b3ID]["sortOrder"], byID[b2ID]["sortOrder"])
	}
	if byID[b2ID]["sortOrder"].(float64) <= byID[b1ID]["sortOrder"].(float64) {
		t.Fatalf("sortOrder after reorder: b1=%v b2=%v; want b1 < b2 (current stays ahead of queue)", byID[b1ID]["sortOrder"], byID[b2ID]["sortOrder"])
	}
}

// TestBean_ReorderBags_RejectsDuplicateID verifies reorderBags 400s when
// the same bagId appears twice in the request instead of silently
// assigning it a sortOrder twice (discarding one of the assignments).
func TestBean_ReorderBags_RejectsDuplicateID(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	id, _ := createTestBean(t, mux, map[string]any{"stock_g": 300, "roastDate": "2026-08-01"})
	for _, sg := range []int{200, 250} {
		doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(id)+"/new-bag", mustMarshal(t, map[string]any{"stock_g": sg}))
	}
	bags := getBeanBags(t, mux, id)
	b2ID := int64(bags[1]["id"].(float64))

	rec := doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(id)+"/reorder-bags",
		mustMarshal(t, map[string]any{"bagIds": []any{b2ID, b2ID}}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
}

// TestBean_ReorderBags_RejectsIncompleteList verifies reorderBags 400s
// when the request omits an upcoming bag — leaving it at its old sortOrder
// value, which the newly-assigned contiguous values can collide with.
func TestBean_ReorderBags_RejectsIncompleteList(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	id, _ := createTestBean(t, mux, map[string]any{"stock_g": 300, "roastDate": "2026-08-01"})
	for _, sg := range []int{200, 250} {
		doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(id)+"/new-bag", mustMarshal(t, map[string]any{"stock_g": sg}))
	}
	bags := getBeanBags(t, mux, id)
	b2ID := int64(bags[1]["id"].(float64))
	// Omits bags[2] entirely — only 1 of the 2 upcoming bags.

	rec := doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(id)+"/reorder-bags",
		mustMarshal(t, map[string]any{"bagIds": []any{b2ID}}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
}

// TestBean_ReorderBags_RejectsCurrentBagInList verifies reorderBags 400s
// when the request includes the current (not "upcoming") bag — reorder is
// scoped to the queue behind the current bag only.
func TestBean_ReorderBags_RejectsCurrentBagInList(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	id, _ := createTestBean(t, mux, map[string]any{"stock_g": 300, "roastDate": "2026-08-01"})
	doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(id)+"/new-bag", mustMarshal(t, map[string]any{"stock_g": 200}))
	bags := getBeanBags(t, mux, id)
	b1ID := int64(bags[0]["id"].(float64)) // current (first, has stock)
	b2ID := int64(bags[1]["id"].(float64))

	rec := doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(id)+"/reorder-bags",
		mustMarshal(t, map[string]any{"bagIds": []any{b1ID, b2ID}}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
}

// TestBean_ReorderBags_RejectsUnknownBagID verifies reorderBags 400s when
// the request names a bag id that is not part of the bean at all — the same
// shape as the duplicate/current rejections, so the client gets a single
// "your bagIds are wrong" status class instead of a 404 that reads like a
// missing route.
func TestBean_ReorderBags_RejectsUnknownBagID(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	id, _ := createTestBean(t, mux, map[string]any{"stock_g": 300, "roastDate": "2026-08-01"})
	doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(id)+"/new-bag", mustMarshal(t, map[string]any{"stock_g": 200}))
	bags := getBeanBags(t, mux, id)
	b2ID := int64(bags[1]["id"].(float64))

	rec := doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(id)+"/reorder-bags",
		mustMarshal(t, map[string]any{"bagIds": []any{b2ID, b2ID + 999999}}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
}

// TestBean_ReorderBags_AssignsUniqueContiguousSortOrder verifies the success
// path assigns every upcoming bag a distinct, contiguous sortOrder in the
// requested order (baseline+1, baseline+2, ...), so a later reorder or the
// SimulateBagQueue replay can never see two bags sharing a position.
func TestBean_ReorderBags_AssignsUniqueContiguousSortOrder(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	id, _ := createTestBean(t, mux, map[string]any{"stock_g": 300, "roastDate": "2026-08-01"})
	for _, sg := range []int{200, 250, 275} {
		doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(id)+"/new-bag", mustMarshal(t, map[string]any{"stock_g": sg}))
	}
	bags := getBeanBags(t, mux, id)
	// bags[0] is current; bags[1..3] are the upcoming queue.
	currentID := int64(bags[0]["id"].(float64))
	b2ID := int64(bags[1]["id"].(float64))
	b3ID := int64(bags[2]["id"].(float64))
	b4ID := int64(bags[3]["id"].(float64))

	// Reverse the upcoming order: b4, b3, b2.
	rec := doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(id)+"/reorder-bags",
		mustMarshal(t, map[string]any{"bagIds": []any{b4ID, b3ID, b2ID}}))
	if rec.Code != http.StatusOK {
		t.Fatalf("reorder-bags status = %d; body=%s", rec.Code, rec.Body.String())
	}
	bean := decodeBody(t, rec.Body.Bytes())
	outBags, _ := bean["bags"].([]any)
	byID := make(map[int64]map[string]any, len(outBags))
	for _, raw := range outBags {
		bg, _ := raw.(map[string]any)
		byID[int64(bg["id"].(float64))] = bg
	}
	base := int64(byID[currentID]["sortOrder"].(float64))
	want := []int64{base + 1, base + 2, base + 3}
	got := []int64{
		int64(byID[b4ID]["sortOrder"].(float64)),
		int64(byID[b3ID]["sortOrder"].(float64)),
		int64(byID[b2ID]["sortOrder"].(float64)),
	}
	seen := make(map[int64]bool, len(got))
	for i, s := range got {
		if s != want[i] {
			t.Fatalf("sortOrder[%d] = %d, want %d — reordered bags must be contiguous and in requested order", i, s, want[i])
		}
		if seen[s] {
			t.Fatalf("duplicate sortOrder %d across reordered bags", s)
		}
		seen[s] = true
	}
}

// getBeanBags fetches bean id's bags array via GET /api/library, in
// declared order — shared by the reorderBags validation tests above.
func getBeanBags(t *testing.T, mux *http.ServeMux, id int64) []map[string]any {
	t.Helper()
	rec := doJSON(t, mux, http.MethodGet, "/api/library", nil)
	lib := decodeBody(t, rec.Body.Bytes())
	libBeans, _ := lib["beans"].([]any)
	for _, raw := range libBeans {
		b, _ := raw.(map[string]any)
		if int64(b["id"].(float64)) == id {
			bags, _ := b["bags"].([]any)
			out := make([]map[string]any, len(bags))
			for i, raw := range bags {
				out[i], _ = raw.(map[string]any)
			}
			return out
		}
	}
	t.Fatalf("bean %d not found in GET /api/library response", id)
	return nil
}

func TestBean_FreezePortionsNoActiveBag(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	id, _ := createTestBean(t, mux, nil) // no stock_g/roastDate/batchNumber -> no bag
	rec := doJSON(t, mux, http.MethodPost, "/api/library/bean/"+itoa(id)+"/freeze-portions",
		mustMarshal(t, map[string]any{"portionCount": 1, "portionWeight_g": 18}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (no active bag); body=%s", rec.Code, rec.Body.String())
	}
}

func TestBean_Image_RoundTrip(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	id, _ := createTestBean(t, mux, nil)

	rec := doJSON(t, mux, http.MethodGet, "/api/library/bean/"+itoa(id)+"/image", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 before upload, got %d", rec.Code)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/library/bean/"+itoa(id)+"/image", bytes.NewReader(makeJPEG(t, 64, 48)))
	req.Header.Set("Content-Type", "image/jpeg")
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req)
	if rec2.Code != http.StatusOK {
		t.Fatalf("upload status = %d; body=%s", rec2.Code, rec2.Body.String())
	}
	bean := decodeBody(t, rec2.Body.Bytes())
	if bean["image"] != "jpg" {
		t.Fatalf("image ext = %v, want jpg", bean["image"])
	}

	rec = doJSON(t, mux, http.MethodGet, "/api/library/bean/"+itoa(id)+"/image", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 after upload, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/jpeg" {
		t.Errorf("Content-Type = %q, want image/jpeg", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "private, no-cache" {
		t.Errorf("Cache-Control = %q, want private, no-cache", cc)
	}
	if lm := rec.Header().Get("Last-Modified"); lm != "" {
		req := httptest.NewRequest(http.MethodGet, "/api/library/bean/"+itoa(id)+"/image", nil)
		req.Header.Set("If-Modified-Since", lm)
		rec304 := httptest.NewRecorder()
		mux.ServeHTTP(rec304, req)
		if rec304.Code != http.StatusNotModified {
			t.Errorf("revalidation status = %d, want 304", rec304.Code)
		}
	}
}

func TestBean_PostImage_UnsupportedType(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	id, _ := createTestBean(t, mux, nil)
	req := httptest.NewRequest(http.MethodPost, "/api/library/bean/"+itoa(id)+"/image", bytes.NewReader([]byte("not an image")))
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
}

func TestGrinder_Image_ThumbnailServed(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	rec := doJSON(t, mux, http.MethodPost, "/api/library/grinder", mustMarshal(t, map[string]any{"name": "Niche"}))
	id := int64(decodeBody(t, rec.Body.Bytes())["id"].(float64))

	req := httptest.NewRequest(http.MethodPost, "/api/library/grinder/"+itoa(id)+"/image", bytes.NewReader(makeJPEG(t, 1700, 1300)))
	req.Header.Set("Content-Type", "image/jpeg")
	up := httptest.NewRecorder()
	mux.ServeHTTP(up, req)
	if up.Code != http.StatusOK {
		t.Fatalf("upload status = %d; body=%s", up.Code, up.Body.String())
	}
	if _, err := os.Stat(filepath.Join(h.imageDir, "grinder-"+itoa(id)+".thumb.jpg")); err != nil {
		t.Fatalf("thumbnail not generated: %v", err)
	}

	full := doJSON(t, mux, http.MethodGet, "/api/library/grinder/"+itoa(id)+"/image", nil)
	thumb := doJSON(t, mux, http.MethodGet, "/api/library/grinder/"+itoa(id)+"/image?thumb=1", nil)
	if full.Code != http.StatusOK || thumb.Code != http.StatusOK {
		t.Fatalf("GET codes: full=%d thumb=%d", full.Code, thumb.Code)
	}
	if thumb.Body.Len() >= full.Body.Len() {
		t.Errorf("thumb (%d B) not smaller than full (%d B)", thumb.Body.Len(), full.Body.Len())
	}
}

func TestBean_Image_WebPUploadStoredAsJPEG(t *testing.T) {
	webp, err := os.ReadFile("testdata/sample.webp")
	if err != nil {
		t.Fatal(err)
	}
	h, repo, _ := newTestHandlers(t)
	mux := newMux(h)
	id, _ := createTestBean(t, mux, nil)

	req := httptest.NewRequest(http.MethodPost, "/api/library/bean/"+itoa(id)+"/image", bytes.NewReader(webp))
	req.Header.Set("Content-Type", "image/webp")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("upload status = %d; body=%s", rec.Code, rec.Body.String())
	}
	if got := decodeBody(t, rec.Body.Bytes())["image"]; got != "jpg" {
		t.Errorf("response image ext = %v, want jpg", got)
	}
	lib, _ := repo.GetLibrary()
	if lib.Beans[0]["image"] != "jpg" {
		t.Errorf("persisted bean image ext = %v, want jpg", lib.Beans[0]["image"])
	}
	if _, err := os.Stat(filepath.Join(h.imageDir, itoa(id)+".jpg")); err != nil {
		t.Errorf("converted file missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(h.imageDir, itoa(id)+".webp")); !os.IsNotExist(err) {
		t.Errorf("source webp not cleaned up: %v", err)
	}
}

// ── Grinders ────────────────────────────────────────────────────────────

func TestGrinder_CreateUpdateResetBurrsDelete(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)

	rec := doJSON(t, mux, http.MethodPost, "/api/library/grinder", mustMarshal(t, map[string]any{"name": "Niche Zero"}))
	if rec.Code != http.StatusOK {
		t.Fatalf("create status = %d; body=%s", rec.Code, rec.Body.String())
	}
	grinder := decodeBody(t, rec.Body.Bytes())
	id := int64(grinder["id"].(float64))

	rec = doJSON(t, mux, http.MethodPut, "/api/library/grinder/"+itoa(id), mustMarshal(t, map[string]any{"burrType": "64mm conical"}))
	updated := decodeBody(t, rec.Body.Bytes())
	if updated["burrType"] != "64mm conical" {
		t.Fatalf("unexpected updated grinder: %+v", updated)
	}

	rec = doJSON(t, mux, http.MethodPost, "/api/library/grinder/"+itoa(id)+"/reset-burrs", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("reset-burrs status = %d; body=%s", rec.Code, rec.Body.String())
	}
	reset := decodeBody(t, rec.Body.Bytes())
	wear, ok := reset["wear"].(map[string]any)
	if !ok {
		t.Fatalf("expected wear object, got %+v", reset["wear"])
	}
	if _, ok := wear["shotsSinceBurrs"]; !ok {
		t.Errorf("expected wear.shotsSinceBurrs, got %+v", wear)
	}
	if _, ok := wear["gramsSinceBurrs"]; !ok {
		t.Errorf("expected wear.gramsSinceBurrs, got %+v", wear)
	}

	// GET /api/library also enriches grinders with wear.
	rec = doJSON(t, mux, http.MethodGet, "/api/library", nil)
	lib := decodeBody(t, rec.Body.Bytes())
	grinders, _ := lib["grinders"].([]any)
	if len(grinders) != 1 {
		t.Fatalf("expected 1 grinder, got %+v", grinders)
	}
	g0, _ := grinders[0].(map[string]any)
	if _, ok := g0["wear"]; !ok {
		t.Errorf("expected GET /api/library grinders to carry computed wear, got %+v", g0)
	}

	rec = doJSON(t, mux, http.MethodPost, "/api/library/grinder/"+itoa(id)+"/delete", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status = %d; body=%s", rec.Code, rec.Body.String())
	}
}

func TestGrinder_CreateRequiresName(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	rec := doJSON(t, mux, http.MethodPost, "/api/library/grinder", mustMarshal(t, map[string]any{}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

// ── Baskets ─────────────────────────────────────────────────────────────

func TestBasket_CRUD(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)

	rec := doJSON(t, mux, http.MethodGet, "/api/library/baskets", nil)
	arr := decodeBodyArray(t, rec.Body.Bytes())
	if len(arr) != 0 {
		t.Fatalf("expected empty baskets, got %+v", arr)
	}

	rec = doJSON(t, mux, http.MethodPost, "/api/library/basket", mustMarshal(t, map[string]any{"name": "VST 18g", "wallType": "precision-machined"}))
	if rec.Code != http.StatusOK {
		t.Fatalf("create status = %d; body=%s", rec.Code, rec.Body.String())
	}
	basket := decodeBody(t, rec.Body.Bytes())
	id := int64(basket["id"].(float64))

	rec = doJSON(t, mux, http.MethodPost, "/api/library/basket", mustMarshal(t, map[string]any{"name": "x", "wallType": "bogus"}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid wallType, got %d", rec.Code)
	}

	rec = doJSON(t, mux, http.MethodPut, "/api/library/basket/"+itoa(id), mustMarshal(t, map[string]any{"shape": "tapered"}))
	updated := decodeBody(t, rec.Body.Bytes())
	if updated["shape"] != "tapered" {
		t.Fatalf("unexpected updated basket: %+v", updated)
	}

	rec = doJSON(t, mux, http.MethodDelete, "/api/library/basket/"+itoa(id), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status = %d; body=%s", rec.Code, rec.Body.String())
	}
}

// TestBasket_EnumFieldsRejectNonStringValues guards #901: a wallType/shape
// value that decodes to something other than a JSON string (e.g. a number)
// used to silently fall back to Go's zero value "" and sail past validation
// instead of getting rejected like any truthy, non-matching value.
func TestBasket_EnumFieldsRejectNonStringValues(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)

	rec := doJSON(t, mux, http.MethodPost, "/api/library/basket", mustMarshal(t, map[string]any{"name": "x", "wallType": 5}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("create with non-string wallType: status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, mux, http.MethodPost, "/api/library/basket", mustMarshal(t, map[string]any{"name": "x", "shape": 5}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("create with non-string shape: status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, mux, http.MethodPost, "/api/library/basket", mustMarshal(t, map[string]any{"name": "VST 18g", "wallType": "precision-machined"}))
	if rec.Code != http.StatusOK {
		t.Fatalf("create status = %d; body=%s", rec.Code, rec.Body.String())
	}
	basket := decodeBody(t, rec.Body.Bytes())
	id := int64(basket["id"].(float64))

	rec = doJSON(t, mux, http.MethodPut, "/api/library/basket/"+itoa(id), mustMarshal(t, map[string]any{"wallType": 5}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("update with non-string wallType: status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, mux, http.MethodPut, "/api/library/basket/"+itoa(id), mustMarshal(t, map[string]any{"shape": 5}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("update with non-string shape: status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}

	// The rejected updates above must not have overwritten wallType with "".
	rec = doJSON(t, mux, http.MethodGet, "/api/library/baskets", nil)
	arr := decodeBodyArray(t, rec.Body.Bytes())
	if len(arr) != 1 {
		t.Fatalf("expected 1 basket, got %+v", arr)
	}
	if arr[0]["wallType"] != "precision-machined" {
		t.Fatalf("rejected update overwrote wallType: got %+v", arr[0])
	}
}

// ── Puck screens ────────────────────────────────────────────────────────

func TestPuckScreen_CRUD(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)

	rec := doJSON(t, mux, http.MethodPost, "/api/library/puckscreen", mustMarshal(t, map[string]any{"name": "IMS", "thickness": "thin"}))
	if rec.Code != http.StatusOK {
		t.Fatalf("create status = %d; body=%s", rec.Code, rec.Body.String())
	}
	ps := decodeBody(t, rec.Body.Bytes())
	id := int64(ps["id"].(float64))

	rec = doJSON(t, mux, http.MethodPut, "/api/library/puckscreen/"+itoa(id), mustMarshal(t, map[string]any{"thickness": "bogus"}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid thickness, got %d", rec.Code)
	}

	rec = doJSON(t, mux, http.MethodGet, "/api/library/puckscreens", nil)
	arr := decodeBodyArray(t, rec.Body.Bytes())
	if len(arr) != 1 {
		t.Fatalf("expected 1 puck screen, got %+v", arr)
	}

	rec = doJSON(t, mux, http.MethodDelete, "/api/library/puckscreen/"+itoa(id), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status = %d; body=%s", rec.Code, rec.Body.String())
	}
}

// TestPuckScreen_EnumFieldRejectsNonStringValue guards #901: a thickness
// value that decodes to a non-string JSON value used to silently pass
// validation as Go's zero value "" instead of getting rejected.
func TestPuckScreen_EnumFieldRejectsNonStringValue(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)

	rec := doJSON(t, mux, http.MethodPost, "/api/library/puckscreen", mustMarshal(t, map[string]any{"name": "x", "thickness": 5}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("create with non-string thickness: status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, mux, http.MethodPost, "/api/library/puckscreen", mustMarshal(t, map[string]any{"name": "IMS", "thickness": "thin"}))
	if rec.Code != http.StatusOK {
		t.Fatalf("create status = %d; body=%s", rec.Code, rec.Body.String())
	}
	ps := decodeBody(t, rec.Body.Bytes())
	id := int64(ps["id"].(float64))

	rec = doJSON(t, mux, http.MethodPut, "/api/library/puckscreen/"+itoa(id), mustMarshal(t, map[string]any{"thickness": 5}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("update with non-string thickness: status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}

	// The rejected update above must not have overwritten thickness with "".
	rec = doJSON(t, mux, http.MethodGet, "/api/library/puckscreens", nil)
	arr := decodeBodyArray(t, rec.Body.Bytes())
	if len(arr) != 1 {
		t.Fatalf("expected 1 puck screen, got %+v", arr)
	}
	if arr[0]["thickness"] != "thin" {
		t.Fatalf("rejected update overwrote thickness: got %+v", arr[0])
	}
}

// ── Milks ───────────────────────────────────────────────────────────────

func TestMilk_CRUDAndDeduct(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)

	rec := doJSON(t, mux, http.MethodPost, "/api/library/milk", mustMarshal(t, map[string]any{"name": "Oat", "stockMl": 1000}))
	if rec.Code != http.StatusOK {
		t.Fatalf("create status = %d; body=%s", rec.Code, rec.Body.String())
	}
	milk := decodeBody(t, rec.Body.Bytes())
	id := int64(milk["id"].(float64))
	if milk["emoji"] != "🥛" {
		t.Errorf("emoji default = %v, want 🥛", milk["emoji"])
	}

	rec = doJSON(t, mux, http.MethodGet, "/api/library/milks", nil)
	arr := decodeBodyArray(t, rec.Body.Bytes())
	if len(arr) != 1 || arr[0]["stockMl"] != float64(1000) {
		t.Fatalf("unexpected milk list: %+v", arr)
	}

	rec = doJSON(t, mux, http.MethodPost, "/api/library/milk/"+itoa(id)+"/deduct", mustMarshal(t, map[string]any{"ml": 200}))
	if rec.Code != http.StatusOK {
		t.Fatalf("deduct status = %d; body=%s", rec.Code, rec.Body.String())
	}
	deducted := decodeBody(t, rec.Body.Bytes())
	if deducted["stockMl"] != float64(800) {
		t.Errorf("stockMl after deduct = %v, want 800", deducted["stockMl"])
	}

	rec = doJSON(t, mux, http.MethodPost, "/api/library/milk/"+itoa(id)+"/deduct", mustMarshal(t, map[string]any{"ml": -5}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-positive ml, got %d", rec.Code)
	}

	rec = doJSON(t, mux, http.MethodDelete, "/api/library/milk/"+itoa(id), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status = %d; body=%s", rec.Code, rec.Body.String())
	}
}

// TestMilk_Restock is the #932/#931 regression test: POST .../restock must
// additively top up stockMl (like /deduct in reverse), not overwrite it.
func TestMilk_Restock(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)

	rec := doJSON(t, mux, http.MethodPost, "/api/library/milk", mustMarshal(t, map[string]any{"name": "Oat", "stockMl": 100}))
	if rec.Code != http.StatusOK {
		t.Fatalf("create status = %d; body=%s", rec.Code, rec.Body.String())
	}
	id := int64(decodeBody(t, rec.Body.Bytes())["id"].(float64))

	rec = doJSON(t, mux, http.MethodPost, "/api/library/milk/"+itoa(id)+"/restock", mustMarshal(t, map[string]any{"ml": 200}))
	if rec.Code != http.StatusOK {
		t.Fatalf("restock status = %d; body=%s", rec.Code, rec.Body.String())
	}
	if got := decodeBody(t, rec.Body.Bytes())["stockMl"]; got != float64(300) {
		t.Errorf("stockMl after restock = %v, want 300 (additive, not overwrite)", got)
	}

	// A second restock stacks on top.
	rec = doJSON(t, mux, http.MethodPost, "/api/library/milk/"+itoa(id)+"/restock", mustMarshal(t, map[string]any{"ml": 50}))
	if got := decodeBody(t, rec.Body.Bytes())["stockMl"]; got != float64(350) {
		t.Errorf("stockMl after second restock = %v, want 350", got)
	}

	rec = doJSON(t, mux, http.MethodPost, "/api/library/milk/"+itoa(id)+"/restock", mustMarshal(t, map[string]any{"ml": 0}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-positive ml, got %d", rec.Code)
	}

	rec = doJSON(t, mux, http.MethodPost, "/api/library/milk/999/restock", mustMarshal(t, map[string]any{"ml": 100}))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown milk id, got %d", rec.Code)
	}
}

// ── Recipes ─────────────────────────────────────────────────────────────

func TestRecipe_CRUD(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)

	rec := doJSON(t, mux, http.MethodPost, "/api/library/recipe", mustMarshal(t, map[string]any{
		"name": "V60 default", "brewMethod": "v60", "targetDose_g": 15, "steps": []map[string]any{
			{"text": "Bloom", "duration_s": 30},
			{"text": "", "duration_s": 10}, // dropped: blank text
		},
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("create status = %d; body=%s", rec.Code, rec.Body.String())
	}
	recipe := decodeBody(t, rec.Body.Bytes())
	id := int64(recipe["id"].(float64))
	steps, _ := recipe["steps"].([]any)
	if len(steps) != 1 {
		t.Fatalf("expected 1 step (blank dropped), got %+v", recipe["steps"])
	}
	if recipe["brewMethod"] != "v60" {
		t.Errorf("brewMethod = %v, want v60", recipe["brewMethod"])
	}

	rec = doJSON(t, mux, http.MethodPost, "/api/library/recipe", mustMarshal(t, map[string]any{"name": "x", "brewMethod": "not-a-method"}))
	other := decodeBody(t, rec.Body.Bytes())
	if other["brewMethod"] != "other" {
		t.Errorf("unknown brewMethod should fall back to 'other', got %v", other["brewMethod"])
	}

	rec = doJSON(t, mux, http.MethodPut, "/api/library/recipe/"+itoa(id), mustMarshal(t, map[string]any{"targetDose_g": 0}))
	updated := decodeBody(t, rec.Body.Bytes())
	if updated["targetDose_g"] != nil {
		t.Errorf("targetDose_g after PUT 0 = %v, want nil (parseFloat||null quirk)", updated["targetDose_g"])
	}

	rec = doJSON(t, mux, http.MethodPost, "/api/library/recipe/"+itoa(id)+"/delete", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status = %d; body=%s", rec.Code, rec.Body.String())
	}
}

func TestRecipe_CreateRequiresName(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	rec := doJSON(t, mux, http.MethodPost, "/api/library/recipe", mustMarshal(t, map[string]any{}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

// Values outside the range of their form field are refused on create and
// update, and nothing of them is stored.
func TestLibrary_RefusesValuesOutOfRange(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	create := func(kind string, body map[string]any) (int, string) {
		body["name"] = "BETA"
		rec := doJSON(t, mux, http.MethodPost, "/api/library/"+kind, mustMarshal(t, body))
		if rec.Code != http.StatusOK {
			return rec.Code, ""
		}
		return rec.Code, itoa(int64(decodeBody(t, rec.Body.Bytes())["id"].(float64)))
	}
	future := time.Now().AddDate(1, 0, 0).Format("2006-01-02")
	for _, tc := range []struct {
		kind, key string
		good      any
		bad       []any
	}{
		{"recipe", "targetDose_g", 18, []any{-5, 101}},
		{"recipe", "targetTime_s", 30, []any{-1, 3601}},
		{"recipe", "waterTemp_c", 93, []any{101}},
		{"milk", "stockMl", 1000, []any{-500, 20001}},
		{"grinder", "purchaseDate", "2024-05-01", []any{future, "abc"}},
		{"bean", "roastDate", "2024-05-01", []any{future, "abc"}},
		{"bean", "stock_g", 250, []any{-1, 20001}},
	} {
		code, id := create(tc.kind, map[string]any{tc.key: tc.good})
		if code != http.StatusOK {
			t.Fatalf("%s %s=%v: create status %d", tc.kind, tc.key, tc.good, code)
		}
		for _, bad := range tc.bad {
			if code, _ := create(tc.kind, map[string]any{tc.key: bad}); code != http.StatusBadRequest {
				t.Errorf("create %s %s=%v: status %d, want 400", tc.kind, tc.key, bad, code)
			}
			rec := doJSON(t, mux, http.MethodPut, "/api/library/"+tc.kind+"/"+id, mustMarshal(t, map[string]any{tc.key: bad}))
			if rec.Code != http.StatusBadRequest {
				t.Errorf("update %s %s=%v: status %d, want 400", tc.kind, tc.key, bad, rec.Code)
			}
		}
	}
	_, beanID := create("bean", map[string]any{})
	for _, bad := range []map[string]any{{"roastDate": "abc"}, {"roastDate": future}, {"stock_g": -1}, {"stock_g": 20001}, {"price_eur": 1001}} {
		if rec := doJSON(t, mux, http.MethodPost, "/api/library/bean/"+beanID+"/new-bag", mustMarshal(t, bad)); rec.Code != http.StatusBadRequest {
			t.Errorf("new bag %v: status %d, want 400", bad, rec.Code)
		}
	}
}
