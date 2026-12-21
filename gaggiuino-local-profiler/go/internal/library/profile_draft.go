package library

// Bean -> machine-profile draft (#2494, moved from the frontend).
//
// The maintainer's own "Sertao Decaf" profile (score-98 shots, already running
// on their machine) has a structure reused as-is for every bean: adaptive
// preinfusion (stops on time/pressure/volume, whichever comes first), a bloom
// pause, a linear pressure ramp, then a flow-target finish phase (named
// "Decline Flow" for the pressure trend it produces). Only the parameters -
// temperature, target pressure, preinfusion duration, ratio - vary per bean,
// never the four-phase skeleton itself.
//
// Every phase is checked field-by-field against the maintainer's exported
// "Sertão Decaf.json" (gentle/decaf reference) and "Adaptive.json" (non-gentle
// reference) profiles: target.start is 0 on Decline Flow too (the "Decline" in
// the name refers to the shot's PRESSURE trend - once the preceding
// PRESSURE-type Ramp phase hits its peak, this FLOW-type phase takes over and
// lets pressure fall naturally while commanding a modest, rising flow-target
// curve), restriction on Decline Flow is a pressure ceiling matching the Ramp
// phase's own peak pressure, there is no flow-ceiling restriction on Ramp, and
// Bloom is a plain fixed-time stop.
//
// WHY decaf/natural is gentler: decaffeination and natural (dry-processed)
// beans both leave a more porous, uneven puck than a washed bean -
// decaffeination strips cell structure, natural processing leaves more fines
// and unevenly-dried mucilage. A porous/uneven puck channels easily under a
// fast, high-pressure hit, so it gets a longer preinfusion (more time to
// saturate evenly before pressure builds), a lower target ramp pressure, and
// a lower brew temperature (porous pucks extract faster, so a lower temp
// avoids over-extraction).
//
// Moved from the frontend in #2494; the editor renders the draft as served.

import (
	"fmt"
	"math"
	"net/http"
	"strings"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// ProfileDraft is the machine-profile draft built for a bean.
type ProfileDraft struct {
	Name                 string              `json:"name"`
	WaterTemperature     float64             `json:"waterTemperature"`
	Recipe               ProfileDraftRecipe  `json:"recipe"`
	Phases               []ProfileDraftPhase `json:"phases"`
	GlobalStopConditions ProfileDraftStops   `json:"globalStopConditions"`
}

// ProfileDraftRecipe is the draft's dose and 1:N ratio.
type ProfileDraftRecipe struct {
	CoffeeIn  float64 `json:"coffeeIn"`
	CoffeeOut float64 `json:"coffeeOut"`
	Ratio     float64 `json:"ratio"`
}

// ProfileDraftPhase is one phase of a profile draft in the machine profile's
// phase shape. A nil pointer is an absent key, a pointer to 0 a present 0:
// the profile the editor sends is machine-facing, so key presence matters.
type ProfileDraftPhase struct {
	Name           string             `json:"name"`
	Type           string             `json:"type"`
	Target         ProfileDraftTarget `json:"target"`
	Restriction    *float64           `json:"restriction,omitempty"`
	StopConditions map[string]float64 `json:"stopConditions,omitempty"`
}

// ProfileDraftTarget is a phase's target curve. Start and Time are pointers
// so an absent key stays absent and a present 0 stays present.
type ProfileDraftTarget struct {
	Start *float64 `json:"start,omitempty"`
	End   float64  `json:"end"`
	Curve string   `json:"curve"`
	Time  *float64 `json:"time,omitempty"`
}

// ProfileDraftStops is the profile's global stop conditions.
type ProfileDraftStops struct {
	Weight float64 `json:"weight"`
}

func numPtr(v float64) *float64 {
	return &v
}

// profileDraftNames are a draft's name per UI language: for a bean without a
// name, and the pattern for one with a name.
var profileDraftNames = map[string][2]string{
	"de": {"Neues Profil", "%s (Vorschlag)"},
	"en": {"New profile", "%s (suggestion)"},
	"it": {"Nuovo profilo", "%s (suggerimento)"},
	"fr": {"Nouveau profil", "%s (suggestion)"},
	"es": {"Nuevo perfil", "%s (sugerencia)"},
	"nl": {"Nieuw profiel", "%s (voorstel)"},
	"pt": {"Novo perfil", "%s (sugestão)"},
}

// profileDraftFor builds the profile draft for a library bean, named in lang
// (English for an unknown one).
func profileDraftFor(bean Entity, lang string) ProfileDraft {
	gentle := boolOf(bean["decaf"]) || strings.ToLower(strOf(bean["process"])) == "natural"

	ratio, ok := shots.BrewRatio(strOf(bean["brewRatio"]))
	coffeeIn := 18.0
	coffeeOut := 36.0
	if ok {
		coffeeOut = math.Round(coffeeIn*ratio*10) / 10
	} else {
		ratio = 2
	}

	rampPressure := 9.0
	waterTemperature := 93.0
	preinfusionTime := 7000.0
	rampTime := 5000.0
	declineEnd := 2.5
	if gentle {
		rampPressure = 7
		waterTemperature = 92
		preinfusionTime = 10000
		rampTime = 4000
		declineEnd = 1.6
	}

	// The roaster's own temperature wins over the general rule.
	if t, ok := scoreBeanFloat(bean["brewTempC"]); ok && t > 0 {
		waterTemperature = t
	}

	names, ok := profileDraftNames[lang]
	if !ok {
		names = profileDraftNames["en"]
	}
	name := names[0]
	if n := strOf(bean["name"]); n != "" {
		name = fmt.Sprintf(names[1], n)
	}

	return ProfileDraft{
		Name:             name,
		WaterTemperature: waterTemperature,
		Recipe: ProfileDraftRecipe{
			CoffeeIn:  coffeeIn,
			CoffeeOut: coffeeOut,
			Ratio:     ratio,
		},
		Phases: []ProfileDraftPhase{
			{
				Name: "Preinfusion",
				Type: "FLOW",
				Target: ProfileDraftTarget{
					End:   2,
					Curve: "INSTANT",
				},
				Restriction: numPtr(2),
				StopConditions: map[string]float64{
					"time":               preinfusionTime,
					"pressureAbove":      2,
					"waterPumpedInPhase": 50,
				},
			},
			{
				// Plain fixed-time bloom, no pressure-based early stop.
				Name: "Bloom",
				Type: "PRESSURE",
				Target: ProfileDraftTarget{
					Start: numPtr(0),
					End:   0,
					Curve: "INSTANT",
				},
				StopConditions: map[string]float64{
					"time": 5000,
				},
			},
			{
				// Ramp duration is 4s gentle and 5s non-gentle; no flow-ceiling
				// restriction on this phase.
				Name: "Ramp",
				Type: "PRESSURE",
				Target: ProfileDraftTarget{
					Start: numPtr(0),
					End:   rampPressure,
					Curve: "LINEAR",
					Time:  numPtr(rampTime),
				},
				StopConditions: map[string]float64{
					"time": rampTime,
				},
			},
			{
				// target.start stays 0 as in both real profiles; restriction is
				// a pressure ceiling matching the Ramp peak, so no pressure step.
				Name: "Decline Flow",
				Type: "FLOW",
				Target: ProfileDraftTarget{
					Start: numPtr(0),
					End:   declineEnd,
					Curve: "LINEAR",
					Time:  numPtr(25000),
				},
				Restriction: numPtr(rampPressure),
			},
		},
		GlobalStopConditions: ProfileDraftStops{
			Weight: coffeeIn * ratio,
		},
	}
}

// getProfileDraft serves GET /api/library/bean/{id}/profile-draft (#2494):
// the profile editor's draft for a library bean. Read-only; nothing is stored.
func (h *Handlers) getProfileDraft(w http.ResponseWriter, r *http.Request) {
	id, noMatch := parseIDParam(r.PathValue("id"))
	if noMatch {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	lib, err := h.repo.GetLibrary()
	if err != nil {
		internalError(w, err)
		return
	}
	bean := findBean(lib.Beans, beanQuery{id: id, hasID: true})
	if bean == nil {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	writeJSON(w, http.StatusOK, profileDraftFor(bean, r.URL.Query().Get("lang")))
}
