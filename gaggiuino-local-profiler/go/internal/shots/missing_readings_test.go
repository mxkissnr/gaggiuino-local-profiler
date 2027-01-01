package shots

import (
	stdjson "encoding/json"
	"math"
	"testing"
)

// gapShot is a 30 s shot at 10 readings per second: 2 bar, from 6 s on 9 bar,
// and from dropAt on 6 bar (0 = no drop). Readings in [from, to) are missing.
func gapShot(from, to, dropAt float64) map[string]any {
	var times, pressure, flow []any
	for i := 0; i <= 300; i++ {
		t := float64(i) / 10
		p := 90.0
		switch {
		case t < 6:
			p = 20
		case dropAt > 0 && t >= dropAt:
			p = 60
		}
		times, flow = append(times, float64(i)), append(flow, 20.0)
		if t >= from && t < to {
			pressure = append(pressure, nil)
		} else {
			pressure = append(pressure, p)
		}
	}
	return map[string]any{"timeInShot": times, "pressure": pressure, "pumpFlow": flow}
}

// #2693: a missing reading (null, open interface) must not move the later ones
// to an earlier time.
func TestMissingReadingsKeepTheirPlace(t *testing.T) {
	for _, tc := range []struct {
		name             string
		from, to, dropAt float64
		channeling       bool
	}{
		{"no gap", 0, 0, 0, false},
		{"gap at the start", 0, 2, 0, false},
		{"gap in the preinfusion", 3, 5, 0, false},
		{"gap in the extraction", 15, 20, 0, false},
		{"gap at the end", 28, 31, 0, false},
		{"drop after a gap at the start", 0, 2, 20, true},
		{"one reading missing in the drop", 20, 20.1, 20, true},
		{"5 s missing in the drop", 17, 22, 20, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dp := gapShot(tc.from, tc.to, tc.dropAt)
			raw, err := stdjson.Marshal(dp)
			if err != nil {
				t.Fatal(err)
			}
			for shape, v := range map[string]any{"map": dp, "raw": stdjson.RawMessage(raw)} {
				shot := Shot{"datapoints": v, "duration": int64(300)}
				m := ComputeShotMetrics(shot)
				if !m.HasPhases || m.PreinfusionSecs != 6 || m.ExtractionSecs != 24 {
					t.Errorf("%s: preinfusion %v, extraction %v; want 6 and 24", shape, m.PreinfusionSecs, m.ExtractionSecs)
				}
				if m.Channeling != tc.channeling {
					t.Errorf("%s: channeling = %v, want %v", shape, m.Channeling, tc.channeling)
				}
				if tc.dropAt == 0 && math.Abs(m.AvgPressureBar-9) > 1e-9 {
					t.Errorf("%s: average pressure = %v, want 9", shape, m.AvgPressureBar)
				}
				detail := CalcShotScoreTargets(shot, ScoreTargets{})
				if detail.Score == nil {
					t.Fatalf("%s: no score", shape)
				}
				for _, c := range detail.Components {
					if c.Name == "channeling" && (c.Inputs["detected"] == 1) != tc.channeling {
						t.Errorf("%s: score channeling = %v, want %v", shape, c.Inputs["detected"], tc.channeling)
					}
				}
			}
		})
	}
}

// A shot that never reaches 1.5 bar shows its last reading as the average,
// also when the readings after it are missing.
func TestExtractionPressure_LastReadingMissing(t *testing.T) {
	if v, ok := extractionPressure([]float64{1, 1.2, math.NaN()}); !ok || v != 1.2 {
		t.Errorf("extractionPressure = %v, %v; want 1.2", v, ok)
	}
}
