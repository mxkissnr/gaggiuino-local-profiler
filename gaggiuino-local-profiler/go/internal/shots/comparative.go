package shots

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/grindscale"
)

// This file computes the comparative grind advice: "which grind setting
// scores best among this shot's comparable siblings". It is separate from
// the single-shot verdict ShotGrindAdvice (grind_advice.go) because it
// compares the shot with the machine's other shots
// (Service.GetComparativeGrindAdvice).

// ComparativeGrindAdvice is the advice plus its evidence: the sample count,
// the best-scoring grind setting/score the advice text quotes and the ranked
// siblings the shot page draws as thumbnails (#2311).
type ComparativeGrindAdvice struct {
	// Type is "finer" | "coarser" | "ok".
	Type string
	Text string

	SampleCount      int
	BestGrindSetting float64
	BestScore        int
	// Siblings are the ranked siblings, best score first.
	Siblings []ComparativeSibling
}

// ComparativeSibling is one ranked sibling: its id, its grind setting on
// today's zero point as the grinder's scale writes it, its score, and the
// shot's own timestamp/duration so the page can label a thumb without the
// shot's row (#2311 review).
type ComparativeSibling struct {
	ShotID int64
	Grind  string
	Score  int
	// Timestamp is the sibling shot's timestamp in Unix seconds.
	Timestamp int64
	// Duration is the sibling shot's duration in tenths of a second.
	Duration float64
}

// comparativeSameBean reports whether two annotations describe the same bean:
// beanId-first match when both sides have one (a row whose beanId points at a
// different bean is NOT rescued by a name match — the same #456 convention
// library.ComputeBeanRemaining already follows), else a case-insensitive
// coffee-name comparison.
func comparativeSameBean(annA, annB map[string]any) bool {
	beanIDA, hasA := annA["beanId"]
	beanIDB, hasB := annB["beanId"]
	if hasA && hasB && beanIDA != nil && beanIDB != nil {
		fa, okA := toFloat(beanIDA)
		fb, okB := toFloat(beanIDB)
		if okA && okB {
			return fa == fb
		}
	}
	coffeeA, _ := annA["coffee"].(string)
	coffeeB, _ := annB["coffee"].(string)
	return coffeeA != "" && strings.EqualFold(strings.TrimSpace(coffeeA), strings.TrimSpace(coffeeB))
}

// comparativeMatch is one reference shot's comparison key — what decides
// whether another shot of the same machine is comparable (same bean,
// grinder and profile, dose within 1 g, a numeric grind setting).
type comparativeMatch struct {
	shotID          int64
	ann             map[string]any
	grinder         string
	profile         string
	dose            float64
	hasDose         bool
	currentGrind    float64
	hasCurrentGrind bool
	tasteTag        string
	// grinderID is the reference shot's stored library grinder id, 0 without
	// one (#2328).
	grinderID int64
	// scale is the grinder's scale, nil for a grinder without one (#1961).
	scale *grindscale.Scale
	// toNow maps a setting to the grinder's current zero point (#2311), nil
	// for a grinder without a zero-point history.
	toNow func(position float64, shotUnixSec int64) float64
}

// comparableSibling is one comparable sibling's grind setting, score and
// taste tag (a sour/bitter sibling does not rank, see rankableSiblings).
type comparableSibling struct {
	shotID    int64
	grind     float64
	score     int
	tasteTag  string
	timestamp int64
	duration  float64
}

// newComparativeMatch returns shot's comparison key, or nil when shot has
// no coffee or grinder (no advice is possible then), or is a mixed shot
// (#1837): a bean mix has no single bean to compare grind settings against.
func newComparativeMatch(shot Shot) *comparativeMatch {
	ann := toMap(shot["annotation"])
	if IsBeanMix(ann) {
		return nil
	}
	coffee := strings.ToLower(strings.TrimSpace(annotationStr(ann, "coffee")))
	grinder := strings.ToLower(strings.TrimSpace(annotationStr(ann, "grinder")))
	if coffee == "" || grinder == "" {
		return nil
	}
	m := &comparativeMatch{
		shotID:   shot.id(),
		ann:      ann,
		grinder:  grinder,
		profile:  strings.ToLower(strings.TrimSpace(shot.profileName())),
		tasteTag: tasteTagOf(ann),
	}
	m.grinderID = AnnotationGrinderID(ann)
	m.scale = loadGrinderScale(m.grinderID, grinder)
	m.toNow = loadGrindNormalizer(m.grinderID, grinder)
	m.dose, m.hasDose = toFloat(ann["dose"])
	m.currentGrind, m.hasCurrentGrind = m.position(shot, ann)
	return m
}

// position is a shot's grind setting read on the grinder's scale and moved
// to the grinder's current zero point, so shots on both sides of a
// zero-point reset compare (#2311).
func (m *comparativeMatch) position(s Shot, ann map[string]any) (float64, bool) {
	p, ok := grindscale.Position(m.scale, annotationStr(ann, "grindSetting"))
	if !ok || m.toNow == nil {
		return p, ok
	}
	ts, _ := toFloat(s["timestamp"])
	return m.toNow(p, int64(ts)), true
}

// sibling is s as a ranked sibling: comparable and scored.
func (m *comparativeMatch) sibling(s Shot, score *int) (comparableSibling, bool) {
	g, ok := m.grindOf(s)
	if !ok || score == nil {
		return comparableSibling{}, false
	}
	ts, _ := toFloat(s["timestamp"])
	dur, _ := toFloat(s["duration"])
	return comparableSibling{
		shotID:    s.id(),
		grind:     g,
		score:     *score,
		tasteTag:  tasteTagOf(toMap(s["annotation"])),
		timestamp: int64(ts),
		duration:  dur,
	}, true
}

// grindOf reports whether s is comparable to the reference shot and, if
// so, s's numeric grind setting. It reads only s's id, profile name and
// annotation.
func (m *comparativeMatch) grindOf(s Shot) (float64, bool) {
	if s.id() == m.shotID {
		return 0, false
	}
	a := toMap(s["annotation"])
	// A mixed shot is neither bean, so it never counts as a sibling (#1837).
	if IsBeanMix(a) || !comparativeSameBean(m.ann, a) {
		return 0, false
	}
	if !m.sameGrinder(a) {
		return 0, false
	}
	if strings.ToLower(strings.TrimSpace(s.profileName())) != m.profile {
		return 0, false
	}
	if m.hasDose && m.dose > 0 {
		sd, ok := toFloat(a["dose"])
		if !ok || sd <= 0 || abs(sd-m.dose) > 1 {
			return 0, false
		}
	}
	// Same grinder as the reference shot, so its scale reads this setting too.
	return m.position(s, a)
}

// sameGrinder reports whether annotation a names the reference shot's
// grinder: by id when both shots store one (a renamed grinder keeps its
// shots, #2328), else by name, ignoring case.
func (m *comparativeMatch) sameGrinder(a map[string]any) bool {
	if id := AnnotationGrinderID(a); id > 0 && m.grinderID > 0 {
		return id == m.grinderID
	}
	return strings.ToLower(strings.TrimSpace(annotationStr(a, "grinder"))) == m.grinder
}

// advice ranks the comparable shots' grind settings and phrases the result
// in lang, relative to the reference shot's own setting; nil when nothing
// compares.
func (m *comparativeMatch) advice(comparable []comparableSibling, lang string) *ComparativeGrindAdvice {
	if len(comparable) < 1 {
		return nil
	}
	comparable = rankableSiblings(comparable)
	comparable = m.onScale(comparable)
	if len(comparable) == 0 {
		return nil
	}

	byGrind := map[float64][]int{}
	for _, c := range comparable {
		key := m.bucket(c.grind)
		byGrind[key] = append(byGrind[key], c.score)
	}

	// Go's map iteration order is randomized per-run, so picking the best
	// bucket via `for key := range byGrind` would make the result
	// nondeterministic whenever two grind-setting buckets landed on the exact
	// same average score (realistic — avg is sum(int)/len(int), a common
	// rational) — the same shot's page could recommend a different "best"
	// grind setting on different loads. Sort the keys first and iterate in
	// that fixed order, with a strict `>` comparison so the first (lowest) key
	// seen wins any exact tie — a pragmatic, explicit tiebreak favoring the
	// finer/lower setting.
	keys := make([]float64, 0, len(byGrind))
	for key := range byGrind {
		keys = append(keys, key)
	}
	sort.Float64s(keys)

	bestSetting := 0.0
	bestAvg := -1.0
	haveBest := false
	for _, key := range keys {
		scores := byGrind[key]
		sum := 0
		for _, sc := range scores {
			sum += sc
		}
		avg := float64(sum) / float64(len(scores))
		if avg > bestAvg {
			bestAvg = avg
			bestSetting = key
			haveBest = true
		}
	}
	if !haveBest {
		return nil
	}

	n := len(comparable)
	bestScore := int(roundHalfAwayFromZero(bestAvg))

	out := &ComparativeGrindAdvice{
		Type:             "ok",
		SampleCount:      n,
		BestGrindSetting: bestSetting,
		BestScore:        bestScore,
		Siblings:         m.ranked(comparable),
	}
	if !m.hasCurrentGrind {
		out.Text = cardTextf(lang, "compare_ok", n, bestScore)
		return out
	}
	diff := m.currentGrind - bestSetting
	if outcome := tasteOutcome(m.tasteTag, m.direction(diff)); outcome != "" {
		out.Type, out.Text = tasteAdvice(outcome, lang, n, m.label(bestSetting), bestScore)
		return out
	}
	switch {
	case m.direction(diff) == "":
		out.Text = cardTextf(lang, "compare_ok", n, bestScore)
	case diff > 0:
		out.Type, out.Text = "finer", cardTextf(lang, "compare_finer", n, m.label(bestSetting), bestScore)
	default:
		out.Type, out.Text = "coarser", cardTextf(lang, "compare_coarser", n, m.label(bestSetting), bestScore)
	}
	return out
}

// ranked lists the siblings best score first; equal scores keep the newer
// shot (the higher id) first.
func (m *comparativeMatch) ranked(comparable []comparableSibling) []ComparativeSibling {
	sorted := slices.Clone(comparable)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].score != sorted[j].score {
			return sorted[i].score > sorted[j].score
		}
		return sorted[i].shotID > sorted[j].shotID
	})
	out := make([]ComparativeSibling, len(sorted))
	for i, c := range sorted {
		out[i] = ComparativeSibling{
			ShotID:    c.shotID,
			Grind:     fmt.Sprint(m.label(c.grind)),
			Score:     c.score,
			Timestamp: c.timestamp,
			Duration:  c.duration,
		}
	}
	return out
}

// onScale drops siblings outside the grinder's range: their score says nothing
// about a setting the grinder can reach.
func (m *comparativeMatch) onScale(all []comparableSibling) []comparableSibling {
	if m.scale == nil {
		return all
	}
	kept := make([]comparableSibling, 0, len(all))
	for _, c := range all {
		if m.scale.InRange(c.grind) {
			kept = append(kept, c)
		}
	}
	return kept
}

func (m *comparativeMatch) bucket(grind float64) float64 {
	if m.scale == nil {
		return roundToHalf(grind)
	}
	return m.scale.Snap(grind)
}

// label is how the advice text writes a setting: as the grinder's scale reads
// it (8.0, 8.2,5, 12E, #2225), the plain number without a scale.
func (m *comparativeMatch) label(grind float64) any {
	if m.scale == nil {
		// Round away float noise from the zero-point shift (21.800000000000004).
		return math.Round(grind*100) / 100
	}
	return m.scale.Format(grind)
}

// direction is grindDirection on the grinder's own scale.
func (m *comparativeMatch) direction(diff float64) string {
	if m.scale == nil {
		return grindDirection(diff)
	}
	switch {
	case m.scale.OnTarget(diff):
		return ""
	case diff > 0:
		return "finer"
	default:
		return "coarser"
	}
}

// annotationStr reads ann[key] as a string, or "" if absent/not a string.
func annotationStr(ann map[string]any, key string) string {
	v, _ := ann[key].(string)
	return v
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// roundToHalf buckets a grind setting to the nearest half: Math.round(g*2)/2.
func roundToHalf(v float64) float64 {
	return roundHalfAwayFromZero(v*2) / 2
}

// roundHalfAwayFromZero rounds half away from zero, like math.Round.
func roundHalfAwayFromZero(v float64) float64 {
	if v < 0 {
		return -roundHalfAwayFromZero(-v)
	}
	return float64(int64(v + 0.5))
}

// loadGrindNormalizer is the grinder's zero-point mapping from the installed
// source (SetGrindNormalizerSource), nil without one.
func loadGrindNormalizer(grinderID int64, grinder string) func(position float64, shotUnixSec int64) float64 {
	src := grindNormalizerSource.Load()
	if src == nil {
		return nil
	}
	return (*src)(grinderID, grinder)
}
