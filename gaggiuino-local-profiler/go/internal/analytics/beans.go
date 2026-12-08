package analytics

import (
	"sort"
	"strings"
)

// The bean shelf ("Beans by score", #1467) and the dial-in progression
// chart, moved from the browser (#2320). Both group the window's shots by
// Sample.BeanKey, the one bean-grouping rule (#1625, #2319), so old and new
// names of a renamed library bean stay one row.

// BeanRow is one bean of the shelf: the window's aggregate for its shots.
type BeanRow struct {
	Key       string   `json:"key"`
	Name      string   `json:"name"`
	BeanID    *int64   `json:"beanId"`
	Shots     int      `json:"shots"`
	AvgScore  *int     `json:"avgScore"`
	Best      *int     `json:"best"`
	Hundreds  int      `json:"hundreds"`
	AvgTime   *float64 `json:"avgTime"`
	FirstGood *int     `json:"firstGood"`
	LastGrind *string  `json:"lastGrind"`
	Trend     *float64 `json:"trend"`
}

// DialinBean is one bean's shot sequence in the dial-in progression chart.
type DialinBean struct {
	Key   string       `json:"key"`
	Name  string       `json:"name"`
	Shots []DialinShot `json:"shots"`
}

// DialinShot is one shot of a bean's dial-in arc.
type DialinShot struct {
	ID    int64    `json:"id"`
	Grind *float64 `json:"grind"`
	Score *int     `json:"score"`
}

// beanRowsOf aggregates the window's page (oldest first) into one shelf row
// per bean key, ordered by average score (null last), then shot count, name
// and key. A shot in no bean group (a mix or no bean) is in no row.
func beanRowsOf(page []Sample) []BeanRow {
	groups, keys := groupByBean(page)

	rows := make([]BeanRow, 0, len(keys))
	for _, key := range keys {
		chrono := sortedByTime(groups[key])
		row := BeanRow{
			Key:    key,
			Name:   chrono[0].BeanName,
			BeanID: chrono[0].BeanID,
			Shots:  len(chrono),
		}

		scored := make([]int, 0, len(chrono))
		for _, s := range chrono {
			if s.Score == nil {
				continue
			}
			scored = append(scored, *s.Score)
		}
		if len(scored) > 0 {
			avg := roundInt(meanOf(scored))
			best := scored[0]
			for _, v := range scored[1:] {
				if v > best {
					best = v
				}
			}
			row.AvgScore = &avg
			row.Best = &best
		}
		for _, v := range scored {
			if v >= 100 {
				row.Hundreds++
			}
		}

		// The first shot (1-based, chronological) to reach 80 — among all the
		// bean's shots, scored or not.
		for i, s := range chrono {
			if s.Score != nil && *s.Score >= 80 {
				pos := i + 1
				row.FirstGood = &pos
				break
			}
		}

		// Brew time in seconds, ignoring the <= 5 s noise of aborted shots.
		times := make([]float64, 0, len(chrono))
		for _, s := range chrono {
			if s.DurationS != nil && *s.DurationS > 5 {
				times = append(times, *s.DurationS)
			}
		}
		if len(times) > 0 {
			v := round1(meanOfFloat(times))
			row.AvgTime = &v
		}

		for i := len(chrono) - 1; i >= 0; i-- {
			if chrono[i].Grind != "" {
				g := chrono[i].Grind
				row.LastGrind = &g
				break
			}
		}

		// The newest five scored shots against the up to five before them; four
		// or fewer scored shots leave no non-overlapping pair to compare.
		if n := len(scored); n >= 7 {
			from := n - 10
			if from < 0 {
				from = 0
			}
			prev5 := scored[from : n-5]
			if len(prev5) >= 2 {
				v := round1(meanOf(scored[n-5:]) - meanOf(prev5))
				row.Trend = &v
			}
		}

		rows = append(rows, row)
	}

	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		switch {
		case a.AvgScore == nil && b.AvgScore != nil:
			return false
		case a.AvgScore != nil && b.AvgScore == nil:
			return true
		case a.AvgScore != nil && *a.AvgScore != *b.AvgScore:
			return *a.AvgScore > *b.AvgScore
		}
		if a.Shots != b.Shots {
			return a.Shots > b.Shots
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.Key < b.Key
	})
	return rows
}

// dialinOf lists the window's bean groups ordered by lower-cased name, then
// key, each with its shots oldest first. A shot in no bean group is in no
// entry.
func dialinOf(page []Sample) []DialinBean {
	groups, keys := groupByBean(page)

	out := make([]DialinBean, 0, len(keys))
	for _, key := range keys {
		chrono := sortedByTime(groups[key])
		bean := DialinBean{
			Key:   key,
			Name:  chrono[0].BeanName,
			Shots: make([]DialinShot, 0, len(chrono)),
		}
		for _, s := range chrono {
			bean.Shots = append(bean.Shots, DialinShot{ID: s.ID, Grind: s.GrindNum, Score: s.Score})
		}
		out = append(out, bean)
	}

	sort.SliceStable(out, func(i, j int) bool {
		li, lj := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if li != lj {
			return li < lj
		}
		return out[i].Key < out[j].Key
	})
	return out
}

// groupByBean buckets page by Sample.BeanKey, keeping the keys in first-seen
// order. Each bucket is non-empty; a shot without a bean key is left out.
func groupByBean(page []Sample) (map[string][]Sample, []string) {
	groups := make(map[string][]Sample)
	keys := make([]string, 0, len(page))
	for _, s := range page {
		if s.BeanKey == "" {
			continue
		}
		if _, ok := groups[s.BeanKey]; !ok {
			keys = append(keys, s.BeanKey)
		}
		groups[s.BeanKey] = append(groups[s.BeanKey], s)
	}
	return groups, keys
}

// sortedByTime returns shots oldest first; equal timestamps keep their order.
func sortedByTime(shots []Sample) []Sample {
	out := make([]Sample, len(shots))
	copy(out, shots)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Timestamp < out[j].Timestamp })
	return out
}
