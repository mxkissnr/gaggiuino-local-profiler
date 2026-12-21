package analytics

import (
	"math"
	"sort"
	"time"
)

// The "Did you know?" facts (#1467, #2320): the selection rules of the old
// browser computeFacts, moved to Go. Go only picks a fact and returns its raw
// values; formatting (dates, units, weekday names in the viewer's locale)
// stays in TypeScript. All clock values are local (time.Local, #2274) and the
// weekday numbering is JavaScript's, 0 = Sunday.

// Fact is one selected "Did you know?" card. Values is never nil and Rows is
// never nil, so the JSON always carries an object and an array.
type Fact struct {
	ID      string             `json:"id"`
	Icon    string             `json:"icon"`
	TextKey string             `json:"textKey"`
	Night   bool               `json:"night"`
	Gauge   *float64           `json:"gauge"`
	At      *int64             `json:"at"`
	Until   *int64             `json:"until"`
	Score   *int               `json:"score"`
	Values  map[string]float64 `json:"values"`
	Rows    []FactRow          `json:"rows"`
}

// FactRow is one line of a fact: a shot time with its score, or a weekday
// summary.
type FactRow struct {
	At      *int64 `json:"at"`
	Weekday *int   `json:"weekday"`
	Shots   *int   `json:"shots"`
	Score   *int   `json:"score"`
	Avg     *int   `json:"avg"`
}

const (
	nightStartHour      = 23
	nightEndHour        = 4
	nightGroupShiftSecs = nightEndHour * 3600
)

// factsOf selects the facts over the machine's whole history, oldest first.
// The list is empty (never nil) with fewer than three facts, matching the
// browser rule.
func factsOf(scoped []Sample) []Fact {
	sorted := make([]Sample, len(scoped))
	copy(sorted, scoped)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Timestamp < sorted[j].Timestamp })

	facts := []Fact{}
	if f, ok := factOddHour(sorted); ok {
		facts = append(facts, f)
	}
	if f, ok := factNightRound(sorted); ok {
		facts = append(facts, f)
	}
	if f, ok := factFirstHundred(sorted); ok {
		facts = append(facts, f)
	}
	if f, ok := factHundredRun(sorted); ok {
		facts = append(facts, f)
	}
	if f, ok := factBestWeekday(sorted); ok {
		facts = append(facts, f)
	}
	if f, ok := factTotalYield(sorted); ok {
		facts = append(facts, f)
	}
	if f, ok := factTotalTime(sorted); ok {
		facts = append(facts, f)
	}
	if f, ok := factLongestBreak(sorted); ok {
		facts = append(facts, f)
	}
	if f, ok := factQuickRefill(sorted); ok {
		facts = append(facts, f)
	}
	if f, ok := factLongestShot(sorted); ok {
		facts = append(facts, f)
	}
	if len(facts) < 3 {
		return []Fact{}
	}
	return facts
}

// newFact starts a fact with a non-nil Values map and Rows slice.
func newFact(id, icon, textKey string) Fact {
	return Fact{ID: id, Icon: icon, TextKey: textKey, Values: map[string]float64{}, Rows: []FactRow{}}
}

func localAt(ts int64) time.Time { return time.Unix(ts, 0).In(time.Local) }

func minuteOfDay(ts int64) float64 {
	t := localAt(ts)
	return float64(t.Hour()*60 + t.Minute())
}

// circularMinutes is the shortest distance in minutes between two
// minute-of-day values: 23:30 is one hour from 00:30, not twenty-three.
func circularMinutes(a, b float64) float64 {
	raw := math.Mod(math.Abs(a-b), 1440)
	return math.Min(raw, 1440-raw)
}

// unwrapMinutes returns the minutes of the day as one span without a jump at
// midnight: the day is cut in its longest shot-free stretch, and minutes before
// the cut count into the next day (up to 2879).
func unwrapMinutes(mins []float64) []float64 {
	s := make([]float64, len(mins))
	copy(s, mins)
	sort.Float64s(s)
	cut, longest := s[0], s[0]+1440-s[len(s)-1]
	for i := 1; i < len(s); i++ {
		if gap := s[i] - s[i-1]; gap > longest {
			cut, longest = s[i], gap
		}
	}
	for i, m := range s {
		if m < cut {
			s[i] = m + 1440
		}
	}
	return s
}

func median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	s := make([]float64, len(values))
	copy(s, values)
	sort.Float64s(s)
	mid := len(s) / 2
	if len(s)%2 == 1 {
		return s[mid]
	}
	return (s[mid-1] + s[mid]) / 2
}

// percentile is the linear-interpolated percentile of an unsorted list.
func percentile(values []float64, p float64) float64 {
	if len(values) == 0 {
		return 0
	}
	s := make([]float64, len(values))
	copy(s, values)
	sort.Float64s(s)
	pos := p * float64(len(s)-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	loV := s[lo]
	hiV := s[hi]
	return loV + (hiV-loV)*(pos-float64(lo))
}

func factOddHour(sorted []Sample) (Fact, bool) {
	if len(sorted) == 0 {
		return Fact{}, false
	}
	mins := make([]float64, len(sorted))
	for i, s := range sorted {
		mins[i] = minuteOfDay(s.Timestamp)
	}
	mins = unwrapMinutes(mins)
	med := math.Mod(median(mins), 1440)
	var best *Sample
	bestDist := -1.0
	for i := range sorted {
		dist := circularMinutes(minuteOfDay(sorted[i].Timestamp), med)
		if dist > bestDist {
			bestDist = dist
			best = &sorted[i]
		}
	}
	if best == nil || bestDist < 240 {
		return Fact{}, false
	}
	hour := localAt(best.Timestamp).Hour()
	night := hour >= 22 || hour < 5
	f := newFact("odd_hour", "moon", "analytics_fact_odd_hour_day")
	if night {
		f.TextKey = "analytics_fact_odd_hour"
		f.Night = true
	}
	at := best.Timestamp
	f.At = &at
	f.Score = best.Score
	f.Values["p10"] = math.Mod(percentile(mins, 0.1), 1440)
	f.Values["p90"] = math.Mod(percentile(mins, 0.9), 1440)
	return f, true
}

func factNightRound(sorted []Sample) (Fact, bool) {
	nightShots := make([]Sample, 0, len(sorted))
	for _, s := range sorted {
		h := localAt(s.Timestamp).Hour()
		if h >= nightStartHour || h < nightEndHour {
			nightShots = append(nightShots, s)
		}
	}
	if len(nightShots) == 0 {
		return Fact{}, false
	}
	keyOf := func(ts int64) string {
		t := time.Unix(ts-nightGroupShiftSecs, 0).In(time.Local)
		return t.Format("2006-01-02")
	}
	groups := map[string][]Sample{}
	order := []string{}
	for _, s := range nightShots {
		k := keyOf(s.Timestamp)
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], s)
	}
	var best []Sample
	for _, k := range order {
		if len(groups[k]) > len(best) {
			best = groups[k]
		}
	}
	if len(best) < 3 {
		return Fact{}, false
	}
	start := best[0]
	end := best[len(best)-1]
	spanMin := math.Max(1, math.Round(float64(end.Timestamp-start.Timestamp)/60))
	f := newFact("night_round", "cups", "analytics_fact_night_round")
	f.Night = true
	at, until := start.Timestamp, end.Timestamp
	f.At = &at
	f.Until = &until
	f.Values["n"] = float64(len(best))
	f.Values["minutes"] = spanMin
	for _, s := range best {
		rowAt := s.Timestamp
		f.Rows = append(f.Rows, FactRow{At: &rowAt, Score: s.Score})
	}
	return f, true
}

func factFirstHundred(sorted []Sample) (Fact, bool) {
	var first *Sample
	for i := range sorted {
		if sorted[i].Score != nil && *sorted[i].Score == 100 {
			first = &sorted[i]
			break
		}
	}
	if first == nil {
		return Fact{}, false
	}
	t := localAt(first.Timestamp)
	f := newFact("first_hundred", "clock", "analytics_fact_first_hundred")
	if t.Hour() == t.Minute() {
		f.TextKey = "analytics_fact_first_hundred_wish"
	}
	at := first.Timestamp
	f.At = &at
	f.Score = first.Score
	return f, true
}

func factHundredRun(sorted []Sample) (Fact, bool) {
	run := 0
	bestRun := 0
	var runStart, bestStart, bestEnd *Sample
	for i := range sorted {
		s := &sorted[i]
		if s.Score != nil && *s.Score == 100 {
			if run == 0 {
				runStart = s
			}
			run++
			if run > bestRun {
				bestRun = run
				bestStart = runStart
				bestEnd = s
			}
		} else {
			run = 0
		}
	}
	if bestRun < 3 || bestStart == nil || bestEnd == nil {
		return Fact{}, false
	}
	f := newFact("hundred_run", "bolt", "analytics_fact_hundred_run")
	at, until := bestStart.Timestamp, bestEnd.Timestamp
	f.At = &at
	f.Until = &until
	f.Values["n"] = float64(bestRun)
	return f, true
}

func factBestWeekday(sorted []Sample) (Fact, bool) {
	var n [7]int
	var sum [7]int
	for _, s := range sorted {
		if s.Score == nil {
			continue
		}
		wd := int(localAt(s.Timestamp).Weekday())
		n[wd]++
		sum[wd] += *s.Score
	}
	qualified := []int{}
	for i := 0; i < 7; i++ {
		if n[i] >= 5 {
			qualified = append(qualified, i)
		}
	}
	if len(qualified) < 3 {
		return Fact{}, false
	}
	avgOf := func(i int) float64 {
		if n[i] == 0 {
			return 0
		}
		return float64(sum[i]) / float64(n[i])
	}
	byAvg := make([]int, len(qualified))
	copy(byAvg, qualified)
	sort.SliceStable(byAvg, func(a, b int) bool { return avgOf(byAvg[a]) > avgOf(byAvg[b]) })

	bestWd := byAvg[0]
	minShots := n[qualified[0]]
	for _, i := range qualified[1:] {
		if n[i] < minShots {
			minShots = n[i]
		}
	}
	rare := n[bestWd] == minShots

	f := newFact("best_weekday", "cal", "analytics_fact_best_weekday")
	if rare {
		f.TextKey = "analytics_fact_best_weekday_rare"
	}
	avg := roundInt(avgOf(bestWd))
	shots := n[bestWd]
	f.Values["weekday"] = float64(bestWd)
	f.Values["avg"] = float64(avg)
	f.Values["shots"] = float64(shots)
	top := byAvg
	if len(top) > 4 {
		top = top[:4]
	}
	for _, i := range top {
		rowWd := i
		rowShots := n[i]
		rowAvg := roundInt(avgOf(i))
		f.Rows = append(f.Rows, FactRow{Weekday: &rowWd, Shots: &rowShots, Avg: &rowAvg})
	}
	return f, true
}

func factTotalYield(sorted []Sample) (Fact, bool) {
	grams := 0.0
	shots := 0
	for _, s := range sorted {
		if s.Yield != nil && *s.Yield > 0 {
			grams += *s.Yield
			shots++
		}
	}
	if shots == 0 || grams < 1000 {
		return Fact{}, false
	}
	rem := math.Mod(grams, 10000)
	nextL := (math.Floor(grams/10000) + 1) * 10
	avgG := grams / float64(shots)
	toNext := math.Max(0, math.Ceil((nextL*1000-grams)/avgG))

	f := newFact("total_yield", "jug", "analytics_fact_total_yield")
	gauge := rem / 10000 * 100
	f.Gauge = &gauge
	f.Values["grams"] = grams
	f.Values["shots"] = float64(shots)
	f.Values["toNext"] = toNext
	f.Values["nextL"] = nextL
	return f, true
}

func factTotalTime(sorted []Sample) (Fact, bool) {
	seconds := 0.0
	shots := 0
	for _, s := range sorted {
		if s.DurationS != nil && *s.DurationS > 5 {
			seconds += *s.DurationS
			shots++
		}
	}
	if shots == 0 || seconds < 1800 {
		return Fact{}, false
	}
	key := "analytics_fact_total_time"
	if seconds >= 5400 {
		key = "analytics_fact_total_time_movie"
	}
	f := newFact("total_time", "film", key)
	f.Values["seconds"] = seconds
	f.Values["shots"] = float64(shots)
	return f, true
}

func factLongestBreak(sorted []Sample) (Fact, bool) {
	maxGap := int64(0)
	var before, after *Sample
	for i := 1; i < len(sorted); i++ {
		gap := sorted[i].Timestamp - sorted[i-1].Timestamp
		if gap > maxGap {
			maxGap = gap
			before = &sorted[i-1]
			after = &sorted[i]
		}
	}
	if maxGap < 2*daySeconds || before == nil || after == nil {
		return Fact{}, false
	}
	f := newFact("longest_break", "suitcase", "analytics_fact_longest_break")
	at, until := before.Timestamp, after.Timestamp
	f.At = &at
	f.Until = &until
	f.Score = after.Score
	f.Values["gap"] = float64(maxGap)
	return f, true
}

func factQuickRefill(sorted []Sample) (Fact, bool) {
	minGap := math.Inf(1)
	var first *Sample
	for i := 1; i < len(sorted); i++ {
		gap := float64(sorted[i].Timestamp - sorted[i-1].Timestamp)
		// Sub-10 s gaps are duplicate imports of one shot, not a real refill.
		if gap >= 10 && gap < minGap {
			minGap = gap
			first = &sorted[i-1]
		}
	}
	if first == nil || minGap >= 300 {
		return Fact{}, false
	}
	f := newFact("quick_refill", "bolt", "analytics_fact_quick_refill")
	at := first.Timestamp
	f.At = &at
	f.Values["gap"] = minGap
	return f, true
}

func factLongestShot(sorted []Sample) (Fact, bool) {
	var best *Sample
	bestBrew := 0.0
	for i := range sorted {
		s := &sorted[i]
		if s.DurationS == nil {
			continue
		}
		if *s.DurationS > bestBrew {
			bestBrew = *s.DurationS
			best = s
		}
	}
	if best == nil || bestBrew <= 60 {
		return Fact{}, false
	}
	f := newFact("longest_shot", "snail", "analytics_fact_longest_shot")
	at := best.Timestamp
	f.At = &at
	f.Score = best.Score
	f.Values["seconds"] = bestBrew
	return f, true
}
