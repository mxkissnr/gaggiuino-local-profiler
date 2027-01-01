package system

import (
	"context"
	"encoding/json"
	"log"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines/proto"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/redact"
)

// pollViaGaggiuinoStatus is adapter-agnostic despite the name:
// adapter.GetStatus dispatches to the right machine adapter, and for a
// GaggiMate default that call reads the persistent evt:status cache
// (gaggimate_live.go, #952) rather than opening a fresh WebSocket every tick
// (PR #947's "GaggiMate WS hammer") —
// GetLiveSensorSnapshot/GetLiveSystemState return nil for GaggiMate, which
// deriveMachineState already tolerates. The #725 reachability-recovery catch-up
// sync and the brew-finished 3s pull are implemented (#953,
// sync_triggers.go); still not implemented (see doc.go) is recordConnectivity()'s
// debug-log summary.
func (p *Poller) pollViaGaggiuinoStatus(ctx context.Context) {
	machine, err := p.registry.GetDefaultMachine()
	if err != nil || machine == nil {
		return
	}
	p.pollMachine(ctx, machine)
}

// pollMachine is one live poll tick for machine (#2247: any machine, not only
// the default one). Every value it accumulates goes into that machine's own
// runtime and slots (liveTarget), so two machines polled at once never
// overwrite each other. The recovery catch-up and the MQTT transport stay
// default-machine only; a finished brew syncs that machine's own shots.
func (p *Poller) pollMachine(ctx context.Context, machine *machines.Machine) {
	t := targetOf(machine)
	rt := p.runtimeFor(t)
	// #718: no host configured anywhere -- skip cleanly, don't request against a
	// placeholder/fallback hostname, and don't touch machineReachable (nil stays
	// nil on this early-return path).
	if strings.TrimSpace(machine.Host) == "" {
		return
	}
	// #2296: after failed polls the machine is asked again only once its
	// backoff wait has run out; the tick in between changes nothing.
	p.state.mu.Lock()
	backedOff := time.Now().UnixMilli() < p.state.machine(machine.ID).nextPollAfter
	p.state.mu.Unlock()
	if backedOff {
		return
	}
	adapter, err := p.adapters.GetAdapter(machine)
	if err != nil {
		return
	}

	// The actual HTTP GET happens one layer down, inside the adapter
	// (internal/machines/gaggiuino_adapter.go for a Gaggiuino default), so this
	// traces the poll tick itself rather than the literal request line. Calling
	// debugLogf directly is safe here despite firing every single pollInterval
	// tick (1s): the check behind it (config.IsDebugLoggingEnabled()) goes through
	// internal/config's shared cache, which now carries its own TTL sized for
	// exactly this hot path (#977 follow-up code review, round 5 -- see
	// internal/config/debuglog.go's debugLoggingCache doc comment), so this no
	// longer needs its own throttling wrapper.
	debugLogf("poll: GET status from %s (%s)", machine.Host, machine.Type)
	status, err := adapter.GetStatus(ctx, machine)
	// The machine-traffic brewing flag is set here, once per poll tick, for every
	// adapter and fallback path: the host is normalized exactly as the counting
	// round tripper keys it, and a failed poll reports not brewing.
	brewingHost, _ := machines.NormalizeMachineHost(machine.Host)
	machines.SetMachineBrewing(brewingHost, err == nil && status.Brewing)
	if err != nil {
		p.state.mu.Lock()
		ms := p.state.machine(machine.ID)
		wasUp := ms.wasReachable == nil || *ms.wasReachable
		reachable := false
		ms.reachable = &reachable
		ms.wasReachable = &reachable
		msg := redact.Redact(err.Error())
		ms.lastError = &msg
		// #1324: an unreachable machine has no machine-control snapshot.
		ms.control = nil
		// #2296: log the failure once per outage and again only when the
		// error changes; wait longer after every failure in a row.
		logIt := wasUp || msg != ms.lastPollError
		ms.lastPollError = msg
		ms.failStreak++
		ms.nextPollAfter = time.Now().Add(pollBackoff(ms.failStreak)).UnixMilli()
		p.state.mu.Unlock()
		// #1498: an unreachable machine is not in standby.
		rt.SetStandby(false)
		if logIt {
			log.Printf("system: %s: live poll error: %v", machineLogTag(machine.ID, machine.Name), err)
		}
		p.emitLiveSnapshotFor(t)
		return
	}

	// #1498: reconcile the machine's own standby signal with the runtime
	// before anything below reads it. A standby GaggiMate is still reachable,
	// so live polling keeps running; without this the time-only preheat
	// countdown starts from startLivePolling and reports "ready" from a cold
	// boiler.
	p.applyStandbyTransition(t, time.Now().UnixMilli(), status.Standby)

	// #1324: refresh the opt-in machine-control snapshot. ControlStateFor
	// reads only the registry cache and one KV row (no network), so it runs
	// outside p.state.mu; a nil result (unsupported adapter, setting off or no
	// connected controller) simply stores null.
	ctrl, _ := machines.ControlStateFor(p.registry, adapter, machine)

	p.state.mu.Lock()
	ms := p.state.machine(machine.ID)
	ms.control = ctrl
	prevReachable := ms.wasReachable
	now := time.Now().UnixMilli()
	markReachableLocked(ms, now)
	reachable := true
	ms.wasReachable = &reachable
	// #2317: a version the status reports refreshes the cache whenever it
	// changes, not only after an unreachable->reachable transition.
	if ver := extractVersion(status.Raw); ver != "" && (ms.version == nil || *ms.version != ver) {
		ms.version = &ver
		log.Printf("system: %s: Gaggiuino firmware (from status): %s", machineLogTag(machine.ID, machine.Name), ver)
	}
	p.state.mu.Unlock()

	if prevReachable != nil && !*prevReachable {
		log.Printf("system: %s: live poll recovered", machineLogTag(machine.ID, machine.Name))
	}

	// #1454: one-off fetch of the machine's firmware-set name, gated to a
	// Gaggiuino (a GaggiMate reports no such setting) and to once per reachable
	// stretch. Runs after the reachability/version bookkeeping above so a
	// markReachableLocked reset is already applied.
	p.maybeFetchFirmwareName(ctx, machine, adapter)
	p.maybeStoreFirmware(ctx, machine)

	// #725: unreachable->reachable recovery with an outstanding sync — catch
	// up now instead of waiting for the next scheduled pull. The scheduled
	// sync already covers every other machine.
	if t.isDefault {
		p.maybeCatchUpAfterRecovery(prevReachable)
	}

	// #608/#1447: MQTT for a Gaggiuino default machine when the Settings toggle
	// selects it, the adapter's WS session otherwise. The Gaggiuino firmware's
	// MQTT topics only ever describe a Gaggiuino, so any other machine type
	// (e.g. a GaggiMate default) reads live data from its own adapter instead
	// of being handed the Gaggiuino snapshot. When MQTT is the active transport
	// its getter is used even if it returns nil (a stale/empty MQTT cache),
	// never falling through to open a WS session.
	mqttEligible := machine.IsDefault && machine.Type == "gaggiuino"
	var sensorSnap *proto.SensorStateSnapshotDto
	var sysState *proto.SystemStateDto
	if p.liveTransport != nil {
		if snap, mqttActive := p.liveTransport.SensorSnapshot(mqttEligible); mqttActive {
			sensorSnap = snap
		} else {
			sensorSnap, _ = adapter.GetLiveSensorSnapshot(ctx, machine)
		}
		if sys, mqttActive := p.liveTransport.SystemState(mqttEligible); mqttActive {
			sysState = sys
		} else {
			sysState, _ = adapter.GetLiveSystemState(ctx, machine)
		}
	} else {
		sensorSnap, _ = adapter.GetLiveSensorSnapshot(ctx, machine)
		sysState, _ = adapter.GetLiveSystemState(ctx, machine)
	}

	rawStatus := rawStatusFrom(status, machine.HasWaterSensor)
	result := deriveMachineState(DeriveInput{
		Status:     rawStatus,
		Now:        now,
		SensorSnap: sensorSnap,
		SysState:   sysState,
	})
	derived := result.MachineStatus
	derived.LivePowerW = rawStatus.LivePowerW
	// #2513: only a machine that reports readinessState can get a state here.
	if state := warmSystemState(&derived, rt.Get().MachineStatus); state != "" {
		derived.SystemState = state
	}
	rt.SetMachineStatus(&derived)
	rt.SetCurrentTemps(zeroToNil(derived.Temperature), zeroToNil(derived.TargetTemperature))

	snap := rt.Get()
	// #2512: the first poll of a run on which the machine's own warm-up
	// countdown reads 0 stamps the run's machine ready time.
	if w := derived.WarmupRemainingSeconds; w != nil && *w == 0 && !snap.Standby {
		p.markMachineWarmupDone(t.id, now)
	}
	if _, _, ok := machineWarmup(&derived, now); ok && !snap.Standby {
		p.markMachineCountdown(t.id)
	}
	// #2512: a machine that reports its warm-up state has a warm-up setting
	// worth reading for ready-by planning (once per reachable stretch).
	if derived.WarmupRemainingSeconds != nil {
		p.maybeFetchWarmupMinutes(ctx, machine, adapter)
	}
	p.recordEnergy(t.id, now, rawStatus.EnergyWh)
	if derived.Temperature > 0 && !result.IsBrewing {
		// #1498: standby readings are cold/idle — never let them into the temp
		// history or the open run's samples.
		if !snap.Standby {
			rt.PushTempHistory(derived.Temperature)
			p.recordPreheatSample(t.id, now, derived.Temperature, derived.TargetTemperature)
		}
		if !snap.Standby && snap.SwitchOnAt != nil && derived.TargetTemperature > 0 &&
			derived.Temperature >= derived.TargetTemperature-2 && rt.IsTempStable() {
			// Record the real stabilisation time before backdating the
			// runtime's SwitchOnAt to "preheat complete". markPreheatStable only
			// stamps the first time, so calling it on every poll is safe.
			p.markPreheatStable(t.id, now)
			// #2536: a running machine countdown decides when the machine is
			// ready; a stable boiler does not end it early.
			if _, remaining, ok := machineWarmup(&derived, now); !ok || remaining == 0 {
				preheatMs := int64(loadPreheatMinutes()) * 60_000
				if now-*snap.SwitchOnAt < preheatMs {
					oldOnAt := *snap.SwitchOnAt
					newOnAt := now - preheatMs
					rt.SetSwitchOnAt(&newOnAt)
					// #2512: on a machine that reports its own countdown the push may
					// already have gone out for this run when the countdown hit 0, before
					// the boiler stabilised. The backdate changes SwitchOnAt, the value
					// the one-per-run latch is keyed on, so carry the latch over: same
					// run, no second push. A new switch-on (or standby wake-up) has a
					// different oldOnAt and re-arms as before.
					if t.isDefault {
						p.state.mu.Lock()
						if p.state.preheatNotifiedFor == oldOnAt {
							p.state.preheatNotifiedFor = newOnAt
						}
						p.state.mu.Unlock()
					}
					rt.SetStabilityReady(true)
					p.savePreheatState()
					log.Printf("system: %s: temperature stable -- preheat marked complete", machineLogTag(machine.ID, machine.Name))
					p.publishPreheat(t)
				}
			}
		}
	} else if result.IsBrewing {
		rt.ClearTempHistory()
	}

	p.state.mu.Lock()
	sl := p.state.slotsLocked(t)
	if result.IsBrewing && sl.liveAccum == nil {
		sl.liveAccum = &liveAccumState{startTime: now, profileName: result.ProfileName, prevWeight: derived.Weight, startWh: rawStatus.EnergyWh, powerAt: now}
		log.Printf("system: %s: brew started: profile %s", machineLogTag(machine.ID, machine.Name), result.ProfileName)
		debugLogf("Brew started detail: brewSwitchState=%v sensorBrewActive=%v upTime=%d",
			rawStatus.Brewing, sensorSnap != nil && sensorSnap.BrewActive, rawStatus.UpTime)
	}
	brewJustFinished := false
	if !result.IsBrewing && sl.liveAccum != nil {
		log.Printf("system: %s: brew finished", machineLogTag(machine.ID, machine.Name))
		debugLogf("Brew finished detail: brewSwitchState=%v sensorBrewActive=%v upTime=%d",
			rawStatus.Brewing, sensorSnap != nil && sensorSnap.BrewActive, rawStatus.UpTime)
		if w, ok := finishBrewEnergy(sl.liveAccum, now, rawStatus.EnergyWh, rawStatus.LivePowerW); ok {
			ms := p.state.machine(machine.ID)
			ms.brewEnergy = appendBrewEnergy(ms.brewEnergy, w)
		}
		sl.liveAccum = nil
		sl.liveSeq++
		brewJustFinished = true
	}
	if result.IsBrewing && sl.liveAccum != nil {
		sl.liveAccum.addPower(now, rawStatus.LivePowerW)
	}
	if result.IsBrewing && sl.liveAccum != nil && !liveAccumFull(sl.liveAccum.datapoints.TimeInShot) {
		acc := sl.liveAccum
		elapsed := elapsedTenths(now, acc.startTime)
		weightFlow := derived.Weight - acc.prevWeight
		if weightFlow < 0 {
			weightFlow = 0
		}
		acc.prevWeight = derived.Weight
		acc.datapoints.TimeInShot = append(acc.datapoints.TimeInShot, elapsed)
		acc.datapoints.Pressure = append(acc.datapoints.Pressure, round10(derived.Pressure))
		// #2689: like the saved shot, show the water temperature; the firmware
		// heats the boiler well above it while brewing. 0 means not reported.
		temperature := derived.Temperature
		if water := derefFloat(derived.WaterTemperature); water > 0 {
			temperature = water
		}
		acc.datapoints.Temperature = append(acc.datapoints.Temperature, round10(temperature))
		acc.datapoints.ShotWeight = append(acc.datapoints.ShotWeight, round10(derived.Weight))
		acc.datapoints.WeightFlow = append(acc.datapoints.WeightFlow, round10(weightFlow))
		acc.datapoints.PumpFlow = append(acc.datapoints.PumpFlow, round10(derefFloat(derived.PumpFlow)))
		acc.datapoints.TargetTemperature = append(acc.datapoints.TargetTemperature, round10(derived.TargetTemperature))
	}

	// #902: steam/flush live sessions -- same start/stop/accumulate shape
	// as the brew block above, with a simpler datapoint set
	// (timeInMode/pressure/temperature only). isBrewing/isSteaming/isFlushing
	// are NOT strictly mutually exclusive at the signal level: sensorSnap
	// .steamActive and sysState.operationMode are cached independently with
	// their own staleness windows, so a mode transition can transiently read
	// two of them true within the same tick. Guard with an explicit
	// priority instead of trusting exclusivity: brewing > steaming > flushing
	// > descaling (#983: descale added last, same lowest-priority reasoning
	// as flushing).
	effectiveSteaming := result.IsSteaming && !result.IsBrewing
	effectiveFlushing := result.IsFlushing && !result.IsBrewing && !result.IsSteaming
	effectiveDescaling := result.IsDescaling && !result.IsBrewing && !result.IsSteaming && !result.IsFlushing

	if effectiveSteaming && sl.steamAccum == nil {
		sl.steamAccum = &modeAccumState{startTime: now}
		log.Printf("system: %s: steam started", machineLogTag(machine.ID, machine.Name))
	}
	if !effectiveSteaming && sl.steamAccum != nil {
		log.Printf("system: %s: steam finished", machineLogTag(machine.ID, machine.Name))
		sl.steamAccum = nil
		sl.steamSeq++
	}
	if effectiveSteaming && sl.steamAccum != nil && !liveAccumFull(sl.steamAccum.datapoints.TimeInMode) {
		acc := sl.steamAccum
		acc.datapoints.TimeInMode = append(acc.datapoints.TimeInMode, elapsedTenths(now, acc.startTime))
		acc.datapoints.Pressure = append(acc.datapoints.Pressure, round10(derived.Pressure))
		acc.datapoints.Temperature = append(acc.datapoints.Temperature, round10(derived.Temperature))
	}

	if effectiveFlushing && sl.flushAccum == nil {
		sl.flushAccum = &modeAccumState{startTime: now}
		log.Printf("system: %s: flush started", machineLogTag(machine.ID, machine.Name))
	}
	if !effectiveFlushing && sl.flushAccum != nil {
		log.Printf("system: %s: flush finished", machineLogTag(machine.ID, machine.Name))
		sl.flushAccum = nil
		sl.flushSeq++
	}
	if effectiveFlushing && sl.flushAccum != nil && !liveAccumFull(sl.flushAccum.datapoints.TimeInMode) {
		acc := sl.flushAccum
		acc.datapoints.TimeInMode = append(acc.datapoints.TimeInMode, elapsedTenths(now, acc.startTime))
		acc.datapoints.Pressure = append(acc.datapoints.Pressure, round10(derived.Pressure))
		acc.datapoints.Temperature = append(acc.datapoints.Temperature, round10(derived.Temperature))
	}

	if effectiveDescaling && sl.descaleAccum == nil {
		sl.descaleAccum = &modeAccumState{startTime: now}
		log.Printf("system: %s: descale started", machineLogTag(machine.ID, machine.Name))
	}
	if !effectiveDescaling && sl.descaleAccum != nil {
		log.Printf("system: %s: descale finished", machineLogTag(machine.ID, machine.Name))
		sl.descaleAccum = nil
		sl.descaleSeq++
	}
	if effectiveDescaling && sl.descaleAccum != nil && !liveAccumFull(sl.descaleAccum.datapoints.TimeInMode) {
		acc := sl.descaleAccum
		acc.datapoints.TimeInMode = append(acc.datapoints.TimeInMode, elapsedTenths(now, acc.startTime))
		acc.datapoints.Pressure = append(acc.datapoints.Pressure, round10(derived.Pressure))
		acc.datapoints.Temperature = append(acc.datapoints.Temperature, round10(derived.Temperature))
	}
	p.state.mu.Unlock()

	// #953: 3s after a brew ends, pull the shot the machine just wrote.
	if brewJustFinished {
		if t.isDefault {
			p.scheduleSyncAfterBrew()
		} else {
			p.scheduleOtherSyncAfterBrew(machine)
		}
	}

	p.emitLiveSnapshotFor(t)
}

// switchEntityOf is defaultSwitchEntity for an already-resolved machine.
func switchEntityOf(m *machines.Machine) string {
	if m == nil || m.SwitchEntity == nil {
		return ""
	}
	return *m.SwitchEntity
}

func round10(v float64) int { return int(v*10 + 0.5) }

// elapsedTenths rounds to tenths-of-a-second precision for timeInShot
// datapoints. It uses math.Round rather than a bare `int(x/100)` truncation:
// truncation toward zero would produce a systematic off-by-one offset against
// shots already recorded with rounded values sharing the same DB (#901 code
// review: 950ms elapsed rounds to 10, truncates to 9).
func elapsedTenths(now, startTime int64) int {
	return int(math.Round(float64(now-startTime) / 100))
}

// liveAccumFull reports whether a live accumulator's per-tick time series has
// reached maxLiveAccumPoints. The poll loop skips the append once it has, so a
// machine stuck in a mode can't grow the series (and the per-tick copy and
// broadcast of it) without bound. Every series of one accumulator is appended
// together, so testing any one of them bounds them all.
func liveAccumFull(series []int) bool {
	return len(series) >= maxLiveAccumPoints
}

func zeroToNil(v float64) *float64 {
	if v == 0 {
		return nil
	}
	return &v
}

// statusObject returns the first element when the machine's status body is a
// JSON array (current Gaggiuino firmware), else the body itself so GaggiMate's
// object payload keeps working. An empty array falls through to the raw body,
// which then decodes to no fields.
func statusObject(raw json.RawMessage) json.RawMessage {
	var arr []json.RawMessage
	if err := json.Unmarshal(raw, &arr); err == nil && len(arr) > 0 {
		return arr[0]
	}
	return raw
}

// rawStatusFrom decodes the two fields machines.Status doesn't already
// carry (waterLevel/upTime) straight off its Raw JSON — the rest come from
// Status's own already-parsed fields. Current Gaggiuino firmware reports its
// status as a one-element JSON array whose values are strings, so the body is
// unwrapped before decoding and each field is read tolerantly (#1149).
// hasWaterSensor gates the GaggiMate-specific `wl` field: GaggiMate always
// sends wl=100 when no ALBA sensor is present, so we only read it when the user
// has explicitly flagged the machine as having one. Gaggiuino sends
// `waterLevel` (not `wl`) and has no such ambiguity, so that field is read
// unconditionally as a fallback.
func rawStatusFrom(s machines.Status, hasWaterSensor bool) RawStatus {
	var m map[string]any
	_ = json.Unmarshal(statusObject(s.Raw), &m)

	intField := func(key string) *int {
		v, ok := jsNumberToInt64(m[key])
		if !ok || v < math.MinInt32 || v > math.MaxInt32 {
			return nil
		}
		n := int(v)
		return &n
	}

	var waterLevel *int
	if hasWaterSensor {
		waterLevel = intField("wl")
	}
	if waterLevel == nil {
		waterLevel = intField("waterLevel")
	}

	upTime := 0
	if v := intField("upTime"); v != nil {
		upTime = *v
	}

	var steamOn bool
	if s.SteamOn != nil {
		steamOn = *s.SteamOn
	}
	systemState, systemErrorCode := machineSystemState(m["sys"])
	return RawStatus{
		WaterLevel:        waterLevel,
		UpTime:            upTime,
		Brewing:           s.Brewing,
		FlushActive:       s.Flushing,
		Temperature:       s.Temperature,
		TargetTemperature: s.TargetTemperature,
		Pressure:          s.Pressure,
		Weight:            derefFloat(s.Weight),
		PumpFlow:          s.PumpFlow,
		ProfileID:         s.ProfileID,
		ProfileName:       s.ProfileName,
		SteamSwitchState:  steamOn,
		Warnings:          activeMachineWarnings(m["warn"]),
		UpdateAvailable:   m["up"] == true,
		SystemState:       systemState,
		SystemErrorCode:   systemErrorCode,

		ReadinessState:         intField("readinessState"),
		WarmupElapsedSeconds:   intField("warmupElapsedSeconds"),
		WarmupRemainingSeconds: intField("warmupRemainingSeconds"),
		EnergyWh:               looseFloatPtr(m["energyWattHours"]),
		LivePowerW:             looseFloatPtr(m["livePowerWatts"]),
	}
}

// activeMachineWarnings extracts the active warning keys from a GaggiMate
// evt:status `warn` array. GaggiMate WebSocketHandler.cpp's addWarnings
// emits one {k, l, a} entry per WarningManager warning: k is the key, l its
// level (0 ignore / 1 warn / 2 error) and a whether it is currently active.
// Keep only entries that are active (a == true) and at least warn-level
// (l >= 1), preserving the firmware's order. A non-array value yields nil.
func activeMachineWarnings(v any) []string {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	var out []string
	for _, e := range arr {
		entry, ok := e.(map[string]any)
		if !ok {
			continue
		}
		k, ok := entry["k"].(string)
		if !ok || k == "" {
			continue
		}
		a, _ := entry["a"].(bool)
		l, _ := entry["l"].(float64)
		if a && l >= 1 {
			out = append(out, k)
		}
	}
	return out
}

// machineSystemStates are the GaggiMate display system states (evt:status
// sys.s, firmware v1.9.0+) the Live tab shows instead of "Machine ready"
// (#2139). "ready" and any value not listed here (a newer firmware's state)
// are left out, so the Live tab keeps its usual title for them.
var machineSystemStates = map[string]bool{
	"starting":   true,
	"waiting":    true,
	"updating":   true,
	"autotuning": true,
	"mismatch":   true,
	"error":      true,
}

// machineSystemState reads a GaggiMate evt:status `sys` object: the state
// when it is one of machineSystemStates, and the controller error code sys.c
// only for "error" and only when it is a positive int32 (else 0). The
// display's free-text message sys.m is never read. A missing or malformed
// sys (every Gaggiuino status) yields "", 0.
func machineSystemState(v any) (string, int) {
	sys, ok := v.(map[string]any)
	if !ok {
		return "", 0
	}
	s, _ := sys["s"].(string)
	if !machineSystemStates[s] {
		return "", 0
	}
	code := 0
	if s == "error" {
		if c, ok := jsNumberToInt64(sys["c"]); ok && c > 0 && c <= math.MaxInt32 {
			code = int(c)
		}
	}
	return s, code
}

func derefFloat(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
}

// extractVersion reads the machine's firmware version from the first present
// of softwareVersion/version/firmware/buildNumber/fw_version/buildDate.
func extractVersion(raw json.RawMessage) string {
	var obj struct {
		SoftwareVersion any `json:"softwareVersion"`
		Version         any `json:"version"`
		Firmware        any `json:"firmware"`
		BuildNumber     any `json:"buildNumber"`
		FwVersion       any `json:"fw_version"`
		BuildDate       any `json:"buildDate"`
	}
	if err := json.Unmarshal(statusObject(raw), &obj); err != nil {
		return ""
	}
	for _, v := range []any{obj.SoftwareVersion, obj.Version, obj.Firmware, obj.BuildNumber, obj.FwVersion, obj.BuildDate} {
		if s := anyToString(v); s != "" {
			return s
		}
	}
	return ""
}

func anyToString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return ""
	}
}
