package system

import (
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines/proto"
)

// This file holds the two pure decisions pollViaGaggiuinoStatus() makes:
// normalizing one raw /api/system/status poll (plus whatever's cached from
// the live WS transport) into machineStatus/brew-detection, and the warm/cold
// heuristic for whether a resumed live-polling session should be treated as
// still warm. Both are pure over plain values, so they're unit-testable
// without a fake HTTP server or a RuntimeState.

// MachineStatus is the exact JSON shape GET /api/machine/status returns —
// field names are a binding contract for glp-integration's
// machine_coordinator.py (polls this every 5s) and
// glp-lovelace-card/glp-order-card. The eight SensorSnap-sourced fields and
// four SysState-sourced fields are pointers specifically so they're omitted
// from the JSON entirely when no live WS session has pushed data yet.
type MachineStatus struct {
	Temperature       float64 `json:"temperature"`
	TargetTemperature float64 `json:"targetTemperature"`
	Pressure          float64 `json:"pressure"`
	WaterLevel        *int    `json:"waterLevel"`
	Weight            float64 `json:"weight"`
	UpTime            int     `json:"upTime"`
	ProfileID         *int    `json:"profileId"`
	ProfileName       *string `json:"profileName"`
	BrewSwitchState   bool    `json:"brewSwitchState"`
	SteamSwitchState  bool    `json:"steamSwitchState"`
	// #902: steam/flush live states. isSteaming mirrors brewSwitchState's
	// own sensorSnap-preferred/REST-fallback pattern; isFlushing/opMode
	// have no REST equivalent (the operation-mode enum is only ever pushed
	// via WS/MQTT sysState) and stay false/nil whenever no live transport
	// is connected. opMode is the canonical wire-enum name or nil, always
	// present in the JSON.
	IsSteaming bool `json:"isSteaming"`
	IsFlushing bool `json:"isFlushing"`
	// #983: descale mirrors isFlushing's opMode-only derivation (no REST
	// equivalent, stays false/nil whenever no live transport is connected).
	IsDescaling bool    `json:"isDescaling"`
	OpMode      *string `json:"opMode"`
	UpdatedAt   int64   `json:"updatedAt"`

	// #2511: the current electrical load, nil when not reported. Served as
	// LiveData.powerW only, so /api/machine/status keeps its shape.
	LivePowerW *float64 `json:"-"`

	PumpFlow              *float64 `json:"pumpFlow,omitempty"`
	WeightFlow            *float64 `json:"weightFlow,omitempty"`
	WaterTemperature      *float64 `json:"waterTemperature,omitempty"`
	BoilerState           *bool    `json:"boilerState,omitempty"`
	ValveState            *bool    `json:"valveState,omitempty"`
	SteamValveState       *bool    `json:"steamValveState,omitempty"`
	ValveBState           *bool    `json:"valveBState,omitempty"`
	SteamBoilerRelayState *bool    `json:"steamBoilerRelayState,omitempty"`

	ThermocoupleFaulted       *bool   `json:"thermocoupleFaulted,omitempty"`
	ThermocoupleFaultReason   *string `json:"thermocoupleFaultReason,omitempty"`
	PressureSensorFaulted     *bool   `json:"pressureSensorFaulted,omitempty"`
	PressureSensorFaultReason *string `json:"pressureSensorFaultReason,omitempty"`
	// #1409: GaggiMate active warnings / firmware-update flag, carried from
	// the merged evt:status. omitempty keeps Gaggiuino's /api/machine/status
	// byte-identical, since it reports neither.
	Warnings        []string `json:"warnings,omitempty"`
	UpdateAvailable bool     `json:"updateAvailable,omitempty"`
	// #2139: GaggiMate display system state (evt:status sys.s, firmware
	// v1.9.0+) when it is not "ready", and the controller error code (sys.c)
	// for "error". omitempty: both are empty for "ready" and a missing sys.
	// #2513: a Gaggiuino that reports ReadinessState gets "reheating" or
	// "cooling" here while its warmed-up boiler is off the brew temperature
	// (warmSystemState).
	SystemState     string `json:"systemState,omitempty"`
	SystemErrorCode int    `json:"systemErrorCode,omitempty"`
	// #2512: the Gaggiuino machine's own warm-up state, reported in
	// /api/system/status by firmware main-12fe499 and newer.
	// WarmupRemainingSeconds counts the machine's warm-up setting down from
	// power-on (a firmware restart does not reset it). nil = not reported
	// (older firmware, GaggiMate), so omitempty keeps those responses
	// byte-identical.
	// #2513: ReadinessState is carried as reported. The firmware does not
	// document its values; these meanings are inferred from recordings on
	// main-12fe499 (testdata/coldstart-12fe499.csv):
	//   0  first seconds after power-on, and now and then for a few seconds
	//      while warm and idle
	//   1  warming up, until WarmupRemainingSeconds reaches 0
	//   2  reheating after a flush
	//   3  warm and idle; also right after steaming, with the boiler still
	//      far above the target
	//   5  steaming
	//   6  flushing
	// warmSystemState (preheat.go) is the only place that interprets them.
	ReadinessState         *int `json:"readinessState,omitempty"`
	WarmupElapsedSeconds   *int `json:"warmupElapsedSeconds,omitempty"`
	WarmupRemainingSeconds *int `json:"warmupRemainingSeconds,omitempty"`
}

// RawStatus is the subset of a raw /api/system/status poll's fields
// machines.Status doesn't already carry (that struct is shared with the
// settings/control proxy's reachability probe and doesn't need
// waterLevel/upTime), decoded straight off machines.Status.Raw by poll.go.
type RawStatus struct {
	WaterLevel        *int
	UpTime            int
	Brewing           bool
	FlushActive       bool
	Temperature       float64
	TargetTemperature float64
	Pressure          float64
	Weight            float64
	PumpFlow          *float64
	ProfileID         *int
	ProfileName       *string
	SteamSwitchState  bool
	Warnings          []string
	UpdateAvailable   bool
	SystemState       string
	SystemErrorCode   int
	// #2512: the machine's own warm-up state, nil when not reported.
	ReadinessState         *int
	WarmupElapsedSeconds   *int
	WarmupRemainingSeconds *int
	// #2511: the machine's own energy meter, nil when not reported.
	EnergyWh   *float64
	LivePowerW *float64
}

// DeriveInput bundles one poll tick's raw REST status plus whatever's
// currently cached from the live WS transport (nil/nil on a machine with
// no session yet, or one that's (re)connecting) — deriveMachineState's
// `status`/`live` parameters.
type DeriveInput struct {
	Status     RawStatus
	Now        int64 // epoch ms
	SensorSnap *proto.SensorStateSnapshotDto
	SysState   *proto.SystemStateDto
}

// DeriveResult mirrors deriveMachineState()'s return shape. #901 code
// review: Pressure/Temperature/Weight/TargetTemperature/PumpFlow used to
// also live here as flat fields, duplicating the exact same
// poll-tick-sourced values MachineStatus already carries (ms.Pressure :=
// pressure, etc., below) — two representations of one value with nothing
// enforcing they stay in sync. DeriveResult is never JSON-marshaled itself
// (only MachineStatus is, via machineStatusResponse), so there's no API
// compatibility reason to keep the duplicates; poll.go's
// pollViaGaggiuinoStatus now reads result.MachineStatus.* directly instead.
// IsBrewing/ProfileName stay flat: IsBrewing does equal
// MachineStatus.BrewSwitchState (same reasoning would apply), but
// ProfileName does NOT — it's the "Unknown"-defaulted display value poll.go
// needs for liveAccumState/logging, while MachineStatus.ProfileName is the
// nil-on-empty JSON field, a genuinely different representation, not a
// duplicate.
type DeriveResult struct {
	IsBrewing     bool
	IsSteaming    bool
	IsFlushing    bool
	IsDescaling   bool
	ProfileName   string
	MachineStatus MachineStatus
}

// deriveMachineState computes the machine state field-for-field. Brewing
// detection stays REST-sourced (status.Brewing) even when a live WS sample
// is available, and targetTemperature never reads off the live transport
// either.
func deriveMachineState(in DeriveInput) DeriveResult {
	// #902: brew-start detection stays anchored on the REST brewSwitchState,
	// but once a live transport is connected, sensorSnap.brewActive flipping
	// false (a BREW_AUTO firmware auto-stop, switch still physically up)
	// ends the live brew immediately. sensorSnap.brewActive is mapped
	// identically by both live transports, unlike .brewSwitchActive. No live
	// transport (SensorSnap nil) reproduces the prior REST-only behavior.
	isBrewing := in.Status.Brewing
	if in.SensorSnap != nil && !in.SensorSnap.BrewActive {
		isBrewing = false
	}

	// #902: steam mirrors isBrewing's sensorSnap-preferred/REST-fallback
	// pattern. opMode/isFlushing have no REST equivalent and stay nil/false
	// whenever no live transport is connected.
	isSteaming := in.Status.SteamSwitchState
	if in.SensorSnap != nil {
		isSteaming = in.SensorSnap.SteamActive
	}
	var opMode *string
	if in.SysState != nil {
		if name := proto.NormalizeOperationMode(in.SysState.OperationMode); name != "" {
			opMode = &name
		}
	}
	// #1541: a GaggiMate flush reaches us as the adapter's Flushing (a running
	// utility process), not as a sysState operation mode.
	isFlushing := in.Status.FlushActive || (opMode != nil && (*opMode == "FLUSH" || *opMode == "FLUSH_AUTO"))
	// #983: descale operation mode, same opMode-only derivation as isFlushing.
	isDescaling := opMode != nil && *opMode == "DESCALE"

	pressure := in.Status.Pressure
	temperature := in.Status.Temperature
	weight := in.Status.Weight
	var pumpFlow float64
	if in.SensorSnap != nil {
		pressure = in.SensorSnap.Pressure
		temperature = in.SensorSnap.Temperature
		weight = in.SensorSnap.Weight
		pumpFlow = in.SensorSnap.PumpFlow
	} else if in.Status.PumpFlow != nil {
		pumpFlow = *in.Status.PumpFlow
	}
	targetTemperature := in.Status.TargetTemperature
	profileName := "Unknown"
	if in.Status.ProfileName != nil && *in.Status.ProfileName != "" {
		profileName = *in.Status.ProfileName
	}

	ms := MachineStatus{
		Temperature:       temperature,
		TargetTemperature: targetTemperature,
		Pressure:          pressure,
		WaterLevel:        in.Status.WaterLevel,
		Weight:            weight,
		UpTime:            in.Status.UpTime,
		ProfileID:         in.Status.ProfileID,
		ProfileName:       nonEmptyOrNil(in.Status.ProfileName),
		BrewSwitchState:   isBrewing,
		SteamSwitchState:  in.Status.SteamSwitchState,
		IsSteaming:        isSteaming,
		IsFlushing:        isFlushing,
		IsDescaling:       isDescaling,
		OpMode:            opMode,
		UpdatedAt:         in.Now,
		Warnings:          in.Status.Warnings,
		UpdateAvailable:   in.Status.UpdateAvailable,
		SystemState:       in.Status.SystemState,
		SystemErrorCode:   in.Status.SystemErrorCode,

		ReadinessState:         in.Status.ReadinessState,
		WarmupElapsedSeconds:   in.Status.WarmupElapsedSeconds,
		WarmupRemainingSeconds: in.Status.WarmupRemainingSeconds,
	}

	if in.Status.PumpFlow != nil && in.SensorSnap == nil {
		ms.PumpFlow = &pumpFlow
	}
	if in.SensorSnap != nil {
		s := in.SensorSnap
		ms.PumpFlow = &pumpFlow
		weightFlow := s.WeightFlow
		ms.WeightFlow = &weightFlow
		waterTemp := s.WaterTemperature
		ms.WaterTemperature = &waterTemp
		ms.BoilerState = &s.BoilerState
		ms.ValveState = &s.ValveState
		ms.SteamValveState = &s.SteamValveState
		ms.ValveBState = &s.ValveBState
		ms.SteamBoilerRelayState = &s.SteamBoilerRelayState
	}
	if in.SysState != nil {
		s := in.SysState
		ms.ThermocoupleFaulted = &s.ThermocoupleFaulted
		reason := s.ThermocoupleFaultReason
		ms.ThermocoupleFaultReason = &reason
		ms.PressureSensorFaulted = &s.PressureSensorFaulted
		presReason := s.PressureSensorFaultReason
		ms.PressureSensorFaultReason = &presReason
	}

	return DeriveResult{
		IsBrewing:     isBrewing,
		IsSteaming:    isSteaming,
		IsFlushing:    isFlushing,
		IsDescaling:   isDescaling,
		ProfileName:   profileName,
		MachineStatus: ms,
	}
}

func nonEmptyOrNil(s *string) *string {
	if s == nil || *s == "" {
		return nil
	}
	return s
}

// isStillWarm is pure over the three fields it actually reads (currentTemp,
// switchOnAt, switchOffAt) rather than a whole RuntimeState, so
// RuntimeState.IsStillWarm can call it while already holding its own lock.
func isStillWarm(currentTemp *float64, switchOnAt, switchOffAt *int64, nowMs int64) bool {
	var offMs int64
	if switchOffAt != nil {
		offMs = nowMs - *switchOffAt
	}
	coldOff := offMs >= warmOffMaxDur.Milliseconds()
	if currentTemp != nil {
		return *currentTemp > warmTempMin && !coldOff
	}
	return switchOnAt != nil && !coldOff
}
