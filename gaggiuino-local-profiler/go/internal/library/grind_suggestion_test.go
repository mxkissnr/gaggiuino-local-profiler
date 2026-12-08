package library

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Ported from the frontend's best-combo tests (#2329).

func gs(ts int64, coffee, grinder, setting string, score int) grindShot {
	sc := score
	return grindShot{ts: ts, ann: map[string]any{"coffee": coffee, "grinder": grinder, "grindSetting": setting}, score: &sc}
}

func TestBestGrindCombos_NeedThreeScoredShots(t *testing.T) {
	two := []grindShot{gs(2, "A", "Niche", "18", 90), gs(1, "A", "Niche", "18", 80)}
	if got := bestGrindCombos(two, nil); len(got) != 0 {
		t.Fatalf("two shots must not make a combo: %+v", got)
	}
	unscored := append(two, grindShot{ts: 0, ann: map[string]any{"grinder": "Niche", "grindSetting": "18"}})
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

func TestBeanQuery_IdFirstThenName(t *testing.T) {
	q := beanQuery{id: 7, hasID: true, name: "Bean A"}
	if !q.matches(map[string]any{"beanId": 7.0, "coffee": "Other"}) {
		t.Fatal("same id must match")
	}
	if q.matches(map[string]any{"beanId": 8.0, "coffee": "Bean A"}) {
		t.Fatal("another bean id must not be rescued by the name")
	}
	if !q.matches(map[string]any{"coffee": " bean a "}) {
		t.Fatal("a shot without bean id matches by name")
	}
	if (beanQuery{name: ""}).matches(map[string]any{"coffee": ""}) {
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
