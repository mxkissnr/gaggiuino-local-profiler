package shots

import (
	"math"
	"strconv"
)

// GrindAdvice is the single-shot grind verdict (#2311): what the shot page's
// verdict header, the share card and MCP get_shot say about one shot. It is
// computed only here; the frontend renders Type, Icon and Text as served.
type GrindAdvice struct {
	// Type is "finer", "coarser", "ok", "warning", or "none" when the shot
	// itself gives no grind direction: nothing was extracted, the shot was
	// aborted (#2272) or it ended on its phase time (#2266).
	Type string
	// Icon names the symbol the page draws: "finer", "coarser", "ok",
	// "conflict", "channeling", "ratio" or "none".
	Icon string
	// Text is the sentence in the requested language.
	Text string
}

// The advice's time edges without a profile time window; they equal the
// edges of the default window 25-35 s (#1504).
const (
	grindFarShortS = 18
	grindShortS    = 23
	grindLongS     = 42
	grindFarLongS  = 50
)

// grindEdges are the advice's time edges in seconds.
type grindEdges struct{ farShort, short, long, farLong float64 }

// grindEdgesFor measures the edges from the profile's time window when the
// shot has one (#1504), else the defaults.
func grindEdgesFor(target *TimeTarget) grindEdges {
	if target != nil && target.MinS < target.MaxS {
		return windowGrindEdges(float64(target.MinS), float64(target.MaxS))
	}
	return grindEdges{farShort: grindFarShortS, short: grindShortS, long: grindLongS, farLong: grindFarLongS}
}

// windowGrindEdges are the edges around a time window in seconds; the Dial-In
// wizard's next grind uses them too (#2630).
func windowGrindEdges(low, high float64) grindEdges {
	return grindEdges{farShort: low - 7, short: low - 2, long: high + 7, farLong: high + 15}
}

// ShotGrindAdvice is the grind verdict for one shot in lang. targets are the
// ones it was scored against (ScoreDetail.Targets): the profile time window and
// the bean, whose own brew ratio replaces the classic window.
// It returns nil when there is nothing to say (a shot without a duration),
// and a "none" advice when nothing was extracted or the shot was aborted (the
// score's own rules, so a shot without a score gets no grind direction
// either, #2248, #2272).
func ShotGrindAdvice(shot Shot, targets ScoreTargets, lang string) *GrindAdvice {
	if shot == nil {
		return nil
	}
	if nothingExtracted(extractScoreSeries(shot["datapoints"])) {
		return &GrindAdvice{Type: "none", Icon: "none", Text: cardText(lang, "no_extraction")}
	}
	if isAbortedShot(shot) {
		return &GrindAdvice{Type: "none", Icon: "none", Text: cardTextf(lang, "aborted", fixed0(shotSecs(shot)))}
	}
	return applyShotTaste(timeGrindAdvice(shot, targets, lang), shot, targets.Time, lang)
}

// shotSecs is the shot's duration in seconds (stored in tenths).
func shotSecs(shot Shot) float64 {
	d, _ := toFloat(shot["duration"])
	return d / 10
}

// fixed0 writes v without decimals, halves rounded up like the page's
// toFixed(0) did (Go's %.0f would round them to even). The card model's
// fixed1 is the one-decimal form.
func fixed0(v float64) string {
	return strconv.Itoa(int(math.Round(v)))
}

// timeGrindAdvice is the advice from duration, channeling and ratio alone. A
// shot that ended on its phase time (#2266) skips the duration bands: only
// channeling and the ratio can speak, else it says the time is not a grind
// signal.
func timeGrindAdvice(shot Shot, targets ScoreTargets, lang string) *GrindAdvice {
	secs := shotSecs(shot)
	if secs < abortedShotS {
		return nil
	}
	d := DatapointsMap(shot)
	times := divAll(floatSlice(d["timeInShot"]), 10)
	pressures := divAll(alignedFloats(d["pressure"]), 10)
	if detectChanneling(times, pressures) {
		return &GrindAdvice{Type: "warning", Icon: "channeling", Text: cardText(lang, "grind_channeling")}
	}
	s := fixed0(secs)
	e := grindEdgesFor(targets.Time)
	phaseTimed := endedOnPhaseTime(shot)
	if !phaseTimed {
		switch {
		case secs < e.farShort:
			return &GrindAdvice{Type: "finer", Icon: "finer", Text: cardTextf(lang, "grind_short", s)}
		case secs < e.short:
			return &GrindAdvice{Type: "finer", Icon: "finer", Text: cardTextf(lang, "grind_short_slight", s)}
		case secs > e.farLong:
			return &GrindAdvice{Type: "coarser", Icon: "coarser", Text: cardTextf(lang, "grind_long", s)}
		case secs > e.long:
			return &GrindAdvice{Type: "coarser", Icon: "coarser", Text: cardTextf(lang, "grind_long_slight", s)}
		}
	}
	// The duration is fine: check the brew ratio against the bean's own target,
	// or without one against the classic espresso window (1:1.8-2.2). The yield
	// is machine-stopped, so this is dose/yield guidance rather than a grind
	// direction.
	if r, ok := adviceRatio(shot); ok {
		low, high, suffix, args := 1.7, 2.3, "", []any{localNum(lang, fixed1(r))}
		if targets.Bean != nil {
			if want, ok := parseBrewRatioTarget(targets.Bean.BrewRatio); ok {
				low, high = want-beanRatioTolerance, want+beanRatioTolerance
				suffix, args = "_bean", append(args, localNum(lang, fixed1(want)))
			}
		}
		if r > high {
			return &GrindAdvice{Type: "warning", Icon: "ratio", Text: cardTextf(lang, "ratio_high"+suffix, args...)}
		}
		if r < low {
			return &GrindAdvice{Type: "warning", Icon: "ratio", Text: cardTextf(lang, "ratio_low"+suffix, args...)}
		}
	}
	if phaseTimed {
		return &GrindAdvice{Type: "none", Icon: "none", Text: cardTextf(lang, "grind_phase_time", s)}
	}
	text := cardText(lang, "grind_ok") + " – " + s + " s"
	if avgP, ok := extractionPressure(pressures); ok && avgP > 0 {
		text += ", " + localNum(lang, fixed1(avgP)) + " bar\u00a0Ø"
	}
	return &GrindAdvice{Type: "ok", Icon: "ok", Text: text}
}

// adviceRatio is the shot's brew ratio from the shared yield rule
// (ComputeShotMetrics), only when dose (5-30 g), yield (from 5 g) and ratio
// (0.5-6) are plausible enough to advise on.
func adviceRatio(shot Shot) (float64, bool) {
	m := ComputeShotMetrics(shot)
	if !m.HasRatio || m.DoseG < 5 || m.DoseG > 30 || m.YieldG < 5 {
		return 0, false
	}
	if m.Ratio <= 0.5 || m.Ratio >= 6 {
		return 0, false
	}
	return m.Ratio, true
}

// meanAtLeast is the mean of the values at or above min, 0 when none are.
func meanAtLeast(vals []float64, min float64) float64 {
	sum, n := 0.0, 0
	for _, v := range vals {
		if v >= min {
			sum += v
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

// shotTasteOutcome is tasteOutcome for the single-shot advice: a time far
// outside the window wins over a taste that disagrees with it, and "thin"
// matters only when the time asks for no grind change.
func shotTasteOutcome(tag, dir string, timeFarOff bool) string {
	if tag == tasteThin {
		if dir == "" {
			return tasteThin
		}
		return ""
	}
	out := tasteOutcome(tag, dir)
	if out == tasteConflict && timeFarOff {
		return ""
	}
	return out
}

// applyShotTaste lets the shot's taste tag (#1957) refine the time advice.
// It never overrides a warning (channeling, ratio) or the phase-time "none"
// base, which gives no direction for a tag to refine (#2266).
func applyShotTaste(base *GrindAdvice, shot Shot, target *TimeTarget, lang string) *GrindAdvice {
	tag := shot.Annotation().TasteTag
	if base == nil || tag == "" || base.Type == "warning" {
		return base
	}
	// A "none" base gives no direction for a tag to refine, so thin keeps it:
	// the tag cannot turn the phase-time verdict into an "ok" one (#2266).
	if tag == tasteThin && base.Type == "none" {
		return base
	}
	secs := shotSecs(shot)
	dir := ""
	if base.Type == "finer" || base.Type == "coarser" {
		dir = base.Type
	}
	s := fixed0(secs)
	e := grindEdgesFor(target)
	// A phase-time shot ("none" base) says nothing about the time, so its taste
	// advice must not claim the time fits (#2453).
	suffix := ""
	if base.Type == "none" {
		suffix = "_only"
	}
	switch shotTasteOutcome(tag, dir, secs < e.farShort || secs > e.farLong) {
	case "finer":
		return &GrindAdvice{Type: "finer", Icon: "finer", Text: cardText(lang, "taste_finer"+suffix)}
	case "coarser":
		return &GrindAdvice{Type: "coarser", Icon: "coarser", Text: cardText(lang, "taste_coarser"+suffix)}
	case tasteHold:
		return &GrindAdvice{Type: "ok", Icon: "ok", Text: cardTextf(lang, "taste_balanced", s)}
	case tasteConflict:
		return &GrindAdvice{Type: "warning", Icon: "conflict", Text: cardTextf(lang, "taste_conflict", s)}
	case tasteThin:
		return &GrindAdvice{Type: "ok", Icon: "ok", Text: cardText(lang, "taste_thin")}
	}
	return base
}
