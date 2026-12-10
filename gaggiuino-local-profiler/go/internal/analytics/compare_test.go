package analytics

import (
	"errors"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// The bean comparison (#2119, #2382), ported from
// public-src/views/library/bean-compare-stats.ts: the shared grinder, the
// per-side shot figures, the best grind and the verdict.
//
// The comparison itself is test-local until slice 6's route reaches it: the
// blocking deadcode gate builds ./cmd/... and nothing there calls it yet.
// Slice 6 moves the block below back to compare.go unchanged, the same
// trade-off time_targets_test.go and card.go made for their own slices.

const minVerdictShots = 3

// ErrBeanNotFound reports a compared bean id the library does not hold.
var ErrBeanNotFound = errors.New("bean not found")

// GrindCombosFunc returns a bean's best grind combos, best first (the
// library's grind suggestion rule, #2329).
type GrindCombosFunc func(lib library.Library, beanID int64, beanName string) ([]library.GrindCombo, error)

type BeanComparison struct {
	A       CompareSide    `json:"a"`
	B       CompareSide    `json:"b"`
	Grinder *string        `json:"grinder"`
	Verdict CompareVerdict `json:"verdict"`
}

type CompareSide struct {
	Shots       int           `json:"shots"`
	ScoredShots int           `json:"scoredShots"`
	AvgScore    *int          `json:"avgScore"`
	Best        *int          `json:"best"`
	Rating      *float64      `json:"rating"`
	Taste       *string       `json:"taste"`
	BestGrind   *CompareGrind `json:"bestGrind"`
	Dose        *float64      `json:"dose"`
	Yield       *float64      `json:"yield"`
	AvgTime     *float64      `json:"avgTime"`
	FirstGood   *int          `json:"firstGood"`
}

type CompareGrind struct {
	Grinder      string `json:"grinder"`
	GrindSetting string `json:"grindSetting"`
}

type CompareVerdict struct {
	Kind     string `json:"kind"`   // few | tie | winner
	Side     string `json:"side"`   // few: the side with too few scored shots
	Winner   string `json:"winner"` // winner: a | b
	Diff     int    `json:"diff"`
	Reason   string `json:"reason"` // dialin-same-grinder | dialin | best | rating | score
	MinShots int    `json:"minShots"`
}

// CompareBeans compares library beans a and b on machineID (0 = every
// machine). combos may be nil: no best grind is served then.
func (s *Service) CompareBeans(a, b, machineID int64, combos GrindCombosFunc) (BeanComparison, error) {
	lib, err := s.readLibrary()
	if err != nil {
		return BeanComparison{}, err
	}
	nameA, ok := beanNameOf(lib, a)
	if !ok {
		return BeanComparison{}, ErrBeanNotFound
	}
	nameB, ok := beanNameOf(lib, b)
	if !ok {
		return BeanComparison{}, ErrBeanNotFound
	}

	samples, err := s.Samples(machineID, nil)
	if err != nil {
		return BeanComparison{}, err
	}

	var combosA, combosB []library.GrindCombo
	if combos != nil {
		if combosA, err = combos(lib, a, nameA); err != nil {
			return BeanComparison{}, err
		}
		if combosB, err = combos(lib, b, nameB); err != nil {
			return BeanComparison{}, err
		}
	}
	return compareBeans(samples, a, b, combosA, combosB), nil
}

// beanNameOf finds a library bean's current name by id.
func beanNameOf(lib library.Library, id int64) (string, bool) {
	for _, bean := range lib.Beans {
		if int64Of(bean["id"]) == id {
			name, _ := bean["name"].(string)
			return name, true
		}
	}
	return "", false
}

// compareBeans builds both sides and the verdict from the scoped samples.
func compareBeans(scoped []Sample, a, b int64, combosA, combosB []library.GrindCombo) BeanComparison {
	aOwn := samplesOfBean(scoped, a)
	bOwn := samplesOfBean(scoped, b)

	var grinder *string
	key := ""
	if k, label, ok := sharedGrinder(aOwn, bOwn); ok {
		key = k
		grinder = &label
	}
	shared := grinder != nil

	sideA := compareSide(aOwn, key, shared, combosA)
	sideB := compareSide(bOwn, key, shared, combosB)
	return BeanComparison{
		A:       sideA,
		B:       sideB,
		Grinder: grinder,
		Verdict: compareVerdict(sideA, sideB, shared),
	}
}

// samplesOfBean returns the scoped samples of one library bean.
func samplesOfBean(scoped []Sample, beanID int64) []Sample {
	own := make([]Sample, 0, len(scoped))
	for _, s := range scoped {
		if s.BeanID != nil && *s.BeanID == beanID {
			own = append(own, s)
		}
	}
	return own
}

// grinderKeyOf is the trimmed, lower-cased grinder name a shot counts under.
func grinderKeyOf(s Sample) string {
	return strings.ToLower(strings.TrimSpace(s.Grinder))
}

// sharedGrinder is the grinder both beans used most: among the keys both have
// shots on, the one with the most shots of both together; a tie goes to the
// alphabetically first key. The label is bean a's newest shot on that key.
func sharedGrinder(aOwn, bOwn []Sample) (key, label string, ok bool) {
	aCounts := grinderCounts(aOwn)
	bCounts := grinderCounts(bOwn)

	best := 0
	for _, k := range sortedKeys(aCounts) {
		n, seen := bCounts[k]
		if !seen {
			continue
		}
		total := aCounts[k] + n
		if total > best {
			best = total
			key = k
		}
	}
	if key == "" {
		return "", "", false
	}

	for _, s := range sortedByTime(aOwn) {
		if grinderKeyOf(s) == key {
			label = strings.TrimSpace(s.Grinder)
		}
	}
	return key, label, true
}

// grinderCounts counts samples per non-empty grinder key.
func grinderCounts(samples []Sample) map[string]int {
	counts := make(map[string]int, len(samples))
	for _, s := range samples {
		if k := grinderKeyOf(s); k != "" {
			counts[k]++
		}
	}
	return counts
}

// sortedKeys lists the map's keys in alphabetical order, so a tie on the count
// goes to the first key.
func sortedKeys(counts map[string]int) []string {
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// compareSide is one bean's figures. Results use all its shots; the dial-in
// figures use its shots on the shared grinder key (all its shots when there is
// no shared grinder).
func compareSide(own []Sample, key string, shared bool, combos []library.GrindCombo) CompareSide {
	side := CompareSide{Shots: len(own)}

	var row BeanRow
	if rows := beanRowsOf(own); len(rows) > 0 {
		row = rows[0]
	}
	side.AvgScore = row.AvgScore
	side.Best = row.Best
	for _, s := range own {
		if s.Score != nil {
			side.ScoredShots++
		}
	}

	ratings := make([]int, 0, len(own))
	for _, s := range own {
		if s.Rating != nil {
			ratings = append(ratings, *s.Rating)
		}
	}
	if len(ratings) > 0 {
		v := round1(meanOf(ratings))
		side.Rating = &v
	}

	side.Taste = mostCommonTaste(own)

	dial := own
	if shared {
		dial = make([]Sample, 0, len(own))
		for _, s := range own {
			if grinderKeyOf(s) == key {
				dial = append(dial, s)
			}
		}
	}
	if dialRows := beanRowsOf(dial); len(dialRows) > 0 {
		side.AvgTime = dialRows[0].AvgTime
		side.FirstGood = dialRows[0].FirstGood
	}
	recipe := recipeOf(dial)
	side.Dose = recipe.Dose
	side.Yield = recipe.Yield

	side.BestGrind = bestGrindOf(combos, key, shared)
	return side
}

// bestGrindOf picks the bean's served combo: with no shared grinder the first
// combo, else the first whose grinder matches the shared key.
func bestGrindOf(combos []library.GrindCombo, key string, shared bool) *CompareGrind {
	for _, c := range combos {
		if !shared || strings.ToLower(strings.TrimSpace(c.Grinder)) == key {
			return &CompareGrind{Grinder: c.Grinder, GrindSetting: c.GrindSetting}
		}
	}
	return nil
}

// mostCommonTaste is the tag the bean's shots carry most often; a tie goes to
// the tag listed first in shots.TasteTags().
func mostCommonTaste(own []Sample) *string {
	counts := make(map[string]int, len(own))
	for _, s := range own {
		if s.TasteTag != "" {
			counts[s.TasteTag]++
		}
	}
	best := ""
	bestN := 0
	for _, tag := range shots.TasteTags() {
		if n := counts[tag]; n > bestN {
			best, bestN = tag, n
		}
	}
	if best == "" {
		return nil
	}
	return &best
}

// compareVerdict decides the winner. A bean with fewer than minVerdictShots
// scored shots (or no average) gets no winner; equal averages tie; otherwise
// the higher average wins and the reason is the first that fits: it reached a
// good shot in fewer tries, a higher best, a higher rating, else the average.
func compareVerdict(a, b CompareSide, onSharedGrinder bool) CompareVerdict {
	v := CompareVerdict{MinShots: minVerdictShots}
	if a.ScoredShots < minVerdictShots || a.AvgScore == nil {
		v.Kind, v.Side = "few", "a"
		return v
	}
	if b.ScoredShots < minVerdictShots || b.AvgScore == nil {
		v.Kind, v.Side = "few", "b"
		return v
	}
	diff := *a.AvgScore - *b.AvgScore
	if diff == 0 {
		v.Kind = "tie"
		return v
	}
	v.Kind = "winner"
	w, l := a, b
	v.Winner = "a"
	if diff < 0 {
		w, l = b, a
		v.Winner = "b"
		diff = -diff
	}
	v.Diff = diff
	switch {
	case w.FirstGood != nil && (l.FirstGood == nil || *w.FirstGood < *l.FirstGood):
		if onSharedGrinder {
			v.Reason = "dialin-same-grinder"
		} else {
			v.Reason = "dialin"
		}
	case w.Best != nil && l.Best != nil && *w.Best > *l.Best:
		v.Reason = "best"
	case w.Rating != nil && l.Rating != nil && *w.Rating > *l.Rating:
		v.Reason = "rating"
	default:
		v.Reason = "score"
	}
	return v
}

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

	got, err := svc.CompareBeans(1, 2, 2, combos)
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

	if _, err := svc.CompareBeans(1, 99, 0, nil); !errors.Is(err, ErrBeanNotFound) {
		t.Fatalf("CompareBeans unknown id: err = %v, want ErrBeanNotFound", err)
	}
}
