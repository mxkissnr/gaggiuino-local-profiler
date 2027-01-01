package achievements

import (
	stdjson "encoding/json"
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// #2693: missing readings keep their place, so the preinfusion is the one the
// shot page shows, and a gap does not count as steady pressure.
func TestCurveStats_MissingReadings(t *testing.T) {
	var times, pressure, temp []any
	for i := 0; i <= 200; i++ {
		times = append(times, i)
		var p, c any = 90 + 20*(i/20%2), 930 // 9 and 11 bar, 2 s each
		switch {
		case i < 20 || i >= 100: // missing at the start and for the last 10 s
			p, c = nil, nil
		case i < 60:
			p = 20 + 5*(i/20%2)
		}
		pressure, temp = append(pressure, p), append(temp, c)
	}
	raw, err := stdjson.Marshal(map[string]any{"timeInShot": times, "pressure": pressure, "temperature": temp})
	if err != nil {
		t.Fatal(err)
	}
	cs := newCurveStats(shots.Shot{"datapoints": stdjson.RawMessage(raw)})
	if cs.preinfusionSeconds == nil || *cs.preinfusionSeconds != 6 {
		t.Errorf("preinfusion = %v, want 6", cs.preinfusionSeconds)
	}
	if !cs.tempStable {
		t.Error("tempStable = false for a constant temperature with gaps")
	}
	if cs.pressurePlateau {
		t.Error("pressurePlateau = true for a gap")
	}
}
