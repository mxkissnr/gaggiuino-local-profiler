package analytics

import (
	"testing"
	"time"
	_ "time/tzdata" // Europe/Berlin must load on hosts without a tz database

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// The five tests below pin the Statistics distributions (#2320) that the page
// used to bucket in the browser: the dose bars, the ratio bars, the
// time-of-day chart and the weekday-hour heatmap. Every rule reads the
// window's Samples, so a ratio comes from ComputeShotMetrics and never from a
// stored row weight.

// assertBins compares a distribution bin by bin: value and count.
func assertBins(t *testing.T, got []Bin, want []Bin) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("bins = %+v, want %+v", got, want)
	}
	for i, b := range got {
		if b.Value != want[i].Value || b.Count != want[i].Count {
			t.Fatalf("bins[%d] = %+v, want %+v (all: %+v)", i, b, want[i], got)
		}
	}
}

// dosePage builds one sample per dose.
func dosePage(doses ...float64) []Sample {
	page := make([]Sample, 0, len(doses))
	for i, d := range doses {
		page = append(page, Sample{ID: int64(i + 1), Timestamp: int64(i + 1), Dose: floatPtr(d)})
	}
	return page
}

// TestDoseBinsHalfGramSteps buckets five doses on half-gram steps, from the
// lowest step to the highest, empty steps included.
func TestDoseBinsHalfGramSteps(t *testing.T) {
	page := dosePage(17.9, 18.0, 18.2, 18.6, 19.0)

	bins := doseBinsOf(page)
	assertBins(t, bins, []Bin{
		{Value: 17.5, Count: 1},
		{Value: 18, Count: 2},
		{Value: 18.5, Count: 1},
		{Value: 19, Count: 1},
	})
	total := 0
	for i, b := range bins {
		total += b.Count
		if i > 0 && b.Value-bins[i-1].Value != 0.5 {
			t.Fatalf("bins[%d] = %v, want a half-gram step after %v", i, b.Value, bins[i-1].Value)
		}
	}
	if total != len(page) {
		t.Fatalf("bins count %d shots, want %d", total, len(page))
	}
}

// TestDoseBinsNeedFiveValues draws nothing with fewer than five doses; a dose
// outside 5..50 g does not count towards the five.
func TestDoseBinsNeedFiveValues(t *testing.T) {
	page := dosePage(18.0, 18.4, 18.8, 19.2, 4.0, 60.0)

	if got := doseBinsOf(page); len(got) != 0 {
		t.Fatalf("bins = %+v, want none (four doses inside 5..50)", got)
	}

	// A fifth dose inside the range is what draws the chart.
	if got := doseBinsOf(dosePage(18.0, 18.4, 18.8, 19.2, 19.6)); len(got) == 0 {
		t.Fatal("bins = none with five doses inside 5..50 g")
	}
}

// TestRatioBinsFromShotYield reads the ratio from ComputeShotMetrics, never
// from the list row's stored weight: a weight of 999 changes nothing.
func TestRatioBinsFromShotYield(t *testing.T) {
	ratioPage := func(weight float64) []Sample {
		page := make([]Sample, 0, 5)
		for _, y := range []float64{36, 36.5, 37, 38, 40} {
			page = append(page, sampleOf(shots.Shot{
				"id":        int64(1),
				"timestamp": localTS(time.UTC, 2026, time.January, 5, 9, 0),
				"weight":    weight,
				"annotation": map[string]any{
					"dose":  18.0,
					"yield": y,
				},
			}, intPtr(80), library.Library{}))
		}
		return page
	}

	want := []Bin{
		{Value: 2.0, Count: 3},
		{Value: 2.1, Count: 1},
		{Value: 2.2, Count: 1},
		{Value: 2.3, Count: 0},
	}
	assertBins(t, ratioBinsOf(ratioPage(999)), want)
	assertBins(t, ratioBinsOf(ratioPage(0)), want)
}

// TestHoursUseLocalTime counts a shot in its local hour and averages the
// scored ones; an hour with only unscored shots has a null average.
func TestHoursUseLocalTime(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatalf("LoadLocation(Europe/Berlin): %v", err)
	}
	pinLocal(t, berlin)

	// 07:30 Berlin is 06:30 UTC in January.
	at := time.Date(2026, time.January, 5, 6, 30, 0, 0, time.UTC).Unix()
	hours := hoursOf([]Sample{
		sampleAt(at, 80),
		sampleAt(at+60, 90),
		{ID: 3, Timestamp: at + 120}, // unscored, same hour
	})

	if len(hours) != 24 {
		t.Fatalf("hours = %d entries, want 24", len(hours))
	}
	if hours[7].Count != 3 {
		t.Fatalf("hour 7 count = %d, want 3 (the shots are 07:30 local)", hours[7].Count)
	}
	mustInt(t, hours[7].AvgScore, 85, "hour 7 AvgScore")
	for h, stat := range hours {
		if h == 7 {
			continue
		}
		if stat.Count != 0 || stat.AvgScore != nil {
			t.Fatalf("hour %d = %+v, want empty", h, stat)
		}
	}

	// 03:00 Berlin is 02:00 UTC; two unscored shots leave a null average.
	night := time.Date(2026, time.January, 5, 2, 0, 0, 0, time.UTC).Unix()
	empty := hoursOf([]Sample{{ID: 4, Timestamp: night}, {ID: 5, Timestamp: night + 60}})
	if empty[3].Count != 2 {
		t.Fatalf("hour 3 count = %d, want 2", empty[3].Count)
	}
	if empty[3].AvgScore != nil {
		t.Fatalf("hour 3 AvgScore = %v, want nil (no scored shot)", empty[3].AvgScore)
	}
}

// TestHeatmapMondayFirst puts Monday in row 0 and Sunday in row 6, with the
// columns read as local hours.
func TestHeatmapMondayFirst(t *testing.T) {
	pinLocal(t, time.UTC)
	monday := localTS(time.UTC, 2026, time.January, 5, 9, 0)
	sunday := localTS(time.UTC, 2026, time.January, 11, 22, 0)

	grid := heatmapOf([]Sample{
		{ID: 1, Timestamp: monday},
		{ID: 2, Timestamp: sunday},
	})

	if len(grid) != 7 {
		t.Fatalf("heatmap = %d rows, want 7", len(grid))
	}
	total := 0
	for row := range grid {
		if len(grid[row]) != 24 {
			t.Fatalf("heatmap row %d = %d columns, want 24", row, len(grid[row]))
		}
		for _, n := range grid[row] {
			total += n
		}
	}
	if grid[0][9] != 1 {
		t.Fatalf("grid[0][9] = %d, want 1 (Monday 09:00)", grid[0][9])
	}
	if grid[6][22] != 1 {
		t.Fatalf("grid[6][22] = %d, want 1 (Sunday 22:00)", grid[6][22])
	}
	if total != 2 {
		t.Fatalf("heatmap counts %d shots, want 2", total)
	}
}
