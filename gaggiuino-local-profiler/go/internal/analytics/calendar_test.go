package analytics

import (
	"testing"
	"time"
)

// The coffee year's day, streak and perfect figures (#1467), ported from the
// browser's computeCalendarStats (#2320).

func TestCalendarCurrentStreakEndsYesterday(t *testing.T) {
	pinLocal(t, time.UTC)
	day := func(d int) int64 { return localTS(time.UTC, 2026, time.May, d, 8, 0) }

	cal := calendarOf([]Sample{sampleAt(day(18), 80), sampleAt(day(19), 90)},
		time.Unix(day(20), 0))

	if cal.Stats.Current != 2 {
		t.Fatalf("Current = %d, want 2 (18th and 19th, none on the 20th)", cal.Stats.Current)
	}
}

func TestCalendarCurrentStreakBreaksOnGap(t *testing.T) {
	pinLocal(t, time.UTC)
	day := func(d int) int64 { return localTS(time.UTC, 2026, time.May, d, 8, 0) }

	cal := calendarOf([]Sample{
		sampleAt(day(16), 80),
		sampleAt(day(18), 85),
		sampleAt(day(19), 90),
	}, time.Unix(day(20), 0))

	if cal.Stats.Current != 2 {
		t.Fatalf("Current = %d, want 2 (18th and 19th; the 16th is a gap)", cal.Stats.Current)
	}
}

func TestCalendarLongestRun(t *testing.T) {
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
		t.Fatalf("Longest = nil, want %+v", want)
	}
	if *cal.Stats.Longest != want {
		t.Fatalf("Longest = %+v, want %+v", *cal.Stats.Longest, want)
	}
}

func TestCalendarBusiestDay(t *testing.T) {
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
		t.Fatalf("Busiest = nil, want 2026-05-12")
	}
	if cal.Stats.Busiest.Day != "2026-05-12" || cal.Stats.Busiest.Count != 3 {
		t.Fatalf("Busiest = %+v, want the earlier three-shot day 2026-05-12", *cal.Stats.Busiest)
	}
}

func TestCalendarPerfectShare(t *testing.T) {
	pinLocal(t, time.UTC)
	day := func(d int) int64 { return localTS(time.UTC, 2026, time.May, d, 8, 0) }

	cal := calendarOf([]Sample{
		sampleAt(day(1), 100),
		sampleAt(day(2), 80),
		sampleAt(day(3), 90),
		sampleAt(day(4), 70),
	}, time.Unix(day(20), 0))

	if cal.Stats.Perfect != 1 {
		t.Fatalf("Perfect = %d, want 1", cal.Stats.Perfect)
	}
	if cal.Stats.PerfectShare != 25 {
		t.Fatalf("PerfectShare = %d, want 25", cal.Stats.PerfectShare)
	}
	if len(cal.Days) == 0 || !cal.Days[0].Perfect {
		t.Fatalf("first day Perfect = %v, want true", cal.Days)
	}
}

func TestCalendarLateEveningShotStaysOnLocalDay(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatalf("load Berlin: %v", err)
	}
	pinLocal(t, berlin)
	ts := localTS(berlin, 2026, time.January, 5, 23, 30)

	cal := calendarOf([]Sample{{ID: 42, Timestamp: ts}}, time.Unix(ts+3600, 0))

	if len(cal.Days) != 1 {
		t.Fatalf("Days = %d entries, want 1: %+v", len(cal.Days), cal.Days)
	}
	if cal.Days[0].Date != "2026-01-05" {
		t.Fatalf("Date = %s, want 2026-01-05", cal.Days[0].Date)
	}
	if len(cal.Days[0].ShotIDs) != 1 || cal.Days[0].ShotIDs[0] != 42 {
		t.Fatalf("ShotIDs = %v, want [42]", cal.Days[0].ShotIDs)
	}
}

func TestCalendarEmpty(t *testing.T) {
	pinLocal(t, time.UTC)

	cal := calendarOf(nil, time.Unix(localTS(time.UTC, 2026, time.May, 20, 12, 0), 0))

	if cal.Stats != (CalendarStats{}) {
		t.Fatalf("Stats = %+v, want zero figures", cal.Stats)
	}
	if cal.Stats.Longest != nil || cal.Stats.Busiest != nil {
		t.Fatalf("Longest/Busiest = %v/%v, want nil", cal.Stats.Longest, cal.Stats.Busiest)
	}
	if cal.Days == nil || len(cal.Days) != 0 {
		t.Fatalf("Days = %v, want an empty non-nil slice", cal.Days)
	}
	if cal.Today != "2026-05-20" {
		t.Fatalf("Today = %s, want 2026-05-20", cal.Today)
	}
}
