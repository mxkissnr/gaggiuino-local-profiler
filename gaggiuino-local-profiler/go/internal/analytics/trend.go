package analytics

import "time"

// The Statistics page's score trend (#1490) and recipe averages (#1467),
// moved from the browser (#2320). Both read the window's scored shots; every
// per-shot figure comes from shots.ComputeShotMetrics, never from a stored
// row weight.

const (
	dayKeyLayout = "2006-01-02"
	// trendWindow is the width of the rolling band's window: the day itself
	// plus the six before it.
	trendWindow = 7
)

// Trend is the score trend card: one point per scored shot on the 7- and
// 30-day periods, one entry per local calendar day with a seven-day band on
// the 90-day and whole-history periods.
type Trend struct {
	Long   bool         `json:"long"`
	Avg    *int         `json:"avg"`
	Points []TrendPoint `json:"points"`
	Days   []TrendDay   `json:"days"`
}

// TrendPoint is one scored shot on the short trend.
type TrendPoint struct {
	ID        int64    `json:"id"`
	Timestamp int64    `json:"timestamp"`
	Score     int      `json:"score"`
	DurationS *float64 `json:"durationS"`
	Dose      *float64 `json:"dose"`
	Yield     *float64 `json:"yield"`
	Ratio     *float64 `json:"ratio"`
	Grind     string   `json:"grind"`
	Profile   string   `json:"profile"`
	Coffee    string   `json:"coffee"`
}

// TrendDay is one local calendar day on the long trend; the three figures
// cover the seven-day window ending that day and are null when it holds no
// shot.
type TrendDay struct {
	Date string `json:"date"`
	Mean *int   `json:"mean"`
	Min  *int   `json:"min"`
	Max  *int   `json:"max"`
}

// Recipe is the "Your recipe on average" card; every field is null when no
// shot of the window carries it. Dose, Yield and Ratio describe the same
// shots (#2651): the ones that carry both dose and yield. Without any such
// shot, Dose and Yield are never both set and Ratio stays null.
type Recipe struct {
	Dose  *float64 `json:"dose"`
	Yield *float64 `json:"yield"`
	Ratio *float64 `json:"ratio"`
	// RatioShots counts the shots dose, yield and ratio average over (#2414, #2651).
	RatioShots int      `json:"ratioShots"`
	Time       *int     `json:"time"`
	GrindMin   *float64 `json:"grindMin"`
	GrindMax   *float64 `json:"grindMax"`
}

// trendOf builds the trend card for the window's page and period (0 = whole
// history). Points and Days are never nil, so the JSON always carries an
// array.
func trendOf(page []Sample, days int) Trend {
	t := Trend{
		Long:   days == 90 || days == 0,
		Points: []TrendPoint{},
		Days:   []TrendDay{},
	}
	sum, scored := 0, 0
	for _, s := range page {
		if s.Score == nil {
			continue
		}
		sum += *s.Score
		scored++
	}
	if scored == 0 {
		return t
	}
	avg := roundInt(float64(sum) / float64(scored))
	t.Avg = &avg

	if !t.Long {
		for _, s := range page {
			if s.Score == nil {
				continue
			}
			t.Points = append(t.Points, TrendPoint{
				ID:        s.ID,
				Timestamp: s.Timestamp,
				Score:     *s.Score,
				DurationS: s.DurationS,
				Dose:      s.Dose,
				Yield:     s.Yield,
				Ratio:     s.Ratio,
				Grind:     s.Grind,
				Profile:   s.Profile,
				Coffee:    s.Coffee,
			})
		}
		return t
	}

	byDay := map[int64][]int{}
	var first, last int64
	haveFirst := false
	for _, s := range page {
		if s.Score == nil {
			continue
		}
		n := dayNum(s.Timestamp)
		if !haveFirst {
			first, last = n, n
			haveFirst = true
		}
		if n < first {
			first = n
		}
		if n > last {
			last = n
		}
		byDay[n] = append(byDay[n], *s.Score)
	}
	if !haveFirst {
		return t
	}

	for n := first; n <= last; n++ {
		day := TrendDay{Date: keyFromNum(n)}
		var win []int
		for w := n - trendWindow + 1; w <= n; w++ {
			win = append(win, byDay[w]...)
		}
		if len(win) > 0 {
			mean := roundInt(meanOf(win))
			minV, maxV := win[0], win[0]
			for _, v := range win[1:] {
				if v < minV {
					minV = v
				}
				if v > maxV {
					maxV = v
				}
			}
			day.Mean, day.Min, day.Max = &mean, &minV, &maxV
		}
		t.Days = append(t.Days, day)
	}
	return t
}

// meanOf is the arithmetic mean of a non-empty score slice.
func meanOf(xs []int) float64 {
	sum := 0
	for _, v := range xs {
		sum += v
	}
	return float64(sum) / float64(len(xs))
}

// meanOfFloat is the arithmetic mean of a non-empty slice.
func meanOfFloat(xs []float64) float64 {
	sum := 0.0
	for _, v := range xs {
		sum += v
	}
	return sum / float64(len(xs))
}

// recipeOf averages the window's scored shots: dose, yield and ratio to 0.1
// over the shots that carry both dose and yield (#2651), so the three numbers
// describe the same shots; the ratio is the mean of the per-shot ratios, never
// from the two averages (#2414). Without a shot that carries both, Ratio is
// null and RatioShots 0, and only the dose or the yield is averaged over the
// shots that carry it, never both. The time averages to whole seconds, and the
// grind position range is unchanged.
func recipeOf(page []Sample) Recipe {
	var doses, yields, pairDoses, pairYields, times []float64
	var grindMin, grindMax *float64
	for _, s := range page {
		if s.Score == nil {
			continue
		}
		hasDose := s.Dose != nil && *s.Dose > 0
		hasYield := s.Yield != nil && *s.Yield > 0
		if hasDose {
			doses = append(doses, *s.Dose)
		}
		if hasYield {
			yields = append(yields, *s.Yield)
		}
		if hasDose && hasYield {
			pairDoses = append(pairDoses, *s.Dose)
			pairYields = append(pairYields, *s.Yield)
		}
		if s.DurationS != nil && *s.DurationS > 0 {
			times = append(times, *s.DurationS)
		}
		if s.GrindNum != nil {
			v := *s.GrindNum
			if grindMin == nil || v < *grindMin {
				lo := v
				grindMin = &lo
			}
			if grindMax == nil || v > *grindMax {
				hi := v
				grindMax = &hi
			}
		}
	}

	var r Recipe
	if len(pairDoses) > 0 {
		ratios := make([]float64, len(pairDoses))
		for i := range pairDoses {
			ratios[i] = pairYields[i] / pairDoses[i]
		}
		dv := round1(meanOfFloat(pairDoses))
		yv := round1(meanOfFloat(pairYields))
		rv := round1(meanOfFloat(ratios))
		r.Dose, r.Yield, r.Ratio = &dv, &yv, &rv
	} else if len(doses) > 0 {
		v := round1(meanOfFloat(doses))
		r.Dose = &v
	} else if len(yields) > 0 {
		v := round1(meanOfFloat(yields))
		r.Yield = &v
	}
	r.RatioShots = len(pairDoses)
	if len(times) > 0 {
		v := roundInt(meanOfFloat(times))
		r.Time = &v
	}
	r.GrindMin, r.GrindMax = grindMin, grindMax
	return r
}

// dayNum is ts's local calendar day as a serial day number, read back in UTC
// so consecutive days differ by exactly one across a DST change and never
// skip or repeat a day (the browser's _dayKeyNum rule).
func dayNum(ts int64) int64 {
	t := time.Unix(ts, 0).In(time.Local)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC).Unix() / daySeconds
}

// keyFromNum is the inverse of dayNum: the UTC formatting of n*86400.
func keyFromNum(n int64) string {
	return time.Unix(n*daySeconds, 0).UTC().Format(dayKeyLayout)
}
