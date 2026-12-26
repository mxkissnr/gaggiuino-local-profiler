package shots

import "testing"

// #2602: a machine that measures no pressure still gets a grind verdict from
// the time; the score needs a pressure curve, and a shot in which no water
// moved stays "nothing extracted".
func TestShotWithoutPressureSeries(t *testing.T) {
	series := func(v float64) []any { return []any{v, v, v, v, v} }
	times := []any{0.0, 50.0, 100.0, 150.0, 200.0}
	shot := Shot{"duration": 200.0, "datapoints": map[string]any{"timeInShot": times, "temperature": series(930)}}
	if a := ShotGrindAdvice(shot, ScoreTargets{}, "en"); a == nil || a.Type != "finer" {
		t.Errorf("advice of a 20 s shot without pressure = %+v, want finer", a)
	}
	if nothingExtracted(extractScoreSeries(shot["datapoints"])) {
		t.Error("a shot without a pressure series was reported as nothing extracted")
	}
	if d := CalcShotScoreDetail(shot, nil); d.Score != nil {
		t.Errorf("score without pressure = %v, want none", *d.Score)
	}
	dry := map[string]any{"timeInShot": times, "pumpFlow": series(0), "waterPumped": series(0), "shotWeight": series(0)}
	if !nothingExtracted(extractScoreSeries(dry)) {
		t.Error("a shot in which no water moved was not reported as nothing extracted")
	}
}
