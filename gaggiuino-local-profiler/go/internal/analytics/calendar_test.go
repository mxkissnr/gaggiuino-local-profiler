package analytics

import (
	"testing"
	"time"
)

// The coffee year's day, streak and perfect figures (#1467), ported from the
// browser's computeCalendarStats and computed in Go only (#2320).

// TestCalendarCurrentStreakEndsYesterday: a run ending yesterday still counts
// as the current streak, and a one-shot tie goes to the earlier day.
func TestCalendarCurrentStreakEndsYesterday(tb *testing.T) {
	pinLocal(t, time.UTC)
	day := func(d int) int64 { return localTS(time.UTC, 2026, time.May, d, 8, 0) }

	cal := calendarOf([]Sample{sampleAt(day(18), 80), sampleAt(day(19), 90)},
		time.Unix(day(20), 0))

	if cal.Stats.Current != 2 {
		tb.Fatalf("Current = %d, want 2 (18th and 19th, none on the 20th)", cal.Stats.Current)
	}
	if len(cal.Days) != 2 || cal.Days[0].Date != "2026-05-18" || cal.Days[1].Date != "2026-05-19" {
		tb.Fatalf("Days = %+v, want the 18th and the 19th, oldest first", cal.Days)
	}
	mustInt(t, cal.Days[1].AvgScore, 90, "19th AvgScore")
	if cal.Stats.Busiest == nil || cal.Stats.Busiest.Day != "2026-05-18" {
		tb.Fatalf("Busiest = %+v, want the earlier one-shot day 2026-05-18", cal.Stats.Busiest)
	}
}

// TestCalendarCurrentStreakBreaksOnGap: a missing day between shots ends the
// current streak, and a day without a shot gets no entry.
func TestCalendarCurrentStreakBreaksOnGap(tb *testing.T) {
	pinLocal(t, time.UTC)
	day := func(d int) int64 { return localTS(time.UTC, 2026, time.May, d, 8, 0) }

	cal := calendarOf([]Sample{
		sampleAt(day(17), 80),
		sampleAt(day(20), 90),
	}, time.Unix(day(20), 0))

	if cal.Stats.Current != 1 {
		tb.Fatalf("Current = %d, want 1 (today only; the 17th is a gap)", cal.Stats.Current)
	}
	dates := make([]string, 0, len(cal.Days))
	for _, d := range cal.Days {
		dates = append(dates, d.Date)
	}
	if len(dates) != 2 || dates[0] != "2026-05-17" || dates[1] != "2026-05-20" {
		tb.Fatalf("Days = %v, want only the shot days 2026-05-17 and 2026-05-20", dates)
	}
}

// TestCalendarLongestRun: the longer of two runs wins and carries its own
// first and last dates.
func TestCalendarLongestRun(tb *testing.T) {
	pinLocal(t, time.UTC)
	day := func(d int) int64 { return localTS(time.UTC, 2026, time.May, d, 8, 0) }

	cal := calendarOf([]Sample{
		sampleAt(day(1), 80),
		sampleAt(day(2), 80),
		sampleAt(day(10), 80),
		sampleAt(day(11), 80),
		sampleAt(day(12), 80),
	}, time.Unix(day(20), 0))

	want := CalendarRun{Len: 3, Start: "2026-05-10", End: "2026-05-12"}
	if cal.Stats.Longest == nil {
		tb.Fatalf("Longest = nil, want %+v", want)
	}
	if *cal.Stats.Longest != want {
		tb.Fatalf("Longest = %+v, want %+v", *cal.Stats.Longest, want)
	}
	if len(cal.Days) != 5 || cal.Days[0].Date != "2026-05-01" || cal.Days[4].Date != "2026-05-12" {
		tb.Fatalf("Days = %+v, want the five shot days oldest first", cal.Days)
	}
	if cal.Stats.Current != 0 {
		tb.Fatalf("Current = %d, want 0 (the newest run ends eight days before today)", cal.Stats.Current)
	}
}

// TestCalendarBusiestDay: the earliest day wins a tie, so the first of the two
// three-shot days is the busiest and every day keeps its own count.
func TestCalendarBusiestDay(tb *testing.T) {
	pinLocal(t, time.UTC)
	day := func(d, h int) int64 { return localTS(time.UTC, 2026, time.May, d, h, 0) }

	cal := calendarOf([]Sample{
		sampleAt(day(12, 8), 80),
		sampleAt(day(12, 12), 80),
		sampleAt(day(12, 18), 80),
		sampleAt(day(14, 8), 80),
		sampleAt(day(14, 12), 80),
		sampleAt(day(14, 18), 80),
		sampleAt(day(16, 8), 80),
	}, time.Unix(day(20, 0), 0))

	if cal.Stats.Busiest == nil {
		tb.Fatalf("Busiest = nil, want 2026-05-12")
	}
	if cal.Stats.Busiest.Day != "2026-05-12" || cal.Stats.Busiest.Count != 3 {
		tb.Fatalf("Busiest = %+v, want the earlier three-shot day 2026-05-12", *cal.Stats.Busiest)
	}
	if len(cal.Days) != 3 {
		tb.Fatalf("Days = %d entries, want 3: %+v", len(cal.Days), cal.Days)
	}
	for _, d := range cal.Days {
		switch d.Date {
		case "2026-05-12", "2026-05-14":
			if d.Count != 3 {
				tb.Fatalf("%s Count = %d, want 3", d.Date, d.Count)
			}
		case "2026-05-16":
			if d.Count != 1 {
				tb.Fatalf("%s Count = %d, want 1", d.Date, d.Count)
			}
		default:
			tb.Fatalf("unexpected day %s", d.Date)
		}
	}
}

// TestCalendarPerfectShare: one 100-point shot of four gives perfect 1 and a
// share of 25, and only its own day is marked perfect.
func TestCalendarPerfectShare(tb *testing.T) {
	pinLocal(t, time.UTC)
	day := func(d int) int64 { return localTS(time.UTC, 2026, time.May, d, 8, 0) }

	cal := calendarOf([]Sample{
		sampleAt(day(1), 100),
		sampleAt(day(2), 80),
		sampleAt(day(3), 90),
		sampleAt(day(4), 70),
	}, time.Unix(day(20), 0))

	if cal.Stats.Perfect != 1 {
		tb.Fatalf("Perfect = %d, want 1", cal.Stats.Perfect)
	}
	if cal.Stats.PerfectShare != 25 {
		tb.Fatalf("PerfectShare = %d, want 25", cal.Stats.PerfectShare)
	}
	if len(cal.Days) != 4 {
		tb.Fatalf("Days = %d entries, want 4: %+v", len(cal.Days), cal.Days)
	}
	if !cal.Days[0].Perfect {
		tb.Fatalf("2026-05-01 Perfect = false, want true")
	}
	for _, d := range cal.Days[1:] {
		if d.Perfect {
			tb.Fatalf("%s Perfect = true, want only the 100-point day", d.Date)
		}
	}
	mustInt(t, cal.Days[0].AvgScore, 100, "2026-05-01 AvgScore")
	mustInt(t, cal.Days[1].AvgScore, 80, "2026-05-02 AvgScore")
}

// TestCalendarLateEveningShotStaysOnLocalDay: a 23:30 shot belongs to its own
// local day, and that day keeps its shot id for the detail sheet.
func TestCalendarLateEveningShotStaysOnLocalDay(tb *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		tb.Fatalf("load Berlin: %v", err)
	}
	pinLocal(t, berlin)
	ts := localTS(berlin, 2026, time.January, 5, 23, 30)

	cal := calendarOf([]Sample{{ID: 42, Timestamp: ts}}, time.Unix(ts+3600, 0))

	if len(cal.Days) != 1 {
		tb.Fatalf("Days = %d entries, want 1: %+v", len(cal.Days), cal.Days)
	}
	if cal.Days[0].Date != "2026-01-05" {
		tb.Fatalf("Date = %s, want 2026-01-05", cal.Days[0].Date)
	}
	if len(cal.Days[0].ShotIDs) != 1 || cal.Days[0].ShotIDs[0] != 42 {
		tb.Fatalf("ShotIDs = %v, want [42]", cal.Days[0].ShotIDs)
	}
	if cal.Today != "2026-01-06" {
		tb.Fatalf("Today = %s, want the local date an hour later, 2026-01-06", cal.Today)
	}
	if cal.Stats.Current != 1 {
		tb.Fatalf("Current = %d, want 1 (the shot sits on yesterday's local day)", cal.Stats.Current)
	}
}

// TestCalendarEmpty: no shots give zero figures, no runs and an empty, non-nil
// day list, so the page can draw the grid without a null check.
func TestCalendarEmpty(tb *testing.T) {
	pinLocal(t, time.UTC)

	cal := calendarOf(nil, time.Unix(localTS(time.UTC, 2026, time.May, 20, 12, 0), 0))

	if cal.Stats != (CalendarStats{}) {
		tb.Fatalf("Stats = %+v, want zero figures", cal.Stats)
	}
	if cal.Stats.Longest != nil || cal.Stats.Busiest != nil {
		tb.Fatalf("Longest/Busiest = %v/%v, want nil", cal.Stats.Longest, cal.Stats.Busiest)
	}
	if cal.Days == nil || len(cal.Days) != 0 {
		tb.Fatalf("Days = %v, want an empty non-nil slice", cal.Days)
	}
	if cal.Today != "2026-05-20" {
		tb.Fatalf("Today = %s, want 2026-05-20", cal.Today)
	}
}
