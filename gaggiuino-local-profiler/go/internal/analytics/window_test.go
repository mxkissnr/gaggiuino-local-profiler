package analytics

import (
	"testing"
	"time"
)

// TestSummarizeWindow is the MCP summary's aggregation, now in the analytics
// package: one window's shot count, score, rating, ratio, duration, top beans
// and local weeks, with out-of-window samples left out.
func TestSummarizeWindow(t *testing.T) {
	pinLocal(t, time.UTC)
	// 2026-01-05 is a Monday; +2d stays in the same ISO week, +8d moves to
	// the next one.
	monday := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC).Unix()
	day := int64(86400)
	samples := []Sample{
		{Timestamp: monday, Score: intPtr(80), Rating: intPtr(4), Ratio: floatPtr(2.0), DurationS: floatPtr(30), BeanKey: "name:alpha", BeanName: "Alpha"},
		{Timestamp: monday + day, Score: intPtr(90), Rating: intPtr(5), Ratio: floatPtr(2.5), DurationS: floatPtr(28), BeanKey: "name:alpha", BeanName: "Alpha"},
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
	if out.AverageRatio == nil || *out.AverageRatio != 2.25 {
		t.Fatalf("average_ratio = %v, want 2.25", out.AverageRatio)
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
	if len(out.Weekly) != 2 {
		t.Fatalf("weekly = %d weeks, want 2", len(out.Weekly))
	}
	if out.Weekly[0].WeekStart != "2026-01-05" || out.Weekly[0].Shots != 3 || *out.Weekly[0].AverageScore != 80 {
		t.Fatalf("week[0] = %+v, want 2026-01-05 3 shots avg 80", out.Weekly[0])
	}
	if out.Weekly[1].WeekStart != "2026-01-12" || out.Weekly[1].Shots != 1 {
		t.Fatalf("week[1] = %+v, want 2026-01-12 1 shot", out.Weekly[1])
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

// TestReportAndSummarizeAgree is the #2320 outcome: the Statistics page's
// window figures and the MCP summary's come from the same Samples and the same
// rules, so one machine and 30 days show the same shot count and mean score.
func TestReportAndSummarizeAgree(t *testing.T) {
	pinLocal(t, time.UTC)
	now := time.Unix(jan2026+40*86400, 0)
	day := func(n int64) int64 { return now.Unix() - n*daySeconds }
	svc := NewService(fakeShots{
		scoredShot(day(1), 80, nil),
		scoredShot(day(2), 60, map[string]any{"machineId": int64(2)}),
		unscoredShot(day(3)),
		// Aborted (under 8 s) and date-unknown (before 2020) count in no figure.
		scoredShot(day(4), 90, map[string]any{"machineId": int64(2), "duration": 5.0}),
		scoredShot(1000, 50, nil),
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

	for _, machineID := range []int64{0, 1, 2} {
		report, err := svc.Report(Query{Days: 30, MachineID: machineID}, now)
		if err != nil {
			t.Fatalf("Report(machine %d): %v", machineID, err)
		}
		sum := Summarize(samplesFor(machineID), now.Unix()-30*daySeconds, now.Unix()+1)
		if report.Summary.Shots != sum.ShotCount {
			t.Fatalf("machine %d: %d shots vs %d, want the same", machineID, report.Summary.Shots, sum.ShotCount)
		}
		if report.Summary.AvgScore == nil {
			t.Fatalf("machine %d: Report average score is nil", machineID)
		}
		if sum.AverageScore == nil {
			t.Fatalf("machine %d: Summarize average score is nil", machineID)
		}
		if got, want := *report.Summary.AvgScore, roundInt(*sum.AverageScore); got != want {
			t.Fatalf("machine %d: avg %d vs %d, want the same", machineID, got, want)
		}
	}

	// The fixture itself: 3 counted shots in the window, their mean score 70.
	report, err := svc.Report(Query{Days: 30}, now)
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	if report.Summary.Shots != 3 || report.Summary.AvgScore == nil || *report.Summary.AvgScore != 70 {
		t.Fatalf("all machines = %d shots avg %v, want 3 and 70", report.Summary.Shots, report.Summary.AvgScore)
	}
}
