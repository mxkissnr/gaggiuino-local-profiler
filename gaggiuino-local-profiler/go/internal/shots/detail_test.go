package shots

import (
	"math"
	"testing"
)

func TestAvgActive(t *testing.T) {
	if _, ok := avgActive(nil, 1.5); ok {
		t.Error("avgActive(nil) should report ok=false")
	}
	if got, ok := avgActive([]float64{0, 2, 8, 9}, 1.5); !ok || got != (2.0+8.0+9.0)/3.0 {
		t.Errorf("avgActive(...) = %v, %v, want %v, true", got, ok, (2.0+8.0+9.0)/3.0)
	}
	// No value above threshold: falls back to the last sample, still ok.
	if got, ok := avgActive([]float64{0, 1, 0.5}, 1.5); !ok || got != 0.5 {
		t.Errorf("avgActive(all below threshold) = %v, %v, want 0.5, true", got, ok)
	}
}

func TestDetectPhases(t *testing.T) {
	times := []float64{0, 1, 5, 10, 15, 20, 25, 28}
	pressures := []float64{0, 2, 8.5, 9, 9.2, 9, 8.8, 7}
	pre, ext, endIdx, ok := DetectPhases(PhaseSeries{Times: times, Pressure: pressures})
	if !ok {
		t.Fatal("expected phases to be detected")
	}
	if pre != 5 {
		t.Errorf("preinfusion = %v, want 5", pre)
	}
	if ext != 23 {
		t.Errorf("extraction = %v, want 23", ext)
	}
	if endIdx != 2 || times[endIdx] != pre {
		t.Errorf("endIdx = %d (times[endIdx] = %v), want 2 (%v)", endIdx, times[endIdx], pre)
	}

	// Fewer than 5 pressure samples: never detected.
	if _, _, _, ok := DetectPhases(PhaseSeries{Times: times[:3], Pressure: pressures[:3]}); ok {
		t.Error("expected <5 pressure samples to never detect phases")
	}

	// Pressure never crosses the 3.5 bar threshold: no phases.
	if _, _, _, ok := DetectPhases(PhaseSeries{Times: times, Pressure: []float64{0, 1, 2, 2, 3, 3, 3, 3}}); ok {
		t.Error("expected a curve that never crosses 3.5 bar to have no phases")
	}

	// Threshold crossed before 1s in: preinfusion would be <1.5s, rejected.
	if _, _, _, ok := DetectPhases(PhaseSeries{Times: []float64{0, 0.5, 0.8, 1, 1.5, 2}, Pressure: []float64{0, 4, 5, 5, 5, 5}}); ok {
		t.Error("expected an immediate-pressure curve (no real preinfusion) to have no phases")
	}
}

// soakShot is a real Gaggiuino shot (#2495), every third sample of its curve:
// fill at 3 ml/s to 4 bar, pump off until 2 bar, ramp to 7.5 bar, hold 6 bar.
// The machine's own phase change out of the soak is at 20.2 s.
func soakShot() PhaseSeries {
	return PhaseSeries{
		Times:          []float64{0.2, 1.4, 2.6, 3.8, 5, 6.2, 7.6, 8.8, 10, 10.8, 11.2, 12, 13.2, 14.4, 15.7, 17, 18.2, 19.4, 20.1, 20.6, 21, 21.3, 21.8, 22.2, 23.4, 24.7, 25.9, 27.1, 29.2, 33.1, 38.1, 43.4, 48.7},
		Pressure:       []float64{0.3, 0.2, 0.2, 0.2, 0.4, 0.7, 0.9, 1.5, 2.4, 3.8, 3.9, 3.1, 2.6, 2.4, 2.3, 2.2, 2.1, 2, 2, 2.2, 3, 3.6, 4.5, 5.2, 6.6, 7.3, 7.4, 6.8, 6, 5.9, 5.8, 6, 7},
		PumpFlow:       []float64{0, 3, 2.9, 3, 2.9, 3, 3, 3, 2.9, 2.9, 2.6, 0.4, 0, 0, 0, 0, 0, 0, 0, 0.1, 0.3, 1.1, 1.5, 1.5, 1.1, 1, 1, 0.8, 0.9, 1.4, 1.9, 2.4, 2.5},
		TargetPressure: []float64{4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2.8, 3.6, 4, 4.7, 5.3, 6.6, 7.4, 7.4, 6.8, 6, 6, 6, 6, 6},
		TargetPumpFlow: []float64{3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 3, 3, 3, 3, 3, 3, 3},
	}
}

func TestDetectPhases_Soak(t *testing.T) {
	cases := []struct {
		name string
		edit func(*PhaseSeries)
		want float64
	}{
		{"pump-off soak ends preinfusion", func(*PhaseSeries) {}, 20.6},
		{"without targets the pressure dip shows the soak", func(s *PhaseSeries) {
			s.TargetPressure, s.TargetPumpFlow = nil, nil
		}, 21.3},
		{"a shot stopped in the soak keeps the first crossing", func(s *PhaseSeries) {
			s.Times, s.Pressure = s.Times[:19], s.Pressure[:19]
		}, 10.8},
		{"0/0 targets with the pump running are no soak", func(s *PhaseSeries) {
			for i := range s.Times {
				s.TargetPressure[i], s.TargetPumpFlow[i], s.PumpFlow[i] = 0, 0, 3
				s.Pressure[i] = max(s.Pressure[i], 2.6)
			}
		}, 10.8},
		// Known limit: after the first 5 bar sample the targets cannot tell
		// a soak from a pause in extraction, so a fill that overshoots 5 bar
		// keeps the first crossing (as before #2495) until recorded phases
		// decide it.
		{"a pause after 5 bar keeps the first crossing", func(s *PhaseSeries) {
			s.Pressure[9], s.Pressure[10] = 6, 5.5
		}, 10.8},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := soakShot()
			tc.edit(&s)
			pre, ext, endIdx, ok := DetectPhases(s)
			if !ok || pre != tc.want || s.Times[endIdx] != pre || ext != s.Times[len(s.Times)-1]-pre {
				t.Errorf("DetectPhases = %v, %v, %d, %v; want preinfusion %v", pre, ext, endIdx, ok, tc.want)
			}
		})
	}
}

// A pump-off lead-in before any water flowed is not a soak (#2495): GaggiMate
// profiles can start with the pump off, and its power-driven phases record 0/0
// targets while the flow still builds up.
func TestDetectPhases_PumpOffLeadIn(t *testing.T) {
	// Pump off for leadIn samples (0.5 s apart), then 1 bar/s at 2 ml/s.
	ramp := func(leadIn int) PhaseSeries {
		var s PhaseSeries
		for i := range 40 {
			var p, flow, target float64
			if i >= leadIn {
				p, flow, target = min(9, float64(i-leadIn)/2), 2, 9
			}
			s.Times = append(s.Times, float64(i)/2)
			s.Pressure = append(s.Pressure, p)
			s.PumpFlow = append(s.PumpFlow, flow)
			s.TargetPressure = append(s.TargetPressure, target)
			s.TargetPumpFlow = append(s.TargetPumpFlow, 0)
		}
		return s
	}
	// 1 s of lead-in once dropped the split, 2 s once ended preinfusion there.
	for leadIn, want := range map[int]float64{0: 3.5, 2: 4.5, 4: 5.5} {
		if pre, _, _, ok := DetectPhases(ramp(leadIn)); !ok || pre != want {
			t.Errorf("%d lead-in samples: preinfusion = %v (%v), want %v", leadIn, pre, ok, want)
		}
	}

	// The real soak after the fill still counts behind a lead-in.
	s := soakShot()
	zeros := make([]float64, 4)
	for i := range s.Times {
		s.Times[i] += 2
	}
	s.Times = append([]float64{0, 0.5, 1, 1.5}, s.Times...)
	for _, series := range []*[]float64{&s.Pressure, &s.PumpFlow, &s.TargetPressure, &s.TargetPumpFlow} {
		*series = append(append([]float64{}, zeros...), *series...)
	}
	if pre, _, _, ok := DetectPhases(s); !ok || pre != 22.6 {
		t.Errorf("lead-in before a soak: preinfusion = %v (%v), want 22.6", pre, ok)
	}
}

// A pump-off pause after the first 5 bar sample is never taken for the soak,
// whatever targets surround it (#2495 review): each of these keeps the first
// 3.5 bar crossing at 6 s.
func TestDetectPhases_PauseAfter5BarStaysExtraction(t *testing.T) {
	type stage struct{ secs, bar, flow, target, targetFlow float64 }
	build := func(stages ...stage) PhaseSeries {
		var s PhaseSeries
		at := 0.0
		for _, st := range stages {
			for range int(st.secs * 4) {
				s.Times = append(s.Times, at)
				s.Pressure = append(s.Pressure, st.bar)
				s.PumpFlow = append(s.PumpFlow, st.flow)
				s.TargetPressure = append(s.TargetPressure, st.target)
				s.TargetPumpFlow = append(s.TargetPumpFlow, st.targetFlow)
				at += 0.25
			}
		}
		return s
	}
	pause := stage{2, 3, 0, 0, 0}
	cases := []struct {
		name string
		s    PhaseSeries
	}{
		{"pulses at rising targets", build(stage{6, 3, 3, 3, 0}, stage{5, 6, 2, 6, 0}, pause,
			stage{5, 7, 2, 7, 0}, pause, stage{10, 8, 2, 8, 0})},
		{"a pause between two pressure stages", build(stage{6, 3, 3, 4, 0}, stage{6, 6, 2, 6, 0}, pause,
			stage{15, 9, 2, 9, 0})},
		{"a pause between two equal targets", build(stage{6, 3, 3, 4, 0}, stage{6, 9, 2, 9, 0}, pause,
			stage{15, 9, 2, 9, 0})},
		{"a pause between two flow stages", build(stage{6, 3, 3, 0, 3}, stage{6, 6, 2, 0, 2}, pause,
			stage{15, 9, 2, 9, 0})},
		// GaggiMate records 0/0 targets for phases driven by pump power.
		{"a pause between two power stages", build(stage{6, 3, 3, 0, 0}, stage{6, 6, 2, 0, 0}, pause,
			stage{15, 9, 2, 9, 0})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if pre, _, _, ok := DetectPhases(tc.s); !ok || pre != 6 {
				t.Errorf("preinfusion = %v (%v), want 6", pre, ok)
			}
		})
	}
}

// Known limit (#2495 review): a GaggiMate "Medium 18g 1:2" shot from the
// maintainer's simulator fills to 5 bar, blooms with the pump off, then ramps
// to 9 bar. Its bloom lies after the first 5 bar sample, so it is not counted
// and the first crossing (1.2 s) is too early for a split, as before #2495.
// Recorded phases are to decide this case; update the expectation then.
func TestDetectPhases_GaggiMateBloomAfter5BarIsNotSplit(t *testing.T) {
	var s PhaseSeries
	add := func(t, p, flow, tp float64) {
		s.Times = append(s.Times, t)
		s.Pressure = append(s.Pressure, p)
		s.PumpFlow = append(s.PumpFlow, flow)
		s.TargetPressure = append(s.TargetPressure, tp)
		s.TargetPumpFlow = append(s.TargetPumpFlow, 0)
	}
	add(0.2, 1.4, 0.7, 5)
	add(0.7, 4.1, 2.1, 5)
	add(1.2, 4.8, 2.4, 5)
	add(2.3, 5, 2.5, 5)
	add(2.8, 5, 2.5, 5)
	add(3.3, 2.7, 1.4, 0)
	add(4.3, 0.2, 0.1, 0)
	for t := 5.3; t < 10; t += 0.5 {
		add(t, 0, 0, 0)
	}
	add(10.5, 5.3, 0.8, 9)
	add(11, 8.1, 1.2, 9)
	for t := 12.0; t <= 30; t++ {
		add(t, 8.9, 1.3, 9)
	}
	if pre, _, _, ok := DetectPhases(s); ok {
		t.Errorf("preinfusion = %v, want no split until recorded phases decide it", pre)
	}
}

// The served metrics and the share card read the same split (#2495).
func TestSoakSplit_MetricsAndCard(t *testing.T) {
	s := soakShot()
	tenths := func(vals []float64) []any {
		out := make([]any, len(vals))
		for i, v := range vals {
			out[i] = math.Round(v * 10)
		}
		return out
	}
	dp := map[string]any{
		"timeInShot": tenths(s.Times), "pressure": tenths(s.Pressure), "pumpFlow": tenths(s.PumpFlow),
		"targetPressure": tenths(s.TargetPressure), "targetPumpFlow": tenths(s.TargetPumpFlow),
	}
	shot := Shot{"duration": int64(487), "datapoints": dp}
	if m := ComputeShotMetrics(shot); !m.HasPhases || m.PreinfusionSecs != 20.6 {
		t.Errorf("metrics preinfusion = %v (%v), want 20.6", m.PreinfusionSecs, m.HasPhases)
	}
	if f := (&cardModel{shot: shot}).figures(dp); !f.hasPhases || f.preinfusion != 20.6 {
		t.Errorf("card preinfusion = %v (%v), want 20.6", f.preinfusion, f.hasPhases)
	}
}

// TestShotYield pins the one yield rule the share card and ComputeShotMetrics
// now share: annotated totalWeight, else annotated yield (each only when > 0),
// else the maximum scale-weight sample.
func TestShotYield(t *testing.T) {
	cases := []struct {
		name   string
		shot   Shot
		want   float64
		wantOK bool
	}{
		{
			name: "annotation totalWeight wins over yield and scale weight",
			shot: Shot{
				"datapoints": map[string]any{"shotWeight": []any{100.0, 90.0}},
				"annotation": map[string]any{"totalWeight": 41.5, "yield": 38.0},
			},
			want: 41.5, wantOK: true,
		},
		{
			name: "annotation yield used when totalWeight absent",
			shot: Shot{
				"datapoints": map[string]any{"shotWeight": []any{100.0, 90.0}},
				"annotation": map[string]any{"yield": 37.5},
			},
			want: 37.5, wantOK: true,
		},
		{
			name: "maximum scale-weight sample when no annotation",
			shot: Shot{
				"datapoints": map[string]any{"shotWeight": []any{100.0, 360.0, 250.0}},
				"annotation": map[string]any{},
			},
			want: 36.0, wantOK: true,
		},
		{
			name: "weight series used when shotWeight absent",
			shot: Shot{
				"datapoints": map[string]any{"weight": []any{200.0, 330.0}},
				"annotation": map[string]any{},
			},
			want: 33.0, wantOK: true,
		},
		{
			name: "zero annotation ignored, falls back to scale weight",
			shot: Shot{
				"datapoints": map[string]any{"shotWeight": []any{100.0, 400.0}},
				"annotation": map[string]any{"totalWeight": 0.0, "yield": 0.0},
			},
			want: 40.0, wantOK: true,
		},
		{
			name: "negative annotation ignored",
			shot: Shot{
				"datapoints": map[string]any{"shotWeight": []any{100.0, 400.0}},
				"annotation": map[string]any{"totalWeight": -5.0},
			},
			want: 40.0, wantOK: true,
		},
		{
			name: "no usable data",
			shot: Shot{},
			want: 0, wantOK: false,
		},
		{
			name: "nil shot",
			shot: nil,
			want: 0, wantOK: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := shotYield(tc.shot)
			if ok != tc.wantOK || got != tc.want {
				t.Errorf("shotYield = (%v, %v), want (%v, %v)", got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func shotWithDatapoints(duration int64, dose float64) Shot {
	return Shot{
		"duration": duration,
		"datapoints": map[string]any{
			"timeInShot": []any{float64(0), float64(10), float64(50), float64(100), float64(150), float64(200), float64(250), float64(280)},
			"pressure":   []any{float64(0), float64(20), float64(85), float64(90), float64(92), float64(90), float64(88), float64(85)},
			"shotWeight": []any{float64(0), float64(0), float64(20), float64(80), float64(150), float64(230), float64(300), float64(360)},
		},
		"annotation": map[string]any{
			"dose": dose,
		},
	}
}

func TestComputeShotMetrics(t *testing.T) {
	m := ComputeShotMetrics(shotWithDatapoints(280, 18))

	if !m.HasDose || m.DoseG != 18 {
		t.Errorf("DoseG = %v, HasDose = %v, want 18, true", m.DoseG, m.HasDose)
	}
	if !m.HasYield || m.YieldG != 36 {
		t.Errorf("YieldG = %v, HasYield = %v, want 36, true", m.YieldG, m.HasYield)
	}
	if !m.HasRatio || m.Ratio != 2 {
		t.Errorf("Ratio = %v, HasRatio = %v, want 2, true", m.Ratio, m.HasRatio)
	}
	if m.HasEY {
		t.Error("HasEY should be false with no tds annotated")
	}
	if m.DurationSecs != 28 {
		t.Errorf("DurationSecs = %v, want 28", m.DurationSecs)
	}
	if !m.HasPhases || m.PreinfusionSecs != 5 || m.ExtractionSecs != 23 {
		t.Errorf("phases = %v/%v/%v, want 5/23/true", m.PreinfusionSecs, m.ExtractionSecs, m.HasPhases)
	}
	if m.Channeling {
		t.Error("expected no channeling for this smooth curve")
	}

	if got := ComputeShotMetrics(nil); got.HasDose || got.HasYield || got.HasRatio {
		t.Errorf("ComputeShotMetrics(nil) = %+v, want a zero value", got)
	}
}

func TestComputeShotMetrics_ProcessFigures(t *testing.T) {
	shot := shotWithDatapoints(280, 18)
	d := shot["datapoints"].(map[string]any)
	d["pumpFlow"] = []any{float64(0), float64(1), float64(20), float64(30), float64(0), float64(0), float64(0), float64(0)}
	d["temperature"] = []any{float64(920), float64(940), float64(920), float64(940), float64(920), float64(940), float64(920), float64(940)}
	d["targetPressure"] = []any{float64(30), float64(90), float64(90), float64(60), float64(0), float64(0), float64(0), float64(0)}
	d["targetPumpFlow"] = []any{float64(0), float64(0), float64(0), float64(0), float64(0), float64(0), float64(0), float64(0)}
	d["targetTemperature"] = []any{float64(930), float64(930), float64(930), float64(930), float64(930), float64(930), float64(930), float64(930)}

	m := ComputeShotMetrics(shot)
	if !m.HasAvgFlow || m.AvgFlowMlS != 2.5 {
		t.Errorf("AvgFlowMlS = %v (%v), want 2.5 (mean of the samples above 0.2 ml/s)", m.AvgFlowMlS, m.HasAvgFlow)
	}
	if !m.HasTemp || m.AvgTempC != 93 || m.SdTempC != 1 {
		t.Errorf("temp = %v ± %v (%v), want 93 ± 1", m.AvgTempC, m.SdTempC, m.HasTemp)
	}
	if !m.HasTargetPressure || m.TargetPressureBar != 9 {
		t.Errorf("TargetPressureBar = %v (%v), want 9 (the highest target)", m.TargetPressureBar, m.HasTargetPressure)
	}
	if !m.HasTargetFlow || m.TargetFlowMlS != 0 {
		t.Errorf("TargetFlowMlS = %v (%v), want 0 (all-zero target falls back to its last value)", m.TargetFlowMlS, m.HasTargetFlow)
	}
	if !m.HasTargetTemp || m.TargetTempC != 93 {
		t.Errorf("TargetTempC = %v (%v), want 93", m.TargetTempC, m.HasTargetTemp)
	}

	bare := ComputeShotMetrics(Shot{"duration": int64(100), "datapoints": map[string]any{}})
	if bare.HasAvgFlow || bare.HasTemp || bare.HasTargetPressure || bare.HasTargetFlow || bare.HasTargetTemp {
		t.Errorf("a shot without these series has no Process figures, got %+v", bare)
	}
}

func TestComputeShotMetrics_TemperatureDropoutsSkipped(t *testing.T) {
	t.Run("zero samples are not readings", func(t *testing.T) {
		shot := shotWithDatapoints(280, 18)
		d := shot["datapoints"].(map[string]any)
		d["temperature"] = []any{float64(920), float64(0), float64(940), float64(920), float64(0), float64(940), float64(920), float64(940)}

		m := ComputeShotMetrics(shot)
		if !m.HasTemp {
			t.Fatal("HasTemp = false, want true (six valid samples)")
		}
		if math.Abs(m.AvgTempC-93.0) > 1e-9 {
			t.Errorf("AvgTempC = %v, want 93.0 (zeros are not readings)", m.AvgTempC)
		}
		// Three 92s and three 94s give a population stddev of exactly 1.0;
		// counting the two zeros instead would make it ~40.3.
		if math.Abs(m.SdTempC-1.0) > 1e-9 {
			t.Errorf("SdTempC = %v, want 1.0 (the 0 samples must not inflate the spread)", m.SdTempC)
		}
	})

	t.Run("an all-zero series has no temperature", func(t *testing.T) {
		shot := shotWithDatapoints(280, 18)
		shot["datapoints"].(map[string]any)["temperature"] = []any{float64(0), float64(0), float64(0)}
		if got := ComputeShotMetrics(shot); got.HasTemp {
			t.Errorf("HasTemp = true for an all-zero temperature series, want false (%+v)", got)
		}
	})
}

func TestEYBand(t *testing.T) {
	for _, c := range []struct {
		ey   float64
		want string
	}{{18, "great"}, {20, "great"}, {22, "great"}, {16, "ok"}, {17.9, "ok"}, {22.1, "ok"}, {24, "ok"}, {15.9, "bad"}, {24.1, "bad"}} {
		if got := eyBand(c.ey); got != c.want {
			t.Errorf("eyBand(%v) = %q, want %q", c.ey, got, c.want)
		}
	}
}
