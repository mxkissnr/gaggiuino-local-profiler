package analytics

import (
	"testing"
	"time"
	_ "time/tzdata" // Europe/Berlin must load on hosts without a tz database

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// pinLocal runs the test with time.Local set to loc, restoring it afterwards:
// the local-day rules read time.Local, so every test here must fix it.
func pinLocal(t *testing.T, loc *time.Location) {
	t.Helper()
	old := time.Local
	time.Local = loc
	t.Cleanup(func() { time.Local = old })
}

// sampleAt is a scored Sample at ts with score.
func sampleAt(ts int64, score int) Sample {
	v := score
	return Sample{ID: ts, Timestamp: ts, Score: &v}
}

// localTS is the Unix time of a wall-clock reading in the pinned zone.
func localTS(loc *time.Location, y int, m time.Month, d, h, min int) int64 {
	return time.Date(y, m, d, h, min, 0, 0, loc).Unix()
}

func mustInt(t *testing.T, got *int, want int, label string) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s = nil, want %d", label, want)
	}
	if *got != want {
		t.Fatalf("%s = %d, want %d", label, *got, want)
	}
}

// TestTrendDailyBandRollingWindow pins the seven-day band's mean, min and max
// on every day from the first scored shot to the last.
func TestTrendDailyBandRollingWindow(t *testing.T) {
	pinLocal(t, time.UTC)
	day := func(d int) int64 { return localTS(time.UTC, 2026, time.January, d, 8, 0) }

	trend := trendOf([]Sample{
		sampleAt(day(1), 80),
		sampleAt(day(3), 90),
		sampleAt(day(4), 70),
	}, 90)

	if !trend.Long {
		t.Fatalf("Long = false, want true for the 90-day period")
	}
	if len(trend.Points) != 0 {
		t.Fatalf("Points = %d entries, want none on the long view", len(trend.Points))
	}
	wantDates := []string{"2026-01-01", "2026-01-02", "2026-01-03", "2026-01-04"}
	wantMean := []int{80, 80, 85, 80}
	wantMin := []int{80, 80, 80, 70}
	wantMax := []int{80, 80, 90, 90}
	if len(trend.Days) != len(wantDates) {
		t.Fatalf("Days = %d entries, want %d (%+v)", len(trend.Days), len(wantDates), trend.Days)
	}
	for i, d := range trend.Days {
		if d.Date != wantDates[i] {
			t.Fatalf("Days[%d].Date = %q, want %q", i, d.Date, wantDates[i])
		}
		mustInt(t, d.Mean, wantMean[i], "Days["+wantDates[i]+"].Mean")
		mustInt(t, d.Min, wantMin[i], "Days["+wantDates[i]+"].Min")
		mustInt(t, d.Max, wantMax[i], "Days["+wantDates[i]+"].Max")
	}
}

// TestTrendDailyBandNullsEmptyWindows leaves the three figures nil on a day
// whose seven-day window holds no shot.
func TestTrendDailyBandNullsEmptyWindows(t *testing.T) {
	pinLocal(t, time.UTC)
	day := func(d int) int64 { return localTS(time.UTC, 2026, time.January, d, 8, 0) }

	trend := trendOf([]Sample{
		sampleAt(day(1), 80),
		sampleAt(day(10), 90),
	}, 0)

	if len(trend.Days) != 10 {
		t.Fatalf("Days = %d entries, want 10 (2026-01-01..2026-01-10)", len(trend.Days))
	}
	for _, i := range []int{7, 8} { // 01-08 and 01-09
		d := trend.Days[i]
		if d.Mean != nil || d.Min != nil || d.Max != nil {
			t.Fatalf("Days[%d] %s = (%v, %v, %v), want all nil", i, d.Date, d.Mean, d.Min, d.Max)
		}
	}
	if trend.Days[9].Mean == nil || *trend.Days[9].Mean != 90 {
		t.Fatalf("Days[9] %s mean = %v, want 90", trend.Days[9].Date, trend.Days[9].Mean)
	}
}

// TestTrendDailyBandCrossesMonthAndDST walks one local day at a time over a
// month change and the 2026-03-29 clock change, never skipping or repeating a
// day.
func TestTrendDailyBandCrossesMonthAndDST(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatalf("LoadLocation(Europe/Berlin): %v", err)
	}
	pinLocal(t, loc)

	// DST starts on 2026-03-29, so this range crosses both a month and a
	// clock change.
	trend := trendOf([]Sample{
		sampleAt(localTS(loc, 2026, time.March, 28, 8, 0), 80),
		sampleAt(localTS(loc, 2026, time.April, 2, 8, 0), 90),
	}, 90)

	want := []string{"2026-03-28", "2026-03-29", "2026-03-30", "2026-03-31", "2026-04-01", "2026-04-02"}
	if len(trend.Days) != len(want) {
		t.Fatalf("Days = %d entries, want %d (%+v)", len(trend.Days), len(want), trend.Days)
	}
	for i, d := range trend.Days {
		if d.Date != want[i] {
			t.Fatalf("Days[%d].Date = %q, want %q", i, d.Date, want[i])
		}
	}
}

// TestTrendKeepsLateEveningShotOnItsLocalDay keys a shot by its local calendar
// day, so a late-evening brew stays on the day it was pulled.
func TestTrendKeepsLateEveningShotOnItsLocalDay(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatalf("LoadLocation(Europe/Berlin): %v", err)
	}
	pinLocal(t, loc)

	// 23:30 local on 2026-01-05 is 22:30 UTC, already the next day in UTC;
	// the day key must stay on the local calendar day.
	ts := localTS(loc, 2026, time.January, 5, 23, 30)
	trend := trendOf([]Sample{sampleAt(ts, 88)}, 90)
	if len(trend.Days) != 1 || trend.Days[0].Date != "2026-01-05" {
		t.Fatalf("Days = %+v, want only 2026-01-05", trend.Days)
	}
}

// TestTrendLongOnlyFor90AndAll pins which periods take the long view and the
// rounded mean, leaving unscored shots out of the points.
func TestTrendLongOnlyFor90AndAll(t *testing.T) {
	pinLocal(t, time.UTC)
	day := func(d int) int64 { return localTS(time.UTC, 2026, time.January, d, 8, 0) }
	page := []Sample{
		sampleAt(day(1), 80),
		sampleAt(day(2), 81),
		{ID: day(3), Timestamp: day(3)}, // unscored
		sampleAt(day(3), 86),
	}

	for _, days := range []int{7, 30} {
		trend := trendOf(page, days)
		if trend.Long {
			t.Fatalf("days %d: Long = true, want false", days)
		}
		if len(trend.Points) != 3 {
			t.Fatalf("days %d: Points = %d, want one per scored shot (3)", days, len(trend.Points))
		}
		if len(trend.Days) != 0 {
			t.Fatalf("days %d: Days = %d entries, want none on the short view", days, len(trend.Days))
		}
		if trend.Avg == nil || *trend.Avg != roundInt((80+81+86)/3.0) {
			t.Fatalf("days %d: Avg = %v, want %d", days, trend.Avg, roundInt((80+81+86)/3.0))
		}
	}

	for _, days := range []int{90, 0} {
		trend := trendOf(page, days)
		if !trend.Long {
			t.Fatalf("days %d: Long = false, want true", days)
		}
		if len(trend.Points) != 0 {
			t.Fatalf("days %d: Points = %d entries, want none on the long view", days, len(trend.Points))
		}
		if len(trend.Days) != 3 {
			t.Fatalf("days %d: Days = %d entries, want 3", days, len(trend.Days))
		}
		if trend.Avg == nil || *trend.Avg != 82 { // 247/3 = 82.33 -> 82
			t.Fatalf("days %d: Avg = %v, want 82", days, trend.Avg)
		}
	}

	empty := trendOf(nil, 30)
	if empty.Avg != nil || len(empty.Points) != 0 || len(empty.Days) != 0 {
		t.Fatalf("empty trend = %+v, want a nil average and empty arrays", empty)
	}
	if empty.Points == nil || empty.Days == nil {
		t.Fatalf("empty trend arrays are nil; the JSON must carry []")
	}
}

// TestTrendPointCarriesShotYield reads dose, yield and ratio from the shared
// shot metrics; the list row's stored weight is never the yield.
func TestTrendPointCarriesShotYield(t *testing.T) {
	pinLocal(t, time.UTC)
	shot := shots.Shot{
		"id":        int64(7),
		"timestamp": localTS(time.UTC, 2026, time.January, 2, 8, 0),
		"duration":  300.0,
		"weight":    999.0, // the list row's third yield source: never read
		"annotation": map[string]any{
			"dose":         18.0,
			"yield":        36.0,
			"grindSetting": "12",
			"coffee":       "Test bean",
		},
		"profile": map[string]any{"name": "Test profile"},
	}
	s := sampleOf(shot, intPtr(88), library.Library{})

	trend := trendOf([]Sample{s}, 30)
	if len(trend.Points) != 1 {
		t.Fatalf("Points = %d entries, want 1", len(trend.Points))
	}
	p := trend.Points[0]
	if p.ID != 7 || p.Score != 88 {
		t.Fatalf("point = %+v, want id 7 and score 88", p)
	}
	if p.Dose == nil || *p.Dose != 18 {
		t.Fatalf("Dose = %v, want 18", p.Dose)
	}
	if p.Yield == nil || *p.Yield != 36 {
		t.Fatalf("Yield = %v, want 36 (the annotated yield, not the row weight)", p.Yield)
	}
	if p.Ratio == nil || *p.Ratio != 2 {
		t.Fatalf("Ratio = %v, want 2", p.Ratio)
	}
	if p.Grind != "12" {
		t.Fatalf("Grind = %q, want \"12\"", p.Grind)
	}
	if p.Profile != "Test profile" || p.Coffee != "Test bean" {
		t.Fatalf("profile/coffee = %q/%q, want the shot's names", p.Profile, p.Coffee)
	}
}

// recipeSample is a scored Sample carrying the given figures.
func recipeSample(dose, yieldG, dur, grind *float64) Sample {
	v := 80
	return Sample{ID: 1, Timestamp: 1, Score: &v, Dose: dose, Yield: yieldG, DurationS: dur, GrindNum: grind}
}

func floatPtr(v float64) *float64 { return &v }

// TestRecipeAveragesAndRounding rounds dose and yield to 0.1 half up, the
// ratio from those rounded values, and the time to whole seconds.
func TestRecipeAveragesAndRounding(t *testing.T) {
	r := recipeOf([]Sample{
		recipeSample(floatPtr(18), floatPtr(36), floatPtr(28.4), nil),
		recipeSample(floatPtr(18.5), floatPtr(37.4), floatPtr(29), nil),
	})

	if r.Dose == nil || *r.Dose != 18.3 {
		t.Fatalf("Dose = %v, want 18.3 (round1 of 18.25, half up)", r.Dose)
	}
	if r.Yield == nil || *r.Yield != 36.7 {
		t.Fatalf("Yield = %v, want 36.7", r.Yield)
	}
	if r.Ratio == nil || *r.Ratio != 2 {
		t.Fatalf("Ratio = %v, want 2 (round1 of the mean of 2 and 2.02)", r.Ratio)
	}
	mustInt(t, r.Time, 29, "Time")
}

// TestRecipeRatioOnlyFromShotsWithDoseAndYield is #2414 and #2651: dose,
// yield and ratio all average over the shots that carry both, never over
// different shots; without a shot that carries both, only the dose or only
// the yield is averaged.
func TestRecipeRatioOnlyFromShotsWithDoseAndYield(t *testing.T) {
	r := recipeOf([]Sample{
		recipeSample(floatPtr(18), floatPtr(36), nil, nil),
		recipeSample(floatPtr(19), floatPtr(57), nil, nil),
		recipeSample(nil, floatPtr(35), nil, nil),
		recipeSample(nil, floatPtr(36), nil, nil),
		recipeSample(floatPtr(17), nil, nil, nil),
	})

	if r.Dose == nil || *r.Dose != 18.5 {
		t.Fatalf("Dose = %v, want 18.5 (the two paired shots)", r.Dose)
	}
	if r.Yield == nil || *r.Yield != 46.5 {
		t.Fatalf("Yield = %v, want 46.5 (the two paired shots)", r.Yield)
	}
	if r.Ratio == nil || *r.Ratio != 2.5 {
		t.Fatalf("Ratio = %v, want 2.5 (mean of 1:2 and 1:3, not 46.5/18.5)", r.Ratio)
	}
	if r.RatioShots != 2 {
		t.Fatalf("RatioShots = %d, want 2", r.RatioShots)
	}

	none := recipeOf([]Sample{
		recipeSample(floatPtr(18), nil, nil, nil),
		recipeSample(nil, floatPtr(36), nil, nil),
	})
	if none.Dose == nil || *none.Dose != 18 {
		t.Fatalf("Dose = %v, want 18 without a paired shot", none.Dose)
	}
	if none.Yield != nil || none.Ratio != nil || none.RatioShots != 0 {
		t.Fatalf("Yield = %v, Ratio = %v (%d shots), want nil, nil and 0 without a shot carrying both", none.Yield, none.Ratio, none.RatioShots)
	}
}

// TestRecipeOnePairAmongMany is #2651: a single shot carrying both dose and
// yield sets all three figures; the unpaired shots beside it are ignored.
func TestRecipeOnePairAmongMany(t *testing.T) {
	r := recipeOf([]Sample{
		recipeSample(nil, floatPtr(35), nil, nil),
		recipeSample(nil, floatPtr(36), nil, nil),
		recipeSample(nil, floatPtr(37), nil, nil),
		recipeSample(floatPtr(18), floatPtr(36), nil, nil),
	})

	if r.Dose == nil || *r.Dose != 18 {
		t.Fatalf("Dose = %v, want 18 (the one paired shot)", r.Dose)
	}
	if r.Yield == nil || *r.Yield != 36 {
		t.Fatalf("Yield = %v, want 36 (the one paired shot)", r.Yield)
	}
	if r.Ratio == nil || *r.Ratio != 2 {
		t.Fatalf("Ratio = %v, want 2", r.Ratio)
	}
	if r.RatioShots != 1 {
		t.Fatalf("RatioShots = %d, want 1", r.RatioShots)
	}
}

// TestRecipeYieldAlone is #2651: without a dose the mean yield stands alone.
func TestRecipeYieldAlone(t *testing.T) {
	r := recipeOf([]Sample{
		recipeSample(nil, floatPtr(35), nil, nil),
		recipeSample(nil, floatPtr(36), nil, nil),
	})

	if r.Dose != nil {
		t.Fatalf("Dose = %v, want nil", r.Dose)
	}
	if r.Yield == nil || *r.Yield != 35.5 {
		t.Fatalf("Yield = %v, want 35.5", r.Yield)
	}
	if r.Ratio != nil || r.RatioShots != 0 {
		t.Fatalf("Ratio = %v (%d shots), want nil and 0", r.Ratio, r.RatioShots)
	}
}

// TestRecipeSkipsZeroFigures is #1467: a shot that recorded a zero dose,
// yield or time (an aborted or half-logged one) contributes to neither the
// average nor the ratio, so the figures of the good shots stand alone.
func TestRecipeSkipsZeroFigures(t *testing.T) {
	r := recipeOf([]Sample{
		recipeSample(floatPtr(18), floatPtr(36), floatPtr(30), nil),
		recipeSample(floatPtr(0), floatPtr(0), floatPtr(0), nil),
	})

	if r.Dose == nil || *r.Dose != 18 {
		t.Fatalf("Dose = %v, want 18 (the zero shot skipped)", r.Dose)
	}
	if r.Yield == nil || *r.Yield != 36 {
		t.Fatalf("Yield = %v, want 36 (the zero shot skipped)", r.Yield)
	}
	mustInt(t, r.Time, 30, "Time")
}

// TestRecipeGrindRangeMixesStringAndNumber mixes numeric and free-text
// settings, and gives min == max for a single setting.
func TestRecipeGrindRangeMixesStringAndNumber(t *testing.T) {
	pinLocal(t, time.UTC)
	shotWith := func(setting any) Sample {
		return sampleOf(shots.Shot{
			"id":         int64(1),
			"timestamp":  localTS(time.UTC, 2026, time.January, 2, 8, 0),
			"annotation": map[string]any{"grindSetting": setting},
		}, intPtr(80), library.Library{})
	}

	r := recipeOf([]Sample{
		shotWith("12"),
		shotWith(14.0),
		shotWith("Setting 13,5"),
	})
	if r.GrindMin == nil || *r.GrindMin != 12 {
		t.Fatalf("GrindMin = %v, want 12", r.GrindMin)
	}
	if r.GrindMax == nil || *r.GrindMax != 14 {
		t.Fatalf("GrindMax = %v, want 14", r.GrindMax)
	}

	one := recipeOf([]Sample{shotWith("12")})
	if one.GrindMin == nil || one.GrindMax == nil || *one.GrindMin != 12 || *one.GrindMax != 12 {
		t.Fatalf("one-setting grind range = %v..%v, want 12..12 (min == max)", one.GrindMin, one.GrindMax)
	}
}

// TestRecipeNullFields leaves every field nil when no shot carries it.
func TestRecipeNullFields(t *testing.T) {
	pinLocal(t, time.UTC)
	s := sampleOf(shots.Shot{
		"id":        int64(1),
		"timestamp": localTS(time.UTC, 2026, time.January, 2, 8, 0),
	}, intPtr(80), library.Library{})

	r := recipeOf([]Sample{s})
	if r.Dose != nil || r.Yield != nil || r.Ratio != nil || r.Time != nil || r.GrindMin != nil || r.GrindMax != nil {
		t.Fatalf("Recipe = %+v, want every field nil", r)
	}
}

func TestGrindOfReadsNumbersAndText(t *testing.T) {
	text, num := grindOf("14")
	if text != "14" || num == nil || *num != 14 {
		t.Fatalf("grindOf(14) = %q, %v, want \"14\", 14", text, num)
	}
	text, num = grindOf("Setting 13,5")
	if text != "Setting 13,5" || num == nil || *num != 13.5 {
		t.Fatalf("grindOf(\"Setting 13,5\") = %q, %v, want the text and 13.5", text, num)
	}
	text, num = grindOf("")
	if text != "" || num != nil {
		t.Fatalf("grindOf(\"\") = %q, %v, want empty and nil", text, num)
	}
}
