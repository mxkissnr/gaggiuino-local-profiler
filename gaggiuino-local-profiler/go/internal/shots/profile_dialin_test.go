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
