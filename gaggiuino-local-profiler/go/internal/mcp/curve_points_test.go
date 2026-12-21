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
