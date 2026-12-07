package shots

// Golden test for the shot score: every case in the synthetic fixture
// (test/fixtures/score-parity.json) must score exactly its expected total.
// The fixture started as the shared check between this scorer and a
// TypeScript copy (#1622); since #2310 Go is the only scorer and the fixture
// is a plain golden file. score_version_test.go pins its expected scores.

import (
	"encoding/json"
	"os"
	"testing"
)

type parityBean struct {
	BrewTempC *float64 `json:"brewTempC"`
	BrewRatio string   `json:"brewRatio"`
}

// parityTimeTarget is the fixture's case-level duration window (#1504).
type parityTimeTarget struct {
	MinS int `json:"minS"`
	MaxS int `json:"maxS"`
}

type parityCase struct {
	Name       string            `json:"name"`
	Shot       map[string]any    `json:"shot"`
	Bean       *parityBean       `json:"bean"`
	TimeTarget *parityTimeTarget `json:"timeTarget"`
	Expected   *int              `json:"expected"`
}

func loadScoreParityCases(t *testing.T) []parityCase {
	t.Helper()
	raw, err := os.ReadFile("../../../test/fixtures/score-parity.json")
	if err != nil {
		t.Fatalf("read score parity fixture: %v", err)
	}
	var cases []parityCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatalf("parse score parity fixture: %v", err)
	}
	if len(cases) == 0 {
		t.Fatal("score parity fixture has no cases")
	}
	return cases
}

// profileWindowParityCases are the #1504 cases that must exist in the shared
// fixture: a profile window (40-48 s) on target, fast and long, plus a control
// with no window that keeps the generic 25-35 band.
var profileWindowParityCases = []string{
	"profile window 40-48: 45 s is on target",
	"profile window 40-48: 29 s runs fast",
	"profile window 40-48: 70 s runs long",
	"no window: 29 s keeps the generic band",
}

// noWaterParityCases are the #2242 cases that must exist in the shared
// fixture: a shot in which the pump never ran (unscored), the same residual
// pressure with the pump running (still scored), and a shot with no pump-flow
// series at all (keeps its pre-#2242 score).
var noWaterParityCases = []string{
	"pump never ran (#2242)",
	"residual pressure but the pump ran (#2242)",
	"pump flow series missing keeps today's score (#2242)",
}

// TestScoreParityFixture scores every fixture case against its expected
// total, including the per-profile time window (#1504).
func TestScoreParityFixture(t *testing.T) {
	cases := loadScoreParityCases(t)
	seen := make(map[string]bool, len(cases))
	for _, c := range cases {
		seen[c.Name] = true
	}
	for _, name := range profileWindowParityCases {
		if !seen[name] {
			t.Fatalf("score parity fixture is missing the #1504 case %q", name)
		}
	}
	for _, name := range noWaterParityCases {
		if !seen[name] {
			t.Fatalf("score parity fixture is missing the #2242 case %q", name)
		}
	}

	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			var bean *Bean
			if c.Bean != nil {
				bean = &Bean{BrewTempC: c.Bean.BrewTempC, BrewRatio: c.Bean.BrewRatio}
			}
			var tt *TimeTarget
			if c.TimeTarget != nil {
				tt = &TimeTarget{MinS: c.TimeTarget.MinS, MaxS: c.TimeTarget.MaxS}
			}
			detail := CalcShotScoreTargets(Shot(c.Shot), ScoreTargets{Bean: bean, Time: tt})
			switch {
			case c.Expected == nil:
				if detail.Score != nil {
					t.Errorf("score = %d, want null", *detail.Score)
				}
			case detail.Score == nil:
				t.Errorf("score = null, want %d", *c.Expected)
			case *detail.Score != *c.Expected:
				t.Errorf("score = %d, want %d", *detail.Score, *c.Expected)
			}
		})
	}
}

// TestNoExtractionMatchesParityFixture: over every fixture case a shot has no
// score exactly when it has no extraction (#2248) or is aborted (#2272); the
// no-extraction part is the rule GET /api/shots/{id} serves as noExtraction
// (#2310). The per-case check is the invariant, so a new unscored fixture case
// needs no edit here (#2330).
func TestNoExtractionMatchesParityFixture(t *testing.T) {
	for _, c := range loadScoreParityCases(t) {
		got := noExtraction(extractScoreSeries(c.Shot["datapoints"])) || isAbortedShot(Shot(c.Shot))
		if got != (c.Expected == nil) {
			t.Errorf("%s: noExtraction or aborted = %v, want %v", c.Name, got, c.Expected == nil)
		}
	}
}

// TestNoExtraction_UnscoredByEveryRegisteredModel: with the dev models
// registered, no model scores a fixture case in which nothing was extracted,
// so the score, the served noExtraction hint and the grind advice's "nothing
// extracted" verdict agree for every real model (#2330).
func TestNoExtraction_UnscoredByEveryRegisteredModel(t *testing.T) {
	t.Cleanup(RegisterDevScoreModels())
	for _, m := range loadScoreModels() {
		for _, c := range loadScoreParityCases(t) {
			if !noExtraction(extractScoreSeries(c.Shot["datapoints"])) {
				continue
			}
			if got := m.Score(Shot(c.Shot), ScoreTargets{}).Score; got != nil {
				t.Errorf("model %s, %s: score = %d, want null (nothing extracted)", m.ID, c.Name, *got)
			}
		}
	}
}

// TestNoExtraction_Rules: 4 pressure samples above 0 are needed, and a pump
// that ran when a pump-flow series is recorded (#1538, #2242).
func TestNoExtraction_Rules(t *testing.T) {
	pressure := []any{40.0, 40.0, 40.0, 40.0}
	zeros := []any{0.0, 0.0, 0.0, 0.0}
	cases := []struct {
		name string
		dp   any
		want bool
	}{
		{"no datapoints", nil, true},
		{"three pressure samples", map[string]any{"pressure": []any{40.0, 40.0, 40.0}}, true},
		{"four pressure samples", map[string]any{"pressure": pressure}, false},
		{"pump never ran", map[string]any{"pressure": pressure, "pumpFlow": zeros, "waterPumped": zeros}, true},
		{"weight rose", map[string]any{"pressure": pressure, "pumpFlow": zeros, "shotWeight": []any{0.0, 0.0, 0.0, 12.0}}, false},
		{"pump ran once", map[string]any{"pressure": pressure, "pumpFlow": []any{0.0, 5.0, 0.0, 0.0}}, false},
	}
	for _, c := range cases {
		if got := noExtraction(extractScoreSeries(c.dp)); got != c.want {
			t.Errorf("%s: noExtraction = %v, want %v", c.name, got, c.want)
		}
	}
}
