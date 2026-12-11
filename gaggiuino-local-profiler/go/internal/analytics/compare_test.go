package analytics

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// The bean comparison (#2119, #2382), ported from
// public-src/views/library/bean-compare-stats.ts: the shared grinder, the
// per-side shot figures, the best grind and the verdict.

// compareSample is one directly built Sample of a library bean.
func compareSample(id, ts, beanID int64, grinder string, score *int) Sample {
	bid := beanID
	return Sample{
		ID:        id,
		Timestamp: ts,
		BeanKey:   "id:" + strconv.FormatInt(beanID, 10),
		BeanID:    &bid,
		Grinder:   grinder,
		Score:     score,
	}
}

func TestCompareSharedGrinderMostShotsThenName(t *testing.T) {
	aOwn := []Sample{
		compareSample(1, 10, 1, "Niche", intPtr(80)),
		compareSample(2, 20, 1, "Niche", intPtr(80)),
		compareSample(3, 30, 1, " EK ", intPtr(80)),
	}
	bOwn := []Sample{
		compareSample(4, 40, 2, "niche", intPtr(80)),
		compareSample(5, 50, 2, "EK", intPtr(80)),
		compareSample(6, 60, 2, "ek", intPtr(80)),
	}

	key, label, ok := sharedGrinder(aOwn, bOwn)
	if !ok {
		t.Fatalf("sharedGrinder = no grinder, want the 3:3 tie on ek")
	}
	if key != "ek" {
		t.Fatalf("key = %q, want %q (tie 3:3 goes to the alphabetically first)", key, "ek")
	}
	if label != "EK" {
		t.Fatalf("label = %q, want %q (bean a's newest EK sample, trimmed)", label, "EK")
	}

	if _, _, ok := sharedGrinder(aOwn, []Sample{compareSample(7, 70, 2, "Comandante", intPtr(80))}); ok {
		t.Fatalf("sharedGrinder = a grinder, want none when the beans share no grinder")
	}
}

func TestCompareDialFiguresOnSharedGrinderOnly(t *testing.T) {
	dose18, yield36, dose20, yield50 := 18.0, 36.0, 20.0, 50.0
	dur30 := 30.0
	aOwn := []Sample{
		compareSample(1, 10, 1, "Niche", intPtr(80)),
		compareSample(2, 20, 1, "Niche", intPtr(80)),
		compareSample(3, 30, 1, "EK", intPtr(80)),
	}
	aOwn[0].Dose, aOwn[0].Yield, aOwn[0].DurationS = &dose18, &yield36, &dur30
	aOwn[1].Dose, aOwn[1].Yield, aOwn[1].DurationS = &dose18, &yield36, &dur30
	aOwn[2].Dose, aOwn[2].Yield = &dose20, &yield50

	side := compareSide(aOwn, "niche", true, nil)
	if side.Dose == nil || *side.Dose != 18 || side.Yield == nil || *side.Yield != 36 {
		t.Fatalf("dial dose/yield = %v/%v, want 18/36 (only the shared-grinder shots)", side.Dose, side.Yield)
	}
	if side.AvgTime == nil || *side.AvgTime != 30 {
		t.Fatalf("dial avgTime = %v, want 30", side.AvgTime)
	}

	all := compareSide(aOwn, "", false, nil)
	if all.Dose == nil || *all.Dose != 18.7 {
		t.Fatalf("dose without a shared grinder = %v, want 18.7 (every own shot)", all.Dose)
	}
	if all.Yield == nil || *all.Yield != 40.7 {
		t.Fatalf("yield without a shared grinder = %v, want 40.7", all.Yield)
	}
}

func TestCompareResultsUseAllOwnShots(t *testing.T) {
	scoped := []Sample{
		compareSample(1, 10, 1, "Niche", intPtr(80)),
		compareSample(2, 20, 1, "Niche", intPtr(90)),
		compareSample(3, 30, 1, "Niche", nil),
		compareSample(4, 40, 2, "Niche", intPtr(100)),
		{ID: 5, Timestamp: 50, Grinder: "Niche", Score: intPtr(100)},
	}

	side := compareSide(samplesOfBean(scoped, 1), "", false, nil)
	if side.Shots != 3 || side.ScoredShots != 2 {
		t.Fatalf("shots/scored = %d/%d, want 3/2 (another bean or no bean is not a's)", side.Shots, side.ScoredShots)
	}
	if side.AvgScore == nil || *side.AvgScore != 85 {
		t.Fatalf("avgScore = %v, want 85 (all own scored shots)", side.AvgScore)
	}
	if side.Best == nil || *side.Best != 90 {
		t.Fatalf("best = %v, want 90", side.Best)
	}
}

func TestCompareRatingAndTaste(t *testing.T) {
	r4, r5 := 4, 5
	own := []Sample{
		compareSample(1, 10, 1, "", intPtr(80)),
		compareSample(2, 20, 1, "", intPtr(80)),
		compareSample(3, 30, 1, "", intPtr(80)),
	}
	own[0].Rating, own[1].Rating = &r4, &r5
	own[0].TasteTag, own[1].TasteTag, own[2].TasteTag = "sour", "bitter", "bitter"

	side := compareSide(own, "", false, nil)
	if side.Rating == nil || *side.Rating != 4.5 {
		t.Fatalf("rating = %v, want 4.5", side.Rating)
	}
	if side.Taste == nil || *side.Taste != "bitter" {
		t.Fatalf("taste = %v, want bitter (twice over the single sour)", side.Taste)
	}

	if got := compareSide([]Sample{compareSample(4, 40, 1, "", intPtr(80))}, "", false, nil).Rating; got != nil {
		t.Fatalf("rating without a rating = %v, want nil", *got)
	}
	if got := mostCommonTaste([]Sample{compareSample(5, 50, 1, "", nil)}); got != nil {
		t.Fatalf("taste without a tag = %v, want nil", *got)
	}

	tie := []Sample{
		compareSample(6, 60, 1, "", intPtr(80)),
		compareSample(7, 70, 1, "", intPtr(80)),
	}
	tie[0].TasteTag, tie[1].TasteTag = "sour", "bitter"
	if got := mostCommonTaste(tie); got == nil || *got != "sour" {
		t.Fatalf("tie taste = %v, want sour (the tag listed first)", got)
	}
}

func TestCompareBestGrindFollowsSharedGrinder(t *testing.T) {
	combos := []library.GrindCombo{
		{Grinder: "EK", GrindSetting: "5", AvgScore: 90, ShotCount: 3},
		{Grinder: "Niche", GrindSetting: "12", AvgScore: 88, ShotCount: 3},
	}

	shared := compareSide(nil, "niche", true, combos)
	if shared.BestGrind == nil || shared.BestGrind.Grinder != "Niche" || shared.BestGrind.GrindSetting != "12" {
		t.Fatalf("bestGrind = %+v, want Niche 12 (the shared grinder)", shared.BestGrind)
	}

	open := compareSide(nil, "", false, combos)
	if open.BestGrind == nil || open.BestGrind.Grinder != "EK" || open.BestGrind.GrindSetting != "5" {
		t.Fatalf("bestGrind = %+v, want EK 5 (the first combo)", open.BestGrind)
	}

	if none := compareSide(nil, "", false, nil); none.BestGrind != nil {
		t.Fatalf("bestGrind = %+v, want nil without combos", none.BestGrind)
	}
}

func TestCompareVerdictFewAndTie(t *testing.T) {
	avg80, avg90 := 80, 90

	fewA := compareVerdict(
		CompareSide{ScoredShots: 2, AvgScore: &avg80},
		CompareSide{ScoredShots: 5, AvgScore: &avg90},
		false,
	)
	if fewA.Kind != "few" || fewA.Side != "a" || fewA.MinShots != minVerdictShots {
		t.Fatalf("verdict = %+v, want few/a with MinShots 3", fewA)
	}

	fewB := compareVerdict(
		CompareSide{ScoredShots: 5, AvgScore: &avg90},
		CompareSide{ScoredShots: 2, AvgScore: &avg80},
		false,
	)
	if fewB.Kind != "few" || fewB.Side != "b" {
		t.Fatalf("verdict = %+v, want few/b", fewB)
	}

	tie := compareVerdict(
		CompareSide{ScoredShots: 3, AvgScore: &avg80},
		CompareSide{ScoredShots: 3, AvgScore: &avg80},
		false,
	)
	if tie.Kind != "tie" || tie.Winner != "" || tie.Diff != 0 {
		t.Fatalf("verdict = %+v, want a tie", tie)
	}
}

func TestCompareVerdictReasons(t *testing.T) {
	avg90, avg80 := 90, 80
	first3, first5 := 3, 5
	best95, best85 := 95, 85
	rating5, rating4 := 5.0, 4.0

	cases := []struct {
		name     string
		a        CompareSide
		b        CompareSide
		onShared bool
		reason   string
		winner   string
	}{
		{
			name:     "dialin on the shared grinder",
			a:        CompareSide{ScoredShots: 3, AvgScore: &avg90, FirstGood: &first3},
			b:        CompareSide{ScoredShots: 3, AvgScore: &avg80, FirstGood: &first5},
			onShared: true,
			reason:   "dialin-same-grinder",
			winner:   "a",
		},
		{
			name:     "dialin without a shared grinder",
			a:        CompareSide{ScoredShots: 3, AvgScore: &avg90, FirstGood: &first3},
			b:        CompareSide{ScoredShots: 3, AvgScore: &avg80, FirstGood: &first5},
			onShared: false,
			reason:   "dialin",
			winner:   "a",
		},
		{
			name:     "best",
			a:        CompareSide{ScoredShots: 3, AvgScore: &avg90, FirstGood: &first5, Best: &best95},
			b:        CompareSide{ScoredShots: 3, AvgScore: &avg80, FirstGood: &first5, Best: &best85},
			onShared: false,
			reason:   "best",
			winner:   "a",
		},
		{
			name:     "rating",
			a:        CompareSide{ScoredShots: 3, AvgScore: &avg80, FirstGood: &first5, Best: &best85, Rating: &rating4},
			b:        CompareSide{ScoredShots: 3, AvgScore: &avg90, FirstGood: &first5, Best: &best85, Rating: &rating5},
			onShared: false,
			reason:   "rating",
			winner:   "b",
		},
		{
			name:     "score",
			a:        CompareSide{ScoredShots: 3, AvgScore: &avg80},
			b:        CompareSide{ScoredShots: 3, AvgScore: &avg90},
			onShared: false,
			reason:   "score",
			winner:   "b",
		},
	}

	for _, c := range cases {
		got := compareVerdict(c.a, c.b, c.onShared)
		if got.Kind != "winner" || got.Winner != c.winner || got.Reason != c.reason {
			t.Fatalf("%s: verdict = %+v, want winner %s reason %s", c.name, got, c.winner, c.reason)
		}
		if got.Diff != 10 {
			t.Fatalf("%s: Diff = %d, want 10 (the absolute average difference)", c.name, got.Diff)
		}
		if got.MinShots != minVerdictShots {
			t.Fatalf("%s: MinShots = %d, want 3", c.name, got.MinShots)
		}
	}
}

func TestCompareBeansReadsLibraryAndMachine(t *testing.T) {
	lib := library.Library{Beans: []library.Entity{
		{"id": float64(1), "name": "Kenya"},
		{"id": float64(2), "name": "Brazil"},
	}}
	svc := NewService(fakeShots{
		{shot: shots.Shot{"id": int64(1), "timestamp": jan2026 + 1, "duration": 300.0, "machineId": int64(1),
			"annotation": map[string]any{"beanId": float64(1)}}, score: intPtr(80)},
		{shot: shots.Shot{"id": int64(2), "timestamp": jan2026 + 2, "duration": 300.0, "machineId": int64(1),
			"annotation": map[string]any{"beanId": float64(1)}}, score: intPtr(90)},
		{shot: shots.Shot{"id": int64(3), "timestamp": jan2026 + 3, "duration": 300.0, "machineId": int64(2),
			"annotation": map[string]any{"beanId": float64(1)}}, score: intPtr(70)},
		{shot: shots.Shot{"id": int64(4), "timestamp": jan2026 + 4, "duration": 300.0, "machineId": int64(1),
			"annotation": map[string]any{"beanId": float64(2)}}, score: intPtr(60)},
	}, fakeLibrary{lib: lib})

	type call struct {
		id   int64
		name string
	}
	var calls []call
	combos := func(_ library.Library, id int64, name string) ([]library.GrindCombo, error) {
		calls = append(calls, call{id: id, name: name})
		return []library.GrindCombo{{Grinder: "Niche", GrindSetting: "12", AvgScore: 90, ShotCount: 3}}, nil
	}

	got, err := svc.CompareBeans(1, 2, 2, combos, nil)
	if err != nil {
		t.Fatalf("CompareBeans: %v", err)
	}
	if got.A.Shots != 1 || got.B.Shots != 0 {
		t.Fatalf("shots = %d/%d, want 1/0 (machine 2's shot only)", got.A.Shots, got.B.Shots)
	}
	if got.A.AvgScore == nil || *got.A.AvgScore != 70 {
		t.Fatalf("a avgScore = %v, want 70", got.A.AvgScore)
	}
	if len(calls) != 2 || calls[0] != (call{id: 1, name: "Kenya"}) || calls[1] != (call{id: 2, name: "Brazil"}) {
		t.Fatalf("combos calls = %+v, want one per bean with its library name", calls)
	}

	if _, err := svc.CompareBeans(1, 99, 0, nil, nil); !errors.Is(err, ErrBeanNotFound) {
		t.Fatalf("CompareBeans unknown id: err = %v, want ErrBeanNotFound", err)
	}
}

// beanCompareMux serves bean-compare with a stub best-grind source.
func beanCompareMux() *http.ServeMux {
	mux := http.NewServeMux()
	NewHandlers(compareTestService()).
		WithGrindCombos(func(library.Library, int64, string) ([]library.GrindCombo, error) {
			return []library.GrindCombo{{Grinder: "Niche", GrindSetting: "18", AvgScore: 90, ShotCount: 3}}, nil
		}).
		RegisterRoutes(mux)
	return mux
}

func TestBeanCompareHandlerValidates(t *testing.T) {
	mux := beanCompareMux()
	for _, target := range []string{
		"/api/analytics/bean-compare",
		"/api/analytics/bean-compare?a=1&b=1",
		"/api/analytics/bean-compare?a=x&b=2",
		"/api/analytics/bean-compare?a=1&b=2&machine=0",
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s status = %d, want 400 (body %s)", target, rec.Code, rec.Body.String())
		}
	}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/analytics/bean-compare?a=1&b=99", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown bean status = %d, want 404 (body %s)", rec.Code, rec.Body.String())
	}
}

func TestBeanCompareHandlerServesTheComparison(t *testing.T) {
	mux := beanCompareMux()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/analytics/bean-compare?a=1&b=2&machine=all", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", rec.Code, rec.Body.String())
	}
	var body struct {
		A *struct {
			Shots     *int `json:"shots"`
			BestGrind *struct {
				Grinder      string `json:"grinder"`
				GrindSetting string `json:"grindSetting"`
			} `json:"bestGrind"`
		} `json:"a"`
		B *struct {
			Shots *int `json:"shots"`
		} `json:"b"`
		Verdict *struct {
			MinShots int `json:"minShots"`
		} `json:"verdict"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body %q: %v", rec.Body.String(), err)
	}
	if body.A == nil || body.A.Shots == nil || *body.A.Shots != 3 {
		t.Fatalf("a = %+v, want 3 shots", body.A)
	}
	if body.B == nil || body.B.Shots == nil || *body.B.Shots != 3 {
		t.Fatalf("b = %+v, want 3 shots", body.B)
	}
	if body.Verdict == nil || body.Verdict.MinShots != minVerdictShots {
		t.Fatalf("verdict = %+v, want minShots %d", body.Verdict, minVerdictShots)
	}
	if body.A.BestGrind == nil || body.A.BestGrind.GrindSetting != "18" {
		t.Fatalf("a.bestGrind = %+v, want the stub combos' setting", body.A.BestGrind)
	}
}

// The bean rating (#2389), ported from the TypeScript bean-rating tests:
// one rule for the bean card and the bean comparison.

// ratingShot is a counted 30 s shot carrying ann.
func ratingShot(id, ts int64, ann map[string]any) fakeRow {
	return fakeRow{shot: shots.Shot{"id": id, "timestamp": ts, "duration": 300.0, "annotation": ann}}
}

// ratingService holds library beans 1 "Current Name" and 2 "Other".
func ratingService(rows ...fakeRow) *Service {
	return NewService(fakeShots(rows), fakeLibrary{lib: library.Library{Beans: []library.Entity{
		{"id": float64(1), "name": "Current Name"},
		{"id": float64(2), "name": "Other"},
	}}})
}

// ratingOrNil makes a rating readable in a failure message.
func ratingOrNil(r *float64) any {
	if r == nil {
		return nil
	}
	return *r
}

func mustBeanRating(t *testing.T, svc *Service, beanID, machineID int64) BeanRating {
	t.Helper()
	got, err := svc.BeanRating(beanID, machineID)
	if err != nil {
		t.Fatalf("BeanRating(%d, %d): %v", beanID, machineID, err)
	}
	return got
}

func TestBeanRatingAveragesWholeStarsToOneDecimal(t *testing.T) {
	svc := ratingService(
		ratingShot(1, jan2026+1, map[string]any{"beanId": float64(1), "rating": float64(5)}),
		ratingShot(2, jan2026+2, map[string]any{"beanId": float64(1), "rating": float64(4)}),
		ratingShot(3, jan2026+3, map[string]any{"beanId": float64(1), "rating": float64(4)}),
		ratingShot(4, jan2026+4, map[string]any{"beanId": float64(2), "rating": float64(1)}),
	)
	got := mustBeanRating(t, svc, 1, 0)
	if got.Rating == nil || *got.Rating != 4.3 || got.RatedShots != 3 {
		t.Fatalf("rating = %v of %d, want 4.3 of 3 (another bean's shot does not count)", ratingOrNil(got.Rating), got.RatedShots)
	}
}

func TestBeanRatingSkipsMissingFractionalAndOutOfRangeRatings(t *testing.T) {
	svc := ratingService(
		ratingShot(1, jan2026+1, map[string]any{"beanId": float64(1)}),
		ratingShot(2, jan2026+2, map[string]any{"beanId": float64(1), "rating": float64(0)}),
		ratingShot(3, jan2026+3, map[string]any{"beanId": float64(1), "rating": float64(6)}),
		ratingShot(4, jan2026+4, map[string]any{"beanId": float64(1), "rating": float64(4.5)}),
		ratingShot(5, jan2026+5, map[string]any{"beanId": float64(1), "rating": float64(5)}),
	)
	got := mustBeanRating(t, svc, 1, 0)
	if got.Rating == nil || *got.Rating != 5 || got.RatedShots != 1 {
		t.Fatalf("rating = %v of %d, want 5 of 1 (only the whole star 5 counts)", ratingOrNil(got.Rating), got.RatedShots)
	}
}

func TestBeanRatingFollowsTheLinkedBean(t *testing.T) {
	svc := ratingService(
		// Renamed bean: the stale coffee name does not matter, the beanId does.
		ratingShot(1, jan2026+1, map[string]any{"beanId": float64(1), "coffee": "Old Name", "rating": float64(5)}),
		// No beanId: the name matches case-insensitively.
		ratingShot(2, jan2026+2, map[string]any{"coffee": "current name", "rating": float64(3)}),
		// Names bean 1 but links to bean 2: it is bean 2's shot.
		ratingShot(3, jan2026+3, map[string]any{"beanId": float64(2), "coffee": "Current Name", "rating": float64(1)}),
	)
	if got := mustBeanRating(t, svc, 1, 0); got.Rating == nil || *got.Rating != 4 || got.RatedShots != 2 {
		t.Fatalf("bean 1 rating = %v of %d, want 4 of 2", ratingOrNil(got.Rating), got.RatedShots)
	}
	if got := mustBeanRating(t, svc, 2, 0); got.Rating == nil || *got.Rating != 1 || got.RatedShots != 1 {
		t.Fatalf("bean 2 rating = %v of %d, want 1 of 1", ratingOrNil(got.Rating), got.RatedShots)
	}
}

func TestBeanRatingSkipsMixedAbortedAndDateUnknownShots(t *testing.T) {
	mix := map[string]any{
		"coffee": "Current Name", "beanId": float64(1), "rating": float64(1),
		"beanMix": []any{
			map[string]any{"coffee": "Current Name", "beanId": float64(1), "grams": float64(12)},
			map[string]any{"coffee": "Other", "beanId": float64(2), "grams": float64(6)},
		},
	}
	svc := ratingService(
		ratingShot(1, jan2026+1, mix),
		fakeRow{shot: shots.Shot{"id": int64(2), "timestamp": jan2026 + 2, "duration": 50.0,
			"annotation": map[string]any{"beanId": float64(1), "rating": float64(1)}}},
		ratingShot(3, int64(1000), map[string]any{"beanId": float64(1), "rating": float64(1)}),
		ratingShot(4, jan2026+4, map[string]any{"beanId": float64(1), "rating": float64(4)}),
	)
	if got := mustBeanRating(t, svc, 1, 0); got.Rating == nil || *got.Rating != 4 || got.RatedShots != 1 {
		t.Fatalf("rating = %v of %d, want 4 of 1 (mixed, aborted and date-unknown shots count nowhere)", ratingOrNil(got.Rating), got.RatedShots)
	}
	if got := mustBeanRating(t, svc, 2, 0); got.Rating != nil || got.RatedShots != 0 {
		t.Fatalf("bean 2 rating = %v of %d, want none (its only shot is a mix part)", ratingOrNil(got.Rating), got.RatedShots)
	}
}

func TestBeanRatingOnOneMachine(t *testing.T) {
	svc := ratingService(
		fakeRow{shot: shots.Shot{"id": int64(1), "timestamp": jan2026 + 1, "duration": 300.0, "machineId": int64(2),
			"annotation": map[string]any{"beanId": float64(1), "rating": float64(1)}}},
		ratingShot(2, jan2026+2, map[string]any{"beanId": float64(1), "rating": float64(5)}),
	)
	for _, c := range []struct {
		machine int64
		want    float64
	}{{1, 5}, {2, 1}, {0, 3}} {
		got := mustBeanRating(t, svc, 1, c.machine)
		if got.Rating == nil || *got.Rating != c.want || got.RatedShots == 0 {
			t.Fatalf("machine %d rating = %v of %d, want %v", c.machine, ratingOrNil(got.Rating), got.RatedShots, c.want)
		}
	}
}

func TestBeanRatingUnknownBean(t *testing.T) {
	if _, err := ratingService().BeanRating(99, 0); !errors.Is(err, ErrBeanNotFound) {
		t.Fatalf("err = %v, want ErrBeanNotFound", err)
	}
}

func TestBeanRatingEqualsTheComparisonRating(t *testing.T) {
	svc := ratingService(
		ratingShot(1, jan2026+1, map[string]any{"beanId": float64(1), "rating": float64(5)}),
		ratingShot(2, jan2026+2, map[string]any{"beanId": float64(1), "rating": float64(4)}),
		ratingShot(3, jan2026+3, map[string]any{"beanId": float64(1), "rating": float64(4)}),
		ratingShot(4, jan2026+4, map[string]any{"beanId": float64(2), "rating": float64(3)}),
	)
	comp, err := svc.CompareBeans(1, 2, 0, nil, nil)
	if err != nil {
		t.Fatalf("CompareBeans: %v", err)
	}
	card := mustBeanRating(t, svc, 1, 0)
	if comp.A.Rating == nil || card.Rating == nil || *comp.A.Rating != *card.Rating {
		t.Fatalf("comparison rating %v, card rating %v, want the same", ratingOrNil(comp.A.Rating), ratingOrNil(card.Rating))
	}
}

func TestBeanRatingRouteServesTheRating(t *testing.T) {
	mux := http.NewServeMux()
	NewHandlers(ratingService(
		ratingShot(1, jan2026+1, map[string]any{"beanId": float64(1), "rating": float64(5)}),
		ratingShot(2, jan2026+2, map[string]any{"beanId": float64(1), "rating": float64(4)}),
	)).RegisterRoutes(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/analytics/bean-rating?bean=1&machine=all", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", rec.Code, rec.Body.String())
	}
	var body struct {
		Rating     *float64 `json:"rating"`
		RatedShots *int     `json:"ratedShots"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body %q: %v", rec.Body.String(), err)
	}
	if body.Rating == nil || *body.Rating != 4.5 || body.RatedShots == nil || *body.RatedShots != 2 {
		t.Fatalf("body = %s, want rating 4.5 of 2 shots", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/analytics/bean-rating?bean=2", nil))
	var unrated map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &unrated); err != nil {
		t.Fatalf("decode body %q: %v", rec.Body.String(), err)
	}
	if v, ok := unrated["rating"]; rec.Code != http.StatusOK || !ok || v != nil || unrated["ratedShots"] != float64(0) {
		t.Fatalf("unrated bean = %d %s, want 200 with rating null and ratedShots 0", rec.Code, rec.Body.String())
	}
}

func TestBeanRatingRouteRejectsBadParameters(t *testing.T) {
	mux := http.NewServeMux()
	NewHandlers(ratingService()).RegisterRoutes(mux)

	for _, target := range []string{
		"/api/analytics/bean-rating",
		"/api/analytics/bean-rating?bean=x",
		"/api/analytics/bean-rating?bean=0",
		"/api/analytics/bean-rating?bean=1&machine=x",
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s status = %d, want 400", target, rec.Code)
		}
	}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/analytics/bean-rating?bean=99", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown bean status = %d, want 404", rec.Code)
	}
}

func strPtr(v string) *string { return &v }

func TestBetterOf_MarksTheBetterSidePerRow(t *testing.T) {
	a := CompareSide{AvgScore: intPtr(90), Best: intPtr(95), Rating: nil, FirstGood: intPtr(3), Freshness: strPtr("peak"), PricePerShot: ptrFloat(1.08)}
	b := CompareSide{AvgScore: intPtr(80), Best: intPtr(95), Rating: ptrFloat(4), FirstGood: intPtr(2), Freshness: strPtr("old"), PricePerShot: ptrFloat(1.5)}
	got := betterOf(a, b)
	side := func(p *string) string {
		if p == nil {
			return "none"
		}
		return *p
	}
	if side(got.AvgScore) != "a" || side(got.Best) != "none" || side(got.Rating) != "none" ||
		side(got.FirstGood) != "b" || side(got.Freshness) != "a" || side(got.PricePerShot) != "a" {
		t.Fatalf("better = avg %s best %s rating %s firstGood %s freshness %s price %s",
			side(got.AvgScore), side(got.Best), side(got.Rating), side(got.FirstGood), side(got.Freshness), side(got.PricePerShot))
	}
	if r := betterOf(CompareSide{Freshness: strPtr("fading")}, CompareSide{Freshness: strPtr("almost")}); r.Freshness != nil {
		t.Fatalf("fading vs almost = %v, want no mark", *r.Freshness)
	}
}

func TestBeanFacts_ReadsTheServedLibraryBean(t *testing.T) {
	bean := library.Entity{
		"id": 1.0, "remainingG": 199.6,
		"bags":      []any{library.Entity{"id": 1.0, "stock_g": 250.0, "price_eur": 15.0, "remainingG": int64(200), "current": true}},
		"freshness": &library.Freshness{AgeDays: 10, State: "peak"},
	}
	side := CompareSide{Dose: ptrFloat(18)}
	beanFacts(&side, bean)
	if side.PricePerShot == nil || *side.PricePerShot != 1.08 || side.GramsLeft == nil || *side.GramsLeft != 200 ||
		side.RoastAgeDays == nil || *side.RoastAgeDays != 10 || side.Freshness == nil || *side.Freshness != "peak" {
		t.Fatalf("facts = %+v, want 1.08 per shot, 200 g, 10 days, peak", side)
	}
	bare := CompareSide{Dose: ptrFloat(18)}
	beanFacts(&bare, library.Entity{"id": 2.0})
	if bare.PricePerShot != nil || bare.GramsLeft != nil || bare.RoastAgeDays != nil || bare.Freshness != nil {
		t.Fatalf("bare facts = %+v, want all null", bare)
	}
}

func TestPricePerShot_UsesTheNextFullBagWithoutACurrentOne(t *testing.T) {
	bean := library.Entity{"bags": []any{
		library.Entity{"id": 1.0, "stock_g": 250.0, "price_eur": 99.0, "remainingG": int64(0), "sortOrder": 0.0},
		library.Entity{"id": 2.0, "stock_g": 250.0, "price_eur": 20.0, "remainingG": int64(250), "sortOrder": 2.0},
		library.Entity{"id": 3.0, "stock_g": 250.0, "price_eur": 15.0, "remainingG": int64(250), "sortOrder": 1.0},
	}}
	if got := pricePerShot(bean, ptrFloat(18)); got == nil || *got != 1.08 {
		t.Fatalf("price = %v, want 1.08 from the first full bag in queue order", got)
	}
	if got := pricePerShot(bean, nil); got != nil {
		t.Fatalf("price without a dose = %v, want null", *got)
	}
	unpriced := library.Entity{"bags": []any{library.Entity{"id": 1.0, "stock_g": 250.0, "remainingG": int64(250), "current": true}}}
	if got := pricePerShot(unpriced, ptrFloat(18)); got != nil {
		t.Fatalf("unpriced = %v, want null", *got)
	}
}

func TestCompareBeans_ServesTheBeanFactsFromTheDecoratedBeans(t *testing.T) {
	svc := compareTestService()
	beans := func(lib library.Library) ([]library.Entity, error) {
		out := make([]library.Entity, 0, len(lib.Beans))
		for _, bean := range lib.Beans {
			d := library.Entity{"remainingG": 120.0, "freshness": &library.Freshness{AgeDays: 30, State: "old"}}
			for k, v := range bean {
				d[k] = v
			}
			out = append(out, d)
		}
		return out, nil
	}
	got, err := svc.CompareBeans(1, 2, 0, nil, beans)
	if err != nil {
		t.Fatalf("CompareBeans: %v", err)
	}
	if got.A.GramsLeft == nil || *got.A.GramsLeft != 120 || got.B.Freshness == nil || *got.B.Freshness != "old" {
		t.Fatalf("facts a %+v b %+v, want the decorated beans' grams and band", got.A, got.B)
	}
	if got.Better.Freshness != nil {
		t.Fatalf("equal bands marked %v, want no mark", *got.Better.Freshness)
	}
}
