package analytics

import (
	"errors"
	"sort"
	"strings"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// The library's bean comparison (#2119, #2382): two library beans' shot
// figures on the active machine and which one wins.

const minVerdictShots = 3

// ErrBeanNotFound reports a compared bean id the library does not hold.
var ErrBeanNotFound = errors.New("bean not found")

// GrindCombosFunc returns a bean's best grind combos, best first (the
// library's grind suggestion rule, #2329).
type GrindCombosFunc func(lib library.Library, beanID int64, beanName string) ([]library.GrindCombo, error)

type BeanComparison struct {
	A       CompareSide    `json:"a"`
	B       CompareSide    `json:"b"`
	Grinder *string        `json:"grinder"`
	Verdict CompareVerdict `json:"verdict"`
	Better  CompareBetter  `json:"better"`
}

type CompareSide struct {
	Shots       int           `json:"shots"`
	ScoredShots int           `json:"scoredShots"`
	AvgScore    *int          `json:"avgScore"`
	Best        *int          `json:"best"`
	Rating      *float64      `json:"rating"`
	Taste       *string       `json:"taste"`
	BestGrind   *CompareGrind `json:"bestGrind"`
	Dose        *float64      `json:"dose"`
	Yield       *float64      `json:"yield"`
	AvgTime     *float64      `json:"avgTime"`
	FirstGood   *int          `json:"firstGood"`

	// The bean's own facts (#2388), from the served library bean.
	PricePerShot *float64 `json:"pricePerShot"`
	GramsLeft    *int     `json:"gramsLeft"`
	RoastAgeDays *int     `json:"roastAgeDays"`
	Freshness    *string  `json:"freshness"`
}

type CompareGrind struct {
	Grinder      string `json:"grinder"`
	GrindSetting string `json:"grindSetting"`
}

type CompareVerdict struct {
	Kind     string `json:"kind"`   // few | tie | winner
	Side     string `json:"side"`   // few: the side with too few scored shots
	Winner   string `json:"winner"` // winner: a | b
	Diff     int    `json:"diff"`
	Reason   string `json:"reason"` // dialin-same-grinder | dialin | best | rating | score
	MinShots int    `json:"minShots"`
}

// CompareBeans compares library beans a and b on machineID (0 = every
// machine). combos may be nil: no best grind is served then. beans may be
// nil: the stored beans are read undecorated then, so the bean facts that
// need the decoration (bag status, grams, freshness) stay null.
func (s *Service) CompareBeans(a, b, machineID int64, combos GrindCombosFunc, beans BeansFunc) (BeanComparison, error) {
	lib, err := s.readLibrary()
	if err != nil {
		return BeanComparison{}, err
	}
	nameA, ok := beanNameOf(lib, a)
	if !ok {
		return BeanComparison{}, ErrBeanNotFound
	}
	nameB, ok := beanNameOf(lib, b)
	if !ok {
		return BeanComparison{}, ErrBeanNotFound
	}

	samples, err := s.Samples(machineID, nil)
	if err != nil {
		return BeanComparison{}, err
	}

	var combosA, combosB []library.GrindCombo
	if combos != nil {
		if combosA, err = combos(lib, a, nameA); err != nil {
			return BeanComparison{}, err
		}
		if combosB, err = combos(lib, b, nameB); err != nil {
			return BeanComparison{}, err
		}
	}
	decorated := lib.Beans
	if beans != nil {
		if decorated, err = beans(lib); err != nil {
			return BeanComparison{}, err
		}
	}
	comp := compareBeans(samples, a, b, combosA, combosB)
	withBeanFacts(&comp, beanByID(decorated, a), beanByID(decorated, b))
	return comp, nil
}

// beanNameOf finds a library bean's current name by id.
func beanNameOf(lib library.Library, id int64) (string, bool) {
	for _, bean := range lib.Beans {
		if int64Of(bean["id"]) == id {
			name, _ := bean["name"].(string)
			return name, true
		}
	}
	return "", false
}

// BeanRating is one library bean's star rating (#2389): the mean of the
// whole-star ratings (1-5) of its counted shots, rounded to one decimal (nil
// without a rated shot), and how many counted shots carry a rating. The bean
// card shows it; the bean comparison's rating is the same rule
// (beanRatingOf).
type BeanRating struct {
	Rating     *float64 `json:"rating"`
	RatedShots int      `json:"ratedShots"`
}

// BeanRating rates library bean beanID on machineID (0 = every machine).
func (s *Service) BeanRating(beanID, machineID int64) (BeanRating, error) {
	lib, err := s.readLibrary()
	if err != nil {
		return BeanRating{}, err
	}
	if _, ok := beanNameOf(lib, beanID); !ok {
		return BeanRating{}, ErrBeanNotFound
	}
	samples, err := s.Samples(machineID, nil)
	if err != nil {
		return BeanRating{}, err
	}
	return beanRatingOf(samplesOfBean(samples, beanID)), nil
}

// beanRatingOf is the one bean rating rule over a bean's own samples.
func beanRatingOf(own []Sample) BeanRating {
	ratings := make([]int, 0, len(own))
	for _, s := range own {
		if s.Rating != nil {
			ratings = append(ratings, *s.Rating)
		}
	}
	out := BeanRating{RatedShots: len(ratings)}
	if len(ratings) > 0 {
		v := round1(meanOf(ratings))
		out.Rating = &v
	}
	return out
}

// compareBeans builds both sides and the verdict from the scoped samples.
func compareBeans(scoped []Sample, a, b int64, combosA, combosB []library.GrindCombo) BeanComparison {
	aOwn := samplesOfBean(scoped, a)
	bOwn := samplesOfBean(scoped, b)

	var grinder *string
	key := ""
	if k, label, ok := sharedGrinder(aOwn, bOwn); ok {
		key = k
		grinder = &label
	}
	shared := grinder != nil

	sideA := compareSide(aOwn, key, shared, combosA)
	sideB := compareSide(bOwn, key, shared, combosB)
	return BeanComparison{
		A:       sideA,
		B:       sideB,
		Grinder: grinder,
		Verdict: compareVerdict(sideA, sideB, shared),
	}
}

// samplesOfBean returns the scoped samples of one library bean.
func samplesOfBean(scoped []Sample, beanID int64) []Sample {
	own := make([]Sample, 0, len(scoped))
	for _, s := range scoped {
		if s.BeanID != nil && *s.BeanID == beanID {
			own = append(own, s)
		}
	}
	return own
}

// grinderKeyOf is the trimmed, lower-cased grinder name a shot counts under.
func grinderKeyOf(s Sample) string {
	return strings.ToLower(strings.TrimSpace(s.Grinder))
}

// sharedGrinder is the grinder both beans used most: among the keys both have
// shots on, the one with the most shots of both together; a tie goes to the
// alphabetically first key. The label is bean a's newest shot on that key.
func sharedGrinder(aOwn, bOwn []Sample) (key, label string, ok bool) {
	aCounts := grinderCounts(aOwn)
	bCounts := grinderCounts(bOwn)

	best := 0
	for _, k := range sortedKeys(aCounts) {
		n, seen := bCounts[k]
		if !seen {
			continue
		}
		total := aCounts[k] + n
		if total > best {
			best = total
			key = k
		}
	}
	if key == "" {
		return "", "", false
	}

	for _, s := range sortedByTime(aOwn) {
		if grinderKeyOf(s) == key {
			label = strings.TrimSpace(s.Grinder)
		}
	}
	return key, label, true
}

// grinderCounts counts samples per non-empty grinder key.
func grinderCounts(samples []Sample) map[string]int {
	counts := make(map[string]int, len(samples))
	for _, s := range samples {
		if k := grinderKeyOf(s); k != "" {
			counts[k]++
		}
	}
	return counts
}

// sortedKeys lists the map's keys in alphabetical order, so a tie on the count
// goes to the first key.
func sortedKeys(counts map[string]int) []string {
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// compareSide is one bean's figures. Results use all its shots; the dial-in
// figures use its shots on the shared grinder key (all its shots when there is
// no shared grinder).
func compareSide(own []Sample, key string, shared bool, combos []library.GrindCombo) CompareSide {
	side := CompareSide{Shots: len(own)}

	var row BeanRow
	if rows := beanRowsOf(own); len(rows) > 0 {
		row = rows[0]
	}
	side.AvgScore = row.AvgScore
	side.Best = row.Best
	for _, s := range own {
		if s.Score != nil {
			side.ScoredShots++
		}
	}

	side.Rating = beanRatingOf(own).Rating

	side.Taste = mostCommonTaste(own)

	dial := own
	if shared {
		dial = make([]Sample, 0, len(own))
		for _, s := range own {
			if grinderKeyOf(s) == key {
				dial = append(dial, s)
			}
		}
	}
	if dialRows := beanRowsOf(dial); len(dialRows) > 0 {
		side.AvgTime = dialRows[0].AvgTime
		side.FirstGood = dialRows[0].FirstGood
	}
	recipe := recipeOf(dial)
	side.Dose = recipe.Dose
	side.Yield = recipe.Yield

	side.BestGrind = bestGrindOf(combos, key, shared)
	return side
}

// bestGrindOf picks the bean's served combo: with no shared grinder the first
// combo, else the first whose grinder matches the shared key.
func bestGrindOf(combos []library.GrindCombo, key string, shared bool) *CompareGrind {
	for _, c := range combos {
		if !shared || strings.ToLower(strings.TrimSpace(c.Grinder)) == key {
			return &CompareGrind{Grinder: c.Grinder, GrindSetting: c.GrindSetting}
		}
	}
	return nil
}

// mostCommonTaste is the tag the bean's shots carry most often; a tie goes to
// the tag listed first in shots.TasteTags().
func mostCommonTaste(own []Sample) *string {
	counts := make(map[string]int, len(own))
	for _, s := range own {
		if s.TasteTag != "" {
			counts[s.TasteTag]++
		}
	}
	best := ""
	bestN := 0
	for _, tag := range shots.TasteTags() {
		if n := counts[tag]; n > bestN {
			best, bestN = tag, n
		}
	}
	if best == "" {
		return nil
	}
	return &best
}

// compareVerdict decides the winner. A bean with fewer than minVerdictShots
// scored shots (or no average) gets no winner; equal averages tie; otherwise
// the higher average wins and the reason is the first that fits: it reached a
// good shot in fewer tries, a higher best, a higher rating, else the average.
func compareVerdict(a, b CompareSide, onSharedGrinder bool) CompareVerdict {
	v := CompareVerdict{MinShots: minVerdictShots}
	if a.ScoredShots < minVerdictShots || a.AvgScore == nil {
		v.Kind, v.Side = "few", "a"
		return v
	}
	if b.ScoredShots < minVerdictShots || b.AvgScore == nil {
		v.Kind, v.Side = "few", "b"
		return v
	}
	diff := *a.AvgScore - *b.AvgScore
	if diff == 0 {
		v.Kind = "tie"
		return v
	}
	v.Kind = "winner"
	w, l := a, b
	v.Winner = "a"
	if diff < 0 {
		w, l = b, a
		v.Winner = "b"
		diff = -diff
	}
	v.Diff = diff
	switch {
	case w.FirstGood != nil && (l.FirstGood == nil || *w.FirstGood < *l.FirstGood):
		if onSharedGrinder {
			v.Reason = "dialin-same-grinder"
		} else {
			v.Reason = "dialin"
		}
	case w.Best != nil && l.Best != nil && *w.Best > *l.Best:
		v.Reason = "best"
	case w.Rating != nil && l.Rating != nil && *w.Rating > *l.Rating:
		v.Reason = "rating"
	default:
		v.Reason = "score"
	}
	return v
}
