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
	// Prefill fills a new annotation of the bean: best combo, then the known
	// setting, then the bean's last shot (the dose always from its last shot).
	Prefill GrindPrefill `json:"prefill"`
	// Recent is Prefill with the bean's most recent setting first (the
	// "previous shot" clone, #389).
	Recent GrindPrefill `json:"recent"`
	// StartGrind is the Dial-In wizard's start grind on the requested grinder,
	// nil when there is none.
	StartGrind *string `json:"startGrind"`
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

// onGrinder reports whether a shot annotation names library grinder g
// (#2328): by id when the shot stores one, else by name, ignoring case.
func onGrinder(ann map[string]any, g Entity, name string) bool {
	if gid := shots.AnnotationGrinderID(ann); gid > 0 {
		id, ok := grindscale.GrinderID(g)
		return ok && gid == id
	}
	n, _ := ann["grinder"].(string)
	return strings.EqualFold(strings.TrimSpace(n), strings.TrimSpace(name))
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
		// #2328: group by the grinder's id when the shot's grinder resolves,
		// and show its current library name.
		gid := shots.AnnotationGrinderID(s.ann)
		ident := "name:" + strings.ToLower(grinder)
		if g := grindscale.FindGrinder(grinders, gid, grinder); g != nil {
			if id, ok := grindscale.GrinderID(g); ok {
				ident = "id:" + strconv.FormatInt(id, 10)
			}
			if n, _ := g["name"].(string); strings.TrimSpace(n) != "" {
				grinder = strings.TrimSpace(n)
			}
		}
		scale := grindscale.ForGrinder(grinders, gid, grinder)
		pos, ok := grindscale.Position(scale, valueText(s.ann["grindSetting"]))
		if !ok {
			continue
		}
		if toNow := GrindNormalizer(grinders, gid, grinder); toNow != nil {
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
		key := ident + "\x00" + numberText(bucket)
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

// beanGrindShots is the bean's non-mixed shots (bean id first, else the
// name), newest first.
func beanGrindShots(repo *shots.Repository, q beanQuery) ([]grindShot, error) {
	return loadGrindShots(repo, func(ann map[string]any) bool {
		return !shots.IsBeanMix(ann) && q.matches(ann)
	})
}

// BestGrindCombos is the bean's best grinder and grind setting combinations,
// best first; the comparison page shows them (#2382). Without a bean name
// there are none.
func BestGrindCombos(lib Library, repo *shots.Repository, beanID int64, beanName string) ([]GrindCombo, error) {
	q := beanQuery{id: beanID, hasID: beanID > 0, name: strings.TrimSpace(beanName)}
	if q.name == "" {
		return []GrindCombo{}, nil
	}
	beanShots, err := beanGrindShots(repo, q)
	if err != nil {
		return nil, err
	}
	return bestGrindCombos(beanShots, lib.Grinders), nil
}

// ComputeGrindSuggestion is the bean's grind suggestion from the library and
// the shot history. beanID is 0 for a bean outside the library; grinder is the
// Dial-In session's grinder ("" for none). Without a bean name only the start
// grind is computed, from the grinder's last shot.
func ComputeGrindSuggestion(lib Library, repo *shots.Repository, beanID int64, beanName, grinder string) (GrindSuggestion, error) {
	q := beanQuery{id: beanID, hasID: beanID > 0, name: strings.TrimSpace(beanName)}
	out := GrindSuggestion{Combos: []GrindCombo{}}
	if q.name != "" {
		beanShots, err := beanGrindShots(repo, q)
		if err != nil {
			return out, err
		}
		out.Combos = bestGrindCombos(beanShots, lib.Grinders)
		out.Prefill = suggestPrefill(lib, q, beanShots, out.Combos, false)
		out.Recent = suggestPrefill(lib, q, beanShots, out.Combos, true)
	}
	start, err := dialinStartGrind(lib, repo, q, out, strings.TrimSpace(grinder))
	if err != nil {
		return out, err
	}
	out.StartGrind = start
	return out, nil
}

// defaultGrinderName is the trimmed name of the library's default grinder,
// "" without one.
func defaultGrinderName(grinders []Entity) string {
	for _, g := range grinders {
		if d, _ := g["isDefault"].(bool); d {
			n, _ := g["name"].(string)
			return strings.TrimSpace(n)
		}
	}
	return ""
}

// findBean is the library bean q names: by id when q has one, else by exact name.
func findBean(beans []Entity, q beanQuery) Entity {
	for _, b := range beans {
		if q.hasID {
			if id, ok := idOf(b, "id"); ok && id == q.id {
				return b
			}
			continue
		}
		if n, _ := b["name"].(string); n == q.name {
			return b
		}
	}
	return nil
}

// knownSetting is the bean's first remembered setting on library grinder g
// named grinder (#2379: an entry that stores a grinder id matches by id, an
// entry without one by name, see onGrinder), or its first of all when no
// grinder is asked for (g nil, grinder ""). It returns the entry's grinder
// name, grinder id (0 without one) and setting on today's zero point.
func knownSetting(grinders []Entity, bean Entity, g Entity, grinder string) (string, int64, string, bool) {
	grinder = strings.TrimSpace(grinder)
	known, _ := bean["knownGrindSettings"].([]any)
	for _, raw := range known {
		k, _ := raw.(map[string]any)
		if (g != nil || grinder != "") && !onGrinder(k, g, grinder) {
			continue
		}
		name, _ := k["grinder"].(string)
		id, setting := shots.AnnotationGrinderID(k), valueText(k["grindSetting"])
		if at, ok := idOf(k, "updatedAt"); ok {
			setting = currentSetting(grinders, id, name, setting, at/1000)
		}
		return name, id, setting, true
	}
	return "", 0, "", false
}

// prefillSetting is setting as a valid value of scale, "" when it is off the scale.
func prefillSetting(scale *grindscale.Scale, setting string) string {
	pos, ok := grindscale.Position(scale, setting)
	if !ok || !scale.InRange(pos) {
		return ""
	}
	return scale.Format(scale.Snap(pos))
}

// currentSetting is text, recorded at atSec on the grinder id and name, on
// today's zero point; unchanged when the grinder has no zero-point history or
// text is no position on its scale.
func currentSetting(grinders []Entity, id int64, name, text string, atSec int64) string {
	toNow := GrindNormalizer(grinders, id, name)
	scale := grindscale.ForGrinder(grinders, id, name)
	pos, ok := grindscale.Position(scale, text)
	if toNow == nil || !ok {
		return text
	}
	pos = toNow(pos, atSec)
	if scale != nil {
		return scale.Format(pos)
	}
	return numberText(pos)
}

func currentShotSetting(grinders []Entity, shot *grindShot) string {
	name, _ := shot.ann["grinder"].(string)
	return currentSetting(grinders, shots.AnnotationGrinderID(shot.ann), name, valueText(shot.ann["grindSetting"]), shot.ts)
}

// suggestPrefill picks the bean's grinder, setting and dose (#310, #389,
// #1954). With a default grinder only that grinder's shots, combos and known
// setting count; another grinder's numbers are on a different scale.
func suggestPrefill(lib Library, q beanQuery, beanShots []grindShot, combos []GrindCombo, recent bool) GrindPrefill {
	def := defaultGrinderName(lib.Grinders)
	defGrinder := grindscale.FindGrinder(lib.Grinders, 0, def)
	onDefault := func(g string) bool { return strings.EqualFold(strings.TrimSpace(g), def) }
	var lastForBean, lastGrindShot *grindShot
	if len(beanShots) > 0 {
		lastForBean = &beanShots[0]
	}
	if def == "" {
		lastGrindShot = lastForBean
	} else {
		for i := range beanShots {
			if onGrinder(beanShots[i].ann, defGrinder, def) && valueText(beanShots[i].ann["grindSetting"]) != "" {
				lastGrindShot = &beanShots[i]
				break
			}
		}
	}
	grinder, setting := "", ""
	if recent && lastGrindShot != nil && valueText(lastGrindShot.ann["grindSetting"]) != "" {
		grinder, _ = lastGrindShot.ann["grinder"].(string)
		setting = currentShotSetting(lib.Grinders, lastGrindShot)
	}
	if setting == "" {
		found := false
		for _, c := range combos {
			if def == "" || onDefault(c.Grinder) {
				grinder, setting, found = c.Grinder, c.GrindSetting, true
				break
			}
		}
		if !found {
			if g, _, s, ok := knownSetting(lib.Grinders, findBean(lib.Beans, q), defGrinder, def); ok {
				grinder, setting = g, s
			}
		}
	}
	if lastGrindShot != nil {
		if grinder == "" {
			grinder, _ = lastGrindShot.ann["grinder"].(string)
		}
		if setting == "" {
			setting = currentShotSetting(lib.Grinders, lastGrindShot)
		}
	}
	dose := ""
	if lastForBean != nil {
		dose = valueText(lastForBean.ann["dose"])
	}
	if def != "" {
		grinder = def
	}
	if scale := grindscale.ForGrinder(lib.Grinders, 0, grinder); scale != nil {
		setting = prefillSetting(scale, setting)
	}
	return GrindPrefill{Grinder: grinder, GrindSetting: setting, Dose: dose}
}

// startSetting is value read on the scale of the grinder id and grinder name
// (grindscale.FindGrinder) and written as the scale writes it; nil when it
// holds no setting.
func startSetting(grinders []Entity, id int64, grinder, value string) *string {
	scale := grindscale.ForGrinder(grinders, id, grinder)
	pos, ok := grindscale.Position(scale, value)
	if !ok {
		return nil
	}
	text := numberText(pos)
	if scale != nil {
		text = scale.Format(pos)
	}
	return &text
}

// dialinStartGrind is the wizard's start grind (#310, #1954, #2411) on the
// session grinder: the requested grinder, else the library's default grinder.
// For a bean on the default grinder its prefill (only that grinder's history
// counts); on any other grinder its best combo there, without a default
// grinder its best combo at all, then its known setting for the grinder.
// Last, the grinder's most recent shot of any bean whose setting reads on the
// grinder's scale (#2387: a newer shot without one is skipped), on today's
// zero point.
func dialinStartGrind(lib Library, repo *shots.Repository, q beanQuery, s GrindSuggestion, grinder string) (*string, error) {
	def := defaultGrinderName(lib.Grinders)
	if grinder == "" {
		// #2411: a session that names no grinder pulls on the default one.
		grinder = def
	}
	session := grindscale.FindGrinder(lib.Grinders, 0, grinder)
	if q.name != "" {
		if def != "" && strings.EqualFold(grinder, def) {
			// #1954: the prefill reads only the default grinder's history; without
			// one the grinder's own last shot below still gives a start (#2411).
			if start := startSetting(lib.Grinders, 0, def, s.Prefill.GrindSetting); start != nil {
				return start, nil
			}
		} else {
			for _, c := range s.Combos {
				if grinder != "" && strings.EqualFold(c.Grinder, grinder) {
					return startSetting(lib.Grinders, 0, c.Grinder, c.GrindSetting), nil
				}
			}
			// #1954: with a default grinder another grinder's combo is on another scale.
			if grinder == "" && len(s.Combos) > 0 {
				return startSetting(lib.Grinders, 0, s.Combos[0].Grinder, s.Combos[0].GrindSetting), nil
			}
			if g, gid, v, ok := knownSetting(lib.Grinders, findBean(lib.Beans, q), session, grinder); ok {
				return startSetting(lib.Grinders, gid, g, v), nil
			}
		}
	}
	if grinder == "" {
		return nil, nil
	}
	grinderShots, err := loadGrindShots(repo, func(ann map[string]any) bool {
		return onGrinder(ann, session, grinder)
	})
	if err != nil {
		return nil, err
	}
	// #2387: newest first; a shot without a setting, or with one the grinder's
	// scale cannot read, is skipped instead of ending the search.
	for _, shot := range grinderShots {
		id := shots.AnnotationGrinderID(shot.ann)
		scale := grindscale.ForGrinder(lib.Grinders, id, grinder)
		pos, ok := grindscale.Position(scale, valueText(shot.ann["grindSetting"]))
		if !ok {
			continue
		}
		if toNow := GrindNormalizer(lib.Grinders, id, grinder); toNow != nil {
			pos = toNow(pos, shot.ts)
		}
		text := numberText(pos)
		if scale != nil {
			text = scale.Format(pos)
		}
		return &text, nil
	}
	return nil, nil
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
