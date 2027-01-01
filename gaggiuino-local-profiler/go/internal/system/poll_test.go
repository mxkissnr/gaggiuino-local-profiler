package system

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/ha"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines/proto"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/sse"
)

// TestPollViaGaggiuinoStatus_MachineReachable is the #655 regression test:
// a powered-off/unreachable machine must be distinguishable from an
// idle-but-reachable one via machineReachable (false vs. true), not both
// collapsing to the same "isLive: false" shape.
func TestPollViaGaggiuinoStatus_MachineReachable(t *testing.T) {
	fake := &fakeAdapter{}
	fake.setStatus(okStatus(t, `{"waterLevel":80,"upTime":1234}`, 93.5, 94, 9, 18.2, false, "Espresso", 1), nil)
	p, _ := newTestPoller(t, fake)

	p.pollViaGaggiuinoStatus(context.Background())
	ld := p.LiveData()
	if ld.MachineReachable == nil || !*ld.MachineReachable {
		t.Fatalf("MachineReachable = %v, want true after a successful poll", ld.MachineReachable)
	}
	if ld.IsLive {
		t.Errorf("IsLive = true, want false (machine not brewing)")
	}

	fake.setStatus(machinesStatusZero(), errBoom)
	p.pollViaGaggiuinoStatus(context.Background())
	ld = p.LiveData()
	if ld.MachineReachable == nil || *ld.MachineReachable {
		t.Fatalf("MachineReachable = %v, want false after a failed poll", ld.MachineReachable)
	}
	// #655: still must NOT look identical to "isLive: false, reachable" —
	// the whole point of this field.
	if ld.IsLive {
		t.Errorf("IsLive = true, want false while unreachable")
	}
}

// TestPollViaGaggiuinoStatus_NoHostConfigured_SkipsCleanly covers #718: an
// unconfigured host must never flip machineReachable at all (stays nil, not
// false) — a false machineReachable specifically claims "this host was
// contacted and didn't answer," which isn't true when there's no host to
// contact.
func TestPollViaGaggiuinoStatus_NoHostConfigured_SkipsCleanly(t *testing.T) {
	sqlDB := newTestDB(t)
	registry := newRegistryForTest(t, sqlDB)
	hub := newHubForTest()
	haClient := newDisabledHAClient()
	poller := NewPoller(registry, fakeAdapterProvider{adapter: &fakeAdapter{}}, hub, haClient)

	poller.pollViaGaggiuinoStatus(context.Background())
	ld := poller.LiveData()
	if ld.MachineReachable != nil {
		t.Fatalf("MachineReachable = %v, want nil (never checked) when no host is configured", *ld.MachineReachable)
	}
}

// TestMachineStatus_AvailableAndStale exercises GET /api/machine/status'
// two booleans across a poll cycle.
func TestMachineStatus_AvailableAndStale(t *testing.T) {
	fake := &fakeAdapter{}
	fake.setStatus(okStatus(t, `{}`, 93.5, 94, 9, 18.2, false, "Espresso", 1), nil)
	p, sqlDB := newTestPoller(t, fake)
	demo := NewDemoService(sqlDB, nil, nil)
	h := NewHandlers(p, demo, testAPIToken)
	mux := newSystemMux(h)

	// Before any poll: available:false.
	rec := doGet(mux, "/api/machine/status")
	body := decodeMap(t, rec.Body.Bytes())
	if body["available"] != false {
		t.Fatalf("available = %v, want false before any poll", body["available"])
	}

	p.pollViaGaggiuinoStatus(context.Background())
	rec = doGet(mux, "/api/machine/status")
	body = decodeMap(t, rec.Body.Bytes())
	if body["available"] != true {
		t.Fatalf("available = %v, want true after a poll", body["available"])
	}
	if body["stale"] != false {
		t.Fatalf("stale = %v, want false right after a fresh poll", body["stale"])
	}
	if body["temperature"] != 93.5 {
		t.Errorf("temperature = %v, want 93.5", body["temperature"])
	}

	// Force staleness by backdating updatedAt directly on the runtime.
	snap := p.Runtime().Get()
	backdated := *snap.MachineStatus
	backdated.UpdatedAt = time.Now().UnixMilli() - 11_000
	p.Runtime().SetMachineStatus(&backdated)
	rec = doGet(mux, "/api/machine/status")
	body = decodeMap(t, rec.Body.Bytes())
	if body["stale"] != true {
		t.Fatalf("stale = %v, want true once updatedAt is >10s old", body["stale"])
	}
}

// TestBrewAccumulation_LiveDataDatapoints exercises the isBrewing
// start/accumulate/stop cycle that feeds GET /api/live/data's datapoints.
func TestBrewAccumulation_LiveDataDatapoints(t *testing.T) {
	fake := &fakeAdapter{}
	p, _ := newTestPoller(t, fake)

	fake.setStatus(okStatus(t, `{}`, 93, 94, 9, 5, true, "Test Profile", 1), nil)
	p.pollViaGaggiuinoStatus(context.Background())
	ld := p.LiveData()
	if !ld.IsLive {
		t.Fatal("expected IsLive=true once brewSwitchState flips true")
	}
	if ld.ProfileName != "Test Profile" {
		t.Errorf("ProfileName = %q, want Test Profile", ld.ProfileName)
	}
	if ld.Datapoints == nil || len(ld.Datapoints.TimeInShot) != 1 {
		t.Fatalf("expected exactly one datapoint after the first brewing poll, got %+v", ld.Datapoints)
	}
	seqBeforeStop := ld.Seq

	fake.setStatus(okStatus(t, `{}`, 93, 94, 9, 9, true, "Test Profile", 1), nil)
	p.pollViaGaggiuinoStatus(context.Background())
	ld = p.LiveData()
	if len(ld.Datapoints.TimeInShot) != 2 {
		t.Fatalf("expected two datapoints after the second brewing poll, got %d", len(ld.Datapoints.TimeInShot))
	}

	fake.setStatus(okStatus(t, `{}`, 93, 94, 0, 9, false, "Test Profile", 1), nil)
	p.pollViaGaggiuinoStatus(context.Background())
	ld = p.LiveData()
	if ld.IsLive {
		t.Fatal("expected IsLive=false once brewSwitchState flips false")
	}
	if ld.Seq != seqBeforeStop+1 {
		t.Errorf("Seq = %d, want %d (incremented on brew finish)", ld.Seq, seqBeforeStop+1)
	}
}

// TestCheckAndApplyMachinePower_NoHAToken_StartsLivePollingAnyway is the
// #901 code-review regression test for finding #1: checkAndApplyMachinePower
// early-exits (and ensures live polling is running) on `!entity || !HA_TOKEN`,
// not just `!entity`. A switch entity configured but no HA token available must
// still start live polling — the bug this used to have fell through to
// GetSwitchState instead, which always returns nil when no token is configured
// (ha/client.go's `!c.enabled()` guard), so isOn stayed nil and
// startLivePolling was never reached for the entire process lifetime.
func TestCheckAndApplyMachinePower_NoHAToken_StartsLivePollingAnyway(t *testing.T) {
	fake := &fakeAdapter{}
	fake.setStatus(okStatus(t, `{}`, 93, 94, 9, 5, false, "Espresso", 1), nil)
	sqlDB := newTestDB(t)
	haClient := newDisabledHAClient() // no SUPERVISOR_TOKEN/GLP_HA_URL -- Enabled() == false
	p := newTestPollerWithHA(t, fake, sqlDB, haClient, "switch.machine")

	if p.livePollActive() {
		t.Fatal("precondition failed: live polling already active")
	}
	if err := p.checkAndApplyMachinePower(context.Background()); err != nil {
		t.Fatalf("checkAndApplyMachinePower: %v", err)
	}
	if !p.livePollActive() {
		t.Fatal("expected live polling to start despite a configured switch entity, because no HA token is configured")
	}
}

// TestBuildLiveDataResponse_NoDataRaceWithConcurrentPollTick is the #901
// code-review regression test for finding #2: buildLiveDataResponse used to
// return a pointer straight into the lock-guarded liveAccum.datapoints
// struct, which pollTick keeps appending to under its own, separately
// re-acquired lock. A caller holding onto that returned LiveData (this
// package's emitLiveSnapshot -> a Hub subscriber's buffered channel ->
// json.Marshal, arbitrarily later — see internal/sse.Handler.send) raced
// with the next tick's writes. Run with `go test -race`: this test only
// proves anything under -race — without the fix in buildLiveDataResponse,
// it fails with a DATA RACE report; with the fix (a deep copy taken under
// lock), it passes clean.
func TestBuildLiveDataResponse_NoDataRaceWithConcurrentPollTick(t *testing.T) {
	fake := &fakeAdapter{}
	p, _ := newTestPoller(t, fake)

	stop := make(chan struct{})
	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()
		weight := 0.0
		for {
			select {
			case <-stop:
				return
			default:
			}
			weight++
			fake.setStatus(okStatus(t, `{}`, 93, 94, 9, weight, true, "Test Profile", 1), nil)
			p.pollViaGaggiuinoStatus(context.Background())
		}
	}()

	for i := 0; i < 200; i++ {
		ld := p.LiveData()
		if _, err := json.Marshal(ld); err != nil {
			t.Errorf("json.Marshal(LiveData): %v", err)
		}
	}

	close(stop)
	wg.Wait()
}

// #2689: the live curve of a shot carries the water temperature, like the
// saved shot, and falls back to the boiler sensor when none is reported.
func TestLiveData_BrewShowsWaterTemperature(t *testing.T) {
	for _, tc := range []struct {
		name string
		snap *proto.SensorStateSnapshotDto
		want int
	}{
		{"water reported", &proto.SensorStateSnapshotDto{Temperature: 106.2, WaterTemperature: 93, BrewActive: true}, 930},
		{"water not reported", &proto.SensorStateSnapshotDto{Temperature: 106.2, BrewActive: true}, 1062},
		{"no live snapshot", nil, 1062},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeAdapter{}
			p, _ := newTestPoller(t, fake)
			fake.setStatus(okStatus(t, `{}`, 106.2, 93, 9, 10, true, "Test Profile", 1), nil)
			fake.setLive(tc.snap, nil)
			p.pollViaGaggiuinoStatus(context.Background())
			p.pollViaGaggiuinoStatus(context.Background())

			ld := p.LiveData()
			if ld.Datapoints == nil || len(ld.Datapoints.Temperature) == 0 {
				t.Fatal("no live datapoints during a brew")
			}
			if got := ld.Datapoints.Temperature[0]; got != tc.want {
				t.Fatalf("live temperature = %d tenths, want %d", got, tc.want)
			}
		})
	}
}

// TestLiveData_IdleStatsAlwaysPresent is the #908 regression test: the
// idle payload exposes current temperature/target, pressure and water
// level even when nothing is brewing, sourced from the per-tick
// machineStatus (no extra sensor calls).
func TestLiveData_IdleStatsAlwaysPresent(t *testing.T) {
	fake := &fakeAdapter{}
	p, sqlDB := newTestPoller(t, fake)

	// Enable water sensor on the default machine so wl is parsed.
	reg := machines.NewRegistry(sqlDB)
	hasWater := true
	if _, err := reg.UpdateMachine(1, machines.MachineInput{HasWaterSensor: &hasWater}, nil); err != nil {
		t.Fatalf("UpdateMachine: %v", err)
	}

	// Before any poll: idle stats are null (no machineStatus yet).
	ld := p.LiveData()
	if ld.Temperature != nil || ld.WaterLevel != nil {
		t.Fatalf("expected nil idle stats before first poll, got temp=%v water=%v", ld.Temperature, ld.WaterLevel)
	}

	// GaggiMate sends "wl" only when sensor is present. hasWaterSensor=true
	// above gates parsing so wl=72 is read and nil is returned when absent.
	fake.setStatus(okStatus(t, `{"wl":72}`, 93.5, 94, 6.2, 0, false, "Espresso", 1), nil)
	p.pollViaGaggiuinoStatus(context.Background())
	ld = p.LiveData()
	if ld.IsLive {
		t.Fatal("IsLive should be false while idle")
	}
	if ld.Temperature == nil || *ld.Temperature != 93.5 {
		t.Errorf("Temperature = %v, want 93.5", ld.Temperature)
	}
	if ld.TargetTemperature == nil || *ld.TargetTemperature != 94 {
		t.Errorf("TargetTemperature = %v, want 94", ld.TargetTemperature)
	}
	if ld.Pressure == nil || *ld.Pressure != 6.2 {
		t.Errorf("Pressure = %v, want 6.2", ld.Pressure)
	}
	if ld.WaterLevel == nil || *ld.WaterLevel != 72 {
		t.Errorf("WaterLevel = %v, want 72", ld.WaterLevel)
	}
	// #2511: no power on a machine that reports none, else its load.
	if ld.PowerW != nil {
		t.Errorf("PowerW = %v, want nil", *ld.PowerW)
	}
	fake.setStatus(okStatus(t, `{"livePowerWatts":1304.4}`, 93.5, 94, 6.2, 0, false, "Espresso", 1), nil)
	p.pollViaGaggiuinoStatus(context.Background())
	if ld = p.LiveData(); ld.PowerW == nil || *ld.PowerW != 1304.4 {
		t.Errorf("PowerW = %v, want 1304.4", ld.PowerW)
	}
}

// TestSteamFlushLiveSessions is the #908 regression test for
// state.steamAccum/flushAccum: a steam session starts/accumulates/stops
// mirroring the brew accumulator, guarded by the brewing>steaming>flushing
// priority.
func TestSteamFlushLiveSessions(t *testing.T) {
	fake := &fakeAdapter{}
	p, _ := newTestPoller(t, fake)

	// Steam on via live SensorSnap.SteamActive.
	fake.setStatus(okStatus(t, `{}`, 130, 135, 1.5, 0, false, "Espresso", 1), nil)
	fake.setLive(&proto.SensorStateSnapshotDto{Temperature: 130, SteamActive: true}, nil)
	p.pollViaGaggiuinoStatus(context.Background())
	ld := p.LiveData()
	if !ld.IsSteaming {
		t.Fatal("expected IsSteaming=true once SensorSnap.SteamActive flips true")
	}
	if ld.SteamDatapoints == nil || len(ld.SteamDatapoints.TimeInMode) != 1 {
		t.Fatalf("expected one steam datapoint, got %+v", ld.SteamDatapoints)
	}
	if ld.IsLive || ld.IsFlushing {
		t.Error("steam session must not set IsLive/IsFlushing")
	}
	steamSeqBefore := ld.SteamSeq

	p.pollViaGaggiuinoStatus(context.Background())
	if ld = p.LiveData(); len(ld.SteamDatapoints.TimeInMode) != 2 {
		t.Fatalf("expected two steam datapoints after second poll, got %d", len(ld.SteamDatapoints.TimeInMode))
	}

	// Steam off.
	fake.setLive(&proto.SensorStateSnapshotDto{Temperature: 120, SteamActive: false}, nil)
	p.pollViaGaggiuinoStatus(context.Background())
	ld = p.LiveData()
	if ld.IsSteaming {
		t.Fatal("expected IsSteaming=false once SteamActive flips false")
	}
	if ld.SteamSeq != steamSeqBefore+1 {
		t.Errorf("SteamSeq = %d, want %d (incremented on steam finish)", ld.SteamSeq, steamSeqBefore+1)
	}

	// Flush via SysState.OperationMode == FLUSH.
	fake.setLive(nil, &proto.SystemStateDto{OperationMode: proto.ModeFlush})
	p.pollViaGaggiuinoStatus(context.Background())
	ld = p.LiveData()
	if !ld.IsFlushing || ld.FlushDatapoints == nil || len(ld.FlushDatapoints.TimeInMode) != 1 {
		t.Fatalf("expected a flush session to start, got IsFlushing=%v dp=%+v", ld.IsFlushing, ld.FlushDatapoints)
	}

	// Brewing wins over a concurrently-true steam signal (priority guard).
	fake.setStatus(okStatus(t, `{}`, 93, 94, 9, 2, true, "Espresso", 1), nil)
	fake.setLive(&proto.SensorStateSnapshotDto{Temperature: 93, BrewActive: true, SteamActive: true}, nil)
	p.pollViaGaggiuinoStatus(context.Background())
	ld = p.LiveData()
	if !ld.IsLive {
		t.Fatal("expected IsLive=true (brew)")
	}
	if ld.IsSteaming {
		t.Error("steam session must not start while brewing (brewing > steaming priority)")
	}
}

// TestDescaleLiveSession is the #983 regression test for
// state.descaleAccum: a descale session starts/accumulates/stops mirroring
// the steam/flush accumulators, guarded by the
// brewing>steaming>flushing>descaling priority.
func TestDescaleLiveSession(t *testing.T) {
	fake := &fakeAdapter{}
	p, _ := newTestPoller(t, fake)

	// Descale via SysState.OperationMode == DESCALE.
	fake.setStatus(okStatus(t, `{}`, 93, 94, 1.5, 0, false, "Espresso", 1), nil)
	fake.setLive(nil, &proto.SystemStateDto{OperationMode: proto.ModeDescale})
	p.pollViaGaggiuinoStatus(context.Background())
	ld := p.LiveData()
	if !ld.IsDescaling {
		t.Fatal("expected IsDescaling=true once SysState.OperationMode flips to DESCALE")
	}
	if ld.DescaleDatapoints == nil || len(ld.DescaleDatapoints.TimeInMode) != 1 {
		t.Fatalf("expected one descale datapoint, got %+v", ld.DescaleDatapoints)
	}
	if ld.IsLive || ld.IsSteaming || ld.IsFlushing {
		t.Error("descale session must not set IsLive/IsSteaming/IsFlushing")
	}
	descaleSeqBefore := ld.DescaleSeq

	p.pollViaGaggiuinoStatus(context.Background())
	if ld = p.LiveData(); len(ld.DescaleDatapoints.TimeInMode) != 2 {
		t.Fatalf("expected two descale datapoints after second poll, got %d", len(ld.DescaleDatapoints.TimeInMode))
	}

	// Descale off.
	fake.setLive(nil, &proto.SystemStateDto{OperationMode: proto.ModeBrewAuto})
	p.pollViaGaggiuinoStatus(context.Background())
	ld = p.LiveData()
	if ld.IsDescaling {
		t.Fatal("expected IsDescaling=false once OperationMode leaves DESCALE")
	}
	if ld.DescaleSeq != descaleSeqBefore+1 {
		t.Errorf("DescaleSeq = %d, want %d (incremented on descale finish)", ld.DescaleSeq, descaleSeqBefore+1)
	}

	// Flushing wins over a concurrently-true descale signal (priority guard).
	fake.setLive(nil, &proto.SystemStateDto{OperationMode: proto.ModeFlush})
	p.pollViaGaggiuinoStatus(context.Background())
	ld = p.LiveData()
	if !ld.IsFlushing {
		t.Fatal("expected IsFlushing=true (flush)")
	}
	if ld.IsDescaling {
		t.Error("descale session must not start while flushing/steaming/brewing take priority")
	}
}

// TestStopLivePolling_ClearsDescaleAccum covers stopLivePolling's #983
// descale accumulator reset.
func TestStopLivePolling_ClearsDescaleAccum(t *testing.T) {
	fake := &fakeAdapter{}
	fake.setStatus(okStatus(t, `{}`, 93, 94, 1.5, 0, false, "Espresso", 1), nil)
	fake.setLive(nil, &proto.SystemStateDto{OperationMode: proto.ModeDescale})
	p, _ := newTestPoller(t, fake)

	p.startLivePolling() // stopLivePolling only resets accumulators when a ticker is active
	p.pollViaGaggiuinoStatus(context.Background())
	if !p.LiveData().IsDescaling {
		t.Fatal("precondition: expected a live descale session")
	}
	p.stopLivePolling()
	if p.LiveData().IsDescaling {
		t.Fatal("expected descale session cleared after stopLivePolling")
	}
}

// TestStopLivePolling_ClearsSteamFlushAccum covers stopLivePolling's #908
// steam/flush accumulator reset.
func TestStopLivePolling_ClearsSteamFlushAccum(t *testing.T) {
	fake := &fakeAdapter{}
	fake.setStatus(okStatus(t, `{}`, 130, 135, 1.5, 0, false, "Espresso", 1), nil)
	fake.setLive(&proto.SensorStateSnapshotDto{Temperature: 130, SteamActive: true}, nil)
	p, _ := newTestPoller(t, fake)

	p.startLivePolling() // stopLivePolling only resets accumulators when a ticker is active
	p.pollViaGaggiuinoStatus(context.Background())
	if !p.LiveData().IsSteaming {
		t.Fatal("precondition: expected a live steam session")
	}
	p.stopLivePolling()
	if p.LiveData().IsSteaming {
		t.Fatal("expected steam session cleared after stopLivePolling")
	}
}

// TestStopLivePolling_ForcesUnreachableFalse covers stopLivePolling's #655
// unconditional machineReachable=false flip.
func TestStopLivePolling_ForcesUnreachableFalse(t *testing.T) {
	fake := &fakeAdapter{}
	fake.setStatus(okStatus(t, `{}`, 93, 94, 9, 5, false, "Espresso", 1), nil)
	p, _ := newTestPoller(t, fake)

	p.pollViaGaggiuinoStatus(context.Background())
	if ld := p.LiveData(); ld.MachineReachable == nil || !*ld.MachineReachable {
		t.Fatalf("precondition failed: expected reachable=true, got %v", ld.MachineReachable)
	}

	p.stopLivePolling()
	ld := p.LiveData()
	if ld.MachineReachable == nil || *ld.MachineReachable {
		t.Fatalf("MachineReachable = %v, want false after stopLivePolling", ld.MachineReachable)
	}
}

// fakeLiveTransport is the #1447 regression seam: it records the
// isDefaultMachine argument each getter receives and echoes that argument back
// as the "MQTT is active" bool, so a poller that asks for MQTT on a
// non-Gaggiuino default is caught overriding that machine's own live data.
type fakeLiveTransport struct {
	mu      sync.Mutex
	snapArg []bool
	sysArg  []bool
}

func (f *fakeLiveTransport) SensorSnapshot(isDefaultMachine bool) (*proto.SensorStateSnapshotDto, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.snapArg = append(f.snapArg, isDefaultMachine)
	return &proto.SensorStateSnapshotDto{Temperature: 61.5, BrewActive: false}, isDefaultMachine
}

func (f *fakeLiveTransport) SystemState(isDefaultMachine bool) (*proto.SystemStateDto, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sysArg = append(f.sysArg, isDefaultMachine)
	return nil, isDefaultMachine
}

func (f *fakeLiveTransport) args() (snap, sys []bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]bool(nil), f.snapArg...), append([]bool(nil), f.sysArg...)
}

// TestPollViaGaggiuinoStatus_MQTTOnlyForGaggiuinoDefault is the #1447
// regression test: the MQTT live-data transport must only be consulted for a
// default Gaggiuino. A GaggiMate default reads its own adapter's live data
// (temperature 68.4, brewing) instead of the Gaggiuino MQTT snapshot (61.5,
// not brewing), while a Gaggiuino default still uses that snapshot.
func TestPollViaGaggiuinoStatus_MQTTOnlyForGaggiuinoDefault(t *testing.T) {
	cases := []struct {
		name        string
		machineType string
		wantMQTTArg bool
		wantLive    bool
		wantTemp    float64
	}{
		{
			name:        "gaggimate default reads its own adapter",
			machineType: "gaggimate",
			wantMQTTArg: false,
			wantLive:    true,
			wantTemp:    68.4,
		},
		{
			name:        "gaggiuino default uses the MQTT snapshot",
			machineType: "gaggiuino",
			wantMQTTArg: true,
			wantLive:    false,
			wantTemp:    61.5,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeAdapter{}
			fake.setStatus(okStatus(t, `{}`, 68.4, 94, 9, 0, true, "x", 1), nil)
			p, sqlDB := newTestPoller(t, fake)

			registry := machines.NewRegistry(sqlDB)
			if _, err := registry.UpdateMachine(1, machines.MachineInput{Type: &tc.machineType}, nil); err != nil {
				t.Fatalf("UpdateMachine(type=%s): %v", tc.machineType, err)
			}
			lt := &fakeLiveTransport{}
			p.SetLiveTransport(lt)

			p.pollViaGaggiuinoStatus(context.Background())

			snapArgs, sysArgs := lt.args()
			if len(snapArgs) != 1 || snapArgs[0] != tc.wantMQTTArg {
				t.Fatalf("SensorSnapshot called with %v, want [%v]", snapArgs, tc.wantMQTTArg)
			}
			if len(sysArgs) != 1 || sysArgs[0] != tc.wantMQTTArg {
				t.Fatalf("SystemState called with %v, want [%v]", sysArgs, tc.wantMQTTArg)
			}
			ld := p.LiveData()
			if ld.IsLive != tc.wantLive {
				t.Errorf("IsLive = %v, want %v", ld.IsLive, tc.wantLive)
			}
			if ld.Temperature == nil || *ld.Temperature != tc.wantTemp {
				t.Errorf("Temperature = %v, want %v", ld.Temperature, tc.wantTemp)
			}
		})
	}
}

// TestPollViaGaggiuinoStatus_StandbySkipsPreheatSampling pins #1498's sampling
// guard: while the runtime is in standby the poll tick records no preheat
// samples, even if a run is somehow still open, so the history never absorbs
// the cold standby period.
func TestPollViaGaggiuinoStatus_StandbySkipsPreheatSampling(t *testing.T) {
	fake := &fakeAdapter{}
	p := newPreheatHistoryPoller(t, fake)

	// Deliberately open a run and flag standby without the transition's close,
	// so the sampling gate is what this test exercises (not the closed run).
	onAt := time.Now().UnixMilli() - 60_000
	p.openPreheatRun(1, onAt)
	p.runtime.SetStandby(true)

	st := okStatus(t, `{"waterLevel":80,"upTime":1234}`, 35.0, 0, 0, 0, false, "", 0)
	st.Standby = true
	fake.setStatus(st, nil)

	p.pollViaGaggiuinoStatus(context.Background())

	runs := p.PreheatHistory()
	if len(runs) == 0 {
		t.Fatal("expected the pre-opened run to still be present")
	}
	if n := len(runs[0].Samples); n != 0 {
		t.Errorf("preheat run has %d samples, want 0 while in standby", n)
	}
}

// TestPollViaGaggiuinoStatus_ErrorClearsStandby pins #1498's review fix: an
// unreachable machine is not in standby, so a poll error clears the runtime
// flag and /api/preheat then reports standby false.
func TestPollViaGaggiuinoStatus_ErrorClearsStandby(t *testing.T) {
	fake := &fakeAdapter{}
	p := newPreheatHistoryPoller(t, fake)

	p.runtime.SetStandby(true)
	fake.setStatus(machinesStatusZero(), errBoom)

	p.pollViaGaggiuinoStatus(context.Background())

	if p.runtime.Get().Standby {
		t.Error("Standby = true, want false after a poll error")
	}
	if p.PreheatStatus().Standby {
		t.Error("PreheatStatus().Standby = true, want false after a poll error")
	}
}

// TestPollViaGaggiuinoStatus_StandbyKeepsTempHistoryEmpty pins #1498's review
// fix: standby readings never enter the temp history, so the poll tick cannot
// accumulate cold standby samples towards a false stability.
func TestPollViaGaggiuinoStatus_StandbyKeepsTempHistoryEmpty(t *testing.T) {
	fake := &fakeAdapter{}
	p := newPreheatHistoryPoller(t, fake)

	p.runtime.SetStandby(true)
	st := okStatus(t, `{"waterLevel":80,"upTime":1234}`, 30.0, 90.0, 0, 0, false, "", 0)
	st.Standby = true
	fake.setStatus(st, nil)

	for i := 0; i < tempStableMin; i++ {
		p.pollViaGaggiuinoStatus(context.Background())
	}

	p.runtime.mu.Lock()
	n := len(p.runtime.tempHistory)
	p.runtime.mu.Unlock()
	if n != 0 {
		t.Errorf("temp history len = %d, want 0 across standby ticks", n)
	}
}

// TestPollViaGaggiuinoStatus_StandbyThenErrorKeepsNoStaleCountdown pins the
// #1498 follow-up: once a session ends in standby, a poll error clears the
// standby flag, but the switch-on time was dropped on the way into standby, so
// buildPreheatResponse (and PreheatInfo) must report a fresh, full countdown
// instead of resurrecting the ended session.
func TestPollViaGaggiuinoStatus_StandbyThenErrorKeepsNoStaleCountdown(t *testing.T) {
	fake := &fakeAdapter{}
	p := newPreheatHistoryPoller(t, fake)
	markLivePollingActive(t, p)

	now := time.Now().UnixMilli()
	p.runtime.SetStandby(true) // the machine was in standby
	p.applyStandbyTransition(p.defaultTarget(), now, false)
	if p.runtime.Get().SwitchOnAt == nil {
		t.Fatal("precondition: waking should stamp a switch-on time")
	}
	p.applyStandbyTransition(p.defaultTarget(), now+12_000, true) // 12s later the machine sleeps

	// Unreachable: pollViaGaggiuinoStatus's error path clears the standby flag.
	fake.setStatus(machinesStatusZero(), errBoom)
	p.pollViaGaggiuinoStatus(context.Background())

	status := p.PreheatStatus()
	if status.Ready {
		t.Error("Ready = true, want false after the session ended in standby")
	}
	if status.Elapsed != 0 {
		t.Errorf("Elapsed = %d, want 0", status.Elapsed)
	}
	wantRemaining := loadPreheatMinutes() * 60
	if status.Remaining != wantRemaining {
		t.Errorf("Remaining = %d, want the full %d", status.Remaining, wantRemaining)
	}
	if ready, mins := p.PreheatInfo(); ready || mins != loadPreheatMinutes() {
		t.Errorf("PreheatInfo() = (%v, %d), want (false, %d)", ready, mins, loadPreheatMinutes())
	}
}

// TestStopLivePolling_StillWarmRestartKeepsClock pins that the #1498 follow-up
// fix is scoped to the standby path: stopLivePolling must keep the switch-on
// time, so a still-warm restart resumes the same countdown rather than
// resetting it to a fresh preheat.
func TestStopLivePolling_StillWarmRestartKeepsClock(t *testing.T) {
	fake := &fakeAdapter{}
	p := newPreheatHistoryPoller(t, fake)
	t.Cleanup(p.stopLivePolling)

	hot := 90.0
	onAt := time.Now().UnixMilli() - 60_000
	p.runtime.SetCurrentTemps(&hot, nil)
	p.runtime.SetSwitchOnAt(&onAt)

	p.startLivePolling()
	p.stopLivePolling()
	if snap := p.runtime.Get(); snap.SwitchOnAt == nil || *snap.SwitchOnAt != onAt {
		t.Fatalf("SwitchOnAt = %v after stopLivePolling, want unchanged %d", snap.SwitchOnAt, onAt)
	}

	p.startLivePolling()
	if !p.runtime.IsStillWarm(time.Now().UnixMilli()) {
		t.Fatal("precondition: the boiler should read as still warm")
	}
	if snap := p.runtime.Get(); snap.SwitchOnAt == nil || *snap.SwitchOnAt != onAt {
		t.Fatalf("SwitchOnAt = %v after a still-warm restart, want the kept %d", snap.SwitchOnAt, onAt)
	}
}

// TestHandleDefaultMachineChange_StartsSessionWhenNewDefaultOn covers #1543:
// switching the default to an already-on machine while live polling runs must
// start a fresh preheat session (switch-on time present, countdown running)
// instead of leaving the countdown stuck at the full window forever.
func TestHandleDefaultMachineChange_StartsSessionWhenNewDefaultOn(t *testing.T) {
	fake := &fakeAdapter{}
	p, sqlDB := newTestPoller(t, fake)
	markLivePollingActive(t, p)

	// Machine B becomes the default while it is already switched on.
	registry := machines.NewRegistry(sqlDB)
	name, typ, host := "Machine B", "gaggiuino", "machine-b.invalid"
	b, err := registry.CreateMachine(machines.MachineInput{Name: &name, Type: &typ, Host: &host})
	if err != nil {
		t.Fatalf("CreateMachine: %v", err)
	}
	if _, err := registry.SetDefaultMachine(b.ID); err != nil {
		t.Fatalf("SetDefaultMachine: %v", err)
	}

	// The stuck state the issue describes: on, but no switch-on time.
	p.runtime.SetMachineOn(true)
	p.runtime.SetSwitchOnAt(nil)

	p.HandleDefaultMachineChange()

	snap := p.runtime.Get()
	if snap.SwitchOnAt == nil {
		t.Fatal("SwitchOnAt = nil after a default switch to an on machine, want a fresh session")
	}
	status := p.PreheatStatus()
	if status.StabilityReady == nil {
		t.Error("StabilityReady = nil, want present (a session is active)")
	}
	if status.Remaining <= 0 {
		t.Errorf("Remaining = %d, want a running countdown", status.Remaining)
	}
}

// TestHandleDefaultMachineChange_OffDefaultStartsSessionOnSwitchOn is the
// #1551 regression test: live polling and the on/standby flags of the previous
// default (a GaggiMate in standby, no switch entity) must not carry over to a
// new default whose HA switch is off. Polling stops, and the later switch-on
// is a real off->on transition that starts a fresh preheat session instead of
// leaving the countdown at the full window.
func TestHandleDefaultMachineChange_OffDefaultStartsSessionOnSwitchOn(t *testing.T) {
	var switchState atomic.Value
	switchState.Store("off")
	haClient := fakeHA(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/states/switch.machine" {
			_ = json.NewEncoder(w).Encode(map[string]string{"state": switchState.Load().(string)})
			return
		}
		t.Errorf("unexpected HA call: %s %s", r.Method, r.URL.Path)
	})
	fake := &fakeAdapter{}
	p := newTestPollerWithHA(t, fake, newTestDB(t), haClient, "switch.machine")
	var c syncCounter
	p.syncFn = c.fn
	markLivePollingActive(t, p)

	// The previous default's leftovers: polling running, on, in standby, an
	// old switch-on time.
	onAt := time.Now().UnixMilli() - 60_000
	p.runtime.SetMachineOn(true)
	p.runtime.SetStandby(true)
	p.runtime.SetSwitchOnAt(&onAt)

	p.HandleDefaultMachineChange()

	if p.livePollActive() {
		t.Fatal("live polling still active after a default switch to a machine whose switch is off")
	}
	if snap := p.runtime.Get(); snap.SwitchOnAt != nil || snap.MachineOn || snap.Standby {
		t.Fatalf("runtime after the switch = on %v, standby %v, switch-on %v; want all cleared", snap.MachineOn, snap.Standby, snap.SwitchOnAt)
	}

	switchState.Store("on")
	if err := p.checkAndApplyMachinePower(context.Background()); err != nil {
		t.Fatalf("checkAndApplyMachinePower: %v", err)
	}
	if !p.livePollActive() {
		t.Fatal("live polling not started after switching the new default on")
	}
	if snap := p.runtime.Get(); snap.SwitchOnAt == nil || *snap.SwitchOnAt == onAt {
		t.Fatalf("SwitchOnAt = %v after switch-on, want a fresh session", snap.SwitchOnAt)
	}
	if status := p.PreheatStatus(); status.Remaining <= 0 {
		t.Errorf("Remaining = %d, want a running countdown", status.Remaining)
	}
}

// TestHandleDefaultMachineChange_StartsPollingWithoutLivePolling pins that a
// default change also works when live polling was off before: a new default
// without a switch entity gets live polling and a fresh session right away.
func TestHandleDefaultMachineChange_StartsPollingWithoutLivePolling(t *testing.T) {
	fake := &fakeAdapter{}
	p, _ := newTestPoller(t, fake)
	t.Cleanup(p.stopLivePolling)

	p.HandleDefaultMachineChange()

	if !p.livePollActive() {
		t.Fatal("live polling not started for a new default without a switch entity")
	}
	if snap := p.runtime.Get(); snap.SwitchOnAt == nil {
		t.Fatal("SwitchOnAt = nil, want a fresh session")
	}
}

// TestMachineKnownOffline pins #1572's "known offline" predicate that lets the
// profiles and firmware-version handlers skip their fetch timeouts: an
// explicitly unreachable poll state, or the default machine with a configured
// switch that reads off. Everything else stays live, including standby (still
// reachable and answering) and unknown non-default machines.
func TestMachineKnownOffline(t *testing.T) {
	setReachable := func(p *Poller, id int64, v bool) {
		p.state.mu.Lock()
		p.state.machine(id).reachable = ptrBool(v)
		p.state.mu.Unlock()
	}
	setSwitch := func(t *testing.T, p *Poller, entity string) {
		t.Helper()
		if _, err := p.registry.UpdateMachine(1, machines.MachineInput{SwitchEntity: &entity}, nil); err != nil {
			t.Fatalf("UpdateMachine: %v", err)
		}
	}

	cases := []struct {
		name  string
		setup func(t *testing.T, p *Poller) int64
		want  bool
	}{
		{
			name: "unreachable poll state",
			setup: func(t *testing.T, p *Poller) int64 {
				setReachable(p, 1, false)
				return 1
			},
			want: true,
		},
		{
			name: "default machine switch off",
			setup: func(t *testing.T, p *Poller) int64 {
				setSwitch(t, p, "switch.gaggia")
				p.runtime.SetMachineOn(false)
				return 1
			},
			want: true,
		},
		{
			name: "default machine switch off but no switch entity",
			setup: func(t *testing.T, p *Poller) int64 {
				p.runtime.SetMachineOn(false)
				return 1
			},
			want: false,
		},
		{
			name: "default machine standby with switch on",
			setup: func(t *testing.T, p *Poller) int64 {
				setSwitch(t, p, "switch.gaggia")
				p.runtime.SetMachineOn(true)
				p.runtime.SetStandby(true)
				return 1
			},
			want: false,
		},
		{
			name: "non-default machine unknown state",
			setup: func(t *testing.T, p *Poller) int64 {
				return addOtherMachine(t, p.registry, "Second", "gaggiuino", "machine2.test", true).ID
			},
			want: false,
		},
		{
			name: "reachable wins over switch off",
			setup: func(t *testing.T, p *Poller) int64 {
				setSwitch(t, p, "switch.gaggia")
				p.runtime.SetMachineOn(false)
				setReachable(p, 1, true)
				return 1
			},
			want: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := newTestPoller(t, &fakeAdapter{})
			t.Cleanup(p.stopLivePolling)
			id := tc.setup(t, p)
			if got := p.MachineKnownOffline(id); got != tc.want {
				t.Errorf("MachineKnownOffline(%d) = %v, want %v", id, got, tc.want)
			}
		})
	}
}

// TestBrewAccumulator_CapsAtMaxLiveAccumPoints is the #1601 regression test: a
// machine stuck reporting "brewing" must not grow the accumulator (and the
// per-tick deep copy + broadcast of it) without bound. Every series stops at
// exactly maxLiveAccumPoints.
func TestBrewAccumulator_CapsAtMaxLiveAccumPoints(t *testing.T) {
	fake := &fakeAdapter{}
	fake.setStatus(okStatus(t, `{}`, 93, 94, 9, 5, true, "Test Profile", 1), nil)
	p, _ := newTestPoller(t, fake)

	for i := 0; i < maxLiveAccumPoints+10; i++ {
		p.pollViaGaggiuinoStatus(context.Background())
	}

	dp := p.LiveData().Datapoints
	if dp == nil {
		t.Fatal("expected the brew accumulator to still be live")
	}
	for name, series := range map[string][]int{
		"timeInShot":        dp.TimeInShot,
		"pressure":          dp.Pressure,
		"temperature":       dp.Temperature,
		"shotWeight":        dp.ShotWeight,
		"weightFlow":        dp.WeightFlow,
		"pumpFlow":          dp.PumpFlow,
		"targetTemperature": dp.TargetTemperature,
	} {
		if len(series) != maxLiveAccumPoints {
			t.Errorf("%s series length = %d, want exactly %d", name, len(series), maxLiveAccumPoints)
		}
	}
}

// TestSteamAccumulator_CapsAtMaxLiveAccumPoints is the #1601 mode-accumulator
// counterpart: a forgotten steam session caps its series the same way.
func TestSteamAccumulator_CapsAtMaxLiveAccumPoints(t *testing.T) {
	fake := &fakeAdapter{}
	fake.setStatus(okStatus(t, `{}`, 130, 135, 1.5, 0, false, "Espresso", 1), nil)
	fake.setLive(&proto.SensorStateSnapshotDto{Temperature: 130, SteamActive: true}, nil)
	p, _ := newTestPoller(t, fake)

	for i := 0; i < maxLiveAccumPoints+10; i++ {
		p.pollViaGaggiuinoStatus(context.Background())
	}

	ld := p.LiveData()
	if !ld.IsSteaming || ld.SteamDatapoints == nil {
		t.Fatal("expected the steam accumulator to still be live")
	}
	for name, series := range map[string][]int{
		"timeInMode":  ld.SteamDatapoints.TimeInMode,
		"pressure":    ld.SteamDatapoints.Pressure,
		"temperature": ld.SteamDatapoints.Temperature,
	} {
		if len(series) != maxLiveAccumPoints {
			t.Errorf("%s series length = %d, want exactly %d", name, len(series), maxLiveAccumPoints)
		}
	}
}

// perMachineAdapters hands every machine its own fake adapter (#2247), so a
// test can drive two machines' readings independently.
type perMachineAdapters map[int64]*fakeAdapter

func (a perMachineAdapters) GetAdapter(m *machines.Machine) (machines.Adapter, error) {
	if f, ok := a[m.ID]; ok {
		return f, nil
	}
	return nil, errBoom
}

// newTwoMachinePoller wires a Poller around the default machine and a second
// Gaggiuino, each answered by its own fake adapter.
func newTwoMachinePoller(t *testing.T) (p *Poller, def, other *machines.Machine, defFake, otherFake *fakeAdapter) {
	t.Helper()
	registry := machines.NewRegistry(newTestDB(t))
	if err := registry.EnsureDefaultMachine(); err != nil {
		t.Fatalf("EnsureDefaultMachine: %v", err)
	}
	host := "fake-machine.invalid"
	if _, err := registry.UpdateMachine(1, machines.MachineInput{Host: &host}, nil); err != nil {
		t.Fatalf("UpdateMachine: %v", err)
	}
	def, err := registry.GetDefaultMachine()
	if err != nil || def == nil {
		t.Fatalf("GetDefaultMachine: %v", err)
	}
	other = addOtherMachine(t, registry, "Second", "gaggiuino", "second-machine.invalid", true)
	defFake, otherFake = &fakeAdapter{}, &fakeAdapter{}
	p = NewPoller(registry, perMachineAdapters{def.ID: defFake, other.ID: otherFake}, newHubForTest(), newDisabledHAClient())
	return p, def, other, defFake, otherFake
}

// TestPollMachine_TwoMachinesKeepOwnLiveState (#2247): two machines brewing
// at once each keep their own accumulator, sequence counter and readings.
func TestPollMachine_TwoMachinesKeepOwnLiveState(t *testing.T) {
	p, def, other, defFake, otherFake := newTwoMachinePoller(t)
	ctx := context.Background()
	defFake.setStatus(okStatus(t, `{}`, 93, 94, 9, 5, true, "Default Profile", 1), nil)
	otherFake.setStatus(okStatus(t, `{}`, 91, 92, 6, 20, true, "Other Profile", 2), nil)
	p.pollMachine(ctx, def)
	p.pollMachine(ctx, other)
	p.pollMachine(ctx, def)

	d := p.buildLiveDataResponseFor(targetOf(def))
	o := p.buildLiveDataResponseFor(targetOf(other))
	if !d.IsLive || d.ProfileName != "Default Profile" || d.Datapoints == nil || len(d.Datapoints.TimeInShot) != 2 || d.MachineID != def.ID {
		t.Fatalf("default machine live data = %+v, want its own brew with 2 samples", d)
	}
	if !o.IsLive || o.ProfileName != "Other Profile" || o.Datapoints == nil || len(o.Datapoints.TimeInShot) != 1 || o.MachineID != other.ID {
		t.Fatalf("other machine live data = %+v, want its own brew with 1 sample", o)
	}
	if o.Datapoints.ShotWeight[0] != 200 || *o.Temperature != 91 || *d.Temperature != 93 {
		t.Errorf("readings mixed up: other weight %d temp %v, default temp %v", o.Datapoints.ShotWeight[0], *o.Temperature, *d.Temperature)
	}

	// The other machine's shot ends while the default machine keeps brewing.
	otherFake.setStatus(okStatus(t, `{}`, 91, 92, 0, 20, false, "Other Profile", 2), nil)
	p.pollMachine(ctx, other)
	o = p.buildLiveDataResponseFor(targetOf(other))
	d = p.LiveData()
	if o.IsLive || o.Seq != 1 {
		t.Errorf("other machine after its shot: isLive=%v seq=%d, want false and 1", o.IsLive, o.Seq)
	}
	if !d.IsLive || d.Seq != 0 || d.MachineID != def.ID {
		t.Errorf("default machine after the other's shot: isLive=%v seq=%d machineId=%d, want still brewing, seq 0", d.IsLive, d.Seq, d.MachineID)
	}
}

// TestPollMachine_OtherMachineSnapshotIsScoped (#2247): a plain subscriber,
// which is what glp-integration is, receives the default machine's snapshot
// and never another machine's.
func TestPollMachine_OtherMachineSnapshotIsScoped(t *testing.T) {
	p, def, other, defFake, otherFake := newTwoMachinePoller(t)
	ctx := context.Background()
	defFake.setStatus(okStatus(t, `{}`, 93, 94, 0, 0, false, "Default Profile", 1), nil)
	otherFake.setStatus(okStatus(t, `{}`, 91, 92, 0, 0, false, "Other Profile", 2), nil)
	sub, cancel := p.hub.Subscribe()
	defer cancel()

	p.pollMachine(ctx, other)
	p.pollMachine(ctx, def)

	select {
	case ev := <-sub:
		ld, ok := ev.Data.(LiveData)
		if ev.Type != sse.EventLiveSnapshot || ev.MachineID != 0 || !ok || ld.MachineID != def.ID {
			t.Fatalf("first event = %+v, want the default machine's unscoped live-snapshot", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for the default machine's snapshot")
	}
	select {
	case ev := <-sub:
		t.Errorf("unexpected extra event %+v (the other machine's snapshot must stay scoped)", ev)
	default:
	}
}

// TestBuildPreheatResponse_CarriesMachineID (#2247): the preheat status names
// the machine it describes.
func TestBuildPreheatResponse_CarriesMachineID(t *testing.T) {
	p, def, other, _, _ := newTwoMachinePoller(t)
	if got := p.buildPreheatResponse().MachineID; got != def.ID {
		t.Errorf("default preheat machineId = %d, want %d", got, def.ID)
	}
	if got := p.buildPreheatResponseFor(targetOf(other)).MachineID; got != other.ID {
		t.Errorf("other preheat machineId = %d, want %d", got, other.ID)
	}
}

// useTempPreheatFiles points the preheat state and history files at a
// throwaway directory: starting or stopping a loop persists both.
func useTempPreheatFiles(t *testing.T) {
	t.Helper()
	useTempPreheatStateFile(t)
	orig := preheatHistoryFile
	preheatHistoryFile = filepath.Join(t.TempDir(), "preheat_history.json")
	t.Cleanup(func() { preheatHistoryFile = orig })
}

// otherLoopActive reports whether machine m's own live loop runs.
func otherLoopActive(p *Poller, m *machines.Machine) bool {
	p.liveMu.Lock()
	defer p.liveMu.Unlock()
	return p.livePollActiveLocked(targetOf(m))
}

// TestReconcileOtherPolling_WatchStartsAndStops (#2247): a connection that
// watches a non-default machine starts that machine's own loop, and the loop
// and its preheat run end when the connection closes.
func TestReconcileOtherPolling_WatchStartsAndStops(t *testing.T) {
	useTempPreheatFiles(t)
	p, _, other, _, otherFake := newTwoMachinePoller(t)
	otherFake.setStatus(okStatus(t, `{}`, 91, 92, 0, 0, false, "Other Profile", 2), nil)
	p.hub.SetWatchListener(p.reconcileOtherPolling)
	t.Cleanup(p.stopAllOtherLivePolling)
	srv := httptest.NewServer(&sse.Handler{Hub: p.hub})
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/api/events?machineId=%d", srv.URL, other.ID), nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()

	waitFor(t, 2*time.Second, func() bool { return otherLoopActive(p, other) })
	cancel()
	waitFor(t, 2*time.Second, func() bool { return !otherLoopActive(p, other) })
	p.preheatHist.mu.Lock()
	open := p.preheatHist.open[other.ID]
	p.preheatHist.mu.Unlock()
	if open != nil {
		t.Errorf("the other machine's preheat run is still open after its watcher left: %+v", open)
	}
}

// TestReconcileOtherPolling_UnwatchedMachineIsNotPolled (#2247): nobody
// watches the other machine and it has no switch, so it gets no loop and no
// live state.
func TestReconcileOtherPolling_UnwatchedMachineIsNotPolled(t *testing.T) {
	useTempPreheatFiles(t)
	p, _, other, _, _ := newTwoMachinePoller(t)
	p.reconcileOtherPolling()
	p.liveMu.Lock()
	loops := len(p.otherLoops)
	p.liveMu.Unlock()
	if loops != 0 {
		t.Errorf("%d other-machine loops run, want none", loops)
	}
	p.state.mu.Lock()
	_, has := p.state.others[other.ID]
	p.state.mu.Unlock()
	if has {
		t.Error("the unwatched machine got live state")
	}
}

// TestApplyOtherMachinePower_SwitchOnStartsPolling (#2247): a non-default
// machine whose own HA switch reads on is polled without a watcher, and its
// loop stops once the switch reads off.
func TestApplyOtherMachinePower_SwitchOnStartsPolling(t *testing.T) {
	useTempPreheatFiles(t)
	var state atomic.Value
	state.Store("on")
	haSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/states/switch.second") {
			fmt.Fprintf(w, `{"state":%q}`, state.Load())
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(haSrv.Close)
	t.Setenv("SUPERVISOR_TOKEN", "")
	t.Setenv("GLP_HA_URL", haSrv.URL)
	t.Setenv("GLP_HA_TOKEN", "test-token")
	p := newTestPollerWithHA(t, &fakeAdapter{}, newTestDB(t), ha.NewClientFromEnv(), "")
	t.Cleanup(p.stopAllOtherLivePolling)
	other := addOtherMachine(t, p.registry, "Second", "gaggiuino", "second-machine.invalid", true)
	sw := "switch.second"
	other, err := p.registry.UpdateMachine(other.ID, machines.MachineInput{SwitchEntity: &sw}, nil)
	if err != nil {
		t.Fatalf("UpdateMachine: %v", err)
	}
	ctx := context.Background()

	p.applyOtherMachinePower(ctx)
	if !otherLoopActive(p, other) {
		t.Fatal("switched-on other machine is not polled")
	}
	state.Store("off")
	p.applyOtherMachinePower(ctx)
	if otherLoopActive(p, other) {
		t.Error("other machine still polled after its switch read off")
	}
}

// TestHandleDefaultMachineChange_DropsNewDefaultsOtherLoop (#2247): the
// machine that becomes the default leaves its own loop and state behind; the
// default loop takes over.
func TestHandleDefaultMachineChange_DropsNewDefaultsOtherLoop(t *testing.T) {
	useTempPreheatFiles(t)
	p, _, other, _, otherFake := newTwoMachinePoller(t)
	otherFake.setStatus(okStatus(t, `{}`, 91, 92, 0, 0, false, "Other Profile", 2), nil)
	t.Cleanup(p.stopLivePolling)
	t.Cleanup(p.stopAllOtherLivePolling)
	p.startOtherLivePolling(other)
	if _, err := p.registry.SetDefaultMachine(other.ID); err != nil {
		t.Fatalf("SetDefaultMachine: %v", err)
	}

	p.HandleDefaultMachineChange()

	if otherLoopActive(p, &machines.Machine{ID: other.ID}) {
		t.Error("the new default still runs its other-machine loop")
	}
	p.state.mu.Lock()
	_, has := p.state.others[other.ID]
	p.state.mu.Unlock()
	if has {
		t.Error("the new default still has other-machine state")
	}
	if !p.livePollActive() {
		t.Error("the default loop did not take over the new default")
	}
}

// TestHandleDefaultMachineChange_ReadyByStaysWithItsMachine (#2247): a
// default change neither moves a pending ready-by target to another machine
// nor drops it; each target stays with the machine it was set for.
func TestHandleDefaultMachineChange_ReadyByStaysWithItsMachine(t *testing.T) {
	useTempPreheatFiles(t)
	p, def, other, _, _ := newTwoMachinePoller(t)
	t.Cleanup(p.stopLivePolling)
	t.Cleanup(p.stopAllOtherLivePolling)
	defAt := time.Now().Add(2 * time.Hour).UnixMilli()
	otherAt := time.Now().Add(3 * time.Hour).UnixMilli()
	p.SetReadyByTarget(targetOf(def), &defAt)
	p.SetReadyByTarget(targetOf(other), &otherAt)
	if _, err := p.registry.SetDefaultMachine(other.ID); err != nil {
		t.Fatalf("SetDefaultMachine: %v", err)
	}

	p.HandleDefaultMachineChange()

	oldDef, err := p.registry.ResolveMachine(&def.ID)
	if err != nil || oldDef == nil || oldDef.IsDefault {
		t.Fatalf("ResolveMachine(old default) = %+v, %v", oldDef, err)
	}
	newDef, err := p.registry.ResolveMachine(&other.ID)
	if err != nil || newDef == nil || !newDef.IsDefault {
		t.Fatalf("ResolveMachine(new default) = %+v, %v", newDef, err)
	}
	if got := p.buildPreheatResponseFor(targetOf(newDef)).ReadyByTargetAt; got == nil || *got != otherAt {
		t.Errorf("new default's readyByTargetAt = %v, want its own %d", got, otherAt)
	}
	if got := p.buildPreheatResponseFor(targetOf(oldDef)).ReadyByTargetAt; got == nil || *got != defAt {
		t.Errorf("old default's readyByTargetAt = %v, want its own %d", got, defAt)
	}
	found := false
	for _, rt := range p.readyByTargets() {
		if rt.id == def.ID && !rt.isDefault {
			found = true
		}
	}
	if !found {
		t.Error("readyByTargets() misses the old default's pending target")
	}
}

// TestLeaseWatch_RenewalKeepsMachinePolled (#2253): a renewed REST watch
// lease outlives its first expiry, and the machine's loop stops once the
// renewed lease runs out.
func TestLeaseWatch_RenewalKeepsMachinePolled(t *testing.T) {
	useTempPreheatFiles(t)
	p, _, other, _, otherFake := newTwoMachinePoller(t)
	otherFake.setStatus(okStatus(t, `{}`, 91, 92, 0, 0, false, "Other Profile", 2), nil)
	t.Cleanup(p.stopAllOtherLivePolling)
	orig := restWatchLease
	restWatchLease = 500 * time.Millisecond
	t.Cleanup(func() { restWatchLease = orig })

	p.leaseWatch(targetOf(other))
	if !otherLoopActive(p, other) {
		t.Fatal("a watch lease did not start polling the machine")
	}
	time.Sleep(300 * time.Millisecond)
	p.leaseWatch(targetOf(other))
	time.Sleep(300 * time.Millisecond)
	if !otherLoopActive(p, other) {
		t.Fatal("machine no longer polled after its first expiry although the lease was renewed")
	}
	deadline := time.Now().Add(3 * time.Second)
	for otherLoopActive(p, other) {
		if time.Now().After(deadline) {
			t.Fatal("machine still polled after the renewed lease ran out")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestLeaseWatch_DefaultMachineTakesNoLease (#2253): reading the default
// machine records no lease and starts no other-machine loop.
func TestLeaseWatch_DefaultMachineTakesNoLease(t *testing.T) {
	p, def, _, _, _ := newTwoMachinePoller(t)
	p.leaseWatch(targetOf(def))
	if got := p.leasedMachines(); len(got) != 0 {
		t.Errorf("leasedMachines() = %v, want none for the default machine", got)
	}
	p.liveMu.Lock()
	n := len(p.otherLoops)
	p.liveMu.Unlock()
	if n != 0 {
		t.Errorf("%d other-machine loops running, want none", n)
	}
}

// TestHandleDefaultMachineChange_ClosesOldDefaultsPreheatRun (#2256): the old
// default's open preheat run ends at the default change instead of staying
// open until that machine's next switch-on, and the new default gets its own
// fresh run.
func TestHandleDefaultMachineChange_ClosesOldDefaultsPreheatRun(t *testing.T) {
	useTempPreheatFiles(t)
	p, def, other, defFake, otherFake := newTwoMachinePoller(t)
	defFake.setStatus(okStatus(t, `{}`, 93, 94, 0, 0, false, "Default Profile", 1), nil)
	otherFake.setStatus(okStatus(t, `{}`, 91, 92, 0, 0, false, "Other Profile", 2), nil)
	t.Cleanup(p.stopLivePolling)
	t.Cleanup(p.stopAllOtherLivePolling)
	p.startLivePolling()
	p.preheatHist.mu.Lock()
	opened := p.preheatHist.open[def.ID] != nil
	p.preheatHist.mu.Unlock()
	if !opened {
		t.Fatal("startLivePolling opened no preheat run for the default machine")
	}
	if _, err := p.registry.SetDefaultMachine(other.ID); err != nil {
		t.Fatalf("SetDefaultMachine: %v", err)
	}
	before := time.Now().UnixMilli()

	p.HandleDefaultMachineChange()
	after := time.Now().UnixMilli()

	p.preheatHist.mu.Lock()
	_, stillOpen := p.preheatHist.open[def.ID]
	var closed []PreheatRun
	for _, r := range p.preheatHist.runs {
		if r.MachineID == def.ID {
			closed = append(closed, r)
		}
	}
	p.preheatHist.mu.Unlock()
	if stillOpen {
		t.Error("the old default's preheat run is still open after the default change")
	}
	if len(closed) != 1 || closed[0].SwitchOffAt == nil || *closed[0].SwitchOffAt < before || *closed[0].SwitchOffAt > after {
		t.Fatalf("old default's closed runs = %+v, want one run switched off at the change (%d..%d)", closed, before, after)
	}

	hist := p.PreheatHistory()
	if len(hist) != 1 || hist[0].MachineID != other.ID || hist[0].SwitchOffAt != nil {
		t.Errorf("new default's history = %+v, want only its own fresh open run", hist)
	}
}

// TestDefaultChange_NoStalePreheatRunID (#2256): the id of the default loop's
// run is consumed when the run closes and cleared when the loop starts without
// opening one, so a later stopLivePolling can never end another machine's run.
func TestDefaultChange_NoStalePreheatRunID(t *testing.T) {
	useTempPreheatFiles(t)
	haClient := fakeHA(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/states/switch.a":
			fmt.Fprint(w, `{"state":"on"}`)
		case "/api/states/switch.b":
			fmt.Fprint(w, `{"state":"off"}`)
		default:
			t.Errorf("unexpected HA call: %s %s", r.Method, r.URL.Path)
		}
	})
	p, def, other, defFake, otherFake := newTwoMachinePoller(t)
	p.ha = haClient
	swA, swB := "switch.a", "switch.b"
	if _, err := p.registry.UpdateMachine(def.ID, machines.MachineInput{SwitchEntity: &swA}, nil); err != nil {
		t.Fatalf("UpdateMachine(%d): %v", def.ID, err)
	}
	other, err := p.registry.UpdateMachine(other.ID, machines.MachineInput{SwitchEntity: &swB}, nil)
	if err != nil {
		t.Fatalf("UpdateMachine(%d): %v", other.ID, err)
	}
	defFake.setStatus(okStatus(t, `{}`, 93, 94, 0, 0, false, "Default Profile", 1), nil)
	otherFake.setStatus(okStatus(t, `{}`, 91, 92, 0, 0, false, "Other Profile", 2), nil)
	t.Cleanup(p.stopLivePolling)
	t.Cleanup(p.stopAllOtherLivePolling)
	runFor := func() int64 {
		p.state.mu.Lock()
		defer p.state.mu.Unlock()
		return p.state.defaultRunFor
	}
	oldRunOpen := func() bool {
		p.preheatHist.mu.Lock()
		defer p.preheatHist.mu.Unlock()
		return p.preheatHist.open[def.ID] != nil
	}

	p.startLivePolling()
	if got := runFor(); got != def.ID {
		t.Fatalf("defaultRunFor after the default loop started = %d, want %d", got, def.ID)
	}

	// The new default's switch is off: the default loop and its session stop.
	if _, err := p.registry.SetDefaultMachine(other.ID); err != nil {
		t.Fatalf("SetDefaultMachine(%d): %v", other.ID, err)
	}
	p.HandleDefaultMachineChange()
	if got := runFor(); got != 0 {
		t.Errorf("defaultRunFor after the default change = %d, want 0 (the run is closed)", got)
	}
	// The old default is still on, its own loop opens a fresh run.
	if !oldRunOpen() {
		t.Fatal("the old default's other-machine loop opened no fresh preheat run")
	}

	// The new default's loop starts on a warm runtime, so it opens no session:
	// no run id may be left behind from the previous default.
	now := time.Now().UnixMilli()
	p.runtime.SetSwitchOnAt(&now)
	p.runtime.SetMachineOn(true)
	p.startLivePolling()
	if got := runFor(); got != 0 {
		t.Fatalf("defaultRunFor after a session-less loop start = %d, want 0", got)
	}
	p.stopLivePolling()
	if !oldRunOpen() {
		t.Error("stopLivePolling closed the old default's own run with a stale run id")
	}

	// A second default change, back to the old default, still closes the right
	// runs and starts a fresh default session.
	if _, err := p.registry.SetDefaultMachine(def.ID); err != nil {
		t.Fatalf("SetDefaultMachine(%d): %v", def.ID, err)
	}
	p.HandleDefaultMachineChange()
	if got := runFor(); got != def.ID {
		t.Errorf("defaultRunFor after the second default change = %d, want %d", got, def.ID)
	}
	if !oldRunOpen() {
		t.Error("the default machine has no open preheat run after the second default change")
	}
}

// captureLog sends the standard logger to a buffer for the rest of the test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })
	return &buf
}

// TestLogLines_PollerNamesTheMachine (#2254): the live poller's log lines
// name the machine as `machine <id> "<name>"`; a machine that no longer
// exists is named by its id alone.
func TestLogLines_PollerNamesTheMachine(t *testing.T) {
	buf := captureLog(t)
	p, _, other, _, otherFake := newTwoMachinePoller(t)
	otherFake.setStatus(okStatus(t, `{}`, 91, 92, 6, 20, true, "Other Profile", 2), nil)

	p.pollMachine(context.Background(), other)

	want := fmt.Sprintf(`system: machine %d "Second": brew started: profile Other Profile`, other.ID)
	if !strings.Contains(buf.String(), want) {
		t.Errorf("log = %q, want a line containing %q", buf.String(), want)
	}
	if got := p.machineTag(9999); got != "machine 9999" {
		t.Errorf("machineTag(unknown) = %q, want %q", got, "machine 9999")
	}
}

// TestLogLines_ReadyBySwitchOnNamesTheMachine (#2254): the power automation's
// ready-by switch-on line names the machine it switched on.
func TestLogLines_ReadyBySwitchOnNamesTheMachine(t *testing.T) {
	buf := captureLog(t)
	p, _, _, other, _ := newTwoMachineHAHandlers(t, "", "switch.second")
	target := time.Now().Add(time.Minute).UnixMilli()
	p.SetReadyByTarget(targetOf(other), &target)

	p.checkReadyByPreheatFor(context.Background(), targetOf(other))

	want := fmt.Sprintf(`system: machine %d "Second": ready-by preheat: switch switch.second -> turn_on`, other.ID)
	if !strings.Contains(buf.String(), want) {
		t.Errorf("log = %q, want a line containing %q", buf.String(), want)
	}
}

// endPollBackoff lets the next poll of machine id run at once, as if its
// #2296 backoff wait had run out.
func endPollBackoff(p *Poller, id int64) {
	p.state.mu.Lock()
	p.state.machine(id).nextPollAfter = 0
	p.state.mu.Unlock()
}

// TestPollMachine_UnreachableLogsOncePerOutage (#2296): a machine that keeps
// failing the same way logs one error line per outage, a new error text logs
// again, and the first good poll logs one recovery line.
func TestPollMachine_UnreachableLogsOncePerOutage(t *testing.T) {
	buf := captureLog(t)
	p, _, other, _, otherFake := newTwoMachinePoller(t)
	ctx := context.Background()
	waitOver := func() { endPollBackoff(p, other.ID) }
	errLines := func() int { return strings.Count(buf.String(), "live poll error") }

	otherFake.setStatus(machines.Status{}, fmt.Errorf("dial tcp: lookup second-machine.invalid: no such host"))
	for i := 0; i < 3; i++ {
		waitOver()
		p.pollMachine(ctx, other)
	}
	if got := errLines(); got != 1 {
		t.Fatalf("error lines after 3 identical failures = %d, want 1; log = %q", got, buf.String())
	}

	otherFake.setStatus(machines.Status{}, fmt.Errorf("dial tcp: connect: connection refused"))
	waitOver()
	p.pollMachine(ctx, other)
	if got := errLines(); got != 2 {
		t.Fatalf("error lines after a new error text = %d, want 2", got)
	}

	otherFake.setStatus(okStatus(t, `{}`, 91, 92, 0, 0, false, "Other Profile", 2), nil)
	waitOver()
	p.pollMachine(ctx, other)
	want := fmt.Sprintf(`system: machine %d "Second": live poll recovered`, other.ID)
	if strings.Count(buf.String(), want) != 1 {
		t.Fatalf("log = %q, want one line %q", buf.String(), want)
	}

	otherFake.setStatus(machines.Status{}, fmt.Errorf("dial tcp: connect: connection refused"))
	p.pollMachine(ctx, other)
	if got := errLines(); got != 3 {
		t.Fatalf("error lines after the next outage = %d, want 3 (same text, new outage)", got)
	}
}

// TestPollMachine_BackoffSkipsTicksAndResets (#2296): after a failed poll the
// machine is not asked again until its backoff wait has run out, the wait
// grows 1, 2, 4, 8, 15, 30 s, and a good poll resets it.
func TestPollMachine_BackoffSkipsTicksAndResets(t *testing.T) {
	for streak, want := range map[int]time.Duration{
		0: 0, 1: time.Second, 2: 2 * time.Second, 3: 4 * time.Second,
		4: 8 * time.Second, 5: 15 * time.Second, 6: 30 * time.Second, 9: 30 * time.Second,
	} {
		if got := pollBackoff(streak); got != want {
			t.Errorf("pollBackoff(%d) = %v, want %v", streak, got, want)
		}
	}

	p, _, other, _, otherFake := newTwoMachinePoller(t)
	ctx := context.Background()
	state := func() (reachable *bool, streak int, next int64) {
		p.state.mu.Lock()
		defer p.state.mu.Unlock()
		ms := p.state.machine(other.ID)
		return ms.reachable, ms.failStreak, ms.nextPollAfter
	}

	otherFake.setStatus(machines.Status{}, fmt.Errorf("dial tcp: connect: connection refused"))
	before := time.Now().UnixMilli()
	p.pollMachine(ctx, other)
	if _, streak, next := state(); streak != 1 || next < before+1000 || next > time.Now().UnixMilli()+1000 {
		t.Fatalf("after one failure: streak %d next %d, want 1 and about now+1s", streak, next)
	}

	// The machine answers again, but the backoff wait is still running: the
	// tick is skipped and the machine stays unreachable.
	otherFake.setStatus(okStatus(t, `{}`, 91, 92, 0, 0, false, "Other Profile", 2), nil)
	p.pollMachine(ctx, other)
	if reachable, streak, _ := state(); reachable == nil || *reachable || streak != 1 {
		t.Fatalf("tick inside the backoff wait: reachable %v streak %d, want false and 1 (skipped)", reachable, streak)
	}

	endPollBackoff(p, other.ID)
	p.pollMachine(ctx, other)
	if reachable, streak, next := state(); reachable == nil || !*reachable || streak != 0 || next != 0 {
		t.Fatalf("after a good poll: reachable %v streak %d next %d, want true, 0, 0", reachable, streak, next)
	}
}

// stopAllOtherLivePolling stops every non-default machine's loop.
func (p *Poller) stopAllOtherLivePolling() {
	p.liveMu.Lock()
	ids := make([]int64, 0, len(p.otherLoops))
	for id := range p.otherLoops {
		ids = append(ids, id)
	}
	p.liveMu.Unlock()
	for _, id := range ids {
		p.stopOtherLivePolling(liveTarget{id: id})
	}
}
