package analytics

import (
	"sort"
	"time"
)

// The coffee year (#1467, #2320): one cell per local day of the machine's
// whole history, and the streak figures above the grid. The browser only draws
// what calendarOf returns, so its day keys can never drift from time.Local
// (#2274).
type Calendar struct {
	Today string        `json:"today"`
	Days  []CalendarDay `json:"days"`
	Stats CalendarStats `json:"stats"`
}

// CalendarDay is one local calendar day with a counted shot, oldest first.
type CalendarDay struct {
	Date     string  `json:"date"`
	Count    int     `json:"count"`
	AvgScore *int    `json:"avgScore"`
	Perfect  bool    `json:"perfect"`
	ShotIDs  []int64 `json:"shotIds"`
}

// CalendarStats are the figures above the grid.
type CalendarStats struct {
	Current      int           `json:"current"`
	Longest      *CalendarRun  `json:"longest"`
	Busiest      *CalendarBusy `json:"busiest"`
	Perfect      int           `json:"perfect"`
	PerfectShare int           `json:"perfectShare"`
}

// CalendarRun is the longest run of consecutive days with a shot.
type CalendarRun struct {
	Len   int    `json:"len"`
	Start string `json:"start"`
	End   string `json:"end"`
}

// CalendarBusy is the day with the most shots.
type CalendarBusy struct {
	Day   string `json:"day"`
	Count int    `json:"count"`
}

// calendarDay is the running aggregate of one local day.
type calendarDay struct {
	count   int
	sum     int
	scored  int
	perfect bool
	shotIDs []int64
}

// calendarOf builds the coffee year over the machine's scoped samples. Days
// is never nil, so the JSON always carries an array.
func calendarOf(scoped []Sample, now time.Time) Calendar {
	today := dayNum(now.Unix())
	cal := Calendar{Today: keyFromNum(today), Days: []CalendarDay{}}

	byDay := map[int64]*calendarDay{}
	for _, s := range scoped {
		n := dayNum(s.Timestamp)
		agg := byDay[n]
		if agg == nil {
			agg = &calendarDay{}
			byDay[n] = agg
		}
		agg.count++
		agg.shotIDs = append(agg.shotIDs, s.ID)
		if s.Score != nil {
			agg.sum += *s.Score
			agg.scored++
			if *s.Score >= 100 {
				agg.perfect = true
				cal.Stats.Perfect++
			}
		}
	}

	nums := make([]int64, 0, len(byDay))
	for n := range byDay {
		nums = append(nums, n)
	}
	sort.Slice(nums, func(i, j int) bool { return nums[i] < nums[j] })

	for _, n := range nums {
		agg := byDay[n]
		day := CalendarDay{Date: keyFromNum(n), Count: agg.count, Perfect: agg.perfect, ShotIDs: agg.shotIDs}
		if agg.scored > 0 {
			avg := roundInt(float64(agg.sum) / float64(agg.scored))
			day.AvgScore = &avg
		}
		cal.Days = append(cal.Days, day)

		// Oldest first, so the earliest day wins a tie.
		if cal.Stats.Busiest == nil || agg.count > cal.Stats.Busiest.Count {
			cal.Stats.Busiest = &CalendarBusy{Day: day.Date, Count: agg.count}
		}
	}

	if len(scoped) > 0 {
		cal.Stats.PerfectShare = roundInt(float64(cal.Stats.Perfect) / float64(len(scoped)) * 100)
	}
	cal.Stats.Longest = longestRun(nums)
	cal.Stats.Current = currentStreak(byDay, today)
	return cal
}

// longestRun finds the longest run of consecutive day numbers (nums sorted
// ascending), keeping the first run on ties.
func longestRun(nums []int64) *CalendarRun {
	if len(nums) == 0 {
		return nil
	}
	bestLen, bestStart, bestEnd := 1, nums[0], nums[0]
	runStart, runLen := nums[0], 1
	for i := 1; i < len(nums); i++ {
		if nums[i] == nums[i-1]+1 {
			runLen++
		} else {
			runStart, runLen = nums[i], 1
		}
		if runLen > bestLen {
			bestLen, bestStart, bestEnd = runLen, runStart, nums[i]
		}
	}
	return &CalendarRun{Len: bestLen, Start: keyFromNum(bestStart), End: keyFromNum(bestEnd)}
}

// currentStreak counts the consecutive days ending today, or ending yesterday
// when today has no shot, and is 0 otherwise.
func currentStreak(byDay map[int64]*calendarDay, today int64) int {
	cursor := today
	if byDay[cursor] == nil {
		cursor = today - 1
	}
	n := 0
	for byDay[cursor] != nil {
		n++
		cursor--
	}
	return n
}
