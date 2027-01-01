package mcp

import (
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// points names the samples that are there, not the ones asked for.
func TestBuildCurve_ShortShotReportsItsOwnPoints(t *testing.T) {
	curve := buildCurve(shots.Shot{"datapoints": map[string]any{
		"timeInShot": []any{1.0, 2.0, 3.0}, "pressure": []any{10.0, 20.0, 30.0},
	}}, 100)
	if curve.Points != 3 || len(curve.TimeS) != 3 {
		t.Errorf("points = %d with %d samples, want 3", curve.Points, len(curve.TimeS))
	}
}

// #2693: a missing reading is null at its own time, not dropped.
func TestBuildCurve_MissingReadingKeepsItsPlace(t *testing.T) {
	curve := buildCurve(shots.Shot{"datapoints": map[string]any{
		"timeInShot": []any{0.0, 10.0, 20.0}, "pressure": []any{nil, 20.0, 30.0}, "temperature": []any{nil, nil, nil},
	}}, 100)
	if len(curve.Series) != 1 || len(curve.Series[0].Values) != 3 {
		t.Fatalf("series = %+v, want pressure with 3 values", curve.Series)
	}
	if v := curve.Series[0].Values; v[0] != nil || *v[1] != 2 || *v[2] != 3 {
		t.Errorf("pressure = %v, want null, 2, 3", v)
	}
}
