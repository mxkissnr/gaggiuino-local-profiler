package shots

import (
	"math"
	"reflect"
	"testing"
)

func TestStddev(t *testing.T) {
	if got := stddev(nil); got != 0 {
		t.Errorf("stddev(nil) = %v, want 0", got)
	}
	if got := stddev([]float64{5}); got != 0 {
		t.Errorf("stddev(single) = %v, want 0", got)
	}
	if got := stddev([]float64{2, 4, 4, 4, 5, 5, 7, 9}); got < 2.0 || got > 2.1 {
		t.Errorf("stddev(...) = %v, want ~2.0", got)
	}
}

func TestDetectChanneling(t *testing.T) {
	// A sharp pressure drop (>1.5 bar) within a 0-3s window, starting from
	// >=5 bar, is channeling.
	times := []float64{0, 1, 2, 3, 4, 5}
	pressuresChanneling := []float64{6, 6, 6, 3, 3, 3}
	if !detectChanneling(times, pressuresChanneling) {
		t.Error("expected channeling to be detected")
	}

	pressuresStable := []float64{6, 6.2, 6.1, 6.3, 6.2, 6.1}
	if detectChanneling(times, pressuresStable) {
		t.Error("expected no channeling for a stable pressure curve")
	}

	// Below 5 samples never counts as channeling, regardless of the curve.
	if detectChanneling(times[:4], []float64{6, 1, 6, 1}) {
		t.Error("expected <5 samples to never be flagged as channeling")
	}

	// A drop starting below 5 bar doesn't count.
	if detectChanneling(times, []float64{4, 4, 4, 1, 1, 1}) {
		t.Error("expected a drop starting below 5 bar to not be flagged")
	}

	// times shorter than pressures must not panic and must not false-positive.
	if detectChanneling(times[:2], pressuresChanneling) {
		t.Error("expected out-of-range time samples to be skipped, not flagged")
	}
}

func TestParseBrewRatioTarget(t *testing.T) {
	cases := []struct {
		in      string
		want    float64
		wantOK  bool
		comment string
	}{
		{"1:2.4", 2.4, true, "standard form"},
		{"1 : 2", 2, true, "spaced form"},
		{"", 0, false, "empty"},
		{"not a ratio", 0, false, "freeform notes"},
		{"2:1", 0, false, "wrong left side"},
		{"1:0", 0, false, "zero is no target (#2486)"},
		{"1:0.0", 0, false, "zero with decimals is no target (#2486)"},
	}
	for _, c := range cases {
		got, ok := parseBrewRatioTarget(c.in)
		if ok != c.wantOK || (ok && got != c.want) {
			t.Errorf("%s: parseBrewRatioTarget(%q) = (%v, %v), want (%v, %v)", c.comment, c.in, got, ok, c.want, c.wantOK)
		}
	}
}

// mkPoints builds a JSON-decoded-shape []any of float64, the same
// representation encoding/json produces for a JSON array of numbers —
// score.go's floatSlice expects exactly this shape.
func mkPoints(vals ...float64) []any {
	out := make([]any, len(vals))
	for i, v := range vals {
		out[i] = v
	}
	return out
}

// fullScoreShot builds a shot whose every scored dimension lands exactly
// on the top of its band, so the weighted total is a clean 100 — see the
// per-component comments for the arithmetic.
func fullScoreShot(durationTenths float64) Shot {
	pressure := make([]any, 20)
	temperature := make([]any, 10)
	timeInShot := make([]any, 20)
	for i := range pressure {
		pressure[i] = 80.0 // /10 = 8.0 bar, inside [7, 9.5] -> 100
		timeInShot[i] = float64(i) * 10
	}
	for i := range temperature {
		temperature[i] = 900.0 // /10 = 90.0C, stddev 0 -> stab 100, inside [90,96] -> acc 100
	}
	return Shot{
		"duration": durationTenths, // /10 = 30s, inside [25,35] -> 100
		"datapoints": map[string]any{
			"pressure":    pressure,
			"temperature": temperature,
			"timeInShot":  timeInShot,
			"weight":      mkPoints(0, 450), // /10 max = 45
		},
		"annotation": map[string]any{
			"dose": 18.0, // 45/18 = 2.5, inside [1.8,2.5] -> 100
		},
	}
}

func TestCalcShotScoreDetail_FullScore(t *testing.T) {
	shot := fullScoreShot(300)
	detail := CalcShotScoreDetail(shot, nil)
	if detail.Score == nil {
		t.Fatal("expected a non-nil score")
	}
	if *detail.Score != 100 {
		t.Errorf("score = %d, want 100", *detail.Score)
	}
	if detail.UsedBeanTarget {
		t.Error("expected usedBeanTarget = false with no bean")
	}
}

func TestCalcShotScoreDetail_NilShot(t *testing.T) {
	detail := CalcShotScoreDetail(nil, nil)
	if detail.Score != nil {
		t.Errorf("expected nil score for a nil shot, got %v", *detail.Score)
	}
}

func TestCalcShotScoreDetail_InsufficientPressureSamples(t *testing.T) {
	shot := Shot{
		"duration": 300.0,
		"datapoints": map[string]any{
			"pressure": mkPoints(80, 80, 80), // only 3 samples >= 5 bar -> "not enough data"
		},
	}
	detail := CalcShotScoreDetail(shot, nil)
	if detail.Score != nil {
		t.Errorf("expected nil score with <=3 pressure samples, got %d", *detail.Score)
	}
}

func TestCalcShotScoreDetail_BeanTargetUsedOnlyWhenBeanPassed(t *testing.T) {
	shot := fullScoreShot(300)
	beanTemp := 90.0
	bean := &Bean{BrewTempC: &beanTemp}

	withoutBean := CalcShotScoreDetail(shot, nil)
	withBean := CalcShotScoreDetail(shot, bean)

	if withoutBean.UsedBeanTarget {
		t.Error("expected usedBeanTarget = false without a bean")
	}
	// The shot has no targetTemperature curve, so a bean's brewTempC is
	// used as the accuracy target instead of the generic 90-96 band.
	if !withBean.UsedBeanTarget {
		t.Error("expected usedBeanTarget = true when a bean with brewTempC is passed and no target curve exists")
	}
}

func TestCalcShotScoreDetail_BeanRatioTargetUsed(t *testing.T) {
	shot := fullScoreShot(300)
	bean := &Bean{BrewRatio: "1:2.5"} // matches the shot's actual 45/18=2.5 ratio exactly
	detail := CalcShotScoreDetail(shot, bean)
	if !detail.UsedBeanTarget {
		t.Error("expected usedBeanTarget = true when the bean has a parseable brewRatio")
	}
	if detail.Score == nil || *detail.Score != 100 {
		t.Errorf("score = %v, want 100 (dev=0 from bean ratio target)", detail.Score)
	}
}

// TestCalcShotScoreDetail_ZeroBeanRatioIsNoTarget covers #2486: a bean
// stored with "1:0" (saved before the bean API refused it, or restored from
// a backup) scores the ratio against the generic band, exactly like a shot
// without a bean, instead of against a target of 0.
func TestCalcShotScoreDetail_ZeroBeanRatioIsNoTarget(t *testing.T) {
	withoutBean := CalcShotScoreDetail(fullScoreShot(300), nil)
	withZero := CalcShotScoreDetail(fullScoreShot(300), &Bean{BrewRatio: "1:0"})
	if withZero.UsedBeanTarget {
		t.Error("expected usedBeanTarget = false for a bean ratio of 1:0")
	}
	if withZero.Score == nil || withoutBean.Score == nil || *withZero.Score != *withoutBean.Score {
		t.Errorf("score with a 1:0 bean = %v, want the score without a bean %v", withZero.Score, withoutBean.Score)
	}
	ratio := componentByName(t, withZero.Components, "ratio")
	if ratio.Target != "generic" {
		t.Errorf("ratio target = %q, want generic", ratio.Target)
	}
	if _, ok := ratio.Inputs["target_ratio"]; ok {
		t.Errorf("ratio inputs carry a target_ratio for a 1:0 bean: %+v", ratio.Inputs)
	}
}

// TestCalcShotScoreDetail_DurationAsInt64 pins that shot["duration"] works
// scored the same whether it's a float64 (as tests build it by hand) or an
// int64 (as hydrateRow actually stores it, scanned straight off the shots
// table's INTEGER column) — see toFloat's doc comment.
func TestCalcShotScoreDetail_DurationAsInt64(t *testing.T) {
	shot := fullScoreShot(300)
	shot["duration"] = int64(300)
	detail := CalcShotScoreDetail(shot, nil)
	if detail.Score == nil || *detail.Score != 100 {
		t.Errorf("score with int64 duration = %v, want 100", detail.Score)
	}
}

func TestCalcShotScore_WrapsDetail(t *testing.T) {
	shot := fullScoreShot(300)
	score := CalcShotScore(shot, nil)
	if score == nil || *score != 100 {
		t.Errorf("CalcShotScore = %v, want 100", score)
	}
}

func componentByName(t *testing.T, components []ScoreComponent, name string) *ScoreComponent {
	t.Helper()
	for i := range components {
		if components[i].Name == name {
			return &components[i]
		}
	}
	t.Fatalf("no %q component in %+v", name, components)
	return nil
}

func TestCalcShotScoreDetail_Components(t *testing.T) {
	detail := CalcShotScoreDetail(fullScoreShot(300), nil)
	if detail.Score == nil {
		t.Fatal("expected a non-nil score")
	}
	wantNames := []string{"pressure", "temperature", "duration", "ratio", "channeling"}
	wantWeights := []int{25, 20, 20, 20, 15}
	if len(detail.Components) != len(wantNames) {
		t.Fatalf("components = %d, want %d: %+v", len(detail.Components), len(wantNames), detail.Components)
	}
	var sumScoreWeight, sumWeight int
	for i, c := range detail.Components {
		if c.Name != wantNames[i] {
			t.Errorf("component %d name = %q, want %q", i, c.Name, wantNames[i])
		}
		if c.Weight != wantWeights[i] {
			t.Errorf("component %d weight = %d, want %d", i, c.Weight, wantWeights[i])
		}
		if c.Target != "generic" {
			t.Errorf("component %d target = %q, want generic", i, c.Target)
		}
		sumScoreWeight += c.Score * c.Weight
		sumWeight += c.Weight
	}
	if got := jsRound(float64(sumScoreWeight) / float64(sumWeight)); got != *detail.Score {
		t.Errorf("weighted component average = %d, want score %d", got, *detail.Score)
	}
	if got := componentByName(t, detail.Components, "pressure").Inputs["avg_pressure_bar"]; got != 8 {
		t.Errorf("avg_pressure_bar = %v, want 8", got)
	}
	if got := componentByName(t, detail.Components, "duration").Inputs["seconds"]; got != 30 {
		t.Errorf("seconds = %v, want 30", got)
	}
	if got := componentByName(t, detail.Components, "channeling").Inputs["detected"]; got != 0 {
		t.Errorf("detected = %v, want 0", got)
	}
}

func TestCalcShotScoreDetail_ComponentsBeanRatioTarget(t *testing.T) {
	shot := fullScoreShot(300)
	bean := &Bean{BrewRatio: "1:2.5"}
	detail := CalcShotScoreDetail(shot, bean)
	ratio := componentByName(t, detail.Components, "ratio")
	if ratio.Target != "bean" {
		t.Errorf("ratio target = %q, want bean", ratio.Target)
	}
	if got := ratio.Inputs["target_ratio"]; got != 2.5 {
		t.Errorf("target_ratio = %v, want 2.5", got)
	}
}

func TestCalcShotScoreDetail_ComponentsProfileTempTarget(t *testing.T) {
	shot := fullScoreShot(300)
	shot["datapoints"].(map[string]any)["targetTemperature"] = mkPoints(900, 900, 900, 900, 900, 900)
	detail := CalcShotScoreDetail(shot, nil)
	temp := componentByName(t, detail.Components, "temperature")
	if temp.Target != "profile" {
		t.Errorf("temperature target = %q, want profile", temp.Target)
	}
	if got := temp.Inputs["target_temp_c"]; got != 90 {
		t.Errorf("target_temp_c = %v, want 90", got)
	}
}

func TestCalcShotScoreDetail_NilScoreHasNilComponents(t *testing.T) {
	if got := CalcShotScoreDetail(nil, nil).Components; got != nil {
		t.Errorf("nil-shot components = %v, want nil", got)
	}
	shot := Shot{
		"duration": 300.0,
		"datapoints": map[string]any{
			"pressure": mkPoints(80, 80, 80), // only 3 samples >= 5 bar
		},
	}
	if got := CalcShotScoreDetail(shot, nil).Components; got != nil {
		t.Errorf("insufficient-pressure components = %v, want nil", got)
	}
}

// ── #1538: sub-5-bar shots ────────────────────────────────────────────────

// profileWithPhases builds the embedded-profile shape hydrateRow produces for
// a Gaggiuino shot (a map[string]any), one phase per given type in order.
func profileWithPhases(types ...string) map[string]any {
	phases := make([]any, len(types))
	for i, name := range types {
		phases[i] = map[string]any{"type": name}
	}
	return map[string]any{"phases": phases}
}

// sub5Shot builds a shot whose flat pressure never reaches 5 bar: every
// sample records barTenths with targetTenths as its target and phaseIdx as
// its phase. profile is attached only when non-nil.
func sub5Shot(barTenths, targetTenths float64, phaseIdx []float64, profile map[string]any) Shot {
	n := len(phaseIdx)
	pressure := make([]any, n)
	target := make([]any, n)
	idx := make([]any, n)
	for i := 0; i < n; i++ {
		pressure[i] = barTenths
		target[i] = targetTenths
		idx[i] = phaseIdx[i]
	}
	shot := Shot{
		"duration": 300.0, // 30 s, so the duration part also scores
		"datapoints": map[string]any{
			"pressure":       pressure,
			"targetPressure": target,
			"phaseIndex":     idx,
		},
	}
	if profile != nil {
		shot["profile"] = profile
	}
	return shot
}

// #1538 (a): a shot that reaches 5 bar must score exactly as before and carry
// no pressure note.
func TestCalcShotScoreDetail_HighPressureUnchanged(t *testing.T) {
	detail := CalcShotScoreDetail(fullScoreShot(300), nil)
	if detail.Score == nil || *detail.Score != 100 {
		t.Fatalf("score = %v, want 100", detail.Score)
	}
	if detail.PressureNote != "" {
		t.Errorf("pressure note = %q, want empty for a >=5-bar shot", detail.PressureNote)
	}
	p := componentByName(t, detail.Components, "pressure")
	if p.Target != "generic" || p.Inputs["avg_pressure_bar"] != 8 {
		t.Errorf("pressure = %+v, want the fixed generic band on 8 bar", p)
	}
}

// #1538 (b): a flat 4-bar profile that hits its own 4-bar target gets full
// marks on pressure, measured only over its PRESSURE-phase samples.
func TestCalcShotScoreDetail_Sub5BarProfileHit(t *testing.T) {
	shot := sub5Shot(40, 40, []float64{0, 1, 1, 1, 1, 1, 1, 1}, profileWithPhases("FLOW", "PRESSURE"))
	detail := CalcShotScoreDetail(shot, nil)
	if detail.Score == nil {
		t.Fatal("expected a score for a flat 4-bar shot")
	}
	if detail.PressureNote != PressureNoteProfile {
		t.Errorf("pressure note = %q, want %q", detail.PressureNote, PressureNoteProfile)
	}
	p := componentByName(t, detail.Components, "pressure")
	if p.Target != "profile" || p.Score != 100 {
		t.Errorf("pressure = %+v, want profile target at 100 (perfect tracking)", p)
	}
	if got := p.Inputs["pressure_mae_bar"]; got != 0 {
		t.Errorf("pressure_mae_bar = %v, want 0", got)
	}
	if got := p.Inputs["samples"]; got != 7 {
		t.Errorf("samples = %v, want 7 (the FLOW-phase sample is excluded)", got)
	}
}

// #1538 (c): an 8-bar pressure target the shot only reaches 4.5 bar on scores
// low: MAE 3.5 bar -> 100 - 20*(3.5-0.5) = 40.
func TestCalcShotScoreDetail_Sub5BarProfileMiss(t *testing.T) {
	shot := sub5Shot(45, 80, []float64{0, 1, 1, 1, 1, 1}, profileWithPhases("FLOW", "PRESSURE"))
	detail := CalcShotScoreDetail(shot, nil)
	if detail.Score == nil {
		t.Fatal("expected a score")
	}
	p := componentByName(t, detail.Components, "pressure")
	if p.Score != 40 {
		t.Errorf("pressure score = %d, want 40", p.Score)
	}
	if got := p.Inputs["pressure_mae_bar"]; got != 3.5 {
		t.Errorf("pressure_mae_bar = %v, want 3.5", got)
	}
	if detail.PressureNote != PressureNoteProfile {
		t.Errorf("pressure note = %q, want %q", detail.PressureNote, PressureNoteProfile)
	}
}

// #1538 (d): a FLOW-only profile (lever/flow style) is not penalised against
// a limit: targetPressure in a FLOW phase is a ceiling, so pressure is left
// out and the remaining weights redistribute.
func TestCalcShotScoreDetail_Sub5BarFlowOnlyOmitsPressure(t *testing.T) {
	shot := sub5Shot(40, 80, []float64{0, 1, 1, 1, 1}, profileWithPhases("FLOW", "FLOW"))
	detail := CalcShotScoreDetail(shot, nil)
	if detail.Score == nil {
		t.Fatal("expected a score even without a pressure part")
	}
	if detail.PressureNote != PressureNoteOmitted {
		t.Errorf("pressure note = %q, want %q", detail.PressureNote, PressureNoteOmitted)
	}
	for _, c := range detail.Components {
		if c.Name == "pressure" {
			t.Fatalf("expected no pressure component against a FLOW limit, got %+v", c)
		}
	}
}

// #1538 (e): a sub-5-bar shot with no phase data at all still scores, with
// the pressure part left out and the reason recorded.
func TestCalcShotScoreDetail_Sub5BarNoPhaseDataOmitsPressure(t *testing.T) {
	shot := Shot{
		"duration":   300.0,
		"datapoints": map[string]any{"pressure": mkPoints(40, 40, 40, 40, 40, 40)},
	}
	detail := CalcShotScoreDetail(shot, nil)
	if detail.Score == nil {
		t.Fatal("expected a score for a sub-5-bar shot with a pressure curve")
	}
	if detail.PressureNote != PressureNoteOmitted {
		t.Errorf("pressure note = %q, want %q", detail.PressureNote, PressureNoteOmitted)
	}
	for _, c := range detail.Components {
		if c.Name == "pressure" {
			t.Fatalf("expected no pressure component without phase data, got %+v", c)
		}
	}
}

// #1538: the gate is "is there a pressure curve", not "did it reach 5 bar".
func TestCalcShotScoreDetail_GateIsAnyPressureCurve(t *testing.T) {
	three := Shot{"datapoints": map[string]any{"pressure": mkPoints(40, 40, 40)}}
	if got := CalcShotScoreDetail(three, nil).Score; got != nil {
		t.Errorf("3 samples -> score %d, want nil", *got)
	}
	four := Shot{
		"duration":   300.0,
		"datapoints": map[string]any{"pressure": mkPoints(40, 40, 40, 40)},
	}
	if got := CalcShotScoreDetail(four, nil).Score; got == nil {
		t.Error("4 sub-5-bar samples should score, got nil")
	}
}

// #1688: a failed thermocouple read is stored as exactly 0, so a stable series
// with isolated zero samples must still score the temperature part full marks.
func TestCalcShotScoreDetail_TemperatureDropoutsIgnored(t *testing.T) {
	shot := fullScoreShot(300)
	shot["datapoints"].(map[string]any)["temperature"] = mkPoints(900, 0, 900, 900, 0, 900, 900, 900, 0, 900)
	detail := CalcShotScoreDetail(shot, nil)
	if detail.Score == nil || *detail.Score != 100 {
		t.Fatalf("score = %v, want 100", detail.Score)
	}
	if temp := componentByName(t, detail.Components, "temperature"); temp.Score != 100 {
		t.Errorf("temperature component = %d, want 100", temp.Score)
	}
}

// #1688: once the zero dropouts are dropped, fewer than 6 valid temperature
// samples remain, so the temperature part is left out (the existing > 5 gate).
func TestCalcShotScoreDetail_TemperatureOmittedWhenTooManyDropouts(t *testing.T) {
	shot := fullScoreShot(300)
	shot["datapoints"].(map[string]any)["temperature"] = mkPoints(900, 0, 0, 900, 0, 900, 0, 900, 0, 900)
	detail := CalcShotScoreDetail(shot, nil)
	for _, c := range detail.Components {
		if c.Name == "temperature" {
			t.Fatalf("expected no temperature component, got %+v", c)
		}
	}
}

// legacyDurationScore is the pre-#1504 generic duration band, copied
// verbatim (score.go's switch before the window was threaded in). The
// {25,35} window must reproduce it byte-for-byte.
func legacyDurationScore(secs float64) float64 {
	switch {
	case secs >= 25 && secs <= 35:
		return 100
	case (secs >= 20 && secs < 25) || (secs > 35 && secs <= 42):
		return 82
	case secs > 42 && secs <= 55:
		return 62
	case secs < 20:
		return math.Max(15, 70-(20-secs)*5)
	default:
		return math.Max(15, 62-(secs-55)*3)
	}
}

// TestDurationScore_DefaultWindowEqualsLegacyBand pins that the generic
// window {25,35} scores every duration exactly as the pre-#1504 band did,
// and that a shot scored with that window scores like the bean-only path.
func TestDurationScore_DefaultWindowEqualsLegacyBand(t *testing.T) {
	for i := abortedShotS * 10; i <= 1200; i++ {
		secs := float64(i) / 10
		if got, want := durationScore(secs, 25, 35), legacyDurationScore(secs); got != want {
			t.Fatalf("durationScore(%v, 25, 35) = %v, want %v", secs, got, want)
		}
		shot := fullScoreShot(float64(i))
		withWindow := CalcShotScoreTargets(shot, ScoreTargets{Time: &TimeTarget{MinS: 25, MaxS: 35}})
		classic := CalcShotScoreDetail(shot, nil)
		if withWindow.Score == nil || classic.Score == nil {
			t.Fatalf("duration %v: expected scores", secs)
		}
		if *withWindow.Score != *classic.Score {
			t.Fatalf("duration %v: window score = %d, classic = %d", secs, *withWindow.Score, *classic.Score)
		}
	}
}

// TestCalcShotScoreTargets_WindowEdges pins the window curve at its edges:
// a {40,48} window moves 82 to 37..39s and 48..55s, 62 to 56..68s and the
// falloff to the new far edges.
func TestCalcShotScoreTargets_WindowEdges(t *testing.T) {
	cases := []struct {
		seconds float64
		want    int
	}{
		{45, 100},
		{37, 82},
		{33, 60},
		{29, 40},
		{50, 82},
		{60, 62},
		{70, 56},
	}
	window := &TimeTarget{MinS: 40, MaxS: 48}
	for _, tc := range cases {
		detail := CalcShotScoreTargets(fullScoreShot(tc.seconds*10), ScoreTargets{Time: window})
		comp, ok := durationComponent(detail)
		if !ok {
			t.Fatalf("%vs: no duration component in %+v", tc.seconds, detail)
		}
		if comp.Score != tc.want {
			t.Errorf("%vs: duration score = %d, want %d", tc.seconds, comp.Score, tc.want)
		}
		if comp.Target != "profile" {
			t.Errorf("%vs: duration target = %q, want profile", tc.seconds, comp.Target)
		}
		if got := comp.Inputs["min_s"]; got != 40 {
			t.Errorf("%vs: min_s = %v, want 40", tc.seconds, got)
		}
		if got := comp.Inputs["max_s"]; got != 48 {
			t.Errorf("%vs: max_s = %v, want 48", tc.seconds, got)
		}
	}
}

// TestCalcShotScoreTargets_NoWindowIsClassic pins that a ScoreTargets with
// no window scores exactly like the legacy bean-only entry point.
func TestCalcShotScoreTargets_NoWindowIsClassic(t *testing.T) {
	temp := 93.0
	beans := []*Bean{nil, {BrewTempC: &temp, BrewRatio: "1:2.5"}}
	for _, bean := range beans {
		shot := fullScoreShot(300)
		got := CalcShotScoreTargets(shot, ScoreTargets{Bean: bean})
		want := CalcShotScoreDetail(shot, bean)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("no-window score = %+v, want %+v", got, want)
		}
		comp, ok := durationComponent(got)
		if !ok {
			t.Fatalf("no duration component in %+v", got)
		}
		if comp.Target != "generic" {
			t.Errorf("duration target = %q, want generic", comp.Target)
		}
		if _, ok := comp.Inputs["min_s"]; ok {
			t.Error("generic duration inputs carry min_s")
		}
		if _, ok := comp.Inputs["max_s"]; ok {
			t.Error("generic duration inputs carry max_s")
		}
	}
}

// durationComponent returns the duration part of a detail.
func durationComponent(detail ScoreDetail) (ScoreComponent, bool) {
	for _, c := range detail.Components {
		if c.Name == "duration" {
			return c, true
		}
	}
	return ScoreComponent{}, false
}

// pumplessShot builds the shot a phase-less profile records on Gaggiuino
// main-7cb0a86 (#2242): residual pressure fading to 0, pump flow and water
// pumped at 0 throughout, no scale, and a flat 1 C temperature and target.
func pumplessShot() Shot {
	zeros := mkPoints(0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	return Shot{
		"duration": 273.0,
		"datapoints": map[string]any{
			"pressure":          mkPoints(3, 3, 3, 2, 2, 2, 1, 1, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0),
			"pumpFlow":          zeros,
			"waterPumped":       zeros,
			"shotWeight":        zeros,
			"temperature":       mkPoints(10, 10, 10, 10, 10, 10, 10, 10, 10, 10, 10, 10, 10, 10, 10, 10, 10, 10, 10, 10),
			"targetTemperature": mkPoints(10, 10, 10, 10, 10, 10, 10, 10, 10, 10, 10, 10, 10, 10, 10, 10, 10, 10, 10, 10),
			"timeInShot":        mkPoints(0, 10, 20, 30, 40, 50, 60, 70, 80, 90, 100, 110, 120, 130, 140, 150, 160, 170, 180, 190),
		},
	}
}

// #2242: the ground-truth shot from a dev install on Gaggiuino main-7cb0a86 —
// a blind shot with a phase-less profile. It recorded only residual pressure,
// pump flow / water pumped / weight at 0 throughout, and a flat 1 C
// temperature and target, and it scored 100 before this rule.
func TestPumpNeverRanIsNotScored(t *testing.T) {
	shot := pumplessShot()
	detail := CalcShotScoreTargets(shot, ScoreTargets{})
	if detail.Score != nil {
		t.Fatalf("score = %d, want nil for a shot in which the pump never ran", *detail.Score)
	}
	if len(detail.Components) != 0 {
		t.Errorf("components = %+v, want none for an unscored shot", detail.Components)
	}
	if got := scoreWithAdherence(shot, ScoreTargets{}).Score; got != nil {
		t.Errorf("adherence score = %d, want nil for a shot in which the pump never ran", *got)
	}
}

// #2242: the rule only fires when no water moved at all — a shot with pump
// flow at 0 but a scale reading above 0 is still scored (a GaggiMate shot
// without pump-flow data at all is too).
func TestNoWaterMovedKeepsAShotWithWeight(t *testing.T) {
	shot := pumplessShot()
	shot["datapoints"].(map[string]any)["shotWeight"] = mkPoints(0, 300) // 30 g
	if got := CalcShotScoreTargets(shot, ScoreTargets{}).Score; got == nil {
		t.Error("a shot with a 30 g scale reading should still score, got nil")
	}
}

func TestCalcShotScoreTargets_AbortedShotHasNoScore(t *testing.T) {
	if got := CalcShotScoreTargets(fullScoreShot(79), ScoreTargets{}); got.Score != nil {
		t.Fatalf("7.9 s: score = %d, want nil", *got.Score)
	}
	for _, tenths := range []float64{80, 0} {
		if got := CalcShotScoreTargets(fullScoreShot(tenths), ScoreTargets{}); got.Score == nil {
			t.Fatalf("duration %v: score = nil, want a score", tenths)
		}
	}
}

func TestCalcShotScoreTargets_TimeMissCapsScore(t *testing.T) {
	cases := []struct {
		tenths float64
		window *TimeTarget
		want   int
	}{
		{300, nil, 100},
		{200, nil, 74},
		{150, nil, 59},
		{450, nil, 74},
		{550, nil, 59},
		{450, &TimeTarget{MinS: 40, MaxS: 48}, 100},
		{700, &TimeTarget{MinS: 40, MaxS: 48}, 59},
	}
	for _, c := range cases {
		got := CalcShotScoreTargets(fullScoreShot(c.tenths), ScoreTargets{Time: c.window})
		if got.Score == nil || *got.Score != c.want {
			t.Errorf("duration %v window %+v: score = %v, want %d", c.tenths, c.window, got.Score, c.want)
		}
	}
}

func TestCalcShotScoreTargets_PhaseTimeLeavesDurationOut(t *testing.T) {
	shot := fullScoreShot(650)
	shot["datapoints"].(map[string]any)["finalExitReason"] = 5
	got := CalcShotScoreTargets(shot, ScoreTargets{})
	if got.Score == nil || *got.Score != 100 {
		t.Fatalf("phase-time shot: score = %v, want 100", got.Score)
	}
	if _, ok := durationComponent(got); ok {
		t.Fatalf("phase-time shot: duration part present in %+v", got.Components)
	}
	shot["datapoints"].(map[string]any)["finalExitReason"] = 1
	if got := CalcShotScoreTargets(shot, ScoreTargets{}); got.Score == nil || *got.Score != 59 {
		t.Fatalf("weight-stopped 65 s shot: score = %v, want 59", got.Score)
	}
}
