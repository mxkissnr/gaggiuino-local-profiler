package machines

import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/jsnum"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines/proto"
)

// This file defines the machine-profile-input schemas as plain Go structs
// with pointer fields for every optional field — nil means "omitted",
// matching a request body that simply left the key out — plus
// ToWireProfile(): unlike proto.ProfileDto's own decode-path pointer
// semantics (nil = absent from the wire, see messages.go), ToWireProfile()
// unconditionally builds a Target/StopConditions object for every phase —
// defaulting every unset field to zero. Only GlobalStopConditions/Recipe
// stay conditional.

// TransitionInput is a phase's transition target.
type TransitionInput struct {
	Start  *float64               `json:"start"`
	End    *float64               `json:"end"`
	Curve  *proto.TransitionCurve `json:"curve"`
	Time   *float64               `json:"time"`
	Volume *float64               `json:"volume"`
}

// PhaseStopConditionsInput holds a phase's stop conditions.
type PhaseStopConditionsInput struct {
	Time               *float64 `json:"time"`
	PressureAbove      *float64 `json:"pressureAbove"`
	PressureBelow      *float64 `json:"pressureBelow"`
	FlowAbove          *float64 `json:"flowAbove"`
	FlowBelow          *float64 `json:"flowBelow"`
	Weight             *float64 `json:"weight"`
	WaterPumpedInPhase *float64 `json:"waterPumpedInPhase"`
}

// PhaseInput is one phase of a profile. Type has no pointer/omitempty —
// it's required — but a JSON body that omits it entirely decodes to the Go
// zero value (proto.PhaseFlow) rather than a validation error.
type PhaseInput struct {
	Name             *string                   `json:"name"`
	Type             proto.PhaseType           `json:"type"`
	Target           *TransitionInput          `json:"target"`
	Restriction      *float64                  `json:"restriction"`
	StopConditions   *PhaseStopConditionsInput `json:"stopConditions"`
	WaterTemperature *float64                  `json:"waterTemperature"`
	Skip             *bool                     `json:"skip"`
}

// GlobalStopConditionsInput holds a profile's global stop conditions.
// Firmware 12fe499 spells the flow switch correctly over REST; older firmware
// and stored profiles carry the switchToManuaFlowCtrl typo (#2594).
type GlobalStopConditionsInput struct {
	Time                       *float64 `json:"time"`
	Weight                     *float64 `json:"weight"`
	WaterPumped                *float64 `json:"waterPumped"`
	SwitchToManualPressureCtrl *bool    `json:"switchToManualPressureCtrl"`
	SwitchToManualFlowCtrl     *bool    `json:"switchToManualFlowCtrl"`
	SwitchToManuaFlowCtrl      *bool    `json:"switchToManuaFlowCtrl"`
}

// BrewRecipeInput holds a profile's brew recipe.
type BrewRecipeInput struct {
	CoffeeIn  *float64 `json:"coffeeIn"`
	CoffeeOut *float64 `json:"coffeeOut"`
	Ratio     *float64 `json:"ratio"`
}

// ProfileInput is the request body shape for
// POST/PUT /api/machine/profile[/{id}]. MachineID is read directly off the
// decoded body by handlers.go, not part of the wire conversion.
//
// RawBody is set by handlers_profiles.go from the original request bytes —
// not decoded from JSON — so GaggiMate's CreateProfile/UpdateProfile can
// pass the profile through unmodified (GaggiMate has its own JSON shape,
// unrelated to Gaggiuino's Phases/GlobalStopConditions structure).
type ProfileInput struct {
	ID                   *int64                     `json:"id"`
	Name                 string                     `json:"name"`
	Phases               []PhaseInput               `json:"phases"`
	GlobalStopConditions *GlobalStopConditionsInput `json:"globalStopConditions"`
	WaterTemperature     *float64                   `json:"waterTemperature"`
	Recipe               *BrewRecipeInput           `json:"recipe"`
	MachineID            *int64                     `json:"machineId"`
	RawBody              json.RawMessage            `json:"-"`
}

const maxProfileNameLen = 200
const maxPhaseNameLen = 100

// Validate applies the structural checks: 1-200 chars for name, at least
// one phase, and at most 100 chars for each phase name, and refuses numbers
// outside the profile editor's fields (#2565): a negative time would wrap to
// about 49 days in the unsigned wire field.
func (p ProfileInput) Validate() error {
	if len(p.Name) < 1 || len(p.Name) > maxProfileNameLen {
		return fmt.Errorf("name must be 1-%d characters", maxProfileNameLen)
	}
	if len(p.Phases) < 1 {
		return fmt.Errorf("phases must have at least 1 entry")
	}
	for i, ph := range p.Phases {
		if ph.Name != nil && len(*ph.Name) > maxPhaseNameLen {
			return fmt.Errorf("phases[%d].name must be at most %d characters", i, maxPhaseNameLen)
		}
		if err := checkRanges(fmt.Sprintf("phases[%d].", i), ph.ranges()); err != nil {
			return err
		}
	}
	return checkRanges("", p.ranges())
}

// Upper bounds of the profile editor's fields; the lower bound is always 0.
const (
	maxProfileTempC  = 150
	maxProfileTimeMs = 600_000
	maxProfileRate   = 20 // bar or ml/s
	maxProfileAmount = 2000
	maxGaggiMateSecs = 3600
)

type profileRange struct {
	name  string
	value *float64
	max   float64
}

func checkRanges(prefix string, ranges []profileRange) error {
	for _, r := range ranges {
		if r.value != nil && !(*r.value >= 0 && *r.value <= r.max) {
			return fmt.Errorf("%s%s must be between 0 and %g", prefix, r.name, r.max)
		}
	}
	return nil
}

func (ph PhaseInput) ranges() []profileRange {
	out := []profileRange{
		{"waterTemperature", ph.WaterTemperature, maxProfileTempC},
		{"restriction", ph.Restriction, maxProfileRate},
	}
	if t := ph.Target; t != nil {
		out = append(out,
			profileRange{"target.start", t.Start, maxProfileRate}, profileRange{"target.end", t.End, maxProfileRate},
			profileRange{"target.time", t.Time, maxProfileTimeMs}, profileRange{"target.volume", t.Volume, maxProfileAmount})
	}
	if c := ph.StopConditions; c != nil {
		out = append(out,
			profileRange{"stopConditions.time", c.Time, maxProfileTimeMs},
			profileRange{"stopConditions.pressureAbove", c.PressureAbove, maxProfileRate},
			profileRange{"stopConditions.pressureBelow", c.PressureBelow, maxProfileRate},
			profileRange{"stopConditions.flowAbove", c.FlowAbove, maxProfileRate},
			profileRange{"stopConditions.flowBelow", c.FlowBelow, maxProfileRate},
			profileRange{"stopConditions.weight", c.Weight, maxProfileAmount},
			profileRange{"stopConditions.waterPumpedInPhase", c.WaterPumpedInPhase, maxProfileAmount})
	}
	return out
}

func (p ProfileInput) ranges() []profileRange {
	out := []profileRange{{"waterTemperature", p.WaterTemperature, maxProfileTempC}}
	if g := p.GlobalStopConditions; g != nil {
		out = append(out, profileRange{"globalStopConditions.time", g.Time, maxProfileTimeMs},
			profileRange{"globalStopConditions.weight", g.Weight, maxProfileAmount},
			profileRange{"globalStopConditions.waterPumped", g.WaterPumped, maxProfileAmount})
	}
	return out
}

// validateGaggiMateProfileBody checks the minimum structural requirements for a
// GaggiMate profile JSON before it is forwarded to the device. GaggiMate uses
// "label" (not "name") and "phases" (same as Gaggiuino's phases field). Of the
// numbers only temperatures and durations are checked; the machine may send
// them as strings, so they are read leniently.
func validateGaggiMateProfileBody(raw json.RawMessage) error {
	var p struct {
		Label       string `json:"label"`
		Temperature any    `json:"temperature"`
		Phases      []any  `json:"phases"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}
	if len(p.Label) < 1 || len(p.Label) > maxProfileNameLen {
		return fmt.Errorf("label must be 1-%d characters", maxProfileNameLen)
	}
	if len(p.Phases) < 1 {
		return fmt.Errorf("phases must have at least 1 entry")
	}
	number := func(v any) *float64 {
		if f, ok := jsnum.ParseFloat(v); ok {
			return &f
		}
		return nil
	}
	for i, ph := range p.Phases {
		m, _ := ph.(map[string]any)
		if err := checkRanges(fmt.Sprintf("phases[%d].", i), []profileRange{
			{"temperature", number(m["temperature"]), maxProfileTempC},
			{"duration", number(m["duration"]), maxGaggiMateSecs},
		}); err != nil {
			return err
		}
	}
	return checkRanges("", []profileRange{{"temperature", number(p.Temperature), maxProfileTempC}})
}

// InjectIDIfAbsent injects {"id":<pathID>} into a GaggiMate profile JSON body
// when the body carries no "id" key. A body that already has an id (even null)
// is returned unchanged — the client's explicit value wins.
func InjectIDIfAbsent(raw json.RawMessage, pathID string) json.RawMessage {
	if pathID == "" {
		return raw
	}
	var check map[string]json.RawMessage
	if err := json.Unmarshal(raw, &check); err != nil {
		return raw
	}
	if _, ok := check["id"]; ok {
		return raw
	}
	idJSON, err := json.Marshal(pathID)
	if err != nil {
		return raw
	}
	check["id"] = idJSON
	out, err := json.Marshal(check)
	if err != nil {
		return raw
	}
	return out
}

func floatOr(p *float64, def float64) float64 {
	if p == nil {
		return def
	}
	return *p
}

func boolOr(p *bool, def bool) bool {
	if p == nil {
		return def
	}
	return *p
}

// toWirePhase maps one phase to its wire form.
func (ph PhaseInput) toWirePhase() proto.PhaseDto {
	name := ""
	if ph.Name != nil {
		name = *ph.Name
	}

	target := &proto.TransitionDto{}
	if ph.Target != nil {
		target.Start = floatOr(ph.Target.Start, 0)
		target.End = floatOr(ph.Target.End, 0)
		if ph.Target.Curve != nil {
			target.Curve = *ph.Target.Curve
		}
		target.Time = uint32(floatOr(ph.Target.Time, 0))
		target.Volume = floatOr(ph.Target.Volume, 0)
	}

	stop := &proto.PhaseStopConditionsDto{}
	if ph.StopConditions != nil {
		sc := ph.StopConditions
		stop.Time = uint32(floatOr(sc.Time, 0))
		stop.PressureAbove = floatOr(sc.PressureAbove, 0)
		stop.PressureBelow = floatOr(sc.PressureBelow, 0)
		stop.FlowAbove = floatOr(sc.FlowAbove, 0)
		stop.FlowBelow = floatOr(sc.FlowBelow, 0)
		stop.Weight = floatOr(sc.Weight, 0)
		stop.WaterPumpedInPhase = floatOr(sc.WaterPumpedInPhase, 0)
	}

	return proto.PhaseDto{
		Type:             ph.Type,
		Target:           target,
		Restriction:      floatOr(ph.Restriction, 0),
		StopConditions:   stop,
		WaterTemperature: floatOr(ph.WaterTemperature, 0),
		Name:             name,
		Skip:             boolOr(ph.Skip, false),
	}
}

// ToWireProfile converts a ProfileInput to the device wire profile.
func (p ProfileInput) ToWireProfile() *proto.ProfileDto {
	var id uint32
	// Bounds-check before the narrowing cast — p.ID is an int64 (JSON body
	// field or the {id} path wildcard, both parsed at up to 64 bits) and an
	// out-of-range value must not silently truncate onto an unrelated
	// device-side profile id.
	if p.ID != nil && *p.ID >= 0 && *p.ID <= math.MaxUint32 {
		id = uint32(*p.ID)
	}

	phases := make([]proto.PhaseDto, len(p.Phases))
	for i, ph := range p.Phases {
		phases[i] = ph.toWirePhase()
	}

	wire := &proto.ProfileDto{
		ID:               id,
		Name:             p.Name,
		Phases:           phases,
		WaterTemperature: floatOr(p.WaterTemperature, 0),
	}

	if p.GlobalStopConditions != nil {
		g := p.GlobalStopConditions
		flowCtrl := g.SwitchToManuaFlowCtrl
		if g.SwitchToManualFlowCtrl != nil {
			flowCtrl = g.SwitchToManualFlowCtrl
		}
		wire.GlobalStopConditions = &proto.GlobalStopConditionsDto{
			Time:                       uint32(floatOr(g.Time, 0)),
			Weight:                     floatOr(g.Weight, 0),
			WaterPumped:                floatOr(g.WaterPumped, 0),
			SwitchToManualPressureCtrl: boolOr(g.SwitchToManualPressureCtrl, false),
			SwitchToManuaFlowCtrl:      boolOr(flowCtrl, false),
		}
	}
	if p.Recipe != nil {
		rc := p.Recipe
		wire.Recipe = &proto.BrewRecipeDto{
			CoffeeIn:  floatOr(rc.CoffeeIn, 0),
			CoffeeOut: floatOr(rc.CoffeeOut, 0),
			Ratio:     floatOr(rc.Ratio, 0),
		}
	}
	return wire
}

// ── #597 settings/control proxy input validation ────────────────────────

// ValidateOperationMode rejects BREW_MANUAL (1) (live-verified silent no-op
// while idle — see gaggiuino_adapter.go's SetOperationMode), and requires
// the value to otherwise be a defined OperationMode (0-7).
func ValidateOperationMode(m proto.OperationMode) error {
	if m == proto.ModeBrewManual {
		return fmt.Errorf("BREW_MANUAL (1) is not supported via this proxy")
	}
	if m < proto.ModeBrewAuto || m > proto.ModeHome {
		return fmt.Errorf("invalid operation mode")
	}
	return nil
}

// ValidateServiceTestPeripheral requires a defined service-test peripheral.
func ValidateServiceTestPeripheral(p proto.ServiceTestPeripheral) error {
	if p < proto.PeripheralPump || p > proto.PeripheralLED {
		return fmt.Errorf("invalid peripheral")
	}
	return nil
}

// ValidateSettingsPayload checks that body is opaque JSON, an object and
// nothing more. It is passed straight through to the machine's own REST
// endpoint unmodified — see doc.go's bool-as-string quirk section for why
// this stays json.RawMessage rather than a typed struct all the way
// through.
func ValidateSettingsPayload(body json.RawMessage) error {
	_, err := decodeSettingsObject(body)
	return err
}
