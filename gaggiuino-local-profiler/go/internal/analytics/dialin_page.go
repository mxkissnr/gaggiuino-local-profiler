package analytics

import (
	"sort"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// The Dial-In page (#1465, #2382): which bean is shown, its newest shots
// with the grind direction, what they share, and the verdict.

// DialinAllBeans is the bean key that shows every bean.
const DialinAllBeans = "all"

type DialinPage struct {
	Beans   []DialinOption `json:"beans"`   // most recently used first
	Bean    string         `json:"bean"`    // the shown key or "all"
	Shots   []DialinRow    `json:"shots"`   // newest first
	Verdict DialinVerdict  `json:"verdict"`
	Shared  DialinShared   `json:"shared"`
}

type DialinOption struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

type DialinRow struct {
	ID        int64    `json:"id"`
	Timestamp int64    `json:"timestamp"`
	Score     *int     `json:"score"`
	Grind     *float64 `json:"grind"`
	GrindDir  string   `json:"grindDir"`  // "down" | "up" | ""
	Dose      *float64 `json:"dose"`
	Yield     *float64 `json:"yield"`
	Ratio     *float64 `json:"ratio"`
	DurationS *float64 `json:"durationS"`
	Profile   string   `json:"profile"`
	Bean      string   `json:"bean"`
	Grinder   string   `json:"grinder"`
}

type DialinVerdict struct {
	Kind   string `json:"kind"`   // dialled | close | off | last
	Newest *int   `json:"newest"`
	Trend  *int   `json:"trend"`
	Seq    []int  `json:"seq"`
}

// DialinShared holds the values every shown shot agrees on ("" otherwise).
// Bean is set only while all beans are shown: a chosen bean already shows
// in the bean picker.
type DialinShared struct {
	Profile string `json:"profile"`
	Bean    string `json:"bean"`
	Grinder string `json:"grinder"`
}

// DialinPage serves the page for one machine (0 = every machine), the bean
// choice ("" = none, DialinAllBeans = every bean) and the shot count.
func (s *Service) DialinPage(machineID int64, bean string, n int) (DialinPage, error) {
	samples, err := s.Samples(machineID, nil)
	if err != nil {
		return DialinPage{}, err
	}
	return dialinPageOf(samples, bean, n), nil
}

// dialinPageOf builds the page out of the machine's counted shots, which
// come oldest first.
func dialinPageOf(scoped []Sample, chosen string, n int) DialinPage {
	newestFirst := make([]Sample, len(scoped))
	copy(newestFirst, scoped)
	sort.SliceStable(newestFirst, func(i, j int) bool { return newestFirst[i].Timestamp > newestFirst[j].Timestamp })

	options := make([]DialinOption, 0, len(newestFirst))
	known := make(map[string]bool, len(newestFirst))
	for _, s := range newestFirst {
		if s.BeanKey == "" || known[s.BeanKey] {
			continue
		}
		known[s.BeanKey] = true
		options = append(options, DialinOption{Key: s.BeanKey, Label: s.BeanName})
	}

	key := dialinBeanKey(chosen, known, newestFirst)
	allBeans := key == DialinAllBeans

	shown := make([]Sample, 0, len(newestFirst))
	for _, s := range newestFirst {
		if allBeans || s.BeanKey == key {
			shown = append(shown, s)
		}
	}
	if n > 0 && len(shown) > n {
		shown = shown[:n]
	}

	page := DialinPage{
		Beans:  options,
		Bean:   key,
		Shots:  make([]DialinRow, 0, len(shown)),
		Shared: DialinShared{},
	}
	scores := make([]*int, 0, len(shown))
	profiles := make([]string, 0, len(shown))
	beans := make([]string, 0, len(shown))
	grinders := make([]string, 0, len(shown))
	for i, s := range shown {
		row := DialinRow{
			ID:        s.ID,
			Timestamp: s.Timestamp,
			Score:     s.Score,
			Grind:     s.GrindNum,
			Dose:      s.Dose,
			Yield:     s.Yield,
			Ratio:     s.Ratio,
			DurationS: s.DurationS,
			Profile:   s.Profile,
			Bean:      dialinRowBean(s),
			Grinder:   s.Grinder,
		}
		if i+1 < len(shown) {
			row.GrindDir = dialinGrindDir(s, shown[i+1])
		}
		page.Shots = append(page.Shots, row)
		scores = append(scores, s.Score)
		profiles = append(profiles, s.Profile)
		beans = append(beans, row.Bean)
		grinders = append(grinders, s.Grinder)
	}

	page.Verdict = dialinVerdictOf(scores, allBeans)
	page.Shared.Profile = sharedValue(profiles)
	page.Shared.Grinder = sharedValue(grinders)
	if allBeans {
		page.Shared.Bean = sharedValue(beans)
	}
	return page
}

// dialinBeanKey is the shown bean: the choice while it still exists or is "all",
// else the newest shot's bean, else every bean.
func dialinBeanKey(chosen string, known map[string]bool, newestFirst []Sample) string {
	if chosen == DialinAllBeans || known[chosen] {
		return chosen
	}
	if len(newestFirst) > 0 && newestFirst[0].BeanKey != "" {
		return newestFirst[0].BeanKey
	}
	return DialinAllBeans
}

// dialinRowBean is the row's bean label: the group's label, else the name on
// the annotation (a mixed shot or a shot without a bean).
func dialinRowBean(s Sample) string {
	if s.BeanKey != "" {
		return s.BeanName
	}
	return s.Coffee
}

// dialinGrindDir is the arrow between a row and the next older one: only
// within one grinder's own scale, "down" when the newer setting is the
// smaller number.
func dialinGrindDir(newer, older Sample) string {
	if newer.GrindNum == nil || older.GrindNum == nil || newer.Grinder != older.Grinder {
		return ""
	}
	switch {
	case *newer.GrindNum < *older.GrindNum:
		return "down"
	case *newer.GrindNum > *older.GrindNum:
		return "up"
	default:
		return ""
	}
}

// dialinVerdictOf is the verdict over the shown shots' scores, newest first.
func dialinVerdictOf(scores []*int, allBeans bool) DialinVerdict {
	scored := make([]int, 0, len(scores))
	for _, s := range scores {
		if s != nil {
			scored = append(scored, *s)
		}
	}

	out := DialinVerdict{Seq: []int{}}
	if len(scored) > 0 {
		newest := scored[0]
		out.Newest = &newest
	}
	lastThree := scored
	if len(lastThree) > 3 {
		lastThree = lastThree[:3]
	}
	// A "sequence" needs at least two values to read as one.
	if len(lastThree) >= 2 {
		seq := make([]int, len(lastThree))
		for i, v := range lastThree {
			seq[len(lastThree)-1-i] = v
		}
		out.Seq = seq
		trend := *out.Newest - seq[0]
		out.Trend = &trend
	}

	switch {
	case allBeans || out.Newest == nil:
		out.Kind = "last"
	case len(lastThree) == 3 && allAtLeast(lastThree, shots.ScoreStepGreat()):
		out.Kind = "dialled"
	case *out.Newest >= shots.ScoreStepGood():
		out.Kind = "close"
	default:
		out.Kind = "off"
	}
	return out
}

// sharedValue is the value every shown shot agrees on; "" when they differ
// or it is empty.
func sharedValue(values []string) string {
	if len(values) == 0 || values[0] == "" {
		return ""
	}
	for _, v := range values {
		if v != values[0] {
			return ""
		}
	}
	return values[0]
}

func allAtLeast(values []int, min int) bool {
	for _, v := range values {
		if v < min {
			return false
		}
	}
	return true
}
