package analytics

import (
	"math"
	"testing"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

type fakeEnergy struct {
	days  []shots.EnergyDay
	since *string
}

func (f fakeEnergy) EnergyDays(_ int64, since string) ([]shots.EnergyDay, error) {
	*f.since = since
	return f.days, nil
}

// TestReportEnergy (#2511): daily bars up to 30 days, weekly beyond, no gaps,
// and no cost for a sum with an unpriced day.
func TestReportEnergy(t *testing.T) {
	now := time.Date(2026, 12, 26, 15, 0, 0, 0, time.Local) // a Saturday
	c := func(v float64) *float64 { return &v }
	since := ""
	report := func(days int, rows ...shots.EnergyDay) *Energy {
		t.Helper()
		r, err := NewService(fakeShots{}, nil).WithEnergy(fakeEnergy{rows, &since}).Report(Query{Days: days}, now)
		if err != nil {
			t.Fatalf("Report: %v", err)
		}
		return r.Energy
	}

	if e := report(7); e != nil {
		t.Errorf("no recorded day: energy = %+v, want nil", e)
	}

	e := report(7,
		shots.EnergyDay{Day: "2026-12-23", Wh: 300, CostEUR: c(0.09)},
		shots.EnergyDay{Day: "2026-12-23", Wh: 100, CostEUR: c(0.03)}, // a second machine
		shots.EnergyDay{Day: "2026-12-25", Wh: 200, CostEUR: c(0.06)})
	if since != "2026-12-20" {
		t.Errorf("7 days read from %q, want 2026-12-20", since)
	}
	if e == nil || e.Bucket != "day" || len(e.Bars) != 4 {
		t.Fatalf("energy = %+v, want 4 day bars", e)
	}
	if e.Bars[0].Start != "2026-12-23" || e.Bars[0].Wh != 400 || e.Bars[1].Wh != 0 || e.Bars[3].Start != "2026-12-26" {
		t.Errorf("bars = %+v", e.Bars)
	}
	if e.Wh != 600 || e.CostEUR == nil || math.Abs(*e.CostEUR-0.18) > 1e-9 {
		t.Errorf("total = %v Wh, %v EUR, want 600 and 0.18", e.Wh, e.CostEUR)
	}

	e = report(0,
		shots.EnergyDay{Day: "2026-12-10", Wh: 100},
		shots.EnergyDay{Day: "2026-12-20", Wh: 200, CostEUR: c(0.06)},
		shots.EnergyDay{Day: "2026-12-21", Wh: 50, CostEUR: c(0.02)})
	if since != "" || e == nil || e.Bucket != "week" || len(e.Bars) != 3 {
		t.Fatalf("energy = %+v (since %q), want 3 week bars over everything", e, since)
	}
	if e.Bars[0].Start != "2026-12-07" || e.Bars[1].Wh != 200 || e.Bars[2].Start != "2026-12-21" || e.Bars[2].Wh != 50 {
		t.Errorf("weeks = %+v", e.Bars)
	}
	if e.Bars[0].CostEUR != nil || e.CostEUR != nil || e.Bars[1].CostEUR == nil {
		t.Errorf("only the unpriced week and the total lack a cost: %+v", e)
	}
}
