package analytics

import (
	"sort"
	"time"
)

// maxTopBeans bounds the TopBeans list of a WindowSummary.
const maxTopBeans = 10

// WindowSummary is one window's figures: the MCP analytics summary and,
// through the same rule, the Statistics page's window numbers.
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

// Summarize is the MCP summary's window figures, from the same Samples as the
// Statistics page (#2320): the shots whose timestamp falls in
// [sinceSec, untilSec), with deterministic output — top beans by count
// descending then name ascending, weekly buckets oldest first, and weeks
// following time.Local (weekStartSeconds).
func Summarize(samples []Sample, sinceSec, untilSec int64) WindowSummary {
	out := WindowSummary{
		TopBeans: []WindowBean{},
		Weekly:   []WindowWeek{},
	}
	var (
		scores                      []int
		ratingSum, ratioSum, durSum float64
		ratingN, ratioN, durN       int
		beanShots                   = map[string]int{}
		beanFirst                   = map[string]Sample{}
		beanScoreSum, beanScoreN    = map[string]int{}, map[string]int{}
		weekShots                   = map[int64]int{}
		weekScoreSum, weekScoreN    = map[int64]int{}, map[int64]int{}
	)
	for _, s := range samples {
		if s.Timestamp < sinceSec || s.Timestamp >= untilSec {
			continue
		}
		out.ShotCount++
		if s.Score != nil {
			scores = append(scores, *s.Score)
		}
		if s.Rating != nil {
			ratingSum += float64(*s.Rating)
			ratingN++
		}
		if s.Ratio != nil {
			ratioSum += *s.Ratio
			ratioN++
		}
		if s.DurationS != nil {
			durSum += *s.DurationS
			durN++
		}
		if s.BeanKey != "" {
			if _, seen := beanFirst[s.BeanKey]; !seen {
				beanFirst[s.BeanKey] = s
			}
			beanShots[s.BeanKey]++
			if s.Score != nil {
				beanScoreSum[s.BeanKey] += *s.Score
				beanScoreN[s.BeanKey]++
			}
		}
		week := weekStartSeconds(s.Timestamp)
		weekShots[week]++
		if s.Score != nil {
			weekScoreSum[week] += *s.Score
			weekScoreN[week]++
		}
	}
	if len(scores) > 0 {
		out.AverageScore = ptrFloat(meanInts(scores))
		out.MedianScore = ptrFloat(medianInts(scores))
	}
	if ratingN > 0 {
		out.AverageRating = ptrFloat(ratingSum / float64(ratingN))
	}
	if ratioN > 0 {
		out.AverageRatio = ptrFloat(ratioSum / float64(ratioN))
	}
	if durN > 0 {
		out.AverageDurationS = ptrFloat(durSum / float64(durN))
	}

	// Top beans: count descending, then name and key ascending for
	// determinism. The label and id come from the first sample of the group
	// (pages are newest-first, so the newest shot's name for a name group).
	type beanCount struct {
		key, name string
		id        *int64
		count     int
	}
	beans := make([]beanCount, 0, len(beanShots))
	for key, count := range beanShots {
		first := beanFirst[key]
		beans = append(beans, beanCount{key: key, name: first.BeanName, id: first.BeanID, count: count})
	}
	sort.Slice(beans, func(i, j int) bool {
		if beans[i].count != beans[j].count {
			return beans[i].count > beans[j].count
		}
		if beans[i].name != beans[j].name {
			return beans[i].name < beans[j].name
		}
		return beans[i].key < beans[j].key
	})
	for i, b := range beans {
		if i >= maxTopBeans {
			break
		}
		stat := WindowBean{BeanID: b.id, Bean: b.name, Shots: b.count}
		if beanScoreN[b.key] > 0 {
			stat.AverageScore = ptrFloat(float64(beanScoreSum[b.key]) / float64(beanScoreN[b.key]))
		}
		out.TopBeans = append(out.TopBeans, stat)
	}

	// Weekly series, oldest first.
	weeks := make([]int64, 0, len(weekShots))
	for week := range weekShots {
		weeks = append(weeks, week)
	}
	sort.Slice(weeks, func(i, j int) bool { return weeks[i] < weeks[j] })
	for _, week := range weeks {
		stat := WindowWeek{
			WeekStart: time.Unix(week, 0).In(time.Local).Format("2006-01-02"),
			Shots:     weekShots[week],
		}
		if weekScoreN[week] > 0 {
			stat.AverageScore = ptrFloat(float64(weekScoreSum[week]) / float64(weekScoreN[week]))
		}
		out.Weekly = append(out.Weekly, stat)
	}
	return out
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

func meanInts(values []int) float64 {
	var sum int
	for _, v := range values {
		sum += v
	}
	return float64(sum) / float64(len(values))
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
