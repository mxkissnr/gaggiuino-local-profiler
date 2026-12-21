package analytics

// These cases are the selection cases of test/analytics-facts.test.ts,
// ported 1:1 (#2320). That TypeScript test stays as it is until the page is
// rewired to the Go facts (slice 13): it still pins computeFacts, which the
// page keeps using, so touching it here would test nothing new.

import (
	"testing"
	"time"
)

// withYield sets the shot's computed yield in grams.
func withYield(s Sample, grams float64) Sample {
	v := grams
	s.Yield = &v
	return s
}

// withDuration sets the shot's brew time in seconds.
func withDuration(s Sample, seconds float64) Sample {
	v := seconds
	s.DurationS = &v
	return s
}

// TestFactOddHourNightAndDay: odd_hour needs a shot at least 240 circular
// minutes from the median minute of day. A 02:00 shot against an 08:00 median
// takes the night key, a 15:00 shot the day key, and an 11:00 shot (180
// minutes away) no fact at all.
func TestFactOddHourNightAndDay(t *testing.T) {
	pinLocal(t, time.UTC)
	at := func(d, h, m int) int64 { return localTS(time.UTC, 2026, time.January, d, h, m) }

	night := []Sample{}
	for d := 1; d <= 5; d++ {
		night = append(night, sampleAt(at(d, 8, 0), 80))
	}
	night = append(night, sampleAt(at(6, 2, 0), 90))
	f, ok := factOddHour(night)
	if !ok {
		t.Fatal("odd_hour not selected for a 02:00 shot against an 08:00 median")
	}
	if !f.Night {
		t.Error("Night = false, want true for a 02:00 shot")
	}
	if f.TextKey != "analytics_fact_odd_hour" {
		t.Errorf("TextKey = %q, want the night key", f.TextKey)
	}
	if f.At == nil || *f.At != at(6, 2, 0) {
		t.Errorf("At = %v, want the 02:00 shot", f.At)
	}

	day := []Sample{}
	for d := 1; d <= 5; d++ {
		day = append(day, sampleAt(at(d, 8, 0), 80))
	}
	day = append(day, sampleAt(at(6, 15, 0), 90))
	f, ok = factOddHour(day)
	if !ok {
		t.Fatal("odd_hour not selected for a 15:00 shot against an 08:00 median")
	}
	if f.Night {
		t.Error("Night = true, want false for a 15:00 shot")
	}
	if f.TextKey != "analytics_fact_odd_hour_day" {
		t.Errorf("TextKey = %q, want the day key", f.TextKey)
	}

	quiet := []Sample{}
	for d := 1; d <= 5; d++ {
		quiet = append(quiet, sampleAt(at(d, 8, 0), 80))
	}
	quiet = append(quiet, sampleAt(at(6, 11, 0), 90))
	if _, ok := factOddHour(quiet); ok {
		t.Error("odd_hour selected for an 11:00 shot only 180 minutes from the median")
	}
}

// TestFactNightRoundGroupsAcrossMidnight: 23:10, 23:40 and 00:20 on the next
// date are one night round of three, with 70 minutes from first to last and
// one row per shot; two night shots give none.
func TestFactNightRoundGroupsAcrossMidnight(t *testing.T) {
	pinLocal(t, time.UTC)
	at := func(d, h, m int) int64 { return localTS(time.UTC, 2026, time.January, d, h, m) }

	round := []Sample{
		sampleAt(at(5, 23, 10), 80),
		sampleAt(at(5, 23, 40), 85),
		sampleAt(at(6, 0, 20), 90),
	}
	f, ok := factNightRound(round)
	if !ok {
		t.Fatal("night_round not selected for three shots across midnight")
	}
	if f.Values["n"] != 3 {
		t.Errorf("n = %v, want 3", f.Values["n"])
	}
	if f.Values["minutes"] != 70 {
		t.Errorf("minutes = %v, want 70", f.Values["minutes"])
	}
	if len(f.Rows) != 3 {
		t.Errorf("Rows = %d, want 3", len(f.Rows))
	}
	if !f.Night {
		t.Error("Night = false, want true")
	}
	if f.At == nil || *f.At != at(5, 23, 10) {
		t.Errorf("At = %v, want the first shot", f.At)
	}
	if f.Until == nil || *f.Until != at(6, 0, 20) {
		t.Errorf("Until = %v, want the last shot", f.Until)
	}

	two := []Sample{
		sampleAt(at(5, 23, 10), 80),
		sampleAt(at(5, 23, 40), 85),
	}
	if _, ok := factNightRound(two); ok {
		t.Error("night_round selected for only two night shots")
	}
}

// TestFactFirstHundredWish: the first 100-point shot at 11:11 takes the wish
// wording (hour equals minute), 11:12 the plain one.
func TestFactFirstHundredWish(t *testing.T) {
	pinLocal(t, time.UTC)
	at := func(d, h, m int) int64 { return localTS(time.UTC, 2026, time.January, d, h, m) }

	wish, ok := factFirstHundred([]Sample{sampleAt(at(2, 11, 11), 100)})
	if !ok {
		t.Fatal("first_hundred not selected")
	}
	if wish.TextKey != "analytics_fact_first_hundred_wish" {
		t.Errorf("TextKey = %q, want the wish key", wish.TextKey)
	}

	plain, ok := factFirstHundred([]Sample{sampleAt(at(2, 11, 12), 100)})
	if !ok {
		t.Fatal("first_hundred not selected")
	}
	if plain.TextKey != "analytics_fact_first_hundred" {
		t.Errorf("TextKey = %q, want the plain key", plain.TextKey)
	}
}

// TestFactHundredRunBrokenByOtherShot: 100, 100, 90, 100, 100, 100 gives a
// run of three, broken by the 90, and the run's own first and last shot.
func TestFactHundredRunBrokenByOtherShot(t *testing.T) {
	pinLocal(t, time.UTC)
	base := localTS(time.UTC, 2026, time.January, 2, 8, 0)
	scores := []int{100, 100, 90, 100, 100, 100}
	samples := make([]Sample, len(scores))
	for i, sc := range scores {
		ts := base + int64(i*600)
		samples[i] = sampleAt(ts, sc)
	}
	f, ok := factHundredRun(samples)
	if !ok {
		t.Fatal("hundred_run not selected for three trailing 100s")
	}
	if f.Values["n"] != 3 {
		t.Errorf("n = %v, want 3", f.Values["n"])
	}
	if f.At == nil || *f.At != base+1800 {
		t.Errorf("At = %v, want the fourth shot", f.At)
	}
	if f.Until == nil || *f.Until != base+3000 {
		t.Errorf("Until = %v, want the last shot", f.Until)
	}
}

// TestFactBestWeekdayNeedsThreeQualifiedDays: weekdays need five scored shots
// each and at least three weekdays must qualify. The best average wins, the
// rows stop at four, and the rare key marks a best day with the fewest shots.
func TestFactBestWeekdayNeedsThreeQualifiedDays(t *testing.T) {
	pinLocal(t, time.UTC)
	// 2026-01-05 is a Monday, 06 Tuesday, ... 09 Friday.
	addDay := func(out []Sample, day, count, score int) []Sample {
		for i := 0; i < count; i++ {
			ts := localTS(time.UTC, 2026, time.January, day, 8, i)
			out = append(out, sampleAt(ts, score))
		}
		return out
	}

	five := []Sample{}
	five = addDay(five, 5, 5, 92) // Monday, best average
	five = addDay(five, 6, 5, 85)
	five = addDay(five, 7, 5, 70)
	five = addDay(five, 8, 5, 60)
	five = addDay(five, 9, 5, 50)

	f, ok := factBestWeekday(five)
	if !ok {
		t.Fatal("best_weekday not selected for five qualified weekdays")
	}
	if f.Values["weekday"] != 1 {
		t.Errorf("weekday = %v, want 1 (Monday)", f.Values["weekday"])
	}
	if f.Values["avg"] != 92 {
		t.Errorf("avg = %v, want 92", f.Values["avg"])
	}
	if len(f.Rows) != 4 {
		t.Errorf("Rows = %d, want the top 4", len(f.Rows))
	}
	if f.TextKey != "analytics_fact_best_weekday_rare" {
		t.Errorf("TextKey = %q, want the rare key (all days have five shots)", f.TextKey)
	}

	// The best weekday with more shots than the others is not rare.
	notRare := []Sample{}
	notRare = addDay(notRare, 5, 7, 92)
	notRare = addDay(notRare, 6, 5, 85)
	notRare = addDay(notRare, 7, 5, 70)
	if f, ok := factBestWeekday(notRare); !ok {
		t.Fatal("best_weekday not selected")
	} else if f.TextKey != "analytics_fact_best_weekday" {
		t.Errorf("TextKey = %q, want the plain key", f.TextKey)
	}

	two := addDay(addDay(nil, 5, 5, 90), 6, 5, 80)
	if _, ok := factBestWeekday(two); ok {
		t.Error("best_weekday selected with only two qualified weekdays")
	}
}

// TestFactTotalYieldFromShotYield: total_yield sums Sample.Yield only. Thirty
// shots of 40 g give 1200 g, a 10 l next step and a 12 % gauge; twenty shots
// (800 g) give no fact.
func TestFactTotalYieldFromShotYield(t *testing.T) {
	pinLocal(t, time.UTC)
	base := localTS(time.UTC, 2026, time.January, 2, 8, 0)
	samples := make([]Sample, 0, 30)
	for i := 0; i < 30; i++ {
		samples = append(samples, withYield(sampleAt(base+int64(i*3600), 80), 40))
	}
	f, ok := factTotalYield(samples)
	if !ok {
		t.Fatal("total_yield not selected for 1200 g")
	}
	if f.Values["grams"] != 1200 {
		t.Errorf("grams = %v, want 1200", f.Values["grams"])
	}
	if f.Values["shots"] != 30 {
		t.Errorf("shots = %v, want 30", f.Values["shots"])
	}
	if f.Values["nextL"] != 10 {
		t.Errorf("nextL = %v, want 10", f.Values["nextL"])
	}
	if f.Values["toNext"] != 220 {
		t.Errorf("toNext = %v, want 220", f.Values["toNext"])
	}
	if f.Gauge == nil || *f.Gauge != 12 {
		t.Errorf("Gauge = %v, want 12", f.Gauge)
	}

	small := samples[:20]
	if _, ok := factTotalYield(small); ok {
		t.Error("total_yield selected for 800 g")
	}
}

// TestFactTotalTimeMovie: total_time sums the brew time above five seconds.
// Sixty 30 s shots give 1800 s with the plain key, 180 give the movie key, and
// shots of five seconds or less stay out.
func TestFactTotalTimeMovie(t *testing.T) {
	pinLocal(t, time.UTC)
	base := localTS(time.UTC, 2026, time.January, 2, 8, 0)

	sixty := make([]Sample, 0, 60)
	for i := 0; i < 60; i++ {
		sixty = append(sixty, withDuration(sampleAt(base+int64(i*3600), 80), 30))
	}
	f, ok := factTotalTime(sixty)
	if !ok {
		t.Fatal("total_time not selected for 1800 s")
	}
	if f.Values["seconds"] != 1800 {
		t.Errorf("seconds = %v, want 1800", f.Values["seconds"])
	}
	if f.TextKey != "analytics_fact_total_time" {
		t.Errorf("TextKey = %q, want the plain key", f.TextKey)
	}

	hundredEighty := make([]Sample, 0, 180)
	for i := 0; i < 180; i++ {
		hundredEighty = append(hundredEighty, withDuration(sampleAt(base+int64(i*3600), 80), 30))
	}
	f, ok = factTotalTime(hundredEighty)
	if !ok {
		t.Fatal("total_time not selected for 5400 s")
	}
	if f.TextKey != "analytics_fact_total_time_movie" {
		t.Errorf("TextKey = %q, want the movie key", f.TextKey)
	}

	short := make([]Sample, 0, 60)
	for i := 0; i < 60; i++ {
		short = append(short, withDuration(sampleAt(base+int64(i*3600), 80), 5))
	}
	if _, ok := factTotalTime(short); ok {
		t.Error("total_time counted shots of 5 s or less")
	}
}

// TestFactBreakRefillLongestShot: a three-day gap gives longest_break with the
// later shot's score, the 90 s gap gives quick_refill (the 5 s duplicate gap
// stays out) and the 75 s shot gives longest_shot.
func TestFactBreakRefillLongestShot(t *testing.T) {
	pinLocal(t, time.UTC)
	at := func(d, h, m int) int64 { return localTS(time.UTC, 2026, time.January, d, h, m) }

	first := withDuration(sampleAt(at(1, 8, 0), 80), 75)
	second := sampleAt(at(4, 8, 0), 90)
	third := sampleAt(at(4, 8, 0)+90, 70)
	fourth := sampleAt(at(4, 8, 0)+95, 60)
	sorted := []Sample{first, second, third, fourth}

	brk, ok := factLongestBreak(sorted)
	if !ok {
		t.Fatal("longest_break not selected for a three-day gap")
	}
	if brk.Values["gap"] != 259200 {
		t.Errorf("gap = %v, want 259200", brk.Values["gap"])
	}
	if brk.Score == nil || *brk.Score != 90 {
		t.Errorf("Score = %v, want the later shot's score 90", brk.Score)
	}

	refill, ok := factQuickRefill(sorted)
	if !ok {
		t.Fatal("quick_refill not selected for a 90 s gap")
	}
	if refill.Values["gap"] != 90 {
		t.Errorf("gap = %v, want 90 (the 5 s gap is ignored)", refill.Values["gap"])
	}

	shot, ok := factLongestShot(sorted)
	if !ok {
		t.Fatal("longest_shot not selected for a 75 s shot")
	}
	if shot.Values["seconds"] != 75 {
		t.Errorf("seconds = %v, want 75", shot.Values["seconds"])
	}
}

// TestFactsNeedThree: a history that yields only two facts returns an empty,
// non-nil list.
func TestFactsNeedThree(t *testing.T) {
	pinLocal(t, time.UTC)
	base := localTS(time.UTC, 2026, time.January, 2, 8, 0)
	// Three consecutive 100s yield first_hundred and hundred_run only.
	samples := []Sample{
		sampleAt(base, 100),
		sampleAt(base+600, 100),
		sampleAt(base+1200, 100),
	}
	facts := factsOf(samples)
	if facts == nil {
		t.Fatal("factsOf returned nil, want an empty list")
	}
	if len(facts) != 0 {
		t.Errorf("facts = %v, want an empty list for fewer than three facts", facts)
	}
}

// Shots around midnight: the usual time is midnight, not noon.
func TestFactOddHour_UsualTimeAroundMidnight(t *testing.T) {
	pinLocal(t, time.UTC)
	shots := []Sample{}
	for d := 1; d <= 4; d++ {
		shots = append(shots, sampleAt(localTS(time.UTC, 2026, time.January, d, 23, 30), 80), sampleAt(localTS(time.UTC, 2026, time.January, d, 0, 30), 80))
	}
	if f, ok := factOddHour(shots); ok {
		t.Fatalf("a usual shot is called odd: %+v", f)
	}
	noon := localTS(time.UTC, 2026, time.January, 9, 12, 0)
	f, ok := factOddHour(append(shots, sampleAt(noon, 70)))
	if !ok || f.At == nil || *f.At != noon {
		t.Fatalf("fact = %+v, %v; want the noon shot", f, ok)
	}
}
