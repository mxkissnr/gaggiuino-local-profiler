package shots

import (
	"reflect"
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/grindscale"
)

// TestParseGrindNum: without a scale a setting reads as the first number in
// its free text, as before #2225 (the parser now lives in grindscale.Position).
func TestParseGrindNum(t *testing.T) {
	cases := []struct {
		in     string
		want   float64
		wantOK bool
	}{
		{"", 0, false},
		{"3.5", 3.5, true},
		{"Setting 3.5", 3.5, true},
		{"3,5", 3.5, true},
		{"no digits here", 0, false},
		{"12", 12, true},
	}
	for _, c := range cases {
		got, ok := grindscale.Position(nil, c.in)
		if ok != c.wantOK || (ok && got != c.want) {
			t.Errorf("Position(nil, %q) = %v, %v, want %v, %v", c.in, got, ok, c.want, c.wantOK)
		}
	}
}

// comparableShot builds a fullScoreShot (score.go's own test helper — a
// shot that always scores exactly 100) with the id/annotation/profileName/
// machineId fields ComputeComparativeGrindAdvice actually reads.
func comparableShot(id int64, coffee, grinder, grindSetting string, dose float64, profileName string) Shot {
	s := fullScoreShot(300)
	s["id"] = id
	s["machineId"] = int64(1)
	s["profileName"] = profileName
	ann, _ := s["annotation"].(map[string]any)
	ann["coffee"] = coffee
	ann["grinder"] = grinder
	ann["grindSetting"] = grindSetting
	ann["dose"] = dose
	s["annotation"] = ann
	return s
}

func TestComputeComparativeGrindAdvice_NoCoffeeOrGrinder(t *testing.T) {
	shot := comparableShot(1, "", "", "3.0", 18, "Espresso")
	if advice := ComputeComparativeGrindAdvice(shot, nil); advice != nil {
		t.Errorf("expected nil advice with no coffee/grinder set, got %+v", advice)
	}
}

func TestComputeComparativeGrindAdvice_NoComparableShots(t *testing.T) {
	shot := comparableShot(1, "Kenya AA", "Niche Zero", "3.0", 18, "Espresso")
	if advice := ComputeComparativeGrindAdvice(shot, []Shot{shot}); advice != nil {
		t.Errorf("expected nil advice with only itself in allShots, got %+v", advice)
	}
}

// TestComputeComparativeGrindAdvice_FinerAdvice: the current shot's grind
// (5.0) is coarser than the best-scoring comparable bucket (3.0), so the
// advice must say "grind finer" — diff = currentGrind - bestSetting > 0.
func TestComputeComparativeGrindAdvice_FinerAdvice(t *testing.T) {
	shot := comparableShot(1, "Kenya AA", "Niche Zero", "5.0", 18, "Espresso")
	others := []Shot{
		comparableShot(2, "Kenya AA", "Niche Zero", "3.0", 18, "Espresso"),
		comparableShot(3, "Kenya AA", "Niche Zero", "3.0", 18, "Espresso"),
	}
	advice := ComputeComparativeGrindAdvice(shot, others)
	if advice == nil {
		t.Fatal("expected non-nil advice")
	}
	if advice.Type != "finer" {
		t.Errorf("Type = %q, want finer", advice.Type)
	}
	if advice.BestGrindSetting != 3.0 {
		t.Errorf("BestGrindSetting = %v, want 3.0", advice.BestGrindSetting)
	}
	if advice.SampleCount != 2 {
		t.Errorf("SampleCount = %d, want 2", advice.SampleCount)
	}
}

// TestComputeComparativeGrindAdvice_CoarserAdvice: the mirror case — current
// grind (2.0) is finer than the best bucket (4.0), diff < 0 -> "coarser".
func TestComputeComparativeGrindAdvice_CoarserAdvice(t *testing.T) {
	shot := comparableShot(1, "Kenya AA", "Niche Zero", "2.0", 18, "Espresso")
	others := []Shot{
		comparableShot(2, "Kenya AA", "Niche Zero", "4.0", 18, "Espresso"),
	}
	advice := ComputeComparativeGrindAdvice(shot, others)
	if advice == nil {
		t.Fatal("expected non-nil advice")
	}
	if advice.Type != "coarser" {
		t.Errorf("Type = %q, want coarser", advice.Type)
	}
}

// TestComputeComparativeGrindAdvice_OkWhenCurrentGrindClose: within 0.6 of
// the best bucket counts as "ok", not finer/coarser.
func TestComputeComparativeGrindAdvice_OkWhenCurrentGrindClose(t *testing.T) {
	shot := comparableShot(1, "Kenya AA", "Niche Zero", "3.2", 18, "Espresso")
	others := []Shot{
		comparableShot(2, "Kenya AA", "Niche Zero", "3.0", 18, "Espresso"),
	}
	advice := ComputeComparativeGrindAdvice(shot, others)
	if advice == nil {
		t.Fatal("expected non-nil advice")
	}
	if advice.Type != "ok" {
		t.Errorf("Type = %q, want ok", advice.Type)
	}
}

// TestComputeComparativeGrindAdvice_OkWhenNoCurrentGrindSetting: the
// current shot has no parseable grindSetting of its own — advice still
// reports the best comparable bucket, as "ok" (no direction to suggest).
func TestComputeComparativeGrindAdvice_OkWhenNoCurrentGrindSetting(t *testing.T) {
	shot := comparableShot(1, "Kenya AA", "Niche Zero", "", 18, "Espresso")
	others := []Shot{
		comparableShot(2, "Kenya AA", "Niche Zero", "3.0", 18, "Espresso"),
	}
	advice := ComputeComparativeGrindAdvice(shot, others)
	if advice == nil {
		t.Fatal("expected non-nil advice")
	}
	if advice.Type != "ok" {
		t.Errorf("Type = %q, want ok", advice.Type)
	}
}

// TestComputeComparativeGrindAdvice_ExcludesDifferentGrinderOrProfile
// verifies the comparable-shot filters: a shot on a different grinder or a
// different profile must not count.
func TestComputeComparativeGrindAdvice_ExcludesDifferentGrinderOrProfile(t *testing.T) {
	shot := comparableShot(1, "Kenya AA", "Niche Zero", "5.0", 18, "Espresso")
	others := []Shot{
		comparableShot(2, "Kenya AA", "Other Grinder", "3.0", 18, "Espresso"),
		comparableShot(3, "Kenya AA", "Niche Zero", "3.0", 18, "Filter"),
	}
	if advice := ComputeComparativeGrindAdvice(shot, others); advice != nil {
		t.Errorf("expected nil advice (no shots share grinder+profile), got %+v", advice)
	}
}

// TestComputeComparativeGrindAdvice_ExcludesDoseMismatch verifies the >1g
// dose-tolerance filter.
func TestComputeComparativeGrindAdvice_ExcludesDoseMismatch(t *testing.T) {
	shot := comparableShot(1, "Kenya AA", "Niche Zero", "5.0", 18, "Espresso")
	others := []Shot{
		comparableShot(2, "Kenya AA", "Niche Zero", "3.0", 21, "Espresso"), // 3g off -> excluded
	}
	if advice := ComputeComparativeGrindAdvice(shot, others); advice != nil {
		t.Errorf("expected nil advice (dose mismatch), got %+v", advice)
	}
}

// TestComputeComparativeGrindAdvice_BeanIDTakesPrecedenceOverName pins the
// #456 convention: a beanId match wins even when the coffee name string
// differs (a renamed bean), and a beanId MISMATCH excludes a shot even when
// the coffee name string happens to match (e.g. a reused/duplicate name).
func TestComputeComparativeGrindAdvice_BeanIDTakesPrecedenceOverName(t *testing.T) {
	shot := comparableShot(1, "Kenya AA", "Niche Zero", "5.0", 18, "Espresso")
	shot["annotation"].(map[string]any)["beanId"] = int64(42)

	renamedButSameBean := comparableShot(2, "Kenya AA (renamed)", "Niche Zero", "3.0", 18, "Espresso")
	renamedButSameBean["annotation"].(map[string]any)["beanId"] = int64(42)

	sameNameDifferentBean := comparableShot(3, "Kenya AA", "Niche Zero", "3.0", 18, "Espresso")
	sameNameDifferentBean["annotation"].(map[string]any)["beanId"] = int64(99)

	advice := ComputeComparativeGrindAdvice(shot, []Shot{renamedButSameBean, sameNameDifferentBean})
	if advice == nil {
		t.Fatal("expected non-nil advice")
	}
	if advice.SampleCount != 1 {
		t.Errorf("SampleCount = %d, want 1 (only the beanId match)", advice.SampleCount)
	}
}

// TestComputeComparativeGrindAdvice_TiedAverageIsDeterministic pins the
// #901 code review fix (CONFIRMED finding #3): two grind-setting buckets
// with the exact same average score (every comparableShot here scores
// a flat 100 via fullScoreShot, so a 3.0-only bucket and a 5.0-only bucket
// tie exactly) used to pick "best" via unsorted map iteration — Go
// randomizes that order per run, so the same shot could recommend a
// different grind setting across repeated calls. Calling this many times
// (each a fresh internal map) must always return the same answer — the
// documented tiebreak, the lower/finer grind setting wins ties.
func TestComputeComparativeGrindAdvice_TiedAverageIsDeterministic(t *testing.T) {
	shot := comparableShot(1, "Kenya AA", "Niche Zero", "4.0", 18, "Espresso")
	others := []Shot{
		comparableShot(2, "Kenya AA", "Niche Zero", "5.0", 18, "Espresso"),
		comparableShot(3, "Kenya AA", "Niche Zero", "3.0", 18, "Espresso"),
	}

	var first *ComparativeGrindAdvice
	for i := 0; i < 50; i++ {
		advice := ComputeComparativeGrindAdvice(shot, others)
		if advice == nil {
			t.Fatal("expected non-nil advice")
		}
		if first == nil {
			first = advice
			continue
		}
		if advice.BestGrindSetting != first.BestGrindSetting {
			t.Fatalf("run %d: BestGrindSetting = %v, want %v (same as the first run — tied-average pick must be deterministic)", i, advice.BestGrindSetting, first.BestGrindSetting)
		}
	}
	if first.BestGrindSetting != 3.0 {
		t.Errorf("BestGrindSetting = %v, want 3.0 (the documented tiebreak: lower grind setting wins an exact tie)", first.BestGrindSetting)
	}
}

// mixInto turns s into a mixed shot (#1837) naming coffee as its primary bean
// plus a second bean, so everything else about the shot stays comparable.
func mixInto(s Shot, coffee string) Shot {
	ann, _ := s["annotation"].(map[string]any)
	ann["beanMix"] = []any{
		map[string]any{"coffee": coffee, "grams": float64(10)},
		map[string]any{"coffee": coffee + " B", "grams": float64(8)},
	}
	s["annotation"] = ann
	return s
}

// TestComputeComparativeGrindAdvice_MixedShotHasNoAdvice pins #1837: a mix has
// no single bean, so it never acts as the reference shot.
func TestComputeComparativeGrindAdvice_MixedShotHasNoAdvice(t *testing.T) {
	shot := mixInto(comparableShot(1, "Kenya AA", "Niche Zero", "5.0", 18, "Espresso"), "Kenya AA")
	others := []Shot{
		comparableShot(2, "Kenya AA", "Niche Zero", "3.0", 18, "Espresso"),
	}
	if advice := ComputeComparativeGrindAdvice(shot, others); advice != nil {
		t.Errorf("expected nil advice for a mixed reference shot, got %+v", advice)
	}
}

// TestComputeComparativeGrindAdvice_MixedShotIsNotASibling pins #1837: a mixed
// shot is neither of its beans, so it never counts as a comparable sibling —
// its grind setting must not feed the ranking even when its primary bean,
// grinder, profile and dose all match.
func TestComputeComparativeGrindAdvice_MixedShotIsNotASibling(t *testing.T) {
	shot := comparableShot(1, "Kenya AA", "Niche Zero", "5.0", 18, "Espresso")
	mixed := mixInto(comparableShot(2, "Kenya AA", "Niche Zero", "3.0", 18, "Espresso"), "Kenya AA")
	if advice := ComputeComparativeGrindAdvice(shot, []Shot{mixed}); advice != nil {
		t.Errorf("expected nil advice (the only other shot is a mix), got %+v", advice)
	}

	plain := comparableShot(3, "Kenya AA", "Niche Zero", "3.0", 18, "Espresso")
	advice := ComputeComparativeGrindAdvice(shot, []Shot{mixed, plain})
	if advice == nil {
		t.Fatal("expected the plain sibling to still produce advice")
	}
	if advice.SampleCount != 1 {
		t.Errorf("SampleCount = %d, want 1 (the mix is not a sibling)", advice.SampleCount)
	}
}

// TestComparativeAdvice_ZeroPointReset: siblings on both sides of a
// zero-point reset compare on today's zero point (#2311). The sibling at 20
// was ground before a reset that moved the zero point by +2, so it reads as
// 22, the viewed shot's own setting: no change needed.
func TestComparativeAdvice_ZeroPointReset(t *testing.T) {
	SetGrindNormalizerSource(func(_ int64, grinder string) func(float64, int64) float64 {
		return func(position float64, shotUnixSec int64) float64 {
			if shotUnixSec < 2000 {
				return position + 2
			}
			return position
		}
	})
	t.Cleanup(func() { SetGrindNormalizerSource(nil) })

	shot := comparableShot(1, "Kenya AA", "Niche Zero", "22", 18, "Espresso")
	shot["timestamp"] = int64(3000)
	before := comparableShot(2, "Kenya AA", "Niche Zero", "20", 18, "Espresso")
	before["timestamp"] = int64(1000)
	advice := ComputeComparativeGrindAdvice(shot, []Shot{shot, before})
	if advice == nil {
		t.Fatal("expected advice")
	}
	if advice.Type != "ok" || advice.BestGrindSetting != 22 {
		t.Fatalf("advice = %s at best %v, want ok at 22", advice.Type, advice.BestGrindSetting)
	}
	if len(advice.Siblings) != 1 || advice.Siblings[0].Grind != "22" {
		t.Fatalf("siblings = %+v, want one at grind 22", advice.Siblings)
	}
}

// TestComparativeAdvice_SiblingsRankedBestFirst: the ranked siblings carry
// id, grind label and score, best score first, the newer shot first on a tie.
func TestComparativeAdvice_SiblingsRankedBestFirst(t *testing.T) {
	m := newComparativeMatch(comparableShot(1, "Kenya AA", "Niche Zero", "20", 18, "Espresso"))
	if m == nil {
		t.Fatal("newComparativeMatch returned nil")
	}
	advice := m.advice([]comparableSibling{
		{shotID: 2, grind: 18, score: 70},
		{shotID: 3, grind: 20, score: 90},
		{shotID: 4, grind: 22.5, score: 70},
	}, "en")
	want := []ComparativeSibling{
		{ShotID: 3, Grind: "20", Score: 90},
		{ShotID: 4, Grind: "22.5", Score: 70},
		{ShotID: 2, Grind: "18", Score: 70},
	}
	if advice == nil || !reflect.DeepEqual(advice.Siblings, want) {
		t.Fatalf("siblings = %+v, want %+v", advice, want)
	}
}

// TestGrindDirection_NoScaleBoundary ports the "old fixed 0.6 without a scale"
// case of the deleted browser grindOnTarget (public-src/grind-scale.ts): a
// difference under 0.6 is on target, 0.6 exactly is not.
func TestGrindDirection_NoScaleBoundary(t *testing.T) {
	if got := grindDirection(0.59); got != "" {
		t.Errorf("grindDirection(0.59) = %q, want on target", got)
	}
	if got := grindDirection(-0.59); got != "" {
		t.Errorf("grindDirection(-0.59) = %q, want on target", got)
	}
	if got := grindDirection(0.6); got != "finer" {
		t.Errorf("grindDirection(0.6) = %q, want finer", got)
	}
	if got := grindDirection(-0.6); got != "coarser" {
		t.Errorf("grindDirection(-0.6) = %q, want coarser", got)
	}
}

// scoredShotData is a shot's table data that scores 100 (fullScoreShot's own
// datapoints), so a hand-inserted sibling comes back with a non-nil score.
func scoredShotData() map[string]any {
	return map[string]any{"datapoints": fullScoreShot(300)["datapoints"]}
}

// TestGetComparativeGrindAdvice_NoExtractionReturnsNil pins finding 1: a shot
// that extracted nothing gets no comparative advice (#2248), even though its
// siblings score. Service.GetComparativeGrindAdvice is what the page and MCP
// get_shot read, so the rule lives there too, not only in ShotGrindAdvice.
func TestGetComparativeGrindAdvice_NoExtractionReturnsNil(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	svc := NewService(repo)

	ann := func(grind string) map[string]any {
		return map[string]any{"coffee": "Kenya AA", "grinder": "Niche Zero", "grindSetting": grind, "dose": 18.0}
	}
	dur := int64(300)
	insertShot(t, sqlDB, 2, 1000, &dur, "Espresso", scoredShotData(), ann("20"))
	insertShot(t, sqlDB, 3, 2000, &dur, "Espresso", scoredShotData(), ann("20"))

	zero := make([]any, 20)
	times := make([]any, 20)
	for i := range zero {
		zero[i] = 0.0
		times[i] = float64(i) * 10
	}
	insertShot(t, sqlDB, 1, 3000, &dur, "Espresso", map[string]any{"datapoints": map[string]any{
		"pressure":   zero,
		"pumpFlow":   zero,
		"timeInShot": times,
	}}, ann("22"))

	shot, err := svc.GetByID(1)
	if err != nil || shot == nil {
		t.Fatalf("GetByID(1) = %v, %v", shot, err)
	}
	if got, err := svc.GetComparativeGrindAdvice(shot, "en"); err != nil || got != nil {
		t.Fatalf("advice = %+v, %v; want nil, nil", got, err)
	}
}

// TestComparativeLabel_RoundsWithoutScale pins finding 5: without a grinder
// scale the label is the shifted grind rounded to two decimals, not the raw
// float (20 - 42.3 + 44.1 prints as 21.800000000000004).
func TestComparativeLabel_RoundsWithoutScale(t *testing.T) {
	SetGrinderScaleSource(nil)
	t.Cleanup(func() { SetGrinderScaleSource(nil) })

	m := newComparativeMatch(comparableShot(1, "Kenya AA", "Niche Zero", "22", 18, "Espresso"))
	if m == nil {
		t.Fatal("newComparativeMatch returned nil")
	}
	if got := m.label(20 - 42.3 + 44.1); got != 21.8 {
		t.Errorf("label(20-42.3+44.1) = %v (%T), want 21.8", got, got)
	}
	// A whole setting keeps its plain-number shape, still a float64.
	if got := m.label(8); got != float64(8) {
		t.Errorf("label(8) = %v (%T), want 8 (float64)", got, got)
	}
}

// TestComparativeSibling_CarriesTimestampAndDuration pins finding 2: each
// ranked sibling carries its own shot's timestamp and duration, so the page
// can label a thumb whose shot is not in the loaded, paged list.
func TestComparativeSibling_CarriesTimestampAndDuration(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	svc := NewService(repo)

	ann := func(grind string) map[string]any {
		return map[string]any{"coffee": "Kenya AA", "grinder": "Niche Zero", "grindSetting": grind, "dose": 18.0}
	}
	dur := int64(250)
	insertShot(t, sqlDB, 2, 1000, &dur, "Espresso", scoredShotData(), ann("20"))
	insertShot(t, sqlDB, 1, 2000, &dur, "Espresso", scoredShotData(), ann("22"))

	shot, err := svc.GetByID(1)
	if err != nil || shot == nil {
		t.Fatalf("GetByID(1) = %v, %v", shot, err)
	}
	advice, err := svc.GetComparativeGrindAdvice(shot, "en")
	if err != nil {
		t.Fatalf("GetComparativeGrindAdvice: %v", err)
	}
	if advice == nil || len(advice.Siblings) != 1 {
		t.Fatalf("advice = %+v, want one sibling", advice)
	}
	if sib := advice.Siblings[0]; sib.ShotID != 2 || sib.Timestamp != 1000 || sib.Duration != 250 {
		t.Errorf("sibling = %+v, want shot 2 at ts 1000, 250 tenths", sib)
	}
}

// TestComparativeAdvice_RenamedGrinderMatchesByID (#2328): a sibling stored
// under the grinder's old name still compares when both shots carry the same
// grinder id, and a grinder with the same name but another id never does.
func TestComparativeAdvice_RenamedGrinderMatchesByID(t *testing.T) {
	shot := comparableShot(1, "Kenya AA", "Niche Zero", "20", 18, "Espresso")
	shot["annotation"].(map[string]any)["grinderId"] = float64(5)
	renamed := comparableShot(2, "Kenya AA", "Niche", "20", 18, "Espresso")
	renamed["annotation"].(map[string]any)["grinderId"] = float64(5)
	other := comparableShot(3, "Kenya AA", "Niche Zero", "20", 18, "Espresso")
	other["annotation"].(map[string]any)["grinderId"] = float64(6)
	advice := ComputeComparativeGrindAdvice(shot, []Shot{shot, renamed, other})
	if advice == nil {
		t.Fatal("expected advice from the renamed sibling")
	}
	if advice.SampleCount != 1 {
		t.Fatalf("SampleCount = %d, want 1 (only the same grinder id)", advice.SampleCount)
	}
}
