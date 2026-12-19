package analytics

import (
	"math"
	"time"
)

// The Statistics page's distributions (#2320): the dose and ratio bar charts,
// the time-of-day bars and the weekday-hour heatmap. All of them read the
// window's Samples, so a ratio comes from shots.ComputeShotMetrics and never
// from a stored row weight. The bins count on integer steps, never on an
// accumulated float, and the heatmap's colour level stays in the view.

// minSample is the fewest values a distribution needs before it is drawn.
const minSample = 5

// Bin is one bar of a distribution chart: the bucket's value on the x axis
// and the number of shots that fall into it.
type Bin struct {
	Value float64 `json:"value"`
	Count int     `json:"count"`
}

// HourStat is one local hour of the day: the window's shot count in it and
// the mean score of the scored ones (null without one).
type HourStat struct {
	Count    int  `json:"count"`
	AvgScore *int `json:"avgScore"`
}

// binsOf buckets the values strictly between lo and hi into perUnit steps
// (2 for half grams, 10 for tenths) and needs at least five of them. It works
// on integer steps: a value goes to floor(v*perUnit), and every step from the
// lowest to the highest gets a bin, so empty steps stay in the chart.
func binsOf(values []float64, lo, hi, perUnit float64) []Bin {
	kept := make([]float64, 0, len(values))
	for _, v := range values {
		if v > lo && v < hi {
			kept = append(kept, v)
		}
	}
	if len(kept) < minSample {
		return []Bin{}
	}

	lowest, highest := kept[0], kept[0]
	for _, v := range kept[1:] {
		if v < lowest {
			lowest = v
		}
		if v > highest {
			highest = v
		}
	}

	first := int(math.Floor(lowest * perUnit))
	last := int(math.Ceil(highest * perUnit))
	out := make([]Bin, 0, last-first+1)
	index := make(map[int]int, last-first+1)
	for k := first; k <= last; k++ {
		index[k] = len(out)
		out = append(out, Bin{Value: float64(k) / perUnit})
	}
	for _, v := range kept {
		if i, ok := index[int(math.Floor(v*perUnit))]; ok {
			out[i].Count++
		}
	}
	return out
}

// doseBinsOf is the window's dose distribution in half-gram steps over
// 5..50 g.
func doseBinsOf(page []Sample) []Bin {
	values := make([]float64, 0, len(page))
	for _, s := range page {
		if s.Dose != nil {
			values = append(values, *s.Dose)
		}
	}
	return binsOf(values, 5, 50, 2)
}

// ratioBinsOf is the window's ratio distribution in tenths over 1..4.
func ratioBinsOf(page []Sample) []Bin {
	values := make([]float64, 0, len(page))
	for _, s := range page {
		if s.Ratio != nil {
			values = append(values, *s.Ratio)
		}
	}
	return binsOf(values, 1, 4, 10)
}

// hoursOf counts the window's shots per local hour and averages the scored
// ones; the result always has 24 entries.
func hoursOf(page []Sample) []HourStat {
	out := make([]HourStat, 24)
	sum := make([]int, 24)
	scored := make([]int, 24)
	for _, s := range page {
		h := time.Unix(s.Timestamp, 0).In(time.Local).Hour()
		out[h].Count++
		if s.Score != nil {
			sum[h] += *s.Score
			scored[h]++
		}
	}
	for h := range out {
		if scored[h] > 0 {
			mean := roundInt(float64(sum[h]) / float64(scored[h]))
			out[h].AvgScore = &mean
		}
	}
	return out
}

// heatmapOf counts the window's shots per weekday (row 0 = Monday) and local
// hour (column); the result is always 7 x 24. The colour level is the view's
// business, not the report's.
func heatmapOf(page []Sample) [][]int {
	out := make([][]int, 7)
	for row := range out {
		out[row] = make([]int, 24)
	}
	for _, s := range page {
		t := time.Unix(s.Timestamp, 0).In(time.Local)
		out[(int(t.Weekday())+6)%7][t.Hour()]++
	}
	return out
}
