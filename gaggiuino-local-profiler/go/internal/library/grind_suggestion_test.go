package library

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// Ported from the frontend's best-combo tests (#2329).

func gs(ts int64, coffee, grinder, setting string, score int) grindShot {
	sc := score
	return grindShot{ts: ts, ann: shots.ReadAnnotation(map[string]any{"coffee": coffee, "grinder": grinder, "grindSetting": setting}), score: &sc}
}

func TestBestGrindCombos_NeedThreeScoredShots(t *testing.T) {
	two := []grindShot{gs(2, "A", "Niche", "18", 90), gs(1, "A", "Niche", "18", 80)}
	if got := bestGrindCombos(two, nil); len(got) != 0 {
		t.Fatalf("two shots must not make a combo: %+v", got)
	}
	unscored := append(two, grindShot{ts: 0, ann: shots.ReadAnnotation(map[string]any{"grinder": "Niche", "grindSetting": "18"})})
	if got := bestGrindCombos(unscored, nil); len(got) != 0 {
		t.Fatalf("an unscored shot does not count: %+v", got)
	}
}

func TestBestGrindCombos_RanksByAverageAndBucketsToHalf(t *testing.T) {
	shots := []grindShot{
		gs(9, "A", "Niche", "18", 70), gs(8, "A", "Niche", "18.2", 72), gs(7, "A", "Niche", "17.9", 74),
		gs(6, "A", "niche ", "20", 90), gs(5, "A", "Niche", "20", 85), gs(4, "A", "Niche", "20.1", 81),
		gs(3, "A", "Lagom", "5", 99), gs(2, "A", "Lagom", "5", 99),
	}
	got := bestGrindCombos(shots, nil)
	if len(got) != 2 {
		t.Fatalf("want two combos, got %+v", got)
	}
	if got[0] != (GrindCombo{Grinder: "niche", GrindSetting: "20", AvgScore: 85, ShotCount: 3}) {
		t.Fatalf("best combo: %+v", got[0])
	}
	if got[1] != (GrindCombo{Grinder: "Niche", GrindSetting: "18", AvgScore: 72, ShotCount: 3}) {
		t.Fatalf("second combo: %+v", got[1])
	}
}

func TestBestGrindCombos_OnScaleAndZeroPoint(t *testing.T) {
	grinders := []Entity{{
		"name":  "K6",
		"scale": map[string]any{"type": "stepped", "min": 0.0, "max": 60.0, "step": 1.0},
		// Zero point 40 until t=1000 s, then 42: a 20 pulled before reads 22 today.
		"zeroPointHistory": []any{
			map[string]any{"zeroPoint": 40.0, "since": 0.0},
			map[string]any{"zeroPoint": 42.0, "since": 1_000_000.0},
		},
	}}
	shots := []grindShot{
		gs(2000, "A", "K6", "22", 80), gs(1500, "A", "K6", "22", 90),
		gs(500, "A", "K6", "20", 100),
		gs(400, "A", "K6", "99", 100), gs(300, "A", "K6", "99", 100), gs(200, "A", "K6", "99", 100),
	}
	got := bestGrindCombos(shots, grinders)
	if len(got) != 1 || got[0] != (GrindCombo{Grinder: "K6", GrindSetting: "22", AvgScore: 90, ShotCount: 3}) {
		t.Fatalf("got %+v", got)
	}
}

// scorableShotData is shot data CalcShotScore scores 100: 30 s, 8 bar, 90 C,
// 45 g out on an 18 g dose.
func scorableShotData() string {
	bar := make([]any, 20)
	for i := range bar {
		bar[i] = 80.0
	}
	temp := make([]any, 10)
	for i := range temp {
		temp[i] = 900.0
	}
	time := make([]any, 20)
	for i := range time {
		time[i] = float64(i) * 10
	}
	weight := []any{0.0, 450.0} // 0 to 45 g
	data, _ := json.Marshal(map[string]any{"datapoints": map[string]any{
		"pressure": bar, "temperature": temp, "timeInShot": time, "weight": weight,
	}})
	return string(data)
}

// beanShotsRepo seeds three scored shots on grinder Niche at 18 for the
// library bean 7 and returns the shot repository (#2382).
func beanShotsRepo(t *testing.T) *shots.Repository {
	t.Helper()
	h, _, sqlDB := newTestHandlers(t)
	for i := int64(1); i <= 3; i++ {
		if _, err := sqlDB.Exec(`INSERT INTO shots (id, timestamp, duration, profile_name, data, machine_id) VALUES (?, ?, 300, 'P', ?, 1)`, i, 1000+i*1000, scorableShotData()); err != nil {
			t.Fatal(err)
		}
		if _, err := sqlDB.Exec(`INSERT INTO annotations (shot_id, data) VALUES (?, ?)`, i,
			`{"coffee":"Bean A","beanId":7,"grinder":"Niche","grindSetting":"18","dose":18}`); err != nil {
			t.Fatal(err)
		}
	}
	return h.shotsRepo
}

// The comparison's combos are the suggestion's combos: one implementation
// feeds both (#2382).
func TestBestGrindCombosEqualsSuggestionCombos(t *testing.T) {
	shotsRepo := beanShotsRepo(t)
	l := lib(nil, Entity{"id": float64(7), "name": "Bean A"})
	suggestion, err := ComputeGrindSuggestion(l, shotsRepo, 7, "Bean A", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(suggestion.Combos) == 0 {
		t.Fatalf("the seeded shots must make a combo: %+v", suggestion)
	}
	combos, err := BestGrindCombos(l, shotsRepo, 7, "Bean A")
	if err != nil {
		t.Fatal(err)
	}
	if len(combos) != len(suggestion.Combos) {
		t.Fatalf("combos = %+v, want the suggestion's %+v", combos, suggestion.Combos)
	}
	for i := range combos {
		if combos[i] != suggestion.Combos[i] {
			t.Fatalf("combo %d = %+v, want %+v", i, combos[i], suggestion.Combos[i])
		}
	}
	if empty, err := BestGrindCombos(l, shotsRepo, 7, " "); err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("an empty name gives an empty non-nil list: %v %v", empty, err)
	}
}

func TestBeanQuery_IdFirstThenName(t *testing.T) {
	q := beanQuery{id: 7, hasID: true, name: "Bean A"}
	if !q.matches(shots.ReadAnnotation(map[string]any{"beanId": 7.0, "coffee": "Other"})) {
		t.Fatal("same id must match")
	}
	if q.matches(shots.ReadAnnotation(map[string]any{"beanId": 8.0, "coffee": "Bean A"})) {
		t.Fatal("another bean id must not be rescued by the name")
	}
	if !q.matches(shots.ReadAnnotation(map[string]any{"coffee": " bean a "})) {
		t.Fatal("a shot without bean id matches by name")
	}
	if (beanQuery{name: ""}).matches(shots.ReadAnnotation(map[string]any{"coffee": ""})) {
		t.Fatal("an empty name matches nothing")
	}
}

func TestGrindSuggestionRoute(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/library/grind-suggestion?beanId=7&bean=Bean%20A", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := decodeBody(t, rec.Body.Bytes())
	if combos, ok := body["combos"].([]any); !ok || len(combos) != 0 {
		t.Fatalf("an empty history serves an empty list: %v", body)
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/library/grind-suggestion?beanId=x", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad bean id: status %d", rec.Code)
	}
}

// Ported from the frontend's prefill and start-grind tests (#2329).

func lib(grinders []Entity, beans ...Entity) Library {
	return Library{Grinders: grinders, Beans: beans}
}

func at(ts int64, grinder, setting string, dose float64) grindShot {
	return grindShot{ts: ts, ann: shots.ReadAnnotation(map[string]any{"coffee": "Bean A", "grinder": grinder, "grindSetting": setting, "dose": dose})}
}

func TestSuggestPrefill_BestComboThenKnownThenLastShot(t *testing.T) {
	q := beanQuery{id: 7, hasID: true, name: "Bean A"}
	bean := Entity{"id": 7.0, "name": "Bean A", "knownGrindSettings": []any{map[string]any{"grinder": "Lagom", "grindSetting": "9"}}}
	beanShots := []grindShot{at(3, "Niche", "17", 18.5), at(2, "Niche", "18", 18)}
	combos := []GrindCombo{{Grinder: "Niche", GrindSetting: "18", AvgScore: 85, ShotCount: 3}}
	if got := suggestPrefill(lib(nil, bean), q, beanShots, combos, false); got != (GrindPrefill{Grinder: "Niche", GrindSetting: "18", Dose: "18.5"}) {
		t.Fatalf("best combo: %+v", got)
	}
	if got := suggestPrefill(lib(nil, bean), q, beanShots, nil, false); got != (GrindPrefill{Grinder: "Lagom", GrindSetting: "9", Dose: "18.5"}) {
		t.Fatalf("known setting: %+v", got)
	}
	if got := suggestPrefill(lib(nil), q, beanShots, nil, false); got != (GrindPrefill{Grinder: "Niche", GrindSetting: "17", Dose: "18.5"}) {
		t.Fatalf("last shot: %+v", got)
	}
	if got := suggestPrefill(lib(nil, bean), q, beanShots, combos, true); got != (GrindPrefill{Grinder: "Niche", GrindSetting: "17", Dose: "18.5"}) {
		t.Fatalf("recent first: %+v", got)
	}
}

func TestSuggestPrefill_DefaultGrinderOnlyUsesItsOwnSettings(t *testing.T) {
	grinders := []Entity{{"name": "Niche", "isDefault": false}, {"name": "New Grinder", "isDefault": true}}
	q := beanQuery{id: 7, hasID: true, name: "Bean A"}
	bean := Entity{"id": 7.0, "name": "Bean A", "knownGrindSettings": []any{
		map[string]any{"grinder": "Niche", "grindSetting": "18"},
		map[string]any{"grinder": "New Grinder", "grindSetting": "24"},
	}}
	beanShots := []grindShot{at(3, "Niche", "17", 18)}
	combos := []GrindCombo{{Grinder: "Niche", GrindSetting: "18", AvgScore: 90, ShotCount: 3}}
	if got := suggestPrefill(lib(grinders, bean), q, beanShots, combos, false); got != (GrindPrefill{Grinder: "New Grinder", GrindSetting: "24", Dose: "18"}) {
		t.Fatalf("got %+v", got)
	}
	if got := suggestPrefill(lib(grinders), q, beanShots, combos, true); got != (GrindPrefill{Grinder: "New Grinder", GrindSetting: "", Dose: "18"}) {
		t.Fatalf("another grinder's setting must not leak: %+v", got)
	}
}

func TestSuggestPrefill_ScaledGrinderGetsAValidSetting(t *testing.T) {
	grinders := []Entity{{"name": "K6", "scale": map[string]any{"type": "stepped", "min": 0.0, "max": 60.0, "step": 1.0}}}
	q := beanQuery{name: "Bean A"}
	if got := suggestPrefill(lib(grinders), q, []grindShot{at(1, "K6", "33.4", 18)}, nil, false); got.GrindSetting != "33" {
		t.Fatalf("snapped: %+v", got)
	}
	if got := suggestPrefill(lib(grinders), q, []grindShot{at(1, "K6", "99", 18)}, nil, false); got.GrindSetting != "" {
		t.Fatalf("off the scale stays empty: %+v", got)
	}
}

func TestDialinStartGrind_DefaultGrinderUsesThePrefill(t *testing.T) {
	grinders := []Entity{{"name": "New Grinder", "isDefault": true}}
	s := GrindSuggestion{Prefill: GrindPrefill{Grinder: "New Grinder", GrindSetting: "24"}}
	got, err := dialinStartGrind(lib(grinders), nil, beanQuery{name: "Bean A"}, s, "New Grinder")
	if err != nil || got == nil || *got != "24" {
		t.Fatalf("got %v %v", got, err)
	}
}

// #2411: with a default grinder a session on another grinder takes the bean's
// known setting there, never the best combo of another grinder.
func TestDialinStartGrind_DefaultGrinderLeavesOtherGrindersCombosOut(t *testing.T) {
	grinders := []Entity{{"name": "Niche", "isDefault": true}, {"name": "Lagom"}}
	bean := Entity{"id": 7.0, "name": "Bean A", "knownGrindSettings": []any{map[string]any{"grinder": "Lagom", "grindSetting": "9"}}}
	q := beanQuery{id: 7, hasID: true, name: "Bean A"}
	s := GrindSuggestion{Combos: []GrindCombo{{Grinder: "Niche", GrindSetting: "18", AvgScore: 90, ShotCount: 3}}}
	if got, _ := dialinStartGrind(lib(grinders, bean), nil, q, s, "Lagom"); got == nil || *got != "9" {
		t.Fatalf("start grind = %v, want the known 9 on Lagom", got)
	}
}

func TestDialinStartGrind_ComboForGrinderThenKnown(t *testing.T) {
	bean := Entity{"id": 7.0, "name": "Bean A", "knownGrindSettings": []any{map[string]any{"grinder": "Lagom", "grindSetting": "9.5"}}}
	q := beanQuery{id: 7, hasID: true, name: "Bean A"}
	s := GrindSuggestion{Combos: []GrindCombo{
		{Grinder: "Niche", GrindSetting: "18", AvgScore: 90, ShotCount: 3},
		{Grinder: "Lagom", GrindSetting: "10", AvgScore: 80, ShotCount: 3},
	}}
	if got, _ := dialinStartGrind(lib(nil, bean), nil, q, s, "lagom"); got == nil || *got != "10" {
		t.Fatalf("combo on the session grinder: %v", got)
	}
	if got, _ := dialinStartGrind(lib(nil, bean), nil, q, s, ""); got == nil || *got != "18" {
		t.Fatalf("best combo at all: %v", got)
	}
	// A chosen grinder without history never gets another grinder's number.
	_, _, sqlDB := newTestHandlers(t)
	if got, err := dialinStartGrind(lib(nil, bean), shots.NewRepository(sqlDB), q, s, "Comandante"); err != nil || got != nil {
		t.Fatalf("grinder without history: %v %v, want none", got, err)
	}
	if got, _ := dialinStartGrind(lib(nil, bean), nil, q, GrindSuggestion{}, "Lagom"); got == nil || *got != "9.5" {
		t.Fatalf("known setting: %v", got)
	}
}

// k6Shot is one seeded shot: its timestamp in seconds and its annotation JSON.
type k6Shot struct {
	ts  int64
	ann string
}

// startGrindOnK6 seeds library grinder K6 (stepped 0-60, zero point 40, then
// 42 from t=1000 s) and one shot per annotation, then returns the startGrind of
// GET /api/library/grind-suggestion?grinder=K6.
func startGrindOnK6(t *testing.T, rows []k6Shot) any {
	t.Helper()
	h, repo, sqlDB := newTestHandlers(t)
	k6 := Entity{
		"id":    int64(5),
		"name":  "K6",
		"scale": map[string]any{"type": "stepped", "min": 0.0, "max": 60.0, "step": 1.0},
		// Zero point 40 until t=1000 s, then 42: a 20 pulled before reads 22 today.
		"zeroPointHistory": []any{
			map[string]any{"zeroPoint": 40.0, "since": 0.0},
			map[string]any{"zeroPoint": 42.0, "since": 1_000_000.0},
		},
	}
	if err := repo.SaveLibrary(lib([]Entity{k6})); err != nil {
		t.Fatal(err)
	}
	for i, row := range rows {
		id := int64(i + 1)
		if _, err := sqlDB.Exec(`INSERT INTO shots (id, timestamp, duration, profile_name, data, machine_id) VALUES (?, ?, 300, 'P', '{}', 1)`, id, row.ts); err != nil {
			t.Fatal(err)
		}
		if _, err := sqlDB.Exec(`INSERT INTO annotations (shot_id, data) VALUES (?, ?)`, id, row.ann); err != nil {
			t.Fatal(err)
		}
	}
	rec := httptest.NewRecorder()
	newMux(h).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/library/grind-suggestion?grinder=K6", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	return decodeBody(t, rec.Body.Bytes())["startGrind"]
}

// The newest shot on K6 has no grind setting and the one before it has a
// setting the stepped scale cannot read; the oldest shot still gives the start
// grind, moved from zero point 40 to today's 42 (#2387).
func TestDialinStartGrind_SkipsNewerShotsWithoutAReadableSetting(t *testing.T) {
	got := startGrindOnK6(t, []k6Shot{
		// Older shot, linked by id under an old name, pulled at 20 on zero point 40.
		{500, `{"coffee":"A","grinder":"K6 old","grinderId":5,"grindSetting":"20"}`},
		{1500, `{"coffee":"B","grinder":"K6","grindSetting":"fine"}`},
		{2000, `{"coffee":"B","grinder":"k6"}`},
	})
	if got != "22" {
		t.Fatalf("startGrind = %v, want the older shot's 20 moved to today's zero point (22)", got)
	}
}

// With no shot on the grinder carrying a readable setting the wizard still
// has no start grind, exactly as before (#2387).
func TestDialinStartGrind_NoReadableSettingOnTheGrinderGivesNone(t *testing.T) {
	got := startGrindOnK6(t, []k6Shot{
		{1500, `{"coffee":"B","grinder":"K6","grindSetting":"fine"}`},
		{2000, `{"coffee":"B","grinder":"K6","grindSetting":""}`},
	})
	if got != nil {
		t.Fatalf("startGrind = %v, want none", got)
	}
}

func TestGrindSuggestionRoute_StartGrindFromTheGrindersLastShot(t *testing.T) {
	h, _, sqlDB := newTestHandlers(t)
	for _, row := range []struct {
		id, ts  int64
		machine int
		ann     string
	}{
		{1, 1000, 1, `{"coffee":"Other","grinder":"Niche","grindSetting":"16"}`},
		{2, 2000, 2, `{"coffee":"Else","grinder":"niche","grindSetting":"18"}`},
		{3, 3000, 1, `{"coffee":"Else","grinder":"Lagom","grindSetting":"5"}`},
	} {
		if _, err := sqlDB.Exec(`INSERT INTO shots (id, timestamp, duration, profile_name, data, machine_id) VALUES (?, ?, 300, 'P', '{}', ?)`, row.id, row.ts, row.machine); err != nil {
			t.Fatal(err)
		}
		if _, err := sqlDB.Exec(`INSERT INTO annotations (shot_id, data) VALUES (?, ?)`, row.id, row.ann); err != nil {
			t.Fatal(err)
		}
	}
	rec := httptest.NewRecorder()
	newMux(h).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/library/grind-suggestion?grinder=Niche", nil))
	body := decodeBody(t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || body["startGrind"] != "18" {
		t.Fatalf("status %d, body %v", rec.Code, body)
	}
}

func TestBestGrindCombos_GroupsByGrinderIDAndShowsTheCurrentName(t *testing.T) {
	grinders := []Entity{{"id": float64(5), "name": "Niche Zero"}, {"id": float64(6), "name": "Niche zero"}}
	score := 80
	var beanShots []grindShot
	for i := int64(1); i <= 4; i++ {
		beanShots = append(beanShots,
			grindShot{ts: i, score: &score, ann: shots.ReadAnnotation(map[string]any{"coffee": "Bean A", "grinder": "Niche", "grinderId": float64(5), "grindSetting": "12"})},
			grindShot{ts: i, score: &score, ann: shots.ReadAnnotation(map[string]any{"coffee": "Bean A", "grinder": "Niche zero", "grinderId": float64(6), "grindSetting": "12"})})
	}
	combos := bestGrindCombos(beanShots, grinders)
	if len(combos) != 2 {
		t.Fatalf("combos = %+v, want one per grinder id", combos)
	}
	counts := map[string]int{}
	for _, c := range combos {
		counts[c.Grinder] = c.ShotCount
	}
	if counts["Niche Zero"] != 4 || counts["Niche zero"] != 4 {
		t.Fatalf("combos = %+v, want 4 shots each under the current names", combos)
	}
}

// An entry that stores a grinder id matches only that grinder (even under a
// stale name); an entry without one matches by trimmed name ignoring case.
func TestKnownSetting_ByIDThenByName(t *testing.T) {
	niche := Entity{"id": int64(5), "name": "Niche"}
	lagom := Entity{"id": int64(6), "name": "Lagom"}
	bean := Entity{"id": 7.0, "name": "Bean A", "knownGrindSettings": []any{
		map[string]any{"grinder": "Lagom", "grinderId": 9.0, "grindSetting": "1"},
		map[string]any{"grinder": "Old name", "grinderId": 5.0, "grindSetting": "12"},
		map[string]any{"grinder": "lagom ", "grindSetting": "4"},
		map[string]any{"grinder": "Hand", "grindSetting": "3"},
	}}
	if g, id, v, ok := knownSetting(nil, bean, niche, "Niche"); !ok || g != "Old name" || id != 5 || v != "12" {
		t.Fatalf("by id: %q %d %q %v", g, id, v, ok)
	}
	if g, id, v, ok := knownSetting(nil, bean, lagom, "Lagom"); !ok || g != "lagom " || id != 0 || v != "4" {
		t.Fatalf("another grinder's id must not match, the name-only entry does: %q %d %q %v", g, id, v, ok)
	}
	if g, _, v, ok := knownSetting(nil, bean, nil, "hand"); !ok || g != "Hand" || v != "3" {
		t.Fatalf("free-text grinder by name: %q %q %v", g, v, ok)
	}
	if g, id, _, ok := knownSetting(nil, bean, nil, ""); !ok || g != "Lagom" || id != 9 {
		t.Fatalf("no grinder asked: the first entry: %q %d %v", g, id, ok)
	}
}

// grindSuggestionWithDefault seeds library grinders Niche (id 5, the default)
// and Lagom (id 6), the beans and one shot per annotation (shot i at
// 1000*i s), and returns a function that answers
// GET /api/library/grind-suggestion?<query>.
func grindSuggestionWithDefault(t *testing.T, beans []Entity, anns []string) func(query string) map[string]any {
	t.Helper()
	h, repo, sqlDB := newTestHandlers(t)
	grinders := []Entity{
		{"id": int64(5), "name": "Niche", "isDefault": true},
		{"id": int64(6), "name": "Lagom"},
	}
	if err := repo.SaveLibrary(lib(grinders, beans...)); err != nil {
		t.Fatal(err)
	}
	for i, ann := range anns {
		id := int64(i + 1)
		if _, err := sqlDB.Exec(`INSERT INTO shots (id, timestamp, duration, profile_name, data, machine_id) VALUES (?, ?, 300, 'P', '{}', 1)`, id, id*1000); err != nil {
			t.Fatal(err)
		}
		if _, err := sqlDB.Exec(`INSERT INTO annotations (shot_id, data) VALUES (?, ?)`, id, ann); err != nil {
			t.Fatal(err)
		}
	}
	mux := newMux(h)
	return func(query string) map[string]any {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/library/grind-suggestion?"+query, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
		}
		return decodeBody(t, rec.Body.Bytes())
	}
}

// #2411: a bean without history on the default grinder starts from that
// grinder's newest shot whose setting reads, with or without the grinder in
// the request; the annotation prefill stays empty (#1954).
func TestGrindSuggestionRoute_NewBeanOnTheDefaultGrinderStartsFromItsLastShot(t *testing.T) {
	ask := grindSuggestionWithDefault(t, []Entity{{"id": int64(7), "name": "Winterglow"}}, []string{
		`{"coffee":"Other","grinder":"Niche","grindSetting":"16"}`,
		`{"coffee":"Other","grinder":"Niche","grindSetting":"17"}`,
		`{"coffee":"Else","grinder":"Lagom","grindSetting":"5"}`,
	})
	for _, query := range []string{"beanId=7&bean=Winterglow&grinder=Niche", "beanId=7&bean=Winterglow", ""} {
		body := ask(query)
		if body["startGrind"] != "17" {
			t.Fatalf("%q: startGrind = %v, want Niche's newest 17", query, body["startGrind"])
		}
	}
	prefill, _ := ask("beanId=7&bean=Winterglow")["prefill"].(map[string]any)
	if prefill["grinder"] != "Niche" || prefill["grindSetting"] != "" {
		t.Fatalf("prefill = %v, want the default grinder and no setting", prefill)
	}
}

// #2411: with a default grinder, a known setting on the requested second
// grinder is the start grind, and it does not leak onto the default grinder.
func TestGrindSuggestionRoute_KnownSettingOnTheRequestedGrinder(t *testing.T) {
	bean := Entity{"id": int64(7), "name": "Winterglow", "knownGrindSettings": []any{
		map[string]any{"grinder": "Lagom", "grindSetting": "42"},
	}}
	ask := grindSuggestionWithDefault(t, []Entity{bean}, []string{
		`{"coffee":"Else","grinder":"Lagom","grindSetting":"5"}`,
	})
	if got := ask("beanId=7&bean=Winterglow&grinder=Lagom")["startGrind"]; got != "42" {
		t.Fatalf("startGrind on Lagom = %v, want the known 42", got)
	}
	if got := ask("beanId=7&bean=Winterglow&grinder=Niche")["startGrind"]; got != nil {
		t.Fatalf("startGrind on Niche = %v, want none (no shot on Niche)", got)
	}
}

// The bean's last setting and its remembered one were recorded on an older zero
// point; the suggestion is what to dial in today.
func TestSuggestPrefill_OnTodaysZeroPoint(t *testing.T) {
	bean := Entity{"id": 1.0, "name": "A", "knownGrindSettings": []any{
		Entity{"grinder": "K6", "grindSetting": "20", "updatedAt": 500_000.0},
	}}
	lib := Library{Beans: []Entity{bean}, Grinders: []Entity{{
		"id": 7.0, "name": "K6", "isDefault": true,
		"scale": map[string]any{"type": "stepped", "min": 0.0, "max": 60.0, "step": 1.0},
		"zeroPointHistory": []any{
			Entity{"zeroPoint": 40.0, "since": 0.0},
			Entity{"zeroPoint": 42.0, "since": 1_000_000.0},
		},
	}}}
	q := beanQuery{id: 1, hasID: true, name: "A"}
	last := []grindShot{gs(500, "A", "K6", "20", 80)}
	if got := suggestPrefill(lib, q, last, nil, true).GrindSetting; got != "22" {
		t.Errorf("recent setting = %q, want 22", got)
	}
	if got := suggestPrefill(lib, q, nil, nil, false).GrindSetting; got != "22" {
		t.Errorf("remembered setting = %q, want 22", got)
	}
	// Recorded on the current zero point: unchanged.
	if got := suggestPrefill(lib, q, []grindShot{gs(2000, "A", "K6", "20", 80)}, nil, true).GrindSetting; got != "20" {
		t.Errorf("current setting = %q, want 20", got)
	}
}
