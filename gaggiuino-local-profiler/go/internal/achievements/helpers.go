package achievements

import (
	"encoding/json"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/maintenance"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// The small pure helpers the badge check() functions in registry.go share.
// Kept separate from the registry itself so that file stays a readable data
// list.

// maxShotID is the ceiling for real shot ids (shots.MaxShotID) — demo shots
// are namespaced far above it.
const maxShotID = shots.MaxShotID

// demoIDBase is the base of the demo-shot id range (internal/system's
// demoIDBase, unexported there — every domain package redefines the
// constants it needs, same pattern as internal/system/version.go's
// glpVersion).
const demoIDBase = 900_000_000

// isDemoShot reports whether a shot's id is above the real-id ceiling (a
// seeded demo shot).
func isDemoShot(shot shots.Shot) bool {
	id, ok := asInt64(shot["id"])
	if !ok {
		return true // missing id -> treated as demo/excluded
	}
	return id > maxShotID
}

func isDemoLibraryID(id int64) bool {
	return id >= demoIDBase && id < demoIDBase*2
}

// stddev returns the population standard deviation (0 for fewer than 2
// samples).
func stddev(vals []float64) float64 {
	if len(vals) < 2 {
		return 0
	}
	var sum float64
	for _, v := range vals {
		sum += v
	}
	mean := sum / float64(len(vals))
	var acc float64
	for _, v := range vals {
		acc += (v - mean) * (v - mean)
	}
	return math.Sqrt(acc / float64(len(vals)))
}

// hasPressurePlateau reports whether some >= windowSec stretch holds pressure
// within +/- tolerance bar.
func hasPressurePlateau(times, pressures []float64, windowSec, tolerance float64) bool {
	if len(times) == 0 || len(times) != len(pressures) {
		return false
	}
	lo := 0
	for hi := 0; hi < len(times); hi++ {
		for times[hi]-times[lo] > windowSec {
			lo++
		}
		if times[hi]-times[lo] >= windowSec {
			mn, mx := pressures[lo], pressures[lo]
			for _, p := range pressures[lo : hi+1] {
				mn, mx = min(mn, p), max(mx, p) // NaN stays: a gap is no plateau
			}
			if mx-mn <= tolerance {
				return true
			}
		}
	}
	return false
}

// datapointsScaled reads shot.datapoints[key] as a []float64 with each value
// divided by div, each sample at its own index and NaN for a missing reading
// (#2693); nil without any reading. newCurveStats passes a *shotSeries (the curve decoded once,
// #1616); any other shot is decoded here.
func datapointsScaled(shot shots.Shot, key string, div float64) []float64 {
	if ss, ok := shot["datapoints"].(*shotSeries); ok {
		vals := ss.samples(key)
		out := make([]float64, len(vals))
		for i, f := range vals {
			out[i] = f / div
		}
		return out
	}
	dp := shots.DatapointsMap(shot)
	arr, _ := dp[key].([]any)
	out := make([]float64, len(arr))
	found := false
	for i, x := range arr {
		f, ok := asFloat64(x)
		if !ok {
			f = math.NaN()
		}
		out[i], found = f/div, found || ok
	}
	if !found {
		return nil
	}
	return out
}

// finalWeightG returns the max of shotWeight (or weight), tenths -> grams.
func finalWeightG(shot shots.Shot) float64 {
	if cs := curveOf(shot); cs != nil {
		return cs.finalWeightG
	}
	w := datapointsScaled(shot, "shotWeight", 10)
	if len(w) == 0 {
		w = datapointsScaled(shot, "weight", 10)
	}
	mx := 0.0
	for _, v := range w {
		if v > mx {
			mx = v
		}
	}
	return mx
}

// isTempStable is the temp_stable test: more than 5 temperature samples
// with a standard deviation within tempStableToleranceC.
func isTempStable(shot shots.Shot) bool {
	if cs := curveOf(shot); cs != nil {
		return cs.tempStable
	}
	t := slices.DeleteFunc(datapointsScaled(shot, "temperature", 10), math.IsNaN)
	return len(t) > 5 && stddev(t) <= tempStableToleranceC
}

// hasShotPressurePlateau is the pressure_flat test on one shot.
func hasShotPressurePlateau(shot shots.Shot) bool {
	if cs := curveOf(shot); cs != nil {
		return cs.pressurePlateau
	}
	times := datapointsScaled(shot, "timeInShot", 10)
	pressures := datapointsScaled(shot, "pressure", 10)
	return hasPressurePlateau(times, pressures, pressurePlateauWindowS, pressurePlateauToleranceBar)
}

// shotPreinfusionSeconds is the preinfusion duration the shot page shows
// (shots.DetectPhases), or nil when the curve has no split.
func shotPreinfusionSeconds(shot shots.Shot) *float64 {
	if cs := curveOf(shot); cs != nil {
		return cs.preinfusionSeconds
	}
	pre, _, _, ok := shots.DetectPhases(shots.NewPhaseSeries(func(key string) []float64 {
		return datapointsScaled(shot, key, 10)
	}))
	if !ok {
		return nil
	}
	return &pre
}

// totalYieldG sums every shot's final weight, in grams.
func totalYieldG(c *Context) float64 {
	var sum float64
	for _, s := range c.Shots {
		sum += finalWeightG(s)
	}
	return sum
}

// shotsSortedByTimestamp returns the context's shots ordered by their
// timestamp field (Unix seconds, ascending). Shots without a numeric
// timestamp keep their relative order and sort first.
func shotsSortedByTimestamp(c *Context) []shots.Shot {
	out := append([]shots.Shot(nil), c.Shots...)
	sort.SliceStable(out, func(i, j int) bool {
		ti, _ := asInt64(out[i]["timestamp"])
		tj, _ := asInt64(out[j]["timestamp"])
		return ti < tj
	})
	return out
}

// shotRatio returns yield / dose, or nil.
func shotRatio(shot shots.Shot) *float64 {
	dose := shot.Annotation().Dose
	if dose == 0 {
		return nil
	}
	w := finalWeightG(shot)
	if w == 0 {
		return nil
	}
	r := w / dose
	return &r
}

// beanID extracts a library bean's numeric id (int64 or float64 as decoded
// from JSON).
func beanID(bean library.Entity) (int64, bool) {
	return asInt64(bean["id"])
}

// currentDayStreak returns the length of the run of consecutive local
// calendar days in dateSet that ends today or yesterday. Days are the
// server's local calendar days (time.Local), the same day the shot list's
// today-count uses (#1727), matching shotDaySet's keys.
func currentDayStreak(dateSet map[string]bool, nowMS int64) int {
	now := time.UnixMilli(nowMS).In(time.Local)
	// Step from local noon with AddDate so a DST change never skips or
	// repeats a calendar day.
	cursor := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, time.Local)
	if !dateSet[cursor.Format("2006-01-02")] {
		cursor = cursor.AddDate(0, 0, -1)
		if !dateSet[cursor.Format("2006-01-02")] {
			return 0
		}
	}
	streak := 0
	for dateSet[cursor.Format("2006-01-02")] {
		streak++
		cursor = cursor.AddDate(0, 0, -1)
	}
	return streak
}

// textMatchesAny reports a case-insensitive substring match against any
// keyword.
func textMatchesAny(text string, keywords []string) bool {
	if text == "" {
		return false
	}
	norm := strings.ToLower(text)
	for _, k := range keywords {
		if strings.Contains(norm, k) {
			return true
		}
	}
	return false
}

// maintenanceCleanStreakDays returns "days without an overdue day-based
// maintenance task", re-derived from log history + current thresholds. The
// result is an approximation.
func maintenanceCleanStreakDays(ctx *Context) int {
	const dayMS = float64(86_400_000)
	var latestResetMS *float64
	nowMS := float64(ctx.Now)

	var firstMachineID int64 = 1
	if len(ctx.Machines) > 0 {
		firstMachineID = ctx.Machines[0].ID
	}

	for task := range ctx.StaticMaintenanceTasks {
		global := maintenance.IsGlobalTask(task)
		var scopeIDs []int64
		if global {
			scopeIDs = []int64{firstMachineID}
		} else {
			for _, m := range ctx.Machines {
				scopeIDs = append(scopeIDs, m.ID)
			}
		}
		for _, machineID := range scopeIDs {
			conf := ctx.MaintenanceConfigByMachine[machineID]
			thresholdDays, ok := asFloat64(taskField(conf, task, "threshold_days"))
			if !ok || thresholdDays == 0 {
				continue
			}
			var stamps []float64
			for _, l := range ctx.MaintenanceLogs {
				if l.Task != task {
					continue
				}
				if !global && l.MachineID != machineID {
					continue
				}
				stamps = append(stamps, float64(l.TS)*1000)
			}
			if len(stamps) == 0 {
				continue
			}
			sortFloats(stamps)

			reset := stamps[0]
			for i := 1; i < len(stamps); i++ {
				if (stamps[i]-stamps[i-1])/dayMS > thresholdDays {
					reset = stamps[i]
				}
			}
			lastStamp := stamps[len(stamps)-1]
			pausedMS := float64(maintenance.PausedMsSince(conf[task], int64(lastStamp), ctx.Now))
			currentGapDays := (nowMS - lastStamp - pausedMS) / dayMS
			if currentGapDays > thresholdDays {
				reset = nowMS
			}
			if latestResetMS == nil || reset > *latestResetMS {
				r := reset
				latestResetMS = &r
			}
		}
	}

	if latestResetMS == nil {
		return 0
	}
	return int(math.Floor((nowMS - *latestResetMS) / dayMS))
}

// bagFirstUseAgesDays returns, for every (bean, bag) pair brewed at least
// once, the bean age in days at its EARLIEST use. The age is the shared
// whole-day bean age (#2025) -- the same number the shot badge shows for
// that first shot -- so a frozen portion ages at its slower rate and a
// German-format roast date counts too.
func bagFirstUseAgesDays(shotList []shots.Shot, beans []library.Entity) []float64 {
	byBean := map[int64][]shots.Shot{}
	order := []int64{}
	for _, shot := range shotList {
		bean := library.ResolveBeanForShot(shot, beans)
		if bean == nil {
			continue
		}
		id, ok := beanID(bean)
		if !ok {
			continue
		}
		if _, seen := byBean[id]; !seen {
			order = append(order, id)
		}
		byBean[id] = append(byBean[id], shot)
	}

	var ages []float64
	for _, id := range order {
		beanShots := byBean[id]
		var bean library.Entity
		for _, b := range beans {
			if bid, ok := beanID(b); ok && bid == id {
				bean = b
				break
			}
		}
		if bean == nil {
			continue
		}
		// The first shot of each bag; a bean without bags counts as one (-1).
		read := library.ReadBean(bean)
		first := map[int]shots.Shot{}
		firstTS := map[int]int64{}
		for _, s := range beanShots {
			ts, _ := asInt64(s["timestamp"])
			bag := read.BagAt(ts * 1000)
			if _, seen := first[bag]; !seen || ts < firstTS[bag] {
				first[bag], firstTS[bag] = s, ts
			}
		}
		for bag, shot := range first {
			portion := library.AnnotationFrozenPortionID(shot.Annotation())
			if age, ok := library.BeanAgeAtShot(bean, firstTS[bag], portion); ok {
				ages = append(ages, float64(age))
			}
		}
	}
	return ages
}

// ── tiny local helpers ─────────────────────────────────────────────────

func asFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int64:
		return float64(n), true
	case int:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}

func asInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	case float64:
		return int64(n), true
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	}
	return 0, false
}

func taskField(conf map[string]map[string]any, task, key string) any {
	if conf == nil {
		return nil
	}
	t := conf[task]
	if t == nil {
		return nil
	}
	return t[key]
}

func sortFloats(s []float64) {
	sort.Float64s(s)
}

// localParts returns the server-local calendar/clock parts of a Unix-seconds
// timestamp.
type dateParts struct {
	year, month, day, hour, minute, weekday int
}

func localParts(unixSeconds int64) dateParts {
	d := time.Unix(unixSeconds, 0)
	return dateParts{
		year:    d.Year(),
		month:   int(d.Month()) - 1, // 0-based month
		day:     d.Day(),
		hour:    d.Hour(),
		minute:  d.Minute(),
		weekday: int(d.Weekday()), // Sunday=0
	}
}

func isPalindrome(n int64) bool {
	s := strconv.FormatInt(n, 10)
	for i, j := 0, len(s)-1; i < j; i, j = i+1, j-1 {
		if s[i] != s[j] {
			return false
		}
	}
	return true
}
