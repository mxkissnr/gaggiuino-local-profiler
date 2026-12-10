package analytics

import (
	"sort"
	"time"
)

// maxTopBeans bounds the TopBeans list of a WindowSummary.
const maxTopBeans = 10

// WindowSummary is one window's figures for the MCP analytics summary. The
// figures the Statistics page also shows are the Report's own section
// results for that window, not a second aggregation (#2382): ShotCount and
// AverageScore are the verdict header's (summarize), AverageRatio and
// AverageDurationS the recipe card's ratio and time (recipeOf), and TopBeans
// the bean shelf rows (beanRowsOf) ordered by shot count. MedianScore,
// AverageRating and Weekly appear only in the MCP summary and are computed
// here. A whole-number page figure widens to float64 unchanged.
type WindowSummary struct {
	ShotCount        int
	AverageScore     *float64
	MedianScore      *float64
	AverageRating    *float64
	AverageRatio     *float64
	AverageDurationS *float64
	TopBeans         []WindowBean
	Weekly           []WindowWeek
}

// WindowBean is one bean's row in a WindowSummary: the shots pulled and their
// mean score.
type WindowBean struct {
	BeanID       *int64
	Bean         string
	Shots        int
	AverageScore *float64
}

// WindowWeek is one local week's row in a WindowSummary: the Monday that
// starts it (YYYY-MM-DD in time.Local), the shots and their mean score.
type WindowWeek struct {
	WeekStart    string
	Shots        int
	AverageScore *float64
}

// Summarize is the MCP summary's figures over the shots whose timestamp
// falls in [sinceSec, untilSec), read from the same Samples as the
// Statistics page (#2320). It selects the window and hands it to the
// Report's section functions (#2382), so a figure both show is computed
// once. Output is deterministic: top beans by shot count descending, then
// name and key ascending; weekly buckets oldest first, weeks following
// time.Local (weekStartSeconds).
func Summarize(samples []Sample, sinceSec, untilSec int64) WindowSummary {
	window := make([]Sample, 0, len(samples))
	for _, s := range samples {
		if s.Timestamp >= sinceSec && s.Timestamp < untilSec {
			window = append(window, s)
		}
	}
	// Only Shots and AvgScore of the verdict header are read; its delta and
	// trend warning belong to the page.
	head := summarize(window, 0, untilSec)
	recipe := recipeOf(window)
	out := WindowSummary{
		ShotCount:        head.Shots,
		AverageScore:     floatOfInt(head.AvgScore),
		AverageRatio:     recipe.Ratio,
		AverageDurationS: floatOfInt(recipe.Time),
		TopBeans:         topBeansOf(beanRowsOf(window)),
		Weekly:           weeklyOf(window),
	}
	if scores := scoredOf(window); len(scores) > 0 {
		out.MedianScore = ptrFloat(medianInts(scores))
	}
	ratingSum, ratingN := 0, 0
	for _, s := range window {
		if s.Rating != nil {
			ratingSum += *s.Rating
			ratingN++
		}
	}
	if ratingN > 0 {
		out.AverageRating = ptrFloat(float64(ratingSum) / float64(ratingN))
	}
	return out
}

// topBeansOf turns the bean shelf rows into the MCP top beans: shot count
// descending, then name and key ascending, at most maxTopBeans. rows is
// beanRowsOf's fresh slice and is re-sorted in place.
func topBeansOf(rows []BeanRow) []WindowBean {
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Shots != rows[j].Shots {
			return rows[i].Shots > rows[j].Shots
		}
		if rows[i].Name != rows[j].Name {
			return rows[i].Name < rows[j].Name
		}
		return rows[i].Key < rows[j].Key
	})
	n := min(len(rows), maxTopBeans)
	out := make([]WindowBean, 0, n)
	for _, r := range rows[:n] {
		out = append(out, WindowBean{BeanID: r.BeanID, Bean: r.Name, Shots: r.Shots, AverageScore: floatOfInt(r.AvgScore)})
	}
	return out
}

// weeklyOf is the MCP-only weekly series: one row per local week that has
// shots, oldest first, with the mean of that week's scored shots.
func weeklyOf(window []Sample) []WindowWeek {
	count := map[int64]int{}
	scoreSum, scoreN := map[int64]int{}, map[int64]int{}
	for _, s := range window {
		week := weekStartSeconds(s.Timestamp)
		count[week]++
		if s.Score != nil {
			scoreSum[week] += *s.Score
			scoreN[week]++
		}
	}
	weeks := make([]int64, 0, len(count))
	for week := range count {
		weeks = append(weeks, week)
	}
	sort.Slice(weeks, func(i, j int) bool { return weeks[i] < weeks[j] })
	out := make([]WindowWeek, 0, len(weeks))
	for _, week := range weeks {
		stat := WindowWeek{
			WeekStart: time.Unix(week, 0).In(time.Local).Format("2006-01-02"),
			Shots:     count[week],
		}
		if scoreN[week] > 0 {
			stat.AverageScore = ptrFloat(float64(scoreSum[week]) / float64(scoreN[week]))
		}
		out = append(out, stat)
	}
	return out
}

// floatOfInt widens an optional whole-number page figure for the MCP output.
func floatOfInt(v *int) *float64 {
	if v == nil {
		return nil
	}
	return ptrFloat(float64(*v))
}

// weekStartSeconds returns the Unix time of Monday 00:00 local time
// (time.Local, the app's time zone from TZ, #2274) of the week containing ts,
// the week the app's statistics show (#2319).
func weekStartSeconds(ts int64) int64 {
	t := time.Unix(ts, 0).In(time.Local)
	offsetDays := (int(t.Weekday()) + 6) % 7 // Monday == 0
	start := time.Date(t.Year(), t.Month(), t.Day()-offsetDays, 0, 0, 0, 0, time.Local)
	return start.Unix()
}

func medianInts(values []int) float64 {
	sorted := make([]int, len(values))
	copy(sorted, values)
	sort.Ints(sorted)
	n := len(sorted)
	if n%2 == 1 {
		return float64(sorted[n/2])
	}
	return (float64(sorted[n/2-1]) + float64(sorted[n/2])) / 2
}

func ptrFloat(v float64) *float64 {
	return &v
}
