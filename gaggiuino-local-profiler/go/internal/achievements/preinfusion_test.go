package achievements

import (
	stdjson "encoding/json"
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// #2495: blooming reads the shot page's split, so a pump-off soak counts as
// preinfusion. The fill alone (4 s) would stay under the badge's 10 s.
func TestShotPreinfusionSeconds_CountsSoak(t *testing.T) {
	raw := stdjson.RawMessage(`{
		"timeInShot":     [0, 20, 40, 60, 80, 100, 120, 140, 160, 300],
		"pressure":       [0, 10, 40, 30, 25, 20, 20, 60, 90, 85],
		"pumpFlow":       [0, 40, 40, 0, 0, 0, 0, 20, 20, 20],
		"targetPressure": [40, 40, 40, 0, 0, 0, 0, 90, 90, 90],
		"targetPumpFlow": [40, 40, 40, 0, 0, 0, 0, 0, 0, 0]
	}`)
	shot := shots.Shot{"datapoints": raw}
	if pre := newCurveStats(shot).preinfusionSeconds; pre == nil || *pre != 14 {
		t.Errorf("preinfusion = %v, want 14", pre)
	}
}
