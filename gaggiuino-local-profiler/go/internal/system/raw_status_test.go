package system

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
)

func rawStatusFromBody(t *testing.T, body string, hasWaterSensor bool) RawStatus {
	t.Helper()
	return rawStatusFrom(machines.Status{Raw: json.RawMessage(body)}, hasWaterSensor)
}

// TestRawStatusFrom_CurrentFirmwareArray covers #1149: current Gaggiuino
// firmware reports /api/system/status as a one-element array of string values,
// which used to leave WaterLevel nil and UpTime 0.
func TestRawStatusFrom_CurrentFirmwareArray(t *testing.T) {
	body := `[{"upTime":"58","profileId":"4","targetTemperature":"93.000000","temperature":"87.475311","pressure":"3.100873","waterLevel":"80","weight":"0.000000","brewSwitchState":false,"boilerTemperature":87.47531,"pumpFlow":0}]`

	got := rawStatusFromBody(t, body, false)
	if got.WaterLevel == nil || *got.WaterLevel != 80 {
		t.Fatalf("WaterLevel = %v, want 80", got.WaterLevel)
	}
	if got.UpTime != 58 {
		t.Fatalf("UpTime = %d, want 58", got.UpTime)
	}
}

// TestRawStatusFrom_ObjectNumbers guards the older object-shaped payload.
func TestRawStatusFrom_ObjectNumbers(t *testing.T) {
	got := rawStatusFromBody(t, `{"upTime":58,"waterLevel":80}`, false)
	if got.WaterLevel == nil || *got.WaterLevel != 80 {
		t.Fatalf("WaterLevel = %v, want 80", got.WaterLevel)
	}
	if got.UpTime != 58 {
		t.Fatalf("UpTime = %d, want 58", got.UpTime)
	}
}

// TestRawStatusFrom_GaggiMateWL covers the GaggiMate `wl` gate: only read when
// the machine is flagged as having a water sensor, with waterLevel as fallback.
func TestRawStatusFrom_GaggiMateWL(t *testing.T) {
	cases := []struct {
		name           string
		body           string
		hasWaterSensor bool
		want           *int
	}{
		{"wl preferred with sensor", `{"wl":55,"waterLevel":80}`, true, intPtr(55)},
		{"waterLevel used without sensor", `{"wl":55,"waterLevel":80}`, false, intPtr(80)},
		{"missing waterLevel", `{"wl":55}`, false, nil},
		{"null waterLevel", `{"wl":null,"waterLevel":null}`, false, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := rawStatusFromBody(t, tc.body, tc.hasWaterSensor).WaterLevel
			switch {
			case tc.want == nil && got != nil:
				t.Fatalf("WaterLevel = %d, want nil", *got)
			case tc.want != nil && (got == nil || *got != *tc.want):
				t.Fatalf("WaterLevel = %v, want %d", got, *tc.want)
			}
		})
	}
}

// TestRawStatusFrom_UpTimeOutOfRange covers #1169: an upTime outside int32
// range must fall back to 0 instead of being truncated by a raw int64->int
// conversion.
func TestRawStatusFrom_UpTimeOutOfRange(t *testing.T) {
	got := rawStatusFromBody(t, `{"upTime":1099511627776}`, false) // 1<<40
	if got.UpTime != 0 {
		t.Fatalf("UpTime = %d, want 0", got.UpTime)
	}
}

// TestExtractVersion_ArrayAndObject covers #1149 for the firmware version
// sniff: the array-shaped body must yield the version too.
func TestExtractVersion_ArrayAndObject(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"array", `[{"softwareVersion":"1.2.3"}]`, "1.2.3"},
		{"object", `{"softwareVersion":"1.2.3"}`, "1.2.3"},
		{"empty array", `[]`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := extractVersion(json.RawMessage(tc.body)); got != tc.want {
				t.Fatalf("extractVersion(%s) = %q, want %q", tc.body, got, tc.want)
			}
		})
	}
}

func intPtr(v int) *int { return &v }

// TestRawStatusFrom_GaggiMateWarnings covers #1409: a GaggiMate evt:status
// `warn` array reduces to the active, at-least-warn-level keys in order, and
// `up` drives UpdateAvailable. A Gaggiuino array body carries neither.
func TestRawStatusFrom_GaggiMateWarnings(t *testing.T) {
	body := `{"warn":[{"k":"water","l":1,"a":true},{"k":"flush","l":0,"a":true},{"k":"switch","l":2,"a":false},{"k":"scaleBattery","l":2,"a":true}],"up":true}`

	got := rawStatusFromBody(t, body, false)
	if len(got.Warnings) != 2 || got.Warnings[0] != "water" || got.Warnings[1] != "scaleBattery" {
		t.Fatalf("Warnings = %v, want [water scaleBattery]", got.Warnings)
	}
	if !got.UpdateAvailable {
		t.Fatalf("UpdateAvailable = false, want true")
	}

	plain := rawStatusFromBody(t, `[{"upTime":"58"}]`, false)
	if plain.Warnings != nil {
		t.Fatalf("Warnings = %v, want nil for Gaggiuino", plain.Warnings)
	}
	if plain.UpdateAvailable {
		t.Fatalf("UpdateAvailable = true, want false for Gaggiuino")
	}
}

// TestDeriveAndLiveData_MachineWarnings covers #1409 end to end:
// deriveMachineState forwards the warning fields onto MachineStatus, and
// buildLiveDataResponse surfaces them as a never-nil machineWarnings array
// plus machineUpdateAvailable.
func TestDeriveAndLiveData_MachineWarnings(t *testing.T) {
	derived := deriveMachineState(DeriveInput{
		Status: RawStatus{Warnings: []string{"water"}, UpdateAvailable: true},
		Now:    1,
	}).MachineStatus
	if len(derived.Warnings) != 1 || derived.Warnings[0] != "water" || !derived.UpdateAvailable {
		t.Fatalf("deriveMachineState MachineStatus = %+v, want Warnings [water] UpdateAvailable true", derived)
	}

	p, _ := newTestPoller(t, &fakeAdapter{})

	empty := p.LiveData()
	if empty.MachineWarnings == nil {
		t.Fatalf("LiveData().MachineWarnings = nil, want non-nil empty")
	}
	if len(empty.MachineWarnings) != 0 || empty.MachineUpdateAvailable {
		t.Fatalf("LiveData() = %+v, want empty warnings and no update", empty)
	}

	p.runtime.SetMachineStatus(&MachineStatus{Warnings: []string{"water"}, UpdateAvailable: true})

	got := p.LiveData()
	if len(got.MachineWarnings) != 1 || got.MachineWarnings[0] != "water" || !got.MachineUpdateAvailable {
		t.Fatalf("LiveData() = %+v, want Warnings [water] UpdateAvailable true", got)
	}
}

// TestLiveData_StandbyHidesTargetAndHeatingWarnings covers #2297: a
// GaggiMate (simulator) in standby reported temperature 21, target 0 and the
// active warnings flush and temperature, which the Live tab showed as
// "21.0° / 0°" plus "Flush recommended · Temperature not stable". A target
// or temperature of 0 stays null, and flush/temperature are dropped while
// the machine is in standby or reports a not-ready system state; every other
// warning stays.
func TestLiveData_StandbyHidesTargetAndHeatingWarnings(t *testing.T) {
	p, _ := newTestPoller(t, &fakeAdapter{})
	all := []string{"water", "flush", "temperature", "descaling"}

	p.runtime.SetMachineStatus(&MachineStatus{Temperature: 21, TargetTemperature: 0, Warnings: all})
	p.runtime.SetStandby(true)
	got := p.LiveData()
	if got.Temperature == nil || *got.Temperature != 21 {
		t.Fatalf("Temperature = %v, want 21", got.Temperature)
	}
	if got.TargetTemperature != nil {
		t.Fatalf("TargetTemperature = %v, want nil for target 0", *got.TargetTemperature)
	}
	if strings.Join(got.MachineWarnings, ",") != "water,descaling" {
		t.Fatalf("standby MachineWarnings = %v, want [water descaling]", got.MachineWarnings)
	}

	p.runtime.SetStandby(false)
	p.runtime.SetMachineStatus(&MachineStatus{Temperature: 0, TargetTemperature: 93, Warnings: all, SystemState: "starting"})
	got = p.LiveData()
	if got.Temperature != nil || got.TargetTemperature == nil || *got.TargetTemperature != 93 {
		t.Fatalf("Temperature/TargetTemperature = %v/%v, want nil/93", got.Temperature, got.TargetTemperature)
	}
	if strings.Join(got.MachineWarnings, ",") != "water,descaling" {
		t.Fatalf("not-ready MachineWarnings = %v, want [water descaling]", got.MachineWarnings)
	}

	p.runtime.SetMachineStatus(&MachineStatus{Temperature: 90, TargetTemperature: 93, Warnings: all})
	got = p.LiveData()
	if strings.Join(got.MachineWarnings, ",") != "water,flush,temperature,descaling" {
		t.Fatalf("ready MachineWarnings = %v, want all four", got.MachineWarnings)
	}

	p.runtime.SetMachineStatus(&MachineStatus{Warnings: nil})
	if got = p.LiveData(); got.MachineWarnings == nil {
		t.Fatalf("MachineWarnings = nil, want a non-nil empty array (#1409)")
	}
}

// TestRawStatusFrom_SystemState covers #2139: a GaggiMate evt:status carries
// the display's system state sys.s (firmware v1.9.0+). Only the six
// non-ready states are kept, and the controller error code sys.c only for
// "error"; "ready", an unknown state, a malformed sys, no sys and a Gaggiuino
// status carry none. "fast frame after slow frame" is the body the GaggiMate
// adapter hands on after merging a fast-only frame onto a slow one.
func TestRawStatusFrom_SystemState(t *testing.T) {
	cases := []struct {
		name      string
		body      string
		wantState string
		wantCode  int
	}{
		{"starting", `{"m":1,"sys":{"s":"starting","m":"","c":0}}`, "starting", 0},
		{"waiting", `{"m":1,"sys":{"s":"waiting","m":"","c":0}}`, "waiting", 0},
		{"updating", `{"m":1,"sys":{"s":"updating","m":"","c":0}}`, "updating", 0},
		{"autotuning", `{"m":1,"sys":{"s":"autotuning","m":"","c":0}}`, "autotuning", 0},
		{"mismatch", `{"m":1,"sys":{"s":"mismatch","m":"","c":0}}`, "mismatch", 0},
		{"error with code", `{"m":1,"sys":{"s":"error","m":"Controller error","c":3}}`, "error", 3},
		{"error without code", `{"m":1,"sys":{"s":"error","m":"","c":0}}`, "error", 0},
		{"negative code dropped", `{"m":1,"sys":{"s":"error","c":-1}}`, "error", 0},
		{"code outside error dropped", `{"m":1,"sys":{"s":"waiting","c":7}}`, "waiting", 0},
		{"fast frame after slow frame", `{"tp":"evt:status","m":1,"sys":{"s":"waiting","m":"","c":0},"ct":91.5,"pr":0,"fl":0}`, "waiting", 0},
		{"ready", `{"m":1,"sys":{"s":"ready","m":"","c":0}}`, "", 0},
		{"unknown state", `{"m":1,"sys":{"s":"calibrating","c":0}}`, "", 0},
		{"sys not an object", `{"m":1,"sys":"waiting"}`, "", 0},
		{"no sys", `{"m":1,"ct":91.5}`, "", 0},
		{"gaggiuino array", `[{"upTime":"58","temperature":"87.475311","waterLevel":"80"}]`, "", 0},
		{"gaggiuino object", `{"upTime":58,"waterLevel":80}`, "", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := rawStatusFromBody(t, tc.body, false)
			if got.SystemState != tc.wantState || got.SystemErrorCode != tc.wantCode {
				t.Fatalf("SystemState, SystemErrorCode = %q, %d; want %q, %d", got.SystemState, got.SystemErrorCode, tc.wantState, tc.wantCode)
			}
		})
	}
}

// TestDeriveAndLiveData_SystemState covers #2139 end to end:
// deriveMachineState forwards the system state onto MachineStatus, whose JSON
// omits both fields when there is none (Gaggiuino's /api/machine/status stays
// byte-identical), and LiveData always carries machineSystemState and
// machineSystemErrorCode.
func TestDeriveAndLiveData_SystemState(t *testing.T) {
	derived := deriveMachineState(DeriveInput{
		Status: RawStatus{SystemState: "error", SystemErrorCode: 3},
		Now:    1,
	}).MachineStatus
	if derived.SystemState != "error" || derived.SystemErrorCode != 3 {
		t.Fatalf("deriveMachineState MachineStatus = %+v, want SystemState error SystemErrorCode 3", derived)
	}

	for _, body := range []string{`[{"upTime":"58","temperature":"87.475311"}]`, `{"m":1,"sys":{"s":"ready","m":"","c":0}}`} {
		plain := deriveMachineState(DeriveInput{Status: rawStatusFromBody(t, body, false), Now: 1}).MachineStatus
		raw, err := json.Marshal(plain)
		if err != nil {
			t.Fatalf("json.Marshal(MachineStatus): %v", err)
		}
		if strings.Contains(string(raw), `"systemState"`) || strings.Contains(string(raw), `"systemErrorCode"`) {
			t.Fatalf("MachineStatus JSON for %s = %s, want no systemState or systemErrorCode key", body, raw)
		}
	}

	p, _ := newTestPoller(t, &fakeAdapter{})

	raw, err := json.Marshal(p.LiveData())
	if err != nil {
		t.Fatalf("json.Marshal(LiveData): %v", err)
	}
	var live map[string]any
	if err := json.Unmarshal(raw, &live); err != nil {
		t.Fatalf("json.Unmarshal(LiveData): %v", err)
	}
	if live["machineSystemState"] != "" || live["machineSystemErrorCode"] != 0.0 {
		t.Fatalf("LiveData JSON = %s, want machineSystemState \"\" and machineSystemErrorCode 0 present", raw)
	}

	p.runtime.SetMachineStatus(&MachineStatus{SystemState: "waiting"})
	if got := p.LiveData(); got.MachineSystemState != "waiting" || got.MachineSystemErrorCode != 0 {
		t.Fatalf("LiveData() = %q, %d; want waiting, 0", got.MachineSystemState, got.MachineSystemErrorCode)
	}

	p.runtime.SetMachineStatus(&MachineStatus{SystemState: "error", SystemErrorCode: 3})
	if got := p.LiveData(); got.MachineSystemState != "error" || got.MachineSystemErrorCode != 3 {
		t.Fatalf("LiveData() = %q, %d; want error, 3", got.MachineSystemState, got.MachineSystemErrorCode)
	}
}

// gaggiuinoWarmupStatusBody is a real GET /api/system/status response from a
// Gaggiuino on firmware main-12fe499 (captured 2026-12-19, machine warm and
// ready), the ground truth for the #2512 warm-up fields: a one-element array
// whose readiness fields are JSON numbers while upTime stays a string.
const gaggiuinoWarmupStatusBody = `[{"upTime":"2369","profileId":"4","profileName":"Adaptive","targetTemperature":"93.000000","temperature":"92.917389","pressure":"0.527953","waterLevel":"60","weight":"-259.700012","brewSwitchState":false,"steamSwitchState":false,"machineName":"GC-01","boilerTemperature":92.91739,"pumpFlow":0,"weightFlow":0,"brewActive":false,"brewSwitchActive":false,"steamActive":false,"hotWaterActive":false,"boilerOn":false,"valveOpen":false,"steamValveOn":false,"valveBOpen":false,"steamBoilerRelayOn":false,"operationMode":"HOME","startupInitFinished":true,"tofReady":true,"scalesPresent":false,"tarePending":false,"steamForgottenOn":false,"coreVersion":"12fe499","coreType":"STM32U585-PCB-PCA","pcbV2":false,"powerLineFrequency":50,"debugLoggingEnabled":false,"thermocoupleFaulted":false,"pressureSensorFaulted":false,"thermocoupleFaultReason":"","pressureSensorFaultReason":"","livePowerWatts":4,"energyWattHours":19787.94,"energyTrackedSeconds":8978667,"sessionEnergyWattHours":101.6985,"sessionEnergyTrackedSeconds":4264,"readinessState":3,"warmupElapsedSeconds":4457,"warmupRemainingSeconds":0}]`

// gaggiuinoHeatingStatusBody is a real GET /api/system/status response from a
// Gaggiuino on main-12fe499, captured 2026-12-20 while heating, the ground
// truth for the #2511 energy fields.
const gaggiuinoHeatingStatusBody = `[{"upTime":"53","profileId":"4","profileName":"Adaptive","targetTemperature":"93.000000","temperature":"82.678741","pressure":"7.566569","waterLevel":"100","weight":"0.000000","brewSwitchState":false,"steamSwitchState":false,"machineName":"GC-01","boilerTemperature":82.67874,"pumpFlow":0,"weightFlow":0,"brewActive":false,"brewSwitchActive":false,"steamActive":false,"hotWaterActive":false,"boilerOn":true,"valveOpen":false,"steamValveOn":false,"valveBOpen":false,"steamBoilerRelayOn":false,"operationMode":"HOME","startupInitFinished":true,"tofReady":true,"scalesPresent":false,"tarePending":true,"steamForgottenOn":false,"coreVersion":"12fe499","coreType":"STM32U585-PCB-PCA","pcbV2":false,"powerLineFrequency":50,"debugLoggingEnabled":false,"thermocoupleFaulted":false,"pressureSensorFaulted":false,"thermocoupleFaultReason":"","pressureSensorFaultReason":"","livePowerWatts":1304,"energyWattHours":20468.31,"energyTrackedSeconds":8990664,"sessionEnergyWattHours":17.84826,"sessionEnergyTrackedSeconds":54,"readinessState":1,"warmupElapsedSeconds":57,"warmupRemainingSeconds":843}]`

// TestRawStatusFrom_GaggiuinoEnergyFields (#2511): the real main-12fe499
// bodies yield EnergyWh and LivePowerW; an older firmware body yields none.
func TestRawStatusFrom_GaggiuinoEnergyFields(t *testing.T) {
	got := rawStatusFromBody(t, gaggiuinoHeatingStatusBody, false)
	if got.EnergyWh == nil || *got.EnergyWh != 20468.31 {
		t.Fatalf("EnergyWh = %v, want 20468.31", got.EnergyWh)
	}
	if got.LivePowerW == nil || *got.LivePowerW != 1304 {
		t.Fatalf("LivePowerW = %v, want 1304", got.LivePowerW)
	}

	warm := rawStatusFromBody(t, gaggiuinoWarmupStatusBody, false)
	if warm.EnergyWh == nil || *warm.EnergyWh != 19787.94 {
		t.Fatalf("EnergyWh (warm) = %v, want 19787.94", warm.EnergyWh)
	}
	if warm.LivePowerW == nil || *warm.LivePowerW != 4 {
		t.Fatalf("LivePowerW (warm) = %v, want 4", warm.LivePowerW)
	}
}

// TestRawStatusFrom_EnergyFieldsAsStrings (#2511): numeric strings parse too.
func TestRawStatusFrom_EnergyFieldsAsStrings(t *testing.T) {
	got := rawStatusFromBody(t, `[{"energyWattHours":"20461.00","livePowerWatts":" 1304 "}]`, false)
	if got.EnergyWh == nil || *got.EnergyWh != 20461 {
		t.Fatalf("EnergyWh = %v, want 20461", got.EnergyWh)
	}
	if got.LivePowerW == nil || *got.LivePowerW != 1304 {
		t.Fatalf("LivePowerW = %v, want 1304", got.LivePowerW)
	}
}

// TestRawStatusFrom_EnergyFieldsMissing (#2511): absent, unparseable and
// negative values yield nil.
func TestRawStatusFrom_EnergyFieldsMissing(t *testing.T) {
	missing := rawStatusFromBody(t, `[{"temperature":"92.9"}]`, false)
	if missing.EnergyWh != nil || missing.LivePowerW != nil {
		t.Fatalf("missing = %v / %v, want both nil", missing.EnergyWh, missing.LivePowerW)
	}
	bad := rawStatusFromBody(t, `[{"energyWattHours":"n/a","livePowerWatts":-5}]`, false)
	if bad.EnergyWh != nil || bad.LivePowerW != nil {
		t.Fatalf("bad = %v / %v, want both nil", bad.EnergyWh, bad.LivePowerW)
	}
}

// TestRawStatusFrom_GaggiuinoWarmupFields (#2512): the real main-12fe499 body
// yields all three warm-up fields; an older firmware body yields none.
func TestRawStatusFrom_GaggiuinoWarmupFields(t *testing.T) {
	got := rawStatusFromBody(t, gaggiuinoWarmupStatusBody, false)
	if got.ReadinessState == nil || *got.ReadinessState != 3 {
		t.Fatalf("ReadinessState = %v, want 3", got.ReadinessState)
	}
	if got.WarmupElapsedSeconds == nil || *got.WarmupElapsedSeconds != 4457 {
		t.Fatalf("WarmupElapsedSeconds = %v, want 4457", got.WarmupElapsedSeconds)
	}
	if got.WarmupRemainingSeconds == nil || *got.WarmupRemainingSeconds != 0 {
		t.Fatalf("WarmupRemainingSeconds = %v, want 0", got.WarmupRemainingSeconds)
	}

	old := rawStatusFromBody(t, `[{"upTime":"58","targetTemperature":"93.000000","temperature":"87.475311"}]`, false)
	if old.ReadinessState != nil || old.WarmupElapsedSeconds != nil || old.WarmupRemainingSeconds != nil {
		t.Fatalf("older firmware = %v / %v / %v, want all nil", old.ReadinessState, old.WarmupElapsedSeconds, old.WarmupRemainingSeconds)
	}
}

// TestDeriveMachineState_CarriesWarmupFields (#2512): the warm-up fields reach
// the machine status JSON when reported and leave no key behind otherwise.
func TestDeriveMachineState_CarriesWarmupFields(t *testing.T) {
	with := deriveMachineState(DeriveInput{Status: rawStatusFromBody(t, gaggiuinoWarmupStatusBody, false)}).MachineStatus
	raw, err := json.Marshal(with)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	for _, want := range []string{`"readinessState":3`, `"warmupElapsedSeconds":4457`, `"warmupRemainingSeconds":0`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("MachineStatus JSON = %s, want %s", raw, want)
		}
	}

	without := deriveMachineState(DeriveInput{Status: rawStatusFromBody(t, `{"upTime":58}`, false)}).MachineStatus
	raw, err = json.Marshal(without)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	if strings.Contains(string(raw), "readinessState") || strings.Contains(string(raw), "warmup") {
		t.Fatalf("MachineStatus JSON without the fields = %s, want no warm-up keys", raw)
	}
}
