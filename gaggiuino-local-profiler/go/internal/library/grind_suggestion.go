package library

import (
	"log"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/grindscale"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// This file decides a bean's grind suggestions (#2329): its best
// (grinder, grind setting) combos, the annotation prefill and the Dial-In
// wizard's start grind. Settings are read on the grinder's scale and moved to
// the grinder's current zero point (GrindNormalizer), so shots on both sides
// of a zero-point reset count together. The frontend renders the answer.

// GrindCombo is one grinder and grind setting a bean was pulled at, with the
// average score of those shots. GrindSetting is written as the grinder's scale
// writes it.
type GrindCombo struct {
	Grinder      string `json:"grinder"`
	GrindSetting string `json:"grindSetting"`
	AvgScore     int    `json:"avgScore"`
	ShotCount    int    `json:"shotCount"`
}

// GrindPrefill is the grinder, grind setting and dose a new annotation of the
// bean starts with; empty strings when there is nothing to suggest.
type GrindPrefill struct {
	Grinder      string `json:"grinder"`
	GrindSetting string `json:"grindSetting"`
	Dose         string `json:"dose"`
}

// GrindSuggestion is GET /api/library/grind-suggestion's answer.
type GrindSuggestion struct {
	// Combos are the bean's combos with at least minComboSamples scored shots,
	// best average first.
	Combos []GrindCombo `json:"combos"`
}

// minComboSamples: with one or two shots a single channeling pour can make a
// mediocre combo look best; three is the smallest believable average.
const minComboSamples = 3

// grindShot is one shot of the history: its time, annotation and score.
type grindShot struct {
	ts    int64
	ann   map[string]any
	score *int
}

// beanQuery names the bean a suggestion is for: its library id when it has
// one, and its name (the fallback for shots saved without a bean id, #456).
type beanQuery struct {
	id    int64
	hasID bool
	name  string
}

// matches is the frontend's old rule: bean id first when both sides have
// one, else a case-insensitive name match.
func (q beanQuery) matches(ann map[string]any) bool {
	if q.hasID {
		if v, ok := ann["beanId"].(float64); ok {
			return int64(v) == q.id
		}
	}
	name := strings.TrimSpace(q.name)
	coffee, _ := ann["coffee"].(string)
	return name != "" && strings.EqualFold(strings.TrimSpace(coffee), name)
}

// valueText is an annotation value (string or number) as text.
func valueText(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	}
	return ""
}

func numberText(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// loadGrindShots returns the non-trashed shots keep accepts, newest first.
func loadGrindShots(repo *shots.Repository, keep func(ann map[string]any) bool) ([]grindShot, error) {
	rows, err := repo.ScoredAnnotatedShots(func(s shots.Shot) bool {
		ann, _ := s["annotation"].(map[string]any)
		return ann != nil && keep(ann)
	})
	if err != nil {
		return nil, err
	}
	out := make([]grindShot, 0, len(rows))
	for _, r := range rows {
		ann, _ := r.Shot["annotation"].(map[string]any)
		ts, _ := r.Shot["timestamp"].(int64)
		out = append(out, grindShot{ts: ts, ann: ann, score: r.Score})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ts > out[j].ts })
	return out, nil
}

// bestGrindCombos groups the bean's scored shots by grinder and grind setting
// on today's zero point: snapped to the scale (a setting off the scale's
// range is skipped), else to the nearest half.
func bestGrindCombos(beanShots []grindShot, grinders []Entity) []GrindCombo {
	type group struct {
		combo GrindCombo
		sum   int
	}
	var order []string
	groups := map[string]*group{}
	for _, s := range beanShots {
		grinder, _ := s.ann["grinder"].(string)
		grinder = strings.TrimSpace(grinder)
		if grinder == "" || s.score == nil {
			continue
		}
		scale := grindscale.ForGrinder(grinders, grinder)
		pos, ok := grindscale.Position(scale, valueText(s.ann["grindSetting"]))
		if !ok {
			continue
		}
		if toNow := GrindNormalizer(grinders, grinder); toNow != nil {
			pos = toNow(pos, s.ts)
		}
		var bucket float64
		var label string
		if scale != nil {
			if !scale.InRange(pos) {
				continue
			}
			bucket = scale.Snap(pos)
			label = scale.Format(bucket)
		} else {
			bucket = math.Floor(pos*2+0.5) / 2
			label = numberText(bucket)
		}
		key := strings.ToLower(grinder) + "\x00" + numberText(bucket)
		g := groups[key]
		if g == nil {
			g = &group{combo: GrindCombo{Grinder: grinder, GrindSetting: label}}
			groups[key] = g
			order = append(order, key)
		}
		g.sum += *s.score
		g.combo.ShotCount++
	}
	combos := []GrindCombo{}
	for _, key := range order {
		g := groups[key]
		if g.combo.ShotCount < minComboSamples {
			continue
		}
		g.combo.AvgScore = int(math.Floor(float64(g.sum)/float64(g.combo.ShotCount) + 0.5))
		combos = append(combos, g.combo)
	}
	sort.SliceStable(combos, func(i, j int) bool { return combos[i].AvgScore > combos[j].AvgScore })
	return combos
}

// ComputeGrindSuggestion is the bean's grind suggestion from the library and
// the shot history. beanID is 0 for a bean outside the library.
func ComputeGrindSuggestion(lib Library, repo *shots.Repository, beanID int64, beanName, grinder string) (GrindSuggestion, error) {
	q := beanQuery{id: beanID, hasID: beanID > 0, name: beanName}
	out := GrindSuggestion{Combos: []GrindCombo{}}
	if !q.hasID && strings.TrimSpace(beanName) == "" {
		return out, nil
	}
	beanShots, err := loadGrindShots(repo, func(ann map[string]any) bool {
		return !shots.IsBeanMix(ann) && q.matches(ann)
	})
	if err != nil {
		return out, err
	}
	out.Combos = bestGrindCombos(beanShots, lib.Grinders)
	return out, nil
}

// grindSuggestion serves GET /api/library/grind-suggestion?beanId=&bean=&grinder=
// (#2329). beanId is optional (a bean outside the library has only its name).
func (h *Handlers) grindSuggestion(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var beanID int64
	if v := q.Get("beanId"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id <= 0 {
			writeError(w, http.StatusBadRequest, "Invalid bean ID")
			return
		}
		beanID = id
	}
	lib, err := h.repo.GetLibrary()
	if err != nil {
		log.Printf("library: grind suggestion: %v", err)
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	out, err := ComputeGrindSuggestion(lib, h.shotsRepo, beanID, q.Get("bean"), q.Get("grinder"))
	if err != nil {
		log.Printf("library: grind suggestion: %v", err)
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}
