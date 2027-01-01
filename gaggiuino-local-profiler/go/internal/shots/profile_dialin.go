package shots

import (
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"regexp"
	"strings"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/httputil"
)

// This file is the Profile Dial-In wizard's rule (#313), moved here from the
// frontend (#2482): the worst picked taste symptom selects candidate fields;
// the first one that can still move wins (else "at-limit"). The step is the
// last change to the same field and phase, halved on a direction flip, else
// the base step. The session converges after two balanced rounds, two rounds
// scoring 80 or more, or six rounds.

const (
	profileDialinMaxRounds   = 6
	profileDialinHighScore   = 80
	profileDialinMaxSymptoms = 5
)

// profileDialinPriority ranks the taste symptoms; it is also the list of
// symptoms the route accepts.
var profileDialinPriority = map[string]int{"channeling": 3, "bitter": 2, "sour": 2, "watery": 1, "balanced": 0}

// profileDialinCandidate is one profile field a symptom may move. phaseKind
// "" means a field on the profile itself. min/max are sane per-session
// limits, not machine limits; times are milliseconds on the wire.
type profileDialinCandidate struct {
	phaseKind string
	field     string
	direction float64
	min       float64
	max       float64
	baseStep  float64
	unit      string
}

var profileDialinCandidates = map[string][]profileDialinCandidate{
	"sour": {
		{"preinfusion", "stopConditions.time", 1, 3000, 15000, 1500, "ms"},
		{"ramp", "target.end", 1, 5, 9.5, 0.75, "bar"},
	},
	"bitter": {
		{"", "waterTemperature", -1, 85, 96, 1, "C"},
		{"ramp", "target.end", -1, 5, 9.5, 0.75, "bar"},
		{"decline", "target.time", -1, 10000, 35000, 2000, "ms"},
	},
	"watery": {
		{"", "recipe.ratio", -1, 1.5, 3.5, 0.2, "ratio"},
		{"decline", "restriction", 1, 1, 6, 0.5, ""},
	},
	"channeling": {
		{"preinfusion", "stopConditions.time", 1, 3000, 15000, 1500, "ms"},
		{"preinfusion", "stopConditions.pressureAbove", 1, 1, 4, 0.5, "bar"},
	},
}

var profileDialinReasons = map[string]string{
	"sour|stopConditions.time":                "profile_dialin_reason_sour_preinf_time",
	"sour|target.end":                         "profile_dialin_reason_sour_ramp_pressure",
	"bitter|waterTemperature":                 "profile_dialin_reason_bitter_temp",
	"bitter|target.end":                       "profile_dialin_reason_bitter_ramp_pressure",
	"bitter|target.time":                      "profile_dialin_reason_bitter_decline_time",
	"watery|recipe.ratio":                     "profile_dialin_reason_watery_ratio",
	"watery|restriction":                      "profile_dialin_reason_watery_decline_restriction",
	"channeling|stopConditions.time":          "profile_dialin_reason_channeling_preinf_time",
	"channeling|stopConditions.pressureAbove": "profile_dialin_reason_channeling_preinf_pressure",
}

var (
	profileDialinPreinfName  = regexp.MustCompile(`(?i)preinf`)
	profileDialinRampName    = regexp.MustCompile(`(?i)ramp`)
	profileDialinDeclineName = regexp.MustCompile(`(?i)declin|taper|finish`)
)

// ProfileDialinAdjustment is the change an accepted round applied.
type ProfileDialinAdjustment struct {
	PhaseIndex *int    `json:"phaseIndex"`
	Field      string  `json:"field"`
	Delta      float64 `json:"delta"`
}

// ProfileDialinRound is one accepted round as the wizard stores it. Score is
// looked up by the server from ShotID, never read from the request.
type ProfileDialinRound struct {
	ShotID            int64                    `json:"shotId"`
	Symptom           string                   `json:"symptom"`
	AppliedAdjustment *ProfileDialinAdjustment `json:"appliedAdjustment"`
	Score             *int                     `json:"-"`
}

// ProfileDialinSuggestion is the change for the round under review. Type is
// "adjust", "hold", "at-limit" or "insufficient-data"; Reason is the
// wizard's i18n key. Min and Max bound a manual value for Field.
type ProfileDialinSuggestion struct {
	Type       string   `json:"type"`
	Symptom    string   `json:"symptom"`
	PhaseIndex *int     `json:"phaseIndex"`
	PhaseName  *string  `json:"phaseName"`
	Field      *string  `json:"field"`
	Unit       string   `json:"unit"`
	OldValue   *float64 `json:"oldValue"`
	NewValue   *float64 `json:"newValue"`
	Delta      float64  `json:"delta"`
	Min        *float64 `json:"min"`
	Max        *float64 `json:"max"`
	Reason     string   `json:"reason"`
}

type profileDialinResolved struct {
	profileDialinCandidate
	phaseIndex *int
	phaseName  string
	current    float64
}

func profileDialinPhases(profile map[string]any) []any {
	phases, _ := profile["phases"].([]any)
	return phases
}

func profileDialinObject(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func profileDialinPhaseName(p map[string]any) string {
	name, _ := p["name"].(string)
	return name
}

// profileDialinTarget reads phase.target[key]; a missing or non-number value
// is 0 and ok false.
func profileDialinTarget(p map[string]any, key string) (float64, bool) {
	v, ok := profileDialinObject(p["target"])[key].(float64)
	return v, ok
}

// locateProfileDialinPhase finds the phase a candidate edits: by name first
// ("Preinfusion", "Ramp", "Decline"/"Taper"/"Finish"), then by shape or
// position for profiles with other names.
func locateProfileDialinPhase(phases []any, kind string) (int, bool) {
	if len(phases) == 0 {
		return 0, false
	}
	find := func(match func(map[string]any) bool) int {
		for i, p := range phases {
			if match(profileDialinObject(p)) {
				return i
			}
		}
		return -1
	}
	byName := func(re *regexp.Regexp) int {
		return find(func(p map[string]any) bool { return re.MatchString(profileDialinPhaseName(p)) })
	}
	switch kind {
	case "preinfusion":
		if i := byName(profileDialinPreinfName); i >= 0 {
			return i, true
		}
		return 0, true
	case "ramp":
		if i := byName(profileDialinRampName); i >= 0 {
			return i, true
		}
		rising := find(func(p map[string]any) bool {
			end, _ := profileDialinTarget(p, "end")
			start, _ := profileDialinTarget(p, "start")
			return p["type"] == "PRESSURE" && end > start
		})
		if rising >= 0 {
			return rising, true
		}
		if len(phases) > 1 {
			return 1, true
		}
		return 0, false
	case "decline":
		if i := byName(profileDialinDeclineName); i >= 0 {
			return i, true
		}
		declining := find(func(p map[string]any) bool {
			end, _ := profileDialinTarget(p, "end")
			start, ok := profileDialinTarget(p, "start")
			if !ok {
				start = end
			}
			return end < start
		})
		if declining >= 0 {
			return declining, true
		}
		return len(phases) - 1, true
	}
	return 0, false
}

// profileDialinPath walks a dotted path and returns the object holding its
// last key; nil when a step on the way is not an object.
func profileDialinPath(root map[string]any, path string) (map[string]any, string) {
	keys := strings.Split(path, ".")
	cur := root
	for _, k := range keys[:len(keys)-1] {
		cur = profileDialinObject(cur[k])
		if cur == nil {
			return nil, ""
		}
	}
	return cur, keys[len(keys)-1]
}

func resolveProfileDialinCandidate(c profileDialinCandidate, profile map[string]any) (profileDialinResolved, bool) {
	r := profileDialinResolved{profileDialinCandidate: c}
	target := profile
	if c.phaseKind != "" {
		phases := profileDialinPhases(profile)
		i, ok := locateProfileDialinPhase(phases, c.phaseKind)
		if !ok {
			return r, false
		}
		target = profileDialinObject(phases[i])
		r.phaseIndex = &i
		r.phaseName = profileDialinPhaseName(target)
		if r.phaseName == "" {
			r.phaseName = c.phaseKind
		}
	}
	parent, key := profileDialinPath(target, c.field)
	v, ok := parent[key].(float64)
	if !ok {
		return r, false
	}
	r.current = v
	return r, true
}

func sameProfileDialinPhase(a, b *int) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// profileDialinStep is the last change to the same field and phase (halved
// when the direction flips), else the field's base step.
func profileDialinStep(r profileDialinResolved, history []ProfileDialinRound) float64 {
	for i := len(history) - 1; i >= 0; i-- {
		a := history[i].AppliedAdjustment
		if a == nil || a.Field != r.field || !sameProfileDialinPhase(a.PhaseIndex, r.phaseIndex) {
			continue
		}
		if a.Delta == 0 {
			return r.baseStep
		}
		if (a.Delta > 0) != (r.direction > 0) {
			return math.Abs(a.Delta) / 2
		}
		return math.Abs(a.Delta)
	}
	return r.baseStep
}

func roundProfileDialinValue(v float64, unit string) float64 {
	if unit == "ms" {
		return float64(jsRound(v/100)) * 100
	}
	return float64(jsRound(v/0.1)) / 10
}

func profileDialinDelta(next, old float64) float64 {
	return float64(jsRound((next-old)*1000)) / 1000
}

func (r profileDialinResolved) suggestion(symptom string, next float64) ProfileDialinSuggestion {
	field, old, lo, hi := r.field, r.current, r.min, r.max
	s := ProfileDialinSuggestion{
		Type: "adjust", Symptom: symptom, PhaseIndex: r.phaseIndex, Field: &field, Unit: r.unit,
		OldValue: &old, NewValue: &next, Delta: profileDialinDelta(next, old), Min: &lo, Max: &hi,
		Reason: profileDialinReasons[symptom+"|"+field],
	}
	if r.phaseIndex != nil {
		name := r.phaseName
		s.PhaseName = &name
	}
	if s.Reason == "" {
		s.Reason = "profile_dialin_reason_balanced"
	}
	return s
}

func primaryProfileDialinSymptom(symptoms []string) string {
	best := ""
	for _, s := range symptoms {
		if s == "" || s == "balanced" {
			continue
		}
		if best == "" || profileDialinPriority[s] > profileDialinPriority[best] {
			best = s
		}
	}
	if best == "" {
		return "balanced"
	}
	return best
}

// SuggestProfileAdjustment is the change for a round with the picked taste
// symptoms, against profile and the accepted rounds before it (oldest
// first).
func SuggestProfileAdjustment(symptoms []string, profile map[string]any, history []ProfileDialinRound) ProfileDialinSuggestion {
	primary := primaryProfileDialinSymptom(symptoms)
	if primary == "balanced" {
		return ProfileDialinSuggestion{Type: "hold", Symptom: primary, Reason: "profile_dialin_reason_balanced"}
	}
	var first *ProfileDialinSuggestion
	for _, c := range profileDialinCandidates[primary] {
		r, ok := resolveProfileDialinCandidate(c, profile)
		if !ok {
			continue
		}
		step := profileDialinStep(r, history)
		next := roundProfileDialinValue(math.Min(r.max, math.Max(r.min, r.current+r.direction*step)), r.unit)
		// #2537: a value already beyond the limit clamps back against the
		// direction, which is no change; offer the current value unrounded.
		if (next-r.current)*r.direction < 0 {
			next = r.current
		}
		s := r.suggestion(primary, next)
		if s.Delta != 0 {
			return s
		}
		if first == nil {
			first = &s
		}
	}
	if first == nil {
		return ProfileDialinSuggestion{Type: "insufficient-data", Symptom: primary, Reason: "profile_dialin_no_rounds"}
	}
	first.Type, first.Reason = "at-limit", "profile_dialin_reason_at_limit"
	return *first
}

// applyProfileDialinAdjustment writes s's new value into profile in place
// (the route decodes a fresh profile per request).
func applyProfileDialinAdjustment(profile map[string]any, s ProfileDialinSuggestion) {
	if s.Field == nil || s.NewValue == nil {
		return
	}
	target := profile
	if s.PhaseIndex != nil {
		phases := profileDialinPhases(profile)
		if *s.PhaseIndex < 0 || *s.PhaseIndex >= len(phases) {
			return
		}
		target = profileDialinObject(phases[*s.PhaseIndex])
	}
	if parent, key := profileDialinPath(target, *s.Field); parent != nil {
		parent[key] = *s.NewValue
	}
	if *s.Field == "recipe.ratio" && s.OldValue != nil && *s.OldValue > 0 {
		scaleProfileYield(profile, *s.NewValue / *s.OldValue)
	}
}

// scaleProfileYield moves the yield with the recipe's ratio: the ratio is only
// a label, the machine stops on the weight (profileStop: the global stop, else
// the last phase's).
func scaleProfileYield(profile map[string]any, factor float64) {
	scale := func(m map[string]any, key string) {
		if v, ok := m[key].(float64); ok && v > 0 {
			m[key] = float64(jsRound(v*factor*10)) / 10
		}
	}
	scale(profileDialinObject(profile["recipe"]), "coffeeOut")
	scale(profileDialinObject(profile["globalStopConditions"]), "weight")
	if phases := profileDialinPhases(profile); len(phases) > 0 {
		last := profileDialinObject(phases[len(phases)-1])
		scale(profileDialinObject(last["stopConditions"]), "weight")
	}
}

// profileDialinConverged reports whether the session ends after rounds
// (oldest first, the round under review last) and why, as an i18n key.
func profileDialinConverged(rounds []ProfileDialinRound) (bool, string) {
	if n := len(rounds); n >= 2 {
		a, b := rounds[n-2], rounds[n-1]
		if a.Symptom == "balanced" && b.Symptom == "balanced" {
			return true, "profile_dialin_converged_balanced"
		}
		if a.Score != nil && b.Score != nil && *a.Score >= profileDialinHighScore && *b.Score >= profileDialinHighScore {
			return true, "profile_dialin_converged_score"
		}
	}
	if len(rounds) >= profileDialinMaxRounds {
		return true, "profile_dialin_safety_valve"
	}
	return false, ""
}

// ProfileDialinRequest is POST /api/dialin/profile-next's body: the session's
// current profile, its accepted rounds (oldest first), the shot and taste
// symptoms of the round under review, and an optional manual value for the
// suggested field.
type ProfileDialinRequest struct {
	Profile  map[string]any       `json:"profile"`
	Rounds   []ProfileDialinRound `json:"rounds"`
	ShotID   int64                `json:"shotId"`
	Symptoms []string             `json:"symptoms"`
	Override *float64             `json:"override"`
}

// ProfileDialinAnswer is the wizard's next step: the suggestion, the change
// to record for the round, the profile to send to the machine, and whether
// the session ends with this round.
type ProfileDialinAnswer struct {
	Suggestion        ProfileDialinSuggestion  `json:"suggestion"`
	AppliedAdjustment *ProfileDialinAdjustment `json:"appliedAdjustment"`
	NextProfile       map[string]any           `json:"nextProfile"`
	Converged         bool                     `json:"converged"`
	ConvergenceReason string                   `json:"convergenceReason"`
}

// profileDialinInputError is a request the route answers with 400.
type profileDialinInputError string

func (e profileDialinInputError) Error() string { return string(e) }

// ProfileDialinNext decides the round under review: the suggestion (or the
// manual value, which must lie within the field's limits), the adjusted
// profile, and convergence over the rounds with scores looked up by shot id.
func (s *Service) ProfileDialinNext(req ProfileDialinRequest) (ProfileDialinAnswer, error) {
	sug := SuggestProfileAdjustment(req.Symptoms, req.Profile, req.Rounds)
	if req.Override != nil {
		if sug.Type != "adjust" {
			return ProfileDialinAnswer{}, profileDialinInputError("Nothing to override for this taste")
		}
		v := *req.Override
		if v < *sug.Min || v > *sug.Max {
			return ProfileDialinAnswer{}, profileDialinInputError(fmt.Sprintf("Value must be between %g and %g", *sug.Min, *sug.Max))
		}
		sug.NewValue = &v
		sug.Delta = profileDialinDelta(v, *sug.OldValue)
	}
	out := ProfileDialinAnswer{Suggestion: sug, NextProfile: req.Profile}
	if sug.Type == "adjust" {
		applyProfileDialinAdjustment(req.Profile, sug)
		out.AppliedAdjustment = &ProfileDialinAdjustment{PhaseIndex: sug.PhaseIndex, Field: *sug.Field, Delta: sug.Delta}
	}
	rounds := append(append([]ProfileDialinRound(nil), req.Rounds...), ProfileDialinRound{ShotID: req.ShotID, Symptom: sug.Symptom})
	for i := range rounds {
		shot, err := s.GetByID(rounds[i].ShotID)
		if err != nil {
			return ProfileDialinAnswer{}, err
		}
		if shot != nil {
			rounds[i].Score = s.ComputeScoreDetail(shot).Score
		}
	}
	out.Converged, out.ConvergenceReason = profileDialinConverged(rounds)
	return out, nil
}

func checkProfileDialinRequest(b ProfileDialinRequest) string {
	switch {
	case b.Profile == nil:
		return "Missing profile"
	case len(b.Rounds) > dialinMaxRequestRounds:
		return "Too many rounds"
	case b.ShotID <= 0:
		return "Invalid shot ID"
	case len(b.Symptoms) == 0 || len(b.Symptoms) > profileDialinMaxSymptoms:
		return "Pick one to five symptoms"
	}
	for _, sym := range b.Symptoms {
		if _, ok := profileDialinPriority[sym]; !ok {
			return "Unknown symptom"
		}
	}
	for _, rd := range b.Rounds {
		if rd.ShotID <= 0 {
			return "Invalid shot ID"
		}
	}
	return ""
}

// profileDialinNext serves POST /api/dialin/profile-next, the Profile
// Dial-In wizard's next step (#2482). The wizard renders the answer and
// sends nextProfile to the machine; it decides nothing.
func (h *Handlers) profileDialinNext(w http.ResponseWriter, r *http.Request) {
	body, ok := httputil.DecodeJSONBody[ProfileDialinRequest](w, r, jsonBodyLimit)
	if !ok {
		return
	}
	if msg := checkProfileDialinRequest(body); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	out, err := h.service.ProfileDialinNext(body)
	var inputErr profileDialinInputError
	if errors.As(err, &inputErr) {
		writeError(w, http.StatusBadRequest, inputErr.Error())
		return
	}
	if err != nil {
		log.Printf("shots: profile dial-in next step failed: %v", err)
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}
