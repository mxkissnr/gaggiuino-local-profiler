package shots

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Ported from the frontend's profile-dialin-convergence tests (#2482).

// testDialinProfile is a Gaggiuino profile in wire units (times in ms).
func testDialinProfile() map[string]any {
	return map[string]any{
		"name":             "Test",
		"waterTemperature": 93.0,
		"recipe":           map[string]any{"coffeeIn": 18.0, "coffeeOut": 36.0, "ratio": 2.0},
		"phases": []any{
			map[string]any{"name": "Preinfusion", "type": "FLOW", "target": map[string]any{"end": 2.0}, "stopConditions": map[string]any{"time": 8000.0, "pressureAbove": 2.0}},
			map[string]any{"name": "Ramp", "type": "PRESSURE", "target": map[string]any{"start": 2.0, "end": 9.0, "time": 4000.0}},
			map[string]any{"name": "Decline Flow", "type": "FLOW", "target": map[string]any{"start": 2.5, "end": 1.5, "time": 20000.0}, "restriction": 3.0},
		},
	}
}

func dialinPhase(p map[string]any, i int) map[string]any {
	return p["phases"].([]any)[i].(map[string]any)
}

func TestProfileDialinRoute(t *testing.T) {
	h, _, sqlDB := newTestHandlers(t)
	dur := int64(280)
	full := fullScoreShot(280)
	insertShot(t, sqlDB, 1, 1_700_000_000, &dur, "P", map[string]any{"datapoints": full["datapoints"]}, map[string]any{"dose": 18.0})
	post := func(body map[string]any) (int, ProfileDialinAnswer) {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, "/api/dialin/profile-next", bytes.NewReader(raw))
		rec := httptest.NewRecorder()
		newMux(h).ServeHTTP(rec, req)
		var out ProfileDialinAnswer
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	code, a := post(map[string]any{"profile": testDialinProfile(), "rounds": []any{}, "shotId": 1, "symptoms": []string{"sour", "watery"}})
	if code != http.StatusOK || a.Suggestion.Type != "adjust" || a.AppliedAdjustment == nil || a.AppliedAdjustment.Delta != 1500 ||
		dialinPhase(a.NextProfile, 0)["stopConditions"].(map[string]any)["time"] != 9500.0 || a.Converged {
		t.Fatalf("sour round: %d %+v", code, a)
	}
	code, a = post(map[string]any{"profile": testDialinProfile(), "shotId": 1, "symptoms": []string{"sour"}, "override": 12000})
	if code != http.StatusOK || a.Suggestion.NewValue == nil || *a.Suggestion.NewValue != 12000 || a.AppliedAdjustment.Delta != 4000 ||
		dialinPhase(a.NextProfile, 0)["stopConditions"].(map[string]any)["time"] != 12000.0 {
		t.Fatalf("override: %d %+v", code, a)
	}
	code, a = post(map[string]any{"profile": testDialinProfile(), "shotId": 1, "symptoms": []string{"balanced"},
		"rounds": []any{map[string]any{"shotId": 1, "symptom": "balanced", "appliedAdjustment": nil}}})
	if code != http.StatusOK || a.Suggestion.Type != "hold" || a.AppliedAdjustment != nil || !a.Converged ||
		a.ConvergenceReason != "profile_dialin_converged_balanced" || a.NextProfile["waterTemperature"] != 93.0 {
		t.Fatalf("balanced twice: %d %+v", code, a)
	}
	for name, body := range map[string]map[string]any{
		"override above max": {"profile": testDialinProfile(), "shotId": 1, "symptoms": []string{"sour"}, "override": 20000},
		"override on hold":   {"profile": testDialinProfile(), "shotId": 1, "symptoms": []string{"balanced"}, "override": 5},
		"unknown symptom":    {"profile": testDialinProfile(), "shotId": 1, "symptoms": []string{"salty"}},
		"no symptom":         {"profile": testDialinProfile(), "shotId": 1, "symptoms": []string{}},
		"shot id 0":          {"profile": testDialinProfile(), "shotId": 0, "symptoms": []string{"sour"}},
		"round shot id 0":    {"profile": testDialinProfile(), "shotId": 1, "symptoms": []string{"sour"}, "rounds": []any{map[string]any{"shotId": 0}}},
		"no profile":         {"shotId": 1, "symptoms": []string{"sour"}},
	} {
		if code, _ := post(body); code != http.StatusBadRequest {
			t.Fatalf("%s: %d", name, code)
		}
	}
}

func TestProfileDialinSourLengthensPreinfusion(t *testing.T) {
	s := SuggestProfileAdjustment([]string{"sour"}, testDialinProfile(), nil)
	if s.Type != "adjust" || s.PhaseIndex == nil || *s.PhaseIndex != 0 || *s.Field != "stopConditions.time" ||
		*s.OldValue != 8000 || *s.NewValue != 9500 || s.Delta != 1500 || *s.Min != 3000 || *s.Max != 15000 ||
		*s.PhaseName != "Preinfusion" || s.Unit != "ms" || s.Reason != "profile_dialin_reason_sour_preinf_time" {
		t.Fatalf("sour: %+v", s)
	}
}

func TestProfileDialinBalancedHolds(t *testing.T) {
	s := SuggestProfileAdjustment([]string{"balanced"}, testDialinProfile(), nil)
	if s.Type != "hold" || s.Field != nil || s.Delta != 0 || s.Reason != "profile_dialin_reason_balanced" {
		t.Fatalf("balanced: %+v", s)
	}
}

func TestProfileDialinConvergence(t *testing.T) {
	score := func(v int) *int { return &v }
	cases := []struct {
		rounds    []ProfileDialinRound
		converged bool
		reason    string
	}{
		{[]ProfileDialinRound{{Symptom: "balanced"}}, false, ""},
		{[]ProfileDialinRound{{Symptom: "sour"}, {Symptom: "balanced"}, {Symptom: "balanced"}}, true, "profile_dialin_converged_balanced"},
		{[]ProfileDialinRound{{Symptom: "sour", Score: score(80)}, {Symptom: "bitter", Score: score(85)}}, true, "profile_dialin_converged_score"},
		{[]ProfileDialinRound{{Symptom: "sour", Score: score(79)}, {Symptom: "bitter", Score: score(85)}}, false, ""},
		{[]ProfileDialinRound{{Symptom: "sour"}, {Symptom: "bitter"}, {Symptom: "sour"}, {Symptom: "bitter"}, {Symptom: "sour"}, {Symptom: "bitter"}}, true, "profile_dialin_safety_valve"},
	}
	for i, c := range cases {
		if got, reason := profileDialinConverged(c.rounds); got != c.converged || reason != c.reason {
			t.Fatalf("case %d: %v %q", i, got, reason)
		}
	}
}

func TestProfileDialinPicksWorstSymptom(t *testing.T) {
	cases := map[string][]string{"channeling": {"watery", "channeling", "balanced"}, "sour": {"sour", "bitter"}, "watery": {"balanced", "watery"}}
	for want, picks := range cases {
		if s := SuggestProfileAdjustment(picks, testDialinProfile(), nil); s.Symptom != want || s.Type != "adjust" {
			t.Fatalf("%v: %+v", picks, s)
		}
	}
}

func TestProfileDialinWateryLowersRatio(t *testing.T) {
	s := SuggestProfileAdjustment([]string{"watery"}, testDialinProfile(), nil)
	if s.Type != "adjust" || s.PhaseIndex != nil || s.PhaseName != nil || *s.Field != "recipe.ratio" || *s.NewValue != 1.8 ||
		s.Reason != "profile_dialin_reason_watery_ratio" {
		t.Fatalf("watery: %+v", s)
	}
}

func TestProfileDialinFallsThroughToNextField(t *testing.T) {
	p := testDialinProfile()
	dialinPhase(p, 0)["stopConditions"].(map[string]any)["time"] = 15000.0
	s := SuggestProfileAdjustment([]string{"sour"}, p, nil)
	if s.Type != "adjust" || *s.PhaseIndex != 1 || *s.Field != "target.end" || *s.NewValue != 9.5 || s.Delta != 0.5 ||
		s.Reason != "profile_dialin_reason_sour_ramp_pressure" {
		t.Fatalf("maxed preinfusion must fall through to the ramp: %+v", s)
	}
}

func TestProfileDialinAtLimit(t *testing.T) {
	p := testDialinProfile()
	dialinPhase(p, 0)["stopConditions"].(map[string]any)["time"] = 15000.0
	dialinPhase(p, 1)["target"].(map[string]any)["end"] = 9.5
	s := SuggestProfileAdjustment([]string{"sour"}, p, nil)
	if s.Type != "at-limit" || s.Delta != 0 || *s.Field != "stopConditions.time" || *s.NewValue != 15000 || s.Reason != "profile_dialin_reason_at_limit" {
		t.Fatalf("at limit: %+v", s)
	}
}

func TestProfileDialinInsufficientData(t *testing.T) {
	for _, p := range []map[string]any{{}, {"phases": []any{}}, {"name": "GaggiMate", "temperature": 93.0}} {
		s := SuggestProfileAdjustment([]string{"bitter"}, p, nil)
		if s.Type != "insufficient-data" || s.Field != nil || s.Reason != "profile_dialin_no_rounds" {
			t.Fatalf("%v: %+v", p, s)
		}
	}
}

func TestProfileDialinHalvesStepOnReversal(t *testing.T) {
	p := testDialinProfile()
	p["waterTemperature"] = 85.0
	one := 1
	history := []ProfileDialinRound{{Symptom: "sour", AppliedAdjustment: &ProfileDialinAdjustment{PhaseIndex: &one, Field: "target.end", Delta: 0.75}}}
	s := SuggestProfileAdjustment([]string{"bitter"}, p, history)
	if *s.Field != "target.end" || *s.NewValue != 8.6 || s.Delta != -0.4 {
		t.Fatalf("a flip must halve 0.75 and round to 0.1: %+v", s)
	}
}

func TestProfileDialinKeepsStepSameDirection(t *testing.T) {
	zero := 0
	history := []ProfileDialinRound{{Symptom: "sour", AppliedAdjustment: &ProfileDialinAdjustment{PhaseIndex: &zero, Field: "stopConditions.time", Delta: 1000}}}
	s := SuggestProfileAdjustment([]string{"sour"}, testDialinProfile(), history)
	if *s.NewValue != 9000 || s.Delta != 1000 {
		t.Fatalf("same direction keeps the step: %+v", s)
	}
}

func TestProfileDialinRoundsToCleanTenth(t *testing.T) {
	p := testDialinProfile()
	dialinPhase(p, 0)["stopConditions"].(map[string]any)["time"] = 15000.0
	dialinPhase(p, 1)["target"].(map[string]any)["end"] = 9.1
	one := 1
	history := []ProfileDialinRound{{Symptom: "sour", AppliedAdjustment: &ProfileDialinAdjustment{PhaseIndex: &one, Field: "target.end", Delta: 0.1}}}
	s := SuggestProfileAdjustment([]string{"sour"}, p, history)
	if *s.NewValue != 9.2 || s.Delta != 0.1 {
		t.Fatalf("9.1 + 0.1 must be exactly 9.2: %+v", s)
	}
}

func TestProfileDialinPhaseFallbacks(t *testing.T) {
	phases := []any{
		map[string]any{"type": "FLOW", "target": map[string]any{"end": 2.0}},
		map[string]any{"type": "PRESSURE", "target": map[string]any{"start": 2.0, "end": 9.0}},
		map[string]any{"type": "FLOW", "target": map[string]any{"start": 9.0, "end": 6.0}},
		map[string]any{"type": "FLOW", "target": map[string]any{"end": 6.0}},
	}
	for kind, want := range map[string]int{"preinfusion": 0, "ramp": 1, "decline": 2} {
		if i, ok := locateProfileDialinPhase(phases, kind); !ok || i != want {
			t.Fatalf("%s: %d %v", kind, i, ok)
		}
	}
	named := []any{map[string]any{"name": "Soak"}, map[string]any{"name": "Taper"}, map[string]any{"name": "End"}}
	if i, _ := locateProfileDialinPhase(named, "decline"); i != 1 {
		t.Fatalf("a Taper phase is the decline: %d", i)
	}
	if _, ok := locateProfileDialinPhase([]any{map[string]any{"type": "FLOW"}}, "ramp"); ok {
		t.Fatal("a single flat phase has no ramp")
	}
}

func TestProfileDialinNeverMovesAgainstDirection(t *testing.T) {
	// #2537: a value already past the limit its taste pushes towards is not
	// pulled back into the range; the next candidate or "at-limit" wins.
	flat := func(target map[string]any, temp float64) map[string]any {
		return map[string]any{
			"name":             "Test",
			"waterTemperature": temp,
			"recipe":           map[string]any{"coffeeIn": 18.0, "coffeeOut": 36.0, "ratio": 2.0},
			"phases": []any{
				map[string]any{"name": "Pour", "type": "FLOW", "target": target},
			},
		}
	}
	cases := []struct {
		name      string
		symptom   string
		profile   map[string]any
		wantType  string
		wantField string
		wantNew   float64
		wantDelta float64
	}{
		{
			name:    "bitter below the temperature range takes the ramp",
			symptom: "bitter",
			profile: func() map[string]any {
				p := testDialinProfile()
				p["waterTemperature"] = 84.0
				return p
			}(),
			wantType:  "adjust",
			wantField: "target.end",
			wantNew:   8.3,
			wantDelta: -0.7,
		},
		{
			name:      "bitter below the temperature range with nothing else to move",
			symptom:   "bitter",
			profile:   flat(map[string]any{"end": 6.0}, 84.0),
			wantType:  "at-limit",
			wantField: "waterTemperature",
			wantNew:   84,
			wantDelta: 0,
		},
		{
			name:      "bitter at the temperature floor leaves a short decline alone",
			symptom:   "bitter",
			profile:   flat(map[string]any{"end": 3.0, "time": 8000.0}, 85.0),
			wantType:  "at-limit",
			wantField: "waterTemperature",
			wantNew:   85,
			wantDelta: 0,
		},
		{
			name:    "sour above the pre-infusion limit with no ramp phase",
			symptom: "sour",
			profile: func() map[string]any {
				p := flat(map[string]any{"end": 2.0}, 93.0)
				dialinPhase(p, 0)["name"] = "Preinfusion"
				dialinPhase(p, 0)["stopConditions"] = map[string]any{"time": 20000.0}
				return p
			}(),
			wantType:  "at-limit",
			wantField: "stopConditions.time",
			wantNew:   20000,
			wantDelta: 0,
		},
		{
			name: "watery below the ratio floor with no decline phase",
			profile: func() map[string]any {
				p := flat(map[string]any{"end": 2.0}, 93.0)
				delete(p, "phases")
				p["recipe"].(map[string]any)["ratio"] = 1.4
				return p
			}(),
			symptom:   "watery",
			wantType:  "at-limit",
			wantField: "recipe.ratio",
			wantNew:   1.4,
			wantDelta: 0,
		},
		{
			name:    "bitter above the temperature range still moves to the limit",
			symptom: "bitter",
			profile: func() map[string]any {
				p := testDialinProfile()
				p["waterTemperature"] = 100.0
				return p
			}(),
			wantType:  "adjust",
			wantField: "waterTemperature",
			wantNew:   96,
			wantDelta: -4,
		},
	}
	for _, c := range cases {
		s := SuggestProfileAdjustment([]string{c.symptom}, c.profile, nil)
		if s.Type != c.wantType || s.Field == nil || *s.Field != c.wantField ||
			s.NewValue == nil || *s.NewValue != c.wantNew || s.Delta != c.wantDelta {
			t.Fatalf("%s: %+v", c.name, s)
		}
	}
}

func TestProfileDialinApplyAdjustment(t *testing.T) {
	p := testDialinProfile()
	field, v := "recipe.ratio", 1.8
	applyProfileDialinAdjustment(p, ProfileDialinSuggestion{Field: &field, NewValue: &v})
	two, phaseField, w := 2, "restriction", 3.5
	applyProfileDialinAdjustment(p, ProfileDialinSuggestion{PhaseIndex: &two, Field: &phaseField, NewValue: &w})
	nine := 9
	applyProfileDialinAdjustment(p, ProfileDialinSuggestion{PhaseIndex: &nine, Field: &phaseField, NewValue: &w})
	if p["recipe"].(map[string]any)["ratio"] != 1.8 || dialinPhase(p, 2)["restriction"] != 3.5 || len(p["phases"].([]any)) != 3 {
		t.Fatalf("apply: %v", p)
	}
}

func TestProfileDialinRouteUsesServerScores(t *testing.T) {
	h, _, sqlDB := newTestHandlers(t)
	dur := int64(280)
	full := fullScoreShot(280)
	insertShot(t, sqlDB, 1, 1_700_000_000, &dur, "P", map[string]any{"datapoints": full["datapoints"]}, map[string]any{"dose": 18.0})
	insertShot(t, sqlDB, 2, 1_700_000_100, &dur, "P", map[string]any{"datapoints": full["datapoints"]}, map[string]any{"dose": 18.0})
	s1 := h.service.ComputeScoreDetail(mustShot(t, h, 1)).Score
	if s1 == nil || *s1 < profileDialinHighScore {
		t.Fatalf("fixture shot must score 80 or more: %v", s1)
	}
	raw, _ := json.Marshal(map[string]any{"profile": testDialinProfile(), "shotId": 2, "symptoms": []string{"sour"},
		"rounds": []any{map[string]any{"shotId": 1, "symptom": "bitter", "score": 0}}})
	req := httptest.NewRequest(http.MethodPost, "/api/dialin/profile-next", bytes.NewReader(raw))
	rec := httptest.NewRecorder()
	newMux(h).ServeHTTP(rec, req)
	var out ProfileDialinAnswer
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if rec.Code != http.StatusOK || !out.Converged || out.ConvergenceReason != "profile_dialin_converged_score" {
		t.Fatalf("two high server scores must converge: %d %+v", rec.Code, out)
	}
}

// The machine stops on the weight; a lower ratio alone would change nothing.
func TestProfileDialinRatioMovesTheYield(t *testing.T) {
	p := testDialinProfile()
	p["globalStopConditions"] = map[string]any{"weight": 35.0, "time": 0.0}
	dialinPhase(p, 2)["stopConditions"] = map[string]any{"weight": 36.0}
	applyProfileDialinAdjustment(p, SuggestProfileAdjustment([]string{"watery"}, p, nil))
	recipe := p["recipe"].(map[string]any)
	global := p["globalStopConditions"].(map[string]any)["weight"]
	last := dialinPhase(p, 2)["stopConditions"].(map[string]any)["weight"]
	if recipe["ratio"] != 1.8 || recipe["coffeeOut"] != 32.4 || global != 31.5 || last != 32.4 {
		t.Fatalf("recipe %v, global stop %v, last phase stop %v", recipe, global, last)
	}
}
