package shots

import (
	"math"
	"strings"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/grindscale"
)

// This file is the Dial-In wizard's next-grind rule (#310). It moved here from
// the frontend (#2372) so one implementation decides the wizard's next grind;
// the wizard sends its rounds (shot id + grind position) and renders the
// answer.
//
// The extraction-time band is 25-32 s (mid 28.5 s) unless the session carries
// the profile's own window (#1504). A time the shot page calls fitting
// (grindEdgesFor) counts as "hold", so both give one answer (#2630). The step
// starts proportional to how far off the first round is,
// then behaves like a binary search: a direction flip halves it, the same
// direction keeps it. Below the 0.3 floor further halving is pointless, so
// that counts as converged too. With a grinder scale (#1961) the steps are
// multiplied by the dial's span over 50, moved at least one valid step and
// snapped into range. A round without channeling or extraction data (a
// channeling shot, a shot that extracted nothing, #2372) gives no direction
// and no step update.

// DialinBand is an extraction-time window in seconds.
type DialinBand struct {
	Low  float64 `json:"low"`
	High float64 `json:"high"`
}

var defaultDialinBand = DialinBand{Low: 25, High: 32}

const (
	dialinStepFloor          = 0.3
	dialinMaxRounds          = 6
	dialinHighScore          = 80
	dialinHighScoreGrindDiff = 0.5
	// dialinReferenceSpan is the dial the fixed numbers above were sized for.
	dialinReferenceSpan = 50.0
)

// DialinRound is one evaluated round: the grind position it was pulled at and
// what its shot did.
type DialinRound struct {
	Grind        float64
	Seconds      float64
	Channeling   bool
	NoExtraction bool
	Score        *int
}

// DialinSuggestion is the wizard's next step. Type is "finer", "coarser",
// "hold", "converged" or "insufficient-data"; Reason is the wizard's i18n key.
// Converged tells the wizard to end the session after this round.
type DialinSuggestion struct {
	Type      string     `json:"type"`
	NextGrind *float64   `json:"nextGrind"`
	Delta     float64    `json:"delta"`
	Reason    string     `json:"reason"`
	Band      DialinBand `json:"band"`
	Converged bool       `json:"converged"`
}

type dialinDirection int

const (
	dialinNone dialinDirection = iota // channeling or nothing extracted
	dialinHold
	dialinFiner
	dialinCoarser
)

type dialinClassified struct {
	dir   dialinDirection
	error float64
}

func dialinFactor(scale *grindscale.Scale) float64 {
	return (scale.Max - scale.Min) / dialinReferenceSpan
}

func classifyDialinRound(r DialinRound, mid float64, edges grindEdges) dialinClassified {
	if r.NoExtraction || r.Channeling {
		return dialinClassified{dir: dialinNone}
	}
	e := r.Seconds - mid
	switch {
	case r.Seconds < edges.short:
		return dialinClassified{dir: dialinFiner, error: e}
	case r.Seconds > edges.long:
		return dialinClassified{dir: dialinCoarser, error: e}
	default:
		return dialinClassified{dir: dialinHold, error: e}
	}
}

func dialinConsecutiveHolds(c []dialinClassified) bool {
	n := len(c)
	return n >= 2 && c[n-2].dir == dialinHold && c[n-1].dir == dialinHold
}

func dialinConsecutiveHighScores(rounds []DialinRound, scale *grindscale.Scale) bool {
	n := len(rounds)
	if n < 2 {
		return false
	}
	a, b := rounds[n-2], rounds[n-1]
	if a.Score == nil || b.Score == nil || *a.Score < dialinHighScore || *b.Score < dialinHighScore {
		return false
	}
	limit := dialinHighScoreGrindDiff
	if scale != nil {
		limit = math.Max(dialinHighScoreGrindDiff*dialinFactor(scale), scale.Step) + 1e-9
	}
	return math.Abs(a.Grind-b.Grind) <= limit
}

// dialinStepSize replays the rounds to derive the step for the next
// suggestion; rounds without a direction are skipped.
func dialinStepSize(c []dialinClassified) float64 {
	step := 0.0
	started := false
	prev := dialinNone
	for _, cl := range c {
		if cl.dir == dialinNone {
			continue
		}
		if !started {
			step = math.Min(2.0, math.Max(0.5, math.Abs(cl.error)/6))
			started = true
		} else if cl.dir != dialinHold && prev != dialinNone && prev != dialinHold && cl.dir != prev {
			step /= 2
		}
		if cl.dir != dialinHold {
			prev = cl.dir
		}
	}
	if !started {
		return 0.5
	}
	return step
}

// NextDialinGrind is the wizard's next step after rounds (oldest first).
// scale is the session grinder's scale (nil without one), band the session's
// window (nil for the default 25-32 s).
func NextDialinGrind(rounds []DialinRound, scale *grindscale.Scale, band *DialinBand) DialinSuggestion {
	b, edges := defaultDialinBand, grindEdgesFor(nil)
	if band != nil && band.Low < band.High {
		b, edges = *band, windowGrindEdges(band.Low, band.High)
	}
	s := nextDialinGrind(rounds, scale, b, edges)
	s.Band = b
	s.Converged = s.Type == "converged" || len(rounds) >= dialinMaxRounds
	return s
}

func nextDialinGrind(rounds []DialinRound, scale *grindscale.Scale, b DialinBand, edges grindEdges) DialinSuggestion {
	if len(rounds) == 0 {
		return DialinSuggestion{Type: "insufficient-data", Reason: "dialin_no_rounds"}
	}
	mid := (b.Low + b.High) / 2
	c := make([]dialinClassified, len(rounds))
	for i, r := range rounds {
		c[i] = classifyDialinRound(r, mid, edges)
	}
	last := c[len(c)-1]
	lastGrind := rounds[len(rounds)-1].Grind
	if scale != nil {
		lastGrind = scale.Snap(lastGrind)
	}
	stay := func(typ, reason string) DialinSuggestion {
		g := lastGrind
		return DialinSuggestion{Type: typ, NextGrind: &g, Reason: reason}
	}
	if dialinConsecutiveHolds(c) {
		return stay("converged", "dialin_converged_hold")
	}
	if dialinConsecutiveHighScores(rounds, scale) {
		return stay("converged", "dialin_converged_score")
	}
	if last.dir == dialinNone {
		if rounds[len(rounds)-1].NoExtraction {
			return stay("hold", "dialin_no_extraction")
		}
		return stay("hold", "dialin_channeling")
	}
	step := dialinStepSize(c)
	if step < dialinStepFloor {
		return stay("converged", "dialin_step_floor")
	}
	if len(rounds) >= dialinMaxRounds {
		return DialinSuggestion{Type: "insufficient-data", Reason: "dialin_safety_valve"}
	}
	if last.dir == dialinHold {
		return stay("hold", "dialin_hold_repeat")
	}
	typ, reason := "finer", "dialin_suggest_finer"
	if last.dir == dialinCoarser {
		typ, reason = "coarser", "dialin_suggest_coarser"
	}
	if scale != nil {
		move := math.Max(scale.Step, step*dialinFactor(scale))
		if last.dir == dialinFiner {
			move = -move
		}
		next := scale.Snap(lastGrind + move)
		// At the end of the range there is no further step in this direction.
		if next == lastGrind {
			return stay("hold", "dialin_hold_repeat")
		}
		return DialinSuggestion{Type: typ, NextGrind: &next, Delta: float64(jsRound((next-lastGrind)*1000)) / 1000, Reason: reason}
	}
	delta := step
	if last.dir == dialinFiner {
		delta = -step
	}
	next := float64(jsRound((lastGrind+delta)*10)) / 10
	return DialinSuggestion{Type: typ, NextGrind: &next, Delta: float64(jsRound(delta*10)) / 10, Reason: reason}
}

// DialinRoundInput is one wizard round as the wizard sends it: the confirmed
// shot and the grind position it was pulled at.
type DialinRoundInput struct {
	ShotID       int64   `json:"shotId"`
	GrindSetting float64 `json:"grindSetting"`
}

// DialinNextGrind evaluates each round's shot (duration, channeling, nothing
// extracted, score) and returns the wizard's next step for grinder's scale.
// A round whose shot no longer exists counts as a round without extraction.
func (s *Service) DialinNextGrind(grinder string, band *DialinBand, in []DialinRoundInput) (DialinSuggestion, error) {
	rounds := make([]DialinRound, len(in))
	for i, r := range in {
		rounds[i] = DialinRound{Grind: r.GrindSetting, NoExtraction: true}
		shot, err := s.GetByID(r.ShotID)
		if err != nil {
			return DialinSuggestion{}, err
		}
		if shot == nil {
			continue
		}
		rounds[i] = s.dialinRound(shot, r.GrindSetting)
	}
	return NextDialinGrind(rounds, loadGrinderScale(0, strings.TrimSpace(grinder)), band), nil
}

func (s *Service) dialinRound(shot Shot, grind float64) DialinRound {
	duration, _ := toFloat(shot["duration"])
	r := DialinRound{Grind: grind, Seconds: duration / 10}
	if dp, ok := shot["datapoints"]; !ok || nothingExtracted(extractScoreSeries(dp)) {
		r.NoExtraction = true
		return r
	}
	r.Channeling = ComputeShotMetrics(shot).Channeling
	r.Score = s.ComputeScoreDetail(shot).Score
	return r
}
