package library

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func draftPhase(t *testing.T, draft ProfileDraft, name string) ProfileDraftPhase {
	t.Helper()
	for _, p := range draft.Phases {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("phase %q missing from draft", name)
	return ProfileDraftPhase{}
}

func approx(got, want float64) bool {
	return math.Abs(got-want) < 1e-9
}

func TestProfileDraft_FixedFourPhaseSkeleton(t *testing.T) {
	draft := profileDraftFor(Entity{"name": "Washed Ethiopia"}, "de")
	wantNames := []string{"Preinfusion", "Bloom", "Ramp", "Decline Flow"}
	wantTypes := []string{"FLOW", "PRESSURE", "PRESSURE", "FLOW"}
	if len(draft.Phases) != 4 {
		t.Fatalf("phases = %d, want 4", len(draft.Phases))
	}
	for i, p := range draft.Phases {
		if p.Name != wantNames[i] || p.Type != wantTypes[i] {
			t.Errorf("phase %d = %s/%s, want %s/%s", i, p.Name, p.Type, wantNames[i], wantTypes[i])
		}
	}
}

func TestProfileDraft_DecafGetsTheLongerPreinfusion(t *testing.T) {
	decaf := profileDraftFor(Entity{"name": "Sertao", "decaf": true}, "de")
	if got := draftPhase(t, decaf, "Preinfusion").StopConditions["time"]; got != 10000 {
		t.Errorf("decaf Preinfusion stop time = %v, want 10000", got)
	}
	washed := profileDraftFor(Entity{"name": "Washed Bean", "decaf": false, "process": "Washed"}, "de")
	if got := draftPhase(t, washed, "Preinfusion").StopConditions["time"]; got != 7000 {
		t.Errorf("washed Preinfusion stop time = %v, want 7000", got)
	}
}

func TestProfileDraft_NaturalProcessIsGentle(t *testing.T) {
	natural := profileDraftFor(Entity{"process": "Natural"}, "de")
	if got := draftPhase(t, natural, "Preinfusion").StopConditions["time"]; got != 10000 {
		t.Errorf("natural Preinfusion stop time = %v, want 10000", got)
	}
}

func TestProfileDraft_GentleRampPressureAndTemperature(t *testing.T) {
	decaf := profileDraftFor(Entity{"name": "Sertao", "decaf": true}, "de")
	other := profileDraftFor(Entity{"name": "Standard Washed"}, "de")
	if got := draftPhase(t, decaf, "Ramp").Target.End; got != 7 {
		t.Errorf("decaf Ramp target end = %v, want 7", got)
	}
	if got := draftPhase(t, other, "Ramp").Target.End; got != 9 {
		t.Errorf("non-gentle Ramp target end = %v, want 9", got)
	}
	if r := draftPhase(t, decaf, "Decline Flow").Restriction; r == nil || *r != 7 {
		t.Errorf("decaf Decline Flow restriction = %v, want 7", r)
	}
	if r := draftPhase(t, other, "Decline Flow").Restriction; r == nil || *r != 9 {
		t.Errorf("non-gentle Decline Flow restriction = %v, want 9", r)
	}
	if decaf.WaterTemperature != 92 {
		t.Errorf("decaf water temperature = %v, want 92", decaf.WaterTemperature)
	}
	if other.WaterTemperature != 93 {
		t.Errorf("non-gentle water temperature = %v, want 93", other.WaterTemperature)
	}
}

func TestProfileDraft_DefaultRecipeWithoutRatio(t *testing.T) {
	draft := profileDraftFor(Entity{"name": "No Ratio Bean"}, "de")
	r := draft.Recipe
	if r.CoffeeIn != 18 || r.CoffeeOut != 36 || r.Ratio != 2 {
		t.Fatalf("recipe = %+v, want 18/36/2", r)
	}
}

func TestProfileDraft_RecipeFromBrewRatio(t *testing.T) {
	draft := profileDraftFor(Entity{"name": "Ratio Bean", "brewRatio": "1:2.2"}, "de")
	r := draft.Recipe
	if !approx(r.Ratio, 2.2) || !approx(r.CoffeeIn, 18) || !approx(r.CoffeeOut, 39.6) {
		t.Fatalf("recipe = %+v, want 18/39.6/2.2", r)
	}
}

func TestProfileDraft_UnparseableRatioFallsBack(t *testing.T) {
	draft := profileDraftFor(Entity{"name": "Strong Bean", "brewRatio": "strong"}, "de")
	r := draft.Recipe
	if r.CoffeeIn != 18 || r.CoffeeOut != 36 || r.Ratio != 2 {
		t.Fatalf("recipe = %+v, want 18/36/2", r)
	}
}

func TestProfileDraft_StopWeightFollowsTheRatio(t *testing.T) {
	cases := map[string]struct {
		bean Entity
		want float64
	}{
		"ratio":     {Entity{"brewRatio": "1:2.5"}, 45},
		"no ratio":  {Entity{}, 36},
		"malformed": {Entity{"brewRatio": "strong"}, 36},
		"rounded":   {Entity{"brewRatio": "1:2.35"}, 42.3},
		"limit":     {Entity{"brewRatio": "1:30"}, 540},
		"too high":  {Entity{"brewRatio": "1:200"}, 36},
	}
	for name, c := range cases {
		draft := profileDraftFor(c.bean, "de")
		if got := draft.GlobalStopConditions.Weight; got != c.want || got != draft.Recipe.CoffeeOut {
			t.Errorf("%s: stop weight = %v, want %v", name, draft.GlobalStopConditions.Weight, c.want)
		}
	}
}

func TestProfileDraft_ZeroRatioReadsAsNoRatio(t *testing.T) {
	draft := profileDraftFor(Entity{"name": "Zero Bean", "brewRatio": "1:0"}, "de")
	r := draft.Recipe
	if r.CoffeeIn != 18 || r.CoffeeOut != 36 || r.Ratio != 2 {
		t.Errorf("recipe = %+v, want 18/36/2", r)
	}
	if !approx(draft.GlobalStopConditions.Weight, 36) {
		t.Errorf("stop weight = %v, want 36", draft.GlobalStopConditions.Weight)
	}
}

func TestProfileDraft_DeclineFlowTargetMatchesTheReferenceProfiles(t *testing.T) {
	cases := map[string]struct {
		bean     Entity
		wantEnd  float64
		wantRamp float64
	}{
		"gentle":     {Entity{"name": "Sertao", "decaf": true}, 1.6, 7},
		"non-gentle": {Entity{"name": "Standard Washed"}, 2.5, 9},
	}
	for name, c := range cases {
		draft := profileDraftFor(c.bean, "de")
		decline := draftPhase(t, draft, "Decline Flow")
		ramp := draftPhase(t, draft, "Ramp")
		if decline.Target.Start == nil || *decline.Target.Start != 0 {
			t.Errorf("%s: Decline Flow target start = %v, want present 0", name, decline.Target.Start)
		}
		if !approx(decline.Target.End, c.wantEnd) {
			t.Errorf("%s: Decline Flow target end = %v, want %v", name, decline.Target.End, c.wantEnd)
		}
		if decline.Restriction == nil || !approx(*decline.Restriction, ramp.Target.End) || !approx(*decline.Restriction, c.wantRamp) {
			t.Errorf("%s: Decline Flow restriction = %v, want Ramp peak %v", name, decline.Restriction, c.wantRamp)
		}
		if decline.StopConditions != nil {
			t.Errorf("%s: Decline Flow stopConditions = %v, want nil", name, decline.StopConditions)
		}
	}
}

func TestProfileDraft_BloomIsAPlainTimedStop(t *testing.T) {
	draft := profileDraftFor(Entity{"name": "Washed Bean"}, "de")
	bloom := draftPhase(t, draft, "Bloom")
	if !reflect.DeepEqual(bloom.StopConditions, map[string]float64{"time": 5000}) {
		t.Errorf("Bloom stopConditions = %v, want only time 5000", bloom.StopConditions)
	}
	if bloom.Restriction != nil {
		t.Errorf("Bloom restriction = %v, want nil", bloom.Restriction)
	}
	if bloom.Target.Start == nil || *bloom.Target.Start != 0 {
		t.Errorf("Bloom target start = %v, want present 0", bloom.Target.Start)
	}
}

func TestProfileDraft_RampHasNoRestriction(t *testing.T) {
	cases := map[string]struct {
		bean     Entity
		wantTime float64
	}{
		"gentle":     {Entity{"name": "Sertao", "decaf": true}, 4000},
		"non-gentle": {Entity{"name": "Standard Washed"}, 5000},
	}
	for name, c := range cases {
		ramp := draftPhase(t, profileDraftFor(c.bean, "de"), "Ramp")
		if ramp.Restriction != nil {
			t.Errorf("%s: Ramp restriction = %v, want nil", name, ramp.Restriction)
		}
		if ramp.Target.Time == nil || !approx(*ramp.Target.Time, c.wantTime) {
			t.Errorf("%s: Ramp target time = %v, want %v", name, ramp.Target.Time, c.wantTime)
		}
	}
}

func TestProfileDraft_NameFromTheBean(t *testing.T) {
	if got := profileDraftFor(Entity{"name": "Kenya"}, "de").Name; got != "Kenya (Vorschlag)" {
		t.Errorf("named draft = %q, want Kenya (Vorschlag)", got)
	}
	if got := profileDraftFor(Entity{}, "de").Name; got != "Neues Profil" {
		t.Errorf("unnamed draft = %q, want Neues Profil", got)
	}
}

func TestProfileDraftRoute_ServesTodaysDraft(t *testing.T) {
	h, repo, _ := newTestHandlers(t)
	beans := []Entity{
		{"id": 1.0, "name": "Kenya"},
		{"id": 2.0, "name": "Sertao", "decaf": true, "brewRatio": "1:2.2"},
	}
	if err := repo.SaveLibrary(lib(nil, beans...)); err != nil {
		t.Fatalf("SaveLibrary: %v", err)
	}
	mux := newMux(h)
	recorded := map[string]string{
		"/api/library/bean/1/profile-draft?lang=de": `{"name":"Kenya (Vorschlag)","waterTemperature":93,"recipe":{"coffeeIn":18,"coffeeOut":36,"ratio":2},"phases":[{"name":"Preinfusion","type":"FLOW","target":{"end":2,"curve":"INSTANT"},"restriction":2,"stopConditions":{"time":7000,"pressureAbove":2,"waterPumpedInPhase":50}},{"name":"Bloom","type":"PRESSURE","target":{"start":0,"end":0,"curve":"INSTANT"},"stopConditions":{"time":5000}},{"name":"Ramp","type":"PRESSURE","target":{"start":0,"end":9,"curve":"LINEAR","time":5000},"stopConditions":{"time":5000}},{"name":"Decline Flow","type":"FLOW","target":{"start":0,"end":2.5,"curve":"LINEAR","time":25000},"restriction":9}],"globalStopConditions":{"weight":36}}`,
		"/api/library/bean/2/profile-draft?lang=de": `{"name":"Sertao (Vorschlag)","waterTemperature":92,"recipe":{"coffeeIn":18,"coffeeOut":39.6,"ratio":2.2},"phases":[{"name":"Preinfusion","type":"FLOW","target":{"end":2,"curve":"INSTANT"},"restriction":2,"stopConditions":{"time":10000,"pressureAbove":2,"waterPumpedInPhase":50}},{"name":"Bloom","type":"PRESSURE","target":{"start":0,"end":0,"curve":"INSTANT"},"stopConditions":{"time":5000}},{"name":"Ramp","type":"PRESSURE","target":{"start":0,"end":7,"curve":"LINEAR","time":4000},"stopConditions":{"time":4000}},{"name":"Decline Flow","type":"FLOW","target":{"start":0,"end":1.6,"curve":"LINEAR","time":25000},"restriction":7}],"globalStopConditions":{"weight":39.6}}`,
	}
	for target, wantJSON := range recorded {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, want 200", target, rec.Code)
		}
		var got, want any
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("%s: decoding response %q: %v", target, rec.Body.String(), err)
		}
		if err := json.Unmarshal([]byte(wantJSON), &want); err != nil {
			t.Fatalf("%s: decoding recorded draft: %v", target, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: body = %s\nwant %s", target, rec.Body.String(), wantJSON)
		}
	}
}

func TestProfileDraftRoute_UnknownBeanIsNotFound(t *testing.T) {
	h, repo, _ := newTestHandlers(t)
	if err := repo.SaveLibrary(lib(nil, Entity{"id": 1.0, "name": "Kenya"})); err != nil {
		t.Fatalf("SaveLibrary: %v", err)
	}
	mux := newMux(h)
	for _, target := range []string{"/api/library/bean/99/profile-draft", "/api/library/bean/abc/profile-draft"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404", target, rec.Code)
		}
	}
}

func TestProfileDraft_BrewTemperatureAndLanguage(t *testing.T) {
	got := profileDraftFor(Entity{"name": "Kenya", "decaf": true, "brewTempC": 95.0}, "en")
	if got.WaterTemperature != 95 || got.Name != "Kenya (suggestion)" {
		t.Errorf("draft = %v C %q, want the bean's 95 C and an English name", got.WaterTemperature, got.Name)
	}
	if got := profileDraftFor(Entity{}, "xx").Name; got != "New profile" {
		t.Errorf("unknown language: name = %q, want New profile", got)
	}
}
