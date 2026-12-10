package analytics

import (
	"fmt"
	"testing"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// TestReportAndSummarizeAgree is #2382: the MCP summary takes every figure
// the Statistics page also shows (shot count, mean score, recipe ratio and
// time, and each bean's shots, id and mean score) from the report's own
// aggregation, so one machine and 30 days show the same numbers in both. The
// unscored shot with its own dose, yield and time pins the recipe rule
// (scored shots only), which the old separate aggregation broke.
func TestReportAndSummarizeAgree(t *testing.T) {
	pinLocal(t, time.UTC)
	now := time.Unix(jan2026+40*86400, 0)
	day := func(n int64) int64 { return now.Unix() - n*daySeconds }
	svc := NewService(fakeShots{
		scoredShot(day(1), 80, map[string]any{"annotation": map[string]any{"coffee": "Alpha", "dose": 18.0, "yield": 36.0}}),
		scoredShot(day(2), 60, map[string]any{"machineId": int64(2), "annotation": map[string]any{"coffee": "Beta", "dose": 18.0, "yield": 40.0}}),
		// Unscored: counts in the shots and in its bean's row, but not in the
		// recipe ratio or time (scored shots only).
		{shot: shots.Shot{"id": day(3), "timestamp": day(3), "duration": 250.0,
			"annotation": map[string]any{"coffee": "Alpha", "dose": 20.0, "yield": 60.0}}},
		// Aborted (under 8 s) and date-unknown (before 2020) count in no figure.
		scoredShot(day(4), 90, map[string]any{"machineId": int64(2), "duration": 5.0}),
		scoredShot(1000, 50, nil),
		scoredShot(day(5), 75, map[string]any{"duration": 280.0, "annotation": map[string]any{"coffee": "Alpha", "dose": 18.5, "yield": 37.0}}),
		// Older than the 30-day window.
		scoredShot(day(40), 10, nil),
	}, nil)

	samplesFor := func(machineID int64) []Sample {
		samples, err := svc.Samples(machineID, nil)
		if err != nil {
			t.Fatalf("Samples(%d): %v", machineID, err)
		}
		return samples
	}
	widen := func(v *int) *float64 {
		if v == nil {
			return nil
		}
		f := float64(*v)
		return &f
	}
	same := func(a, b *float64) bool {
		return (a == nil) == (b == nil) && (a == nil || *a == *b)
	}

	for _, machineID := range []int64{0, 1, 2} {
		report, err := svc.Report(Query{Days: 30, MachineID: machineID}, now)
		if err != nil {
			t.Fatalf("Report(machine %d): %v", machineID, err)
		}
		sum := Summarize(samplesFor(machineID), now.Unix()-30*daySeconds, now.Unix()+1)
		if sum.ShotCount != report.Summary.Shots {
			t.Fatalf("machine %d: shot count %d vs %d, want the same", machineID, sum.ShotCount, report.Summary.Shots)
		}
		if !same(sum.AverageScore, widen(report.Summary.AvgScore)) || !same(sum.AverageScore, widen(report.Trend.Avg)) {
			t.Fatalf("machine %d: average score %v vs verdict %v and trend %v, want the same",
				machineID, sum.AverageScore, report.Summary.AvgScore, report.Trend.Avg)
		}
		if sum.AverageScore == nil {
			t.Fatalf("machine %d: Summarize average score is nil", machineID)
		}
		if !same(sum.AverageRatio, report.Recipe.Ratio) || sum.AverageRatio == nil {
			t.Fatalf("machine %d: average ratio %v vs recipe %v, want the same", machineID, sum.AverageRatio, report.Recipe.Ratio)
		}
		if !same(sum.AverageDurationS, widen(report.Recipe.Time)) || sum.AverageDurationS == nil {
			t.Fatalf("machine %d: average duration %v vs recipe %v, want the same", machineID, sum.AverageDurationS, report.Recipe.Time)
		}
		if len(sum.TopBeans) != min(len(report.Beans), maxTopBeans) {
			t.Fatalf("machine %d: %d top beans vs %d shelf rows, want the same up to %d",
				machineID, len(sum.TopBeans), len(report.Beans), maxTopBeans)
		}
		for _, bean := range sum.TopBeans {
			var matches []BeanRow
			for _, row := range report.Beans {
				if row.Name == bean.Bean {
					matches = append(matches, row)
				}
			}
			if len(matches) != 1 {
				t.Fatalf("machine %d: bean %q has %d shelf rows, want exactly one", machineID, bean.Bean, len(matches))
			}
			row := matches[0]
			if row.Shots != bean.Shots {
				t.Fatalf("machine %d: bean %q has %d shots vs %d, want the same", machineID, bean.Bean, bean.Shots, row.Shots)
			}
			if (row.BeanID == nil) != (bean.BeanID == nil) || (row.BeanID != nil && *row.BeanID != *bean.BeanID) {
				t.Fatalf("machine %d: bean %q id %v vs %v, want the same", machineID, bean.Bean, bean.BeanID, row.BeanID)
			}
			if !same(bean.AverageScore, widen(row.AvgScore)) {
				t.Fatalf("machine %d: bean %q average score %v vs %v, want the same", machineID, bean.Bean, bean.AverageScore, row.AvgScore)
			}
		}
	}

	// The fixture itself, so the agreement cannot pass on empty figures.
	report, err := svc.Report(Query{Days: 30}, now)
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	if report.Summary.Shots != 4 || report.Summary.AvgScore == nil || *report.Summary.AvgScore != 72 {
		t.Fatalf("all machines = %d shots avg %v, want 4 and 72", report.Summary.Shots, report.Summary.AvgScore)
	}
	if report.Recipe.Ratio == nil || *report.Recipe.Ratio != 2.1 {
		t.Fatalf("recipe ratio = %v, want 2.1 (round1 of 37.7 over 18.2)", report.Recipe.Ratio)
	}
	if report.Recipe.Time == nil || *report.Recipe.Time != 29 {
		t.Fatalf("recipe time = %v, want 29 (30, 30, 28 s)", report.Recipe.Time)
	}
	sum := Summarize(samplesFor(0), now.Unix()-30*daySeconds, now.Unix()+1)
	if len(sum.TopBeans) != 2 ||
		sum.TopBeans[0].Bean != "Alpha" || sum.TopBeans[0].Shots != 3 ||
		sum.TopBeans[0].AverageScore == nil || *sum.TopBeans[0].AverageScore != 78 ||
		sum.TopBeans[0].BeanID != nil ||
		sum.TopBeans[1].Bean != "Beta" || sum.TopBeans[1].Shots != 1 ||
		sum.TopBeans[1].AverageScore == nil || *sum.TopBeans[1].AverageScore != 60 ||
		sum.TopBeans[1].BeanID != nil {
		t.Fatalf("top beans = %+v, want Alpha 3 shots avg 78 then Beta 1 shot avg 60", sum.TopBeans)
	}
	if sum.MedianScore == nil || *sum.MedianScore != 75 {
		t.Fatalf("median score = %v, want 75", sum.MedianScore)
	}
	if sum.AverageRating != nil {
		t.Fatalf("average rating = %v, want nil (no rating in the fixture)", sum.AverageRating)
	}
}

// TestSummarizeTopBeansByShotCount is the MCP top beans order: the shelf rows
// by shot count, then name, not by the shelf's score order (Beta has the best
// average but fewer shots than Zeta and ties Alpha, which sorts first by
// name), and at most maxTopBeans.
func TestSummarizeTopBeansByShotCount(t *testing.T) {
	var samples []Sample
	ts := int64(1000)
	add := func(key, name string, n, score int) {
		for i := 0; i < n; i++ {
			samples = append(samples, Sample{
				Timestamp: ts, Score: intPtr(score), BeanKey: key, BeanName: name,
			})
			ts++
		}
	}
	add("name:zeta", "Zeta", 3, 70)
	add("name:beta", "Beta", 2, 90)
	add("name:alpha", "Alpha", 2, 60)
	for i := 1; i <= 8; i++ {
		add(fmt.Sprintf("name:s%02d", i), fmt.Sprintf("S%02d", i), 1, 50)
	}

	out := Summarize(samples, 0, 1_000_000)
	if len(out.TopBeans) != 10 {
		t.Fatalf("top beans = %d, want 10 (maxTopBeans)", len(out.TopBeans))
	}
	want := []string{"Zeta", "Alpha", "Beta", "S01", "S02", "S03", "S04", "S05", "S06", "S07"}
	for i, name := range want {
		if out.TopBeans[i].Bean != name {
			t.Fatalf("top bean[%d] = %q, want %q", i, out.TopBeans[i].Bean, name)
		}
	}
	if out.TopBeans[0].Shots != 3 || out.TopBeans[0].AverageScore == nil || *out.TopBeans[0].AverageScore != 70 {
		t.Fatalf("top bean[0] = %+v, want Zeta 3 shots avg 70", out.TopBeans[0])
	}
	if out.TopBeans[1].Bean != "Alpha" || out.TopBeans[1].Shots != 2 {
		t.Fatalf("top bean[1] = %+v, want Alpha 2 shots (fewer than Zeta, ahead of Beta by name)", out.TopBeans[1])
	}
	if out.TopBeans[2].AverageScore == nil || *out.TopBeans[2].AverageScore != 90 {
		t.Fatalf("top bean[2] = %+v, want Beta avg 90", out.TopBeans[2])
	}
	for _, bean := range out.TopBeans {
		if bean.Bean == "S08" {
			t.Fatalf("top beans include S08, cut by maxTopBeans")
		}
	}
}

// TestSummarizeWindow is the MCP summary's aggregation, now in the analytics
// package: one window's shot count, score, rating, recipe ratio and time, top
// beans and local weeks, with out-of-window samples left out.
func TestSummarizeWindow(t *testing.T) {
	pinLocal(t, time.UTC)
	// 2026-01-05 is a Monday; +2d stays in the same ISO week, +8d moves to
	// the next one.
	monday := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC).Unix()
	day := int64(86400)
	samples := []Sample{
		{Timestamp: monday, Score: intPtr(80), Rating: intPtr(4), Dose: floatPtr(18), Yield: floatPtr(36), DurationS: floatPtr(30), BeanKey: "name:alpha", BeanName: "Alpha"},
		{Timestamp: monday + day, Score: intPtr(90), Rating: intPtr(5), Dose: floatPtr(18), Yield: floatPtr(54), DurationS: floatPtr(28), BeanKey: "name:alpha", BeanName: "Alpha"},
		{Timestamp: monday + 2*day, Score: intPtr(70), BeanKey: "name:beta", BeanName: "Beta"},
		{Timestamp: monday + 8*day, Score: intPtr(60), BeanKey: "name:beta", BeanName: "Beta"},
		{Timestamp: monday - 100, Score: intPtr(10), BeanKey: "name:ignored", BeanName: "Ignored"},
	}
	out := Summarize(samples, monday, monday+10*day)

	if out.ShotCount != 4 {
		t.Fatalf("shot_count = %d, want 4", out.ShotCount)
	}
	if out.AverageScore == nil || *out.AverageScore != 75 {
		t.Fatalf("average_score = %v, want 75", out.AverageScore)
	}
	if out.MedianScore == nil || *out.MedianScore != 75 {
		t.Fatalf("median_score = %v, want 75", out.MedianScore)
	}
	if out.AverageRating == nil || *out.AverageRating != 4.5 {
		t.Fatalf("average_rating = %v, want 4.5", out.AverageRating)
	}
	if out.AverageRatio == nil || *out.AverageRatio != 2.5 {
		t.Fatalf("average_ratio = %v, want 2.5 (the recipe ratio: mean yield 45 over mean dose 18)", out.AverageRatio)
	}
	if out.AverageDurationS == nil || *out.AverageDurationS != 29 {
		t.Fatalf("average_duration_s = %v, want 29", out.AverageDurationS)
	}
	if len(out.TopBeans) != 2 {
		t.Fatalf("top_beans = %d, want 2", len(out.TopBeans))
	}
	if out.TopBeans[0].Bean != "Alpha" || out.TopBeans[0].Shots != 2 || *out.TopBeans[0].AverageScore != 85 {
		t.Fatalf("top bean[0] = %+v, want Alpha 2 shots avg 85", out.TopBeans[0])
	}
	if out.TopBeans[1].Bean != "Beta" || *out.TopBeans[1].AverageScore != 65 {
		t.Fatalf("top bean[1] = %+v, want Beta avg 65", out.TopBeans[1])
	}
	for _, bean := range out.TopBeans {
		if bean.Bean == "Ignored" {
			t.Fatalf("top beans include Ignored, a sample before the window")
		}
	}
	if len(out.Weekly) != 2 {
		t.Fatalf("weekly = %d weeks, want 2", len(out.Weekly))
	}
	if out.Weekly[0].WeekStart != "2026-01-05" || out.Weekly[0].Shots != 3 || *out.Weekly[0].AverageScore != 80 {
		t.Fatalf("week[0] = %+v, want 2026-01-05 3 shots avg 80", out.Weekly[0])
	}
	if out.Weekly[1].WeekStart != "2026-01-12" || out.Weekly[1].Shots != 1 {
		t.Fatalf("week[1] = %+v, want 2026-01-12 1 shot", out.Weekly[1])
	}
	if out.Weekly[1].AverageScore == nil || *out.Weekly[1].AverageScore != 60 {
		t.Fatalf("week[1] average = %v, want 60 (the single shot that week)", out.Weekly[1].AverageScore)
	}
}

// TestSummarizeWeekStartsAtLocalMidnight is #2319: weeks start on Monday
// 00:00 in the app's local time zone, not UTC. 00:30 Berlin on Monday
// 2026-01-12 is still Sunday in UTC.
func TestSummarizeWeekStartsAtLocalMidnight(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatalf("LoadLocation(Europe/Berlin): %v", err)
	}
	pinLocal(t, berlin)
	mondayEarly := time.Date(2026, 1, 12, 0, 30, 0, 0, berlin).Unix()
	sundayLate := time.Date(2026, 1, 11, 23, 30, 0, 0, berlin).Unix()
	out := Summarize([]Sample{
		{Timestamp: sundayLate, Score: intPtr(70)},
		{Timestamp: mondayEarly, Score: intPtr(90)},
	}, sundayLate, mondayEarly+1)
	if len(out.Weekly) != 2 {
		t.Fatalf("weekly = %+v, want 2 weeks", out.Weekly)
	}
	if out.Weekly[0].WeekStart != "2026-01-05" || out.Weekly[1].WeekStart != "2026-01-12" {
		t.Fatalf("week starts = %s, %s, want 2026-01-05, 2026-01-12", out.Weekly[0].WeekStart, out.Weekly[1].WeekStart)
	}
}
