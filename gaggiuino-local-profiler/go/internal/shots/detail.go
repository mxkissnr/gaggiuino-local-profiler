package shots

// This file holds the shot metrics (#2312: the only implementation; the shot
// page, dial-in wizard, live reference phases and exports render what GET
// /api/shots/{id} serves): dose -> yield -> ratio, EY and its rating, the
// preinfusion/extraction split, channeling and the Process figures. The
// history-aware comparative grind advice lives separately in comparative.go.
// The metrics here do not use the library bean (#450); only the score does.

// ShotMetrics is the shot-detail page's derived recipe/duration/channeling
// figures — a plain data struct (not pre-formatted strings), same division
// of labor as ScoreDetail: this package computes the numbers, the
// caller decides display formatting/units.
//
// Yield/Ratio/EY come from the shared shotYield rule (annotated totalWeight,
// else annotated yield, else the maximum scale-weight sample) — the same rule
// the share card uses. CalcShotScoreDetail (score.go) deliberately still
// scores ratio/EY off the maximum scale weight alone, so stored scores do not
// change; see score.go.
type ShotMetrics struct {
	HasDose bool
	DoseG   float64

	HasYield bool
	YieldG   float64

	HasRatio bool
	Ratio    float64

	HasEY bool
	EY    float64

	DurationSecs float64

	HasPhases       bool
	PreinfusionSecs float64
	ExtractionSecs  float64

	Channeling bool

	HasAvgPressure bool
	AvgPressureBar float64

	// #2312: the shot page's Process figures. AvgTempC and SdTempC share
	// HasTemp (mean and population standard deviation of every sample).
	HasAvgFlow bool
	AvgFlowMlS float64

	HasTemp  bool
	AvgTempC float64
	SdTempC  float64

	HasTargetPressure bool
	TargetPressureBar float64

	HasTargetFlow bool
	TargetFlowMlS float64

	HasTargetTemp bool
	TargetTempC   float64
}

// avgActive returns the mean of every value above threshold, falling back to
// the series' last value when none qualify — always a number for a non-empty
// vals.
func avgActive(vals []float64, threshold float64) (float64, bool) {
	if len(vals) == 0 {
		return 0, false
	}
	var sum float64
	var n int
	for _, v := range vals {
		if v > threshold {
			sum += v
			n++
		}
	}
	if n > 0 {
		return sum / float64(n), true
	}
	return vals[len(vals)-1], true
}

// extractionMinBar is where extraction starts on the pressure curve (#2413):
// samples below it are pre-infusion and ramp. The score judges the same
// window.
const extractionMinBar = 5.0

// extractionPressure is the shot's one average pressure (#2413), shown in
// the Process rows and in the grind verdict: the mean of the samples at or
// above 5 bar, or, for a shot that never got there (a lever or blooming
// profile, a choked grind), the mean of the samples above 1.5 bar.
func extractionPressure(pressures []float64) (float64, bool) {
	if v := meanAtLeast(pressures, extractionMinBar); v > 0 {
		return v, true
	}
	return avgActive(pressures, 1.5)
}

// detectPhases splits (times, pressures) into preinfusion/extraction, found as
// the first sample at least 1s in where pressure crosses 3.5 bar. endIdx is
// that sample's index (times[endIdx] == preinfusion) so a caller drawing on an
// index-based x axis — the share card — can place the phase boundary without
// re-deriving it.
func detectPhases(times, pressures []float64) (preinfusion, extraction float64, endIdx int, ok bool) {
	if len(times) == 0 || len(pressures) < 5 {
		return 0, 0, 0, false
	}
	const thresh = 3.5
	endIdx = -1
	for i := 0; i < len(pressures); i++ {
		if i >= len(times) {
			continue
		}
		if times[i] >= 1 && pressures[i] >= thresh {
			endIdx = i
			break
		}
	}
	if endIdx <= 0 {
		return 0, 0, 0, false
	}
	preinfusion = times[endIdx]
	if preinfusion < 1.5 {
		return 0, 0, 0, false
	}
	extraction = times[len(times)-1] - preinfusion
	return preinfusion, extraction, endIdx, true
}

// shotYield is the single yield rule shared by the share card and
// ComputeShotMetrics: the shot's annotated totalWeight, else its annotated
// yield (each only when > 0), else the maximum scale-weight sample — shotWeight
// falling back to weight, with the same truthiness quirk CalcShotScoreDetail
// (score.go) applies. score.go itself still scores ratio/EY off the maximum
// scale weight alone, a deliberate divergence that keeps stored scores
// unchanged.
func shotYield(shot Shot) (float64, bool) {
	if shot == nil {
		return 0, false
	}
	ann := toMap(shot["annotation"])
	for _, key := range [...]string{"totalWeight", "yield"} {
		if v, ok := toFloat(ann[key]); ok && v > 0 {
			return v, true
		}
	}
	d := DatapointsMap(shot)
	// wArr replicates the `d.shotWeight || d.weight || []` truthiness quirk
	// — see scoreSeries.weight's doc comment in score.go.
	var wRaw any
	if v, ok := d["shotWeight"]; ok && v != nil {
		wRaw = v
	} else if v, ok := d["weight"]; ok && v != nil {
		wRaw = v
	}
	if wArr := floatSlice(wRaw); len(wArr) > 0 {
		if maxW := maxOf(divAll(wArr, 10)); maxW > 0 {
			return maxW, true
		}
	}
	return 0, false
}

// eyBand rates an extraction yield against the usual espresso window (#2312,
// moved from the shot page): 18-22 % "great", 16-24 % "ok", else "bad".
func eyBand(ey float64) string {
	switch {
	case ey >= 18 && ey <= 22:
		return "great"
	case ey >= 16 && ey <= 24:
		return "ok"
	}
	return "bad"
}

// validTemps drops the exact-zero samples a failed thermocouple read or a
// GaggiMate sample without a temperature leaves behind (#1688, #2425): a
// brew path cannot drop 90 C in one sample, so 0 means "no reading".
func validTemps(temps []float64) []float64 {
	out := make([]float64, 0, len(temps))
	for _, v := range temps {
		if v != 0 {
			out = append(out, v)
		}
	}
	return out
}

// ComputeShotMetrics derives the dose/yield/ratio/EY/duration/phase metrics
// from shot's own datapoints/annotation/duration — the same raw fields
// CalcShotScoreDetail (score.go) already reads, so a shot with too little data
// to score (CalcShotScoreDetail returning a nil Score) can still get partial
// metrics here (e.g. duration alone) — every field is independently gated by
// its own Has* flag.
func ComputeShotMetrics(shot Shot) ShotMetrics {
	var m ShotMetrics
	if shot == nil {
		return m
	}
	d := DatapointsMap(shot)
	times := divAll(floatSlice(d["timeInShot"]), 10)
	pressures := divAll(floatSlice(d["pressure"]), 10)

	if avgP, ok := extractionPressure(pressures); ok {
		m.AvgPressureBar = avgP
		m.HasAvgPressure = true
	}

	// #2312: the Process figures the shot page shows — flow and the flow
	// target as active means (as pressure above), temperature as a plain mean
	// with its spread, the pressure target as its highest value.
	if v, ok := avgActive(divAll(floatSlice(d["pumpFlow"]), 10), 0.2); ok {
		m.AvgFlowMlS, m.HasAvgFlow = v, true
	}
	if temps := validTemps(divAll(floatSlice(d["temperature"]), 10)); len(temps) > 0 {
		m.AvgTempC, m.SdTempC, m.HasTemp = avg(temps), stddev(temps), true
	}
	if tp := divAll(floatSlice(d["targetPressure"]), 10); len(tp) > 0 {
		m.TargetPressureBar, m.HasTargetPressure = maxOf(tp), true
	}
	if v, ok := avgActive(divAll(floatSlice(d["targetPumpFlow"]), 10), 0.2); ok {
		m.TargetFlowMlS, m.HasTargetFlow = v, true
	}
	if tt := divAll(floatSlice(d["targetTemperature"]), 10); len(tt) > 0 {
		m.TargetTempC, m.HasTargetTemp = avg(tt), true
	}

	if durationRaw, ok := toFloat(shot["duration"]); ok {
		m.DurationSecs = durationRaw / 10
	}

	if pre, ext, _, ok := detectPhases(times, pressures); ok {
		m.PreinfusionSecs = pre
		m.ExtractionSecs = ext
		m.HasPhases = true
	}
	m.Channeling = detectChanneling(times, pressures)

	ann := toMap(shot["annotation"])
	if dose, ok := toFloat(ann["dose"]); ok && dose > 0 {
		m.DoseG = dose
		m.HasDose = true
	}

	if y, ok := shotYield(shot); ok {
		m.YieldG = y
		m.HasYield = true
	}

	if m.HasDose && m.HasYield && m.DoseG > 0 {
		m.Ratio = m.YieldG / m.DoseG
		m.HasRatio = true
	}

	if tds, ok := toFloat(ann["tds"]); ok && tds > 0 && m.HasDose && m.HasYield {
		m.EY = (m.YieldG * tds) / m.DoseG
		m.HasEY = true
	}

	return m
}
