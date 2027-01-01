package machines

import (
	"encoding/json"
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines/proto"
)

func TestMachineInputValidate(t *testing.T) {
	valid := MachineInput{Name: strPtr("A"), Type: strPtr("gaggiuino"), Host: strPtr("a.local")}
	if err := valid.validate(true); err != nil {
		t.Fatalf("expected valid input to pass, got: %v", err)
	}

	missingCore := MachineInput{Name: strPtr("A")}
	if err := missingCore.validate(true); err == nil {
		t.Fatal("expected an error for missing type/host on create")
	}
	// The same input is fine for a partial PUT.
	if err := missingCore.validate(false); err != nil {
		t.Fatalf("expected a partial update to allow omitted fields, got: %v", err)
	}

	badType := MachineInput{Type: strPtr("espresso-machine")}
	if err := badType.validate(false); err == nil {
		t.Fatal("expected an error for an invalid type")
	}
}

func TestValidateThemeExactlyOneVariant(t *testing.T) {
	if err := validateTheme(Theme{Preset: "amber-americano"}); err != nil {
		t.Fatalf("valid preset rejected: %v", err)
	}
	if err := validateTheme(Theme{A: "#123456", B: "#abcdef"}); err != nil {
		t.Fatalf("valid a/b colors rejected: %v", err)
	}
	if err := validateTheme(Theme{Preset: "amber-americano", A: "#123456", B: "#abcdef"}); err == nil {
		t.Fatal("expected an error for both preset and a/b set")
	}
	if err := validateTheme(Theme{}); err == nil {
		t.Fatal("expected an error for neither preset nor a/b set")
	}
	if err := validateTheme(Theme{Preset: "not-a-real-preset"}); err == nil {
		t.Fatal("expected an error for an unknown preset key")
	}
	if err := validateTheme(Theme{A: "not-hex", B: "#abcdef"}); err == nil {
		t.Fatal("expected an error for an invalid hex color")
	}
}

func TestProfileInputValidate(t *testing.T) {
	valid := ProfileInput{Name: "Espresso", Phases: []PhaseInput{{Type: proto.PhasePressure}}}
	if err := valid.Validate(); err != nil {
		t.Fatalf("expected valid profile to pass, got: %v", err)
	}

	noName := ProfileInput{Phases: []PhaseInput{{}}}
	if err := noName.Validate(); err == nil {
		t.Fatal("expected an error for an empty name")
	}

	noPhases := ProfileInput{Name: "X"}
	if err := noPhases.Validate(); err == nil {
		t.Fatal("expected an error for zero phases")
	}
}

// ToWireProfile ports toWireProfile()'s unconditional target/stopConditions
// object creation (defaults filled in, never omitted) but conditional
// globalStopConditions/recipe — see validation.go's header comment.
func TestToWireProfile_TargetAndStopConditionsAlwaysPresent(t *testing.T) {
	in := ProfileInput{
		Name: "Minimal",
		Phases: []PhaseInput{
			{Type: proto.PhaseFlow}, // no Target, no StopConditions given at all
		},
	}
	wire := in.ToWireProfile()
	if wire.Phases[0].Target == nil {
		t.Error("Target must always be non-nil after ToWireProfile, even when the input omitted it")
	}
	if wire.Phases[0].StopConditions == nil {
		t.Error("StopConditions must always be non-nil after ToWireProfile, even when the input omitted it")
	}
	if wire.GlobalStopConditions != nil {
		t.Error("GlobalStopConditions must stay nil when the input didn't set it")
	}
	if wire.Recipe != nil {
		t.Error("Recipe must stay nil when the input didn't set it")
	}
}

func TestToWireProfile_EnumFromJSONStringOrNumber(t *testing.T) {
	var in ProfileInput
	body := `{"name":"X","phases":[{"type":"PRESSURE","target":{"curve":"LINEAR"}}]}`
	if err := json.Unmarshal([]byte(body), &in); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	wire := in.ToWireProfile()
	if wire.Phases[0].Type != proto.PhasePressure {
		t.Errorf("Type = %v, want PhasePressure (from JSON string \"PRESSURE\")", wire.Phases[0].Type)
	}
	if wire.Phases[0].Target.Curve != proto.CurveLinear {
		t.Errorf("Curve = %v, want CurveLinear (from JSON string \"LINEAR\")", wire.Phases[0].Target.Curve)
	}

	var in2 ProfileInput
	body2 := `{"name":"X","phases":[{"type":1}]}`
	if err := json.Unmarshal([]byte(body2), &in2); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if in2.Phases[0].Type != proto.PhasePressure {
		t.Errorf("Type = %v, want PhasePressure (from JSON number 1)", in2.Phases[0].Type)
	}
}

// Firmware 12fe499 sends the correctly spelled switchToManualFlowCtrl over
// REST; older firmware and stored profiles carry the switchToManuaFlowCtrl
// typo (#2594).
func TestToWireProfile_FlowSwitchSpellings(t *testing.T) {
	for name, tc := range map[string]struct {
		body     string
		wantFlow bool
	}{
		"correct key true": {
			`{"name":"X","phases":[{}],"globalStopConditions":{"time":45000,"weight":36,"waterPumped":60,"switchToManualFlowCtrl":true}}`,
			true,
		},
		"misspelled key true": {
			`{"name":"X","phases":[{}],"globalStopConditions":{"switchToManuaFlowCtrl":true}}`,
			true,
		},
		"both keys, correct false wins": {
			`{"name":"X","phases":[{}],"globalStopConditions":{"switchToManualFlowCtrl":false,"switchToManuaFlowCtrl":true}}`,
			false,
		},
		"neither key": {
			`{"name":"X","phases":[{}],"globalStopConditions":{"weight":36}}`,
			false,
		},
	} {
		var in ProfileInput
		if err := json.Unmarshal([]byte(tc.body), &in); err != nil {
			t.Fatalf("%s: unmarshal: %v", name, err)
		}
		wire := in.ToWireProfile()
		if wire.GlobalStopConditions == nil {
			t.Fatalf("%s: GlobalStopConditions is nil", name)
		}
		if got := wire.GlobalStopConditions.SwitchToManuaFlowCtrl; got != tc.wantFlow {
			t.Errorf("%s: flow switch = %v, want %v", name, got, tc.wantFlow)
		}
		if name == "correct key true" {
			g := wire.GlobalStopConditions
			if g.Time != 45000 || g.Weight != 36 || g.WaterPumped != 60 {
				t.Errorf("correct key true: time/weight/waterPumped = %d/%g/%g, want 45000/36/60", g.Time, g.Weight, g.WaterPumped)
			}
		}
	}
}

func TestValidateOperationMode(t *testing.T) {
	if err := ValidateOperationMode(proto.ModeBrewManual); err == nil {
		t.Fatal("expected BREW_MANUAL to be rejected")
	}
	if err := ValidateOperationMode(proto.ModeSteam); err != nil {
		t.Fatalf("expected STEAM to be accepted, got: %v", err)
	}
	if err := ValidateOperationMode(proto.OperationMode(99)); err == nil {
		t.Fatal("expected an out-of-range mode to be rejected")
	}
}

func TestValidateServiceTestPeripheral(t *testing.T) {
	if err := ValidateServiceTestPeripheral(proto.PeripheralLED); err != nil {
		t.Fatalf("expected LED to be accepted, got: %v", err)
	}
	if err := ValidateServiceTestPeripheral(proto.ServiceTestPeripheral(99)); err == nil {
		t.Fatal("expected an out-of-range peripheral to be rejected")
	}
}

func TestValidateSettingsPayload(t *testing.T) {
	if err := ValidateSettingsPayload(json.RawMessage(`{"a":1,"b":"true"}`)); err != nil {
		t.Fatalf("expected a plain object to be accepted, got: %v", err)
	}
	if err := ValidateSettingsPayload(json.RawMessage(`[1,2,3]`)); err == nil {
		t.Fatal("expected a JSON array to be rejected")
	}
	if err := ValidateSettingsPayload(json.RawMessage(`not json`)); err == nil {
		t.Fatal("expected invalid JSON to be rejected")
	}
}

// Numbers outside the profile editor's fields are refused; the limits
// themselves and a hold value (-1) of a GaggiMate pump pass.
func TestProfileNumbersInRange(t *testing.T) {
	gaggiuino := func(body string) error {
		var p ProfileInput
		if err := json.Unmarshal([]byte(body), &p); err != nil {
			t.Fatal(err)
		}
		return p.Validate()
	}
	gaggimate := func(body string) error { return validateGaggiMateProfileBody(json.RawMessage(body)) }
	for name, c := range map[string]struct {
		check func(string) error
		body  string
		ok    bool
	}{
		"limits":            {gaggiuino, `{"name":"a","waterTemperature":150,"globalStopConditions":{"weight":2000},"phases":[{"target":{"start":0,"end":20,"time":600000},"stopConditions":{"time":0}}]}`, true},
		"water temperature": {gaggiuino, `{"name":"a","waterTemperature":900,"phases":[{}]}`, false},
		"negative time":     {gaggiuino, `{"name":"a","phases":[{"target":{"time":-5}}]}`, false},
		"phase pressure":    {gaggiuino, `{"name":"a","phases":[{},{"target":{"end":90}}]}`, false},
		"stop weight":       {gaggiuino, `{"name":"a","phases":[{"stopConditions":{"weight":2001}}]}`, false},
		"global weight":     {gaggiuino, `{"name":"a","globalStopConditions":{"weight":-1},"phases":[{}]}`, false},
		"gm limits":         {gaggimate, `{"label":"a","temperature":"93.5","phases":[{"duration":600,"temperature":0,"pump":{"target":"pressure","pressure":-1}}]}`, true},
		"gm temperature":    {gaggimate, `{"label":"a","temperature":900,"phases":[{}]}`, false},
		"gm duration":       {gaggimate, `{"label":"a","phases":[{"duration":-1}]}`, false},
		"gm phase temp":     {gaggimate, `{"label":"a","phases":[{"temperature":"151"}]}`, false},
	} {
		if err := c.check(c.body); (err == nil) != c.ok {
			t.Errorf("%s: err = %v, want ok %v", name, err, c.ok)
		}
	}
}
