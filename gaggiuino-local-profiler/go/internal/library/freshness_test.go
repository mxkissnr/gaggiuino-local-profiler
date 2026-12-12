package library

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/uiprefs"
)

// #2388: the freshness rule moved from the browser (utils.ts resolveFreshness,
// tests in freshness-roast-level-1977 and freshness-tooltip-windows-1853) and
// the bean comparison's roast age (bean-compare-stats) to the server.

func windowsPref(degas, peakFrom, peakUntil, fading float64) map[string]any {
	return map[string]any{"degasUntil": degas, "peakFrom": peakFrom, "peakUntil": peakUntil, "fadingUntil": fading}
}

func TestFreshnessWindowsFor_UsesStoredSetsElseTheDefaults(t *testing.T) {
	if got := freshnessWindowsFor(nil, ""); got != (FreshnessWindows{DegasUntil: 4, PeakFrom: 7, PeakUntil: 21, FadingUntil: 35}) {
		t.Fatalf("global default = %+v", got)
	}
	if got := freshnessWindowsFor(nil, "light"); got != defaultLevelFreshnessWindows["light"] {
		t.Fatalf("light default = %+v", got)
	}
	prefs := map[string]any{
		"bean_freshness":      windowsPref(2, 5, 14, 28),
		"bean_freshness_dark": windowsPref(3, 6, 12, 20),
	}
	if got := freshnessWindowsFor(prefs, ""); got != (FreshnessWindows{DegasUntil: 2, PeakFrom: 5, PeakUntil: 14, FadingUntil: 28}) {
		t.Fatalf("stored global = %+v", got)
	}
	if got := freshnessWindowsFor(prefs, "dark"); got != (FreshnessWindows{DegasUntil: 3, PeakFrom: 6, PeakUntil: 12, FadingUntil: 20}) {
		t.Fatalf("stored dark = %+v", got)
	}
	if got := freshnessWindowsFor(prefs, "medium"); got != defaultLevelFreshnessWindows["medium"] {
		t.Fatalf("uncustomised medium = %+v", got)
	}
}

func TestFreshnessWindowsFor_RejectsABrokenStoredSetAsAWhole(t *testing.T) {
	for name, raw := range map[string]any{
		"not ascending": windowsPref(5, 5, 14, 28),
		"fraction":      windowsPref(2, 5.5, 14, 28),
		"negative":      windowsPref(-1, 5, 14, 28),
		"too large":     windowsPref(2, 5, 14, 400),
		"partial":       map[string]any{"degasUntil": 2.0, "peakFrom": 5.0},
		"string":        map[string]any{"degasUntil": "2", "peakFrom": 5.0, "peakUntil": 14.0, "fadingUntil": 28.0},
		"not an object": 7.0,
	} {
		if got := freshnessWindowsFor(map[string]any{"bean_freshness": raw}, ""); got != defaultFreshnessWindows {
			t.Errorf("%s: windows = %+v, want the default set", name, got)
		}
	}
}

func TestResolveFreshness_BandsTheAge(t *testing.T) {
	for days, want := range map[int]string{0: "degassing", 3: "degassing", 4: "almost", 6: "almost", 7: "peak", 21: "peak", 22: "fading", 35: "fading", 36: "old"} {
		if got := resolveFreshness(days, Entity{}, nil); got.State != want {
			t.Errorf("day %d: state %q, want %q", days, got.State, want)
		}
	}
}

func TestResolveFreshness_NamesTheSourceOfTheWindow(t *testing.T) {
	global := resolveFreshness(10, Entity{"roastLevel": "burnt"}, nil)
	if global.Source != "global" || global.Level != nil || global.Windows != defaultFreshnessWindows {
		t.Fatalf("unknown level = %+v, want the global set", global)
	}
	light := resolveFreshness(30, Entity{"roastLevel": "light"}, nil)
	if light.Source != "level" || light.Level == nil || *light.Level != "light" || light.State != "peak" {
		t.Fatalf("light = %+v, want the light level window", light)
	}
	if got := resolveFreshness(12, Entity{"roastLevel": "dark"}, nil).State; got != "peak" {
		t.Fatalf("dark day 12 = %q, want peak", got)
	}
	if got := resolveFreshness(12, Entity{"roastLevel": "light"}, nil).State; got != "degassing" {
		t.Fatalf("light day 12 = %q, want degassing", got)
	}
}

func TestResolveFreshness_OverrideReplacesThePeakAndKeepsTheOrder(t *testing.T) {
	got := resolveFreshness(10, Entity{"roastLevel": "dark", "bestFromDays": 8.0, "bestUntilDays": 12.0}, nil)
	want := FreshnessWindows{DegasUntil: 5, PeakFrom: 8, PeakUntil: 12, FadingUntil: 30}
	if got.Source != "custom" || got.Windows != want || got.State != "peak" || got.Level == nil || *got.Level != "dark" {
		t.Fatalf("override = %+v, want custom %+v", got, want)
	}
	early := resolveFreshness(0, Entity{"roastLevel": "dark", "bestFromDays": 1.0, "bestUntilDays": 30.0}, nil)
	if early.Windows != (FreshnessWindows{DegasUntil: 0, PeakFrom: 1, PeakUntil: 30, FadingUntil: 31}) {
		t.Fatalf("early override windows = %+v", early.Windows)
	}
}

func TestResolveFreshness_IgnoresALoneOrInvalidOverride(t *testing.T) {
	for name, bean := range map[string]Entity{
		"lone from":  {"bestFromDays": 4.0},
		"lone until": {"bestUntilDays": 10.0},
		"inverted":   {"bestFromDays": 10.0, "bestUntilDays": 4.0},
		"zero from":  {"bestFromDays": 0.0, "bestUntilDays": 10.0},
		"fraction":   {"bestFromDays": 4.5, "bestUntilDays": 10.0},
		"too large":  {"bestFromDays": 4.0, "bestUntilDays": 400.0},
	} {
		if got := resolveFreshness(10, bean, nil); got.Source != "global" || got.Windows != defaultFreshnessWindows {
			t.Errorf("%s: %+v, want the global set", name, got)
		}
	}
}

func TestDecorateBeans_ServesTheCurrentBagFreshness(t *testing.T) {
	now := time.Date(2026, 7, 20, 18, 0, 0, 0, time.Local)
	bean := Entity{
		"id": 1.0, "name": "Alpha", "roastDate": "2026-01-01",
		"bags": []any{Entity{"id": 1.0, "stock_g": 250.0, "roastDate": "2026-07-10"}},
	}
	bare := Entity{"id": 2.0, "name": "Beta"}
	got := DecorateBeans([]Entity{bean, bare}, nil, nil, now)
	f, ok := got[0]["freshness"].(*Freshness)
	if !ok {
		t.Fatalf("freshness = %#v, want a served value", got[0]["freshness"])
	}
	want := Freshness{AgeDays: 10, State: "peak", Windows: defaultFreshnessWindows, Source: "global"}
	if !reflect.DeepEqual(*f, want) {
		t.Fatalf("freshness = %+v, want %+v", *f, want)
	}
	if _, has := got[1]["freshness"]; has {
		t.Fatalf("a bean without a roast date got a freshness: %#v", got[1]["freshness"])
	}
	if _, has := bean["freshness"]; has {
		t.Fatal("decorating changed the stored bean")
	}
}

func TestDecorateBeans_ServesTheFrozenPortionAge(t *testing.T) {
	now := time.Date(2026, 7, 20, 18, 0, 0, 0, time.Local)
	portion := Entity{"id": 7.0, "frozenAt": float64(time.Date(2026, 6, 30, 12, 0, 0, 0, time.Local).UnixMilli()), "portionCount": 4.0, "portionWeight_g": 18.0}
	bean := Entity{
		"id": 1.0, "name": "Alpha",
		"bags": []any{Entity{"id": 1.0, "stock_g": 250.0, "roastDate": "2026-06-25", "frozenPortions": []any{portion}}},
	}
	got := DecorateBeans([]Entity{bean}, nil, nil, now)
	bags, _ := got[0]["bags"].([]any)
	bag, _ := bags[0].(Entity)
	portions, _ := bag["frozenPortions"].([]any)
	served, _ := portions[0].(Entity)
	// Five days old at the freeze, then 20 frozen days count as one.
	if served["ageDays"] != 6 || served["freshness"] != "almost" {
		t.Fatalf("portion = %#v, want ageDays 6 and freshness almost", served)
	}
	// The bag's own badge keeps the plain calendar age: freezing a portion never
	// discounts it (#477).
	if f, _ := got[0]["freshness"].(*Freshness); f == nil || f.AgeDays != 25 {
		t.Fatalf("bag freshness = %+v, want the calendar age 25", f)
	}
	if _, has := portion["ageDays"]; has {
		t.Fatal("decorating changed the stored portion")
	}
}

func TestFreshnessRoute_JudgesABeanALevelOrTheGlobalSet(t *testing.T) {
	h, repo, _ := newTestHandlers(t)
	h.SetFreshnessPrefs(func() (map[string]any, error) {
		return map[string]any{"bean_freshness_dark": windowsPref(3, 6, 12, 20)}, nil
	})
	bean := Entity{"id": 1.0, "name": "Kenya", "roastLevel": "light", "bestFromDays": 8.0, "bestUntilDays": 10.0}
	if err := repo.SaveLibrary(lib(nil, bean)); err != nil {
		t.Fatalf("SaveLibrary: %v", err)
	}
	mux := newMux(h)
	get := func(target string) (int, FreshnessJudgement) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		var j FreshnessJudgement
		if rec.Code == http.StatusOK {
			if err := json.Unmarshal(rec.Body.Bytes(), &j); err != nil {
				t.Fatalf("%s: decoding %q: %v", target, rec.Body.String(), err)
			}
		}
		return rec.Code, j
	}

	code, j := get("/api/library/freshness?bean=1&days=9")
	if code != http.StatusOK || j.Source != "custom" || j.State == nil || *j.State != "peak" ||
		j.Windows != (FreshnessWindows{DegasUntil: 7, PeakFrom: 8, PeakUntil: 10, FadingUntil: 70}) ||
		j.Defaults != defaultLevelFreshnessWindows["light"] || j.Level == nil || *j.Level != "light" {
		t.Fatalf("bean 1 day 9 = %d %+v, want the custom window 7/8/10/70 and peak", code, j)
	}
	code, j = get("/api/library/freshness?level=dark&days=13")
	if code != http.StatusOK || j.Source != "level" || j.State == nil || *j.State != "fading" ||
		j.Windows != (FreshnessWindows{DegasUntil: 3, PeakFrom: 6, PeakUntil: 12, FadingUntil: 20}) ||
		j.Defaults != defaultLevelFreshnessWindows["dark"] {
		t.Fatalf("dark day 13 = %d %+v, want the stored dark window and fading", code, j)
	}
	code, j = get("/api/library/freshness?bean=99")
	if code != http.StatusOK || j.Source != "global" || j.State != nil || j.Level != nil ||
		j.Windows != defaultFreshnessWindows || j.Defaults != defaultFreshnessWindows {
		t.Fatalf("unknown bean = %d %+v, want the global set without a band", code, j)
	}
	for _, target := range []string{
		"/api/library/freshness?days=-1",
		"/api/library/freshness?days=x",
		"/api/library/freshness?days=731",
		"/api/library/freshness?bean=0",
		"/api/library/freshness?level=burnt",
	} {
		if code, _ := get(target); code != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400", target, code)
		}
	}
}

func TestCheckWindows_NamesTheFirstBrokenField(t *testing.T) {
	for name, tc := range map[string]struct {
		raw  any
		code string
	}{
		"valid":                     {windowsPref(4, 7, 21, 35), ""},
		"equal peak bounds (#2417)": {windowsPref(5, 30, 30, 40), "peak_until_order"},
		"peak from not after degas": {windowsPref(5, 5, 14, 28), "peak_from_order"},
		"fading not after peak":     {windowsPref(2, 5, 14, 14), "fading_until_order"},
		"zero degas":                {windowsPref(0, 5, 14, 28), "degas_until_range"},
		"fraction":                  {windowsPref(2, 5.5, 14, 28), "peak_from_range"},
		"too large":                 {windowsPref(2, 5, 14, 400), "fading_until_range"},
		"missing":                   {map[string]any{"degasUntil": 2.0, "peakFrom": 5.0}, "peak_until_range"},
		"string":                    {map[string]any{"degasUntil": "2", "peakFrom": 5.0, "peakUntil": 14.0, "fadingUntil": 28.0}, "degas_until_range"},
		"not an object":             {7.0, "degas_until_range"},
	} {
		w, code := checkWindows(tc.raw)
		if code != tc.code {
			t.Errorf("%s: code %q, want %q", name, code, tc.code)
		}
		if _, ok := validWindows(tc.raw); ok != (tc.code == "") {
			t.Errorf("%s: validWindows ok = %v, want %v", name, ok, tc.code == "")
		}
		if tc.code == "" && w != (FreshnessWindows{DegasUntil: 4, PeakFrom: 7, PeakUntil: 21, FadingUntil: 35}) {
			t.Errorf("%s: windows = %+v", name, w)
		}
	}
}

// #2427: the Settings reset deletes the stored set instead of saving the
// built-in numbers, so a later change of the defaults reaches this user.
func TestFreshnessResetRoute_RemovesTheStoredSet(t *testing.T) {
	h, _, sqlDB := newTestHandlers(t)
	prefsRepo := uiprefs.NewRepository(sqlDB)
	prefs := uiprefs.NewHandlers(prefsRepo)
	h.SetFreshnessPrefs(prefsRepo.Get)
	h.SetFreshnessSave(prefs.SetPref)
	if err := prefs.SetPref("theme", "dark"); err != nil {
		t.Fatalf("seeding a pref: %v", err)
	}
	mux := newMux(h)
	put := func(body string) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/library/freshness", strings.NewReader(body)))
		if rec.Code != http.StatusOK {
			t.Fatalf("save %s = %d %s", body, rec.Code, rec.Body.String())
		}
	}
	stored := func() map[string]any {
		p, err := prefsRepo.Get()
		if err != nil {
			t.Fatalf("reading prefs: %v", err)
		}
		return p
	}
	reset := func(target string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, target, nil))
		return rec
	}
	judge := func(rec *httptest.ResponseRecorder) FreshnessJudgement {
		var j FreshnessJudgement
		if err := json.Unmarshal(rec.Body.Bytes(), &j); err != nil {
			t.Fatalf("decoding %q: %v", rec.Body.String(), err)
		}
		return j
	}

	if p := stored(); p["theme"] != "dark" || len(p) != 1 {
		t.Fatalf("the reset setup seeded %v, want only the theme", p)
	}
	put(`{"level":"medium","degasUntil":6,"peakFrom":10,"peakUntil":24,"fadingUntil":40}`)
	put(`{"degasUntil":3,"peakFrom":6,"peakUntil":18,"fadingUntil":30}`)
	if got := freshnessWindowsFor(stored(), "medium"); got != (FreshnessWindows{DegasUntil: 6, PeakFrom: 10, PeakUntil: 24, FadingUntil: 40}) {
		t.Fatalf("stored medium set = %+v", got)
	}

	rec := reset("/api/library/freshness?level=medium")
	if rec.Code != http.StatusOK {
		t.Fatalf("level reset = %d %s", rec.Code, rec.Body.String())
	}
	j := judge(rec)
	want := defaultLevelFreshnessWindows["medium"]
	if j.Windows != want || j.Defaults != want || j.Source != "level" || j.Level == nil || *j.Level != "medium" || j.State != nil {
		t.Fatalf("level reset answered %+v, want the medium built-in set", j)
	}
	p := stored()
	if _, ok := p["bean_freshness_medium"]; ok {
		t.Fatalf("a level reset kept the stored set: %v", p)
	}
	if _, ok := p["bean_freshness"]; !ok || p["theme"] != "dark" {
		t.Fatalf("a level reset dropped another pref: %v", p)
	}

	rec = reset("/api/library/freshness")
	if rec.Code != http.StatusOK {
		t.Fatalf("global reset = %d %s", rec.Code, rec.Body.String())
	}
	j = judge(rec)
	if j.Windows != defaultFreshnessWindows || j.Defaults != defaultFreshnessWindows || j.Source != "global" || j.Level != nil {
		t.Fatalf("global reset answered %+v, want the built-in global set", j)
	}
	if p := stored(); len(p) != 1 || p["theme"] != "dark" {
		t.Fatalf("a global reset kept another pref: %v", p)
	}

	if rec := reset("/api/library/freshness?level=burnt"); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid level reset = %d, want 400", rec.Code)
	}
	rec = reset("/api/library/freshness?level=medium")
	if rec.Code != http.StatusOK {
		t.Fatalf("second level reset = %d %s, want 200", rec.Code, rec.Body.String())
	}
	if again := judge(rec); again.Windows != want || again.Defaults != want || again.Source != "level" {
		t.Fatalf("second level reset answered %+v, want the medium built-in set", again)
	}

	bare, _, _ := newTestHandlers(t)
	rec = httptest.NewRecorder()
	newMux(bare).ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/library/freshness", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("reset without a ui prefs store = %d, want 500", rec.Code)
	}
}

func TestFreshnessSaveRoute_StoresACheckedSetOrNamesTheField(t *testing.T) {
	h, _, sqlDB := newTestHandlers(t)
	prefsRepo := uiprefs.NewRepository(sqlDB)
	prefs := uiprefs.NewHandlers(prefsRepo)
	h.SetFreshnessPrefs(prefsRepo.Get)
	h.SetFreshnessSave(prefs.SetPref)
	if err := prefs.SetPref("theme", "dark"); err != nil {
		t.Fatalf("seeding a pref: %v", err)
	}
	mux := newMux(h)
	put := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/library/freshness", strings.NewReader(body)))
		return rec
	}
	stored := func() map[string]any {
		p, err := prefsRepo.Get()
		if err != nil {
			t.Fatalf("reading prefs: %v", err)
		}
		return p
	}

	rec := put(`{"level":"medium-light","degasUntil":9,"peakFrom":15,"peakUntil":30,"fadingUntil":50}`)
	var j FreshnessJudgement
	if rec.Code != http.StatusOK {
		t.Fatalf("level save = %d %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &j); err != nil {
		t.Fatalf("decoding %q: %v", rec.Body.String(), err)
	}
	want := FreshnessWindows{DegasUntil: 9, PeakFrom: 15, PeakUntil: 30, FadingUntil: 50}
	if j.Windows != want || j.Source != "level" || j.Level == nil || *j.Level != "medium-light" ||
		j.Defaults != defaultLevelFreshnessWindows["medium-light"] || j.State != nil {
		t.Fatalf("level save answered %+v, want the saved medium-light set", j)
	}
	if got := freshnessWindowsFor(stored(), "medium-light"); got != want {
		t.Fatalf("stored medium-light set = %+v, want %+v", got, want)
	}

	if rec := put(`{"degasUntil":2,"peakFrom":5,"peakUntil":14,"fadingUntil":28}`); rec.Code != http.StatusOK {
		t.Fatalf("global save = %d %s", rec.Code, rec.Body.String())
	}
	p := stored()
	if got := freshnessWindowsFor(p, ""); got != (FreshnessWindows{DegasUntil: 2, PeakFrom: 5, PeakUntil: 14, FadingUntil: 28}) {
		t.Fatalf("stored global set = %+v", got)
	}
	if p["theme"] != "dark" || freshnessWindowsFor(p, "medium-light") != want {
		t.Fatalf("a save dropped another pref: %v", p)
	}

	for body, code := range map[string]string{
		`{"degasUntil":4,"peakFrom":30,"peakUntil":30,"fadingUntil":40}`:   "peak_until_order",
		`{"degasUntil":0,"peakFrom":7,"peakUntil":21,"fadingUntil":35}`:    "degas_until_range",
		`{"degasUntil":4,"peakFrom":null,"peakUntil":21,"fadingUntil":35}`: "peak_from_range",
		`{"level":"dark","degasUntil":4,"peakFrom":7,"peakUntil":21}`:      "fading_until_range",
	} {
		rec := put(body)
		var got struct{ Error, Code string }
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		if rec.Code != http.StatusBadRequest || got.Code != code {
			t.Errorf("%s = %d %s, want 400 with code %s", body, rec.Code, rec.Body.String(), code)
		}
	}
	for _, body := range []string{
		`{"level":"burnt","degasUntil":4,"peakFrom":7,"peakUntil":21,"fadingUntil":35}`,
		`{"level":5,"degasUntil":4,"peakFrom":7,"peakUntil":21,"fadingUntil":35}`,
		`not json`,
	} {
		if rec := put(body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400", body, rec.Code)
		}
	}
	if got := freshnessWindowsFor(stored(), ""); got != (FreshnessWindows{DegasUntil: 2, PeakFrom: 5, PeakUntil: 14, FadingUntil: 28}) {
		t.Fatalf("a rejected save changed the stored global set: %+v", got)
	}
	if _, ok := stored()["bean_freshness_dark"]; ok {
		t.Fatal("a rejected level save stored a set")
	}

	bare, _, _ := newTestHandlers(t)
	rec = httptest.NewRecorder()
	newMux(bare).ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/library/freshness",
		strings.NewReader(`{"degasUntil":4,"peakFrom":7,"peakUntil":21,"fadingUntil":35}`)))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("save without a ui prefs store = %d, want 500", rec.Code)
	}
}

func TestFreshnessDayIntegerBounds(t *testing.T) {
	cases := []struct {
		name string
		in   any
		day  int
		ok   bool
	}{
		{"negative int64", int64(-1), 0, false},
		{"zero int64", int64(0), 0, true},
		{"last int64 day", int64(maxFreshnessDay), maxFreshnessDay, true},
		{"one past int64", int64(maxFreshnessDay + 1), 0, false},
		{"huge int64", int64(1 << 40), 0, false},
		{"int past the bound", int(maxFreshnessDay + 1), 0, false},
		{"fractional float", float64(12.5), 0, false},
		{"whole float", float64(30), 30, true},
		{"string", "7", 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			day, ok := freshnessDay(tc.in)
			if day != tc.day || ok != tc.ok {
				t.Fatalf("freshnessDay(%#v) = %d, %v, want %d, %v", tc.in, day, ok, tc.day, tc.ok)
			}
		})
	}
}
