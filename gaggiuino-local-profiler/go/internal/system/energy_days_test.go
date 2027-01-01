package system

import (
	"math"
	"testing"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// TestRecordEnergy (#2511) feeds meter readings around the value of a real
// machine (20468.31 Wh) through the poller into energy_days.
func TestRecordEnergy(t *testing.T) {
	p, sqlDB := newTestPoller(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)
	noon := time.Date(2026, 12, 20, 12, 0, 0, 0, time.Local)
	at := func(ts time.Time, wh float64) { p.recordEnergy(1, ts.UnixMilli(), &wh) }
	want := func(step string, days ...float64) {
		t.Helper()
		got, err := repo.EnergyDays(1, "")
		if err != nil {
			t.Fatalf("EnergyDays: %v", err)
		}
		if len(got) != len(days) {
			t.Fatalf("%s: days = %+v, want %v", step, got, days)
		}
		for i, wh := range days {
			if math.Abs(got[i].Wh-wh) > 1e-6 {
				t.Errorf("%s: day %d = %v Wh, want %v", step, i, got[i].Wh, wh)
			}
		}
	}

	at(noon, 20468.31)
	want("first sample is only a baseline")
	at(noon.Add(time.Minute), 20478.31)
	want("one minute of heating", 10)
	at(noon.Add(65*time.Second), 20479.31)
	want("not written again within a minute", 10)
	at(noon.Add(2*time.Minute), 20480.31)
	want("next minute", 12)
	at(noon.Add(3*time.Minute), 0)
	at(noon.Add(3*time.Minute+5*time.Second), 20480.31)
	at(noon.Add(4*time.Minute+5*time.Second), 20481.31)
	want("a boot reading of 0 books neither a loss nor the lifetime", 13)
	at(noon.Add(5*time.Minute), 3)
	at(noon.Add(6*time.Minute), 5)
	want("a real reset counts on from the new value", 15)

	midnight := time.Date(2026, 12, 21, 0, 0, 0, 0, time.Local)
	at(midnight.Add(-30*time.Second), 6)
	at(midnight.Add(-20*time.Second), 7)
	at(midnight.Add(10*time.Second), 8)
	at(midnight.Add(70*time.Second), 9)
	want("the day change closes the old day", 17, 2)

	p.recordEnergy(1, midnight.UnixMilli(), nil)
	want("a machine without a meter records nothing", 17, 2)
}
