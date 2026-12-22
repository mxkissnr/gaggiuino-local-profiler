package system

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/ha"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
)

// useTempPreheatStateFile points preheatStateFile at a throwaway file (restored
// on cleanup), the same seam newPreheatHistoryPoller uses for the preheat
// history file.
func useTempPreheatStateFile(t *testing.T) {
	t.Helper()
	orig := preheatStateFile
	preheatStateFile = filepath.Join(t.TempDir(), "preheat_state.json")
	t.Cleanup(func() { preheatStateFile = orig })
}

// writePreheatStateFile writes s verbatim to the (temporary) preheat state
// file, mimicking what a previous run left on disk.
func writePreheatStateFile(t *testing.T, s preheatStateFileShape) {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("marshal preheat state: %v", err)
	}
	if err := os.WriteFile(preheatStateFile, b, 0o644); err != nil {
		t.Fatalf("write preheat state: %v", err)
	}
}

// newPreheatStatePollerWithHA wires a poller around a fake HA server and a
// throwaway preheat state file, so loadPreheatState/checkReadyByPreheat can be
// driven deterministically. The returned counter reports how many HA service
// calls the fake server received.
func newPreheatStatePollerWithHA(t *testing.T, fake *fakeAdapter) (*Poller, *int) {
	t.Helper()
	useTempPreheatStateFile(t)
	calls := 0
	haSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(haSrv.Close)
	t.Setenv("SUPERVISOR_TOKEN", "")
	t.Setenv("GLP_HA_URL", haSrv.URL)
	t.Setenv("GLP_HA_TOKEN", "test-token")
	haClient := ha.NewClientFromEnv()
	return newTestPollerWithHA(t, fake, newTestDB(t), haClient, "switch.machine"), &calls
}

// markLivePollingActive flags live polling as running without spawning the
// ticker goroutine, so applyStandbyTransition tests stay deterministic while
// still exercising its #1498 "live polling must be active" guard.
func markLivePollingActive(t *testing.T, p *Poller) {
	t.Helper()
	p.liveMu.Lock()
	p.liveTicker = time.NewTicker(time.Hour)
	p.liveStop = make(chan struct{})
	p.liveMu.Unlock()
	t.Cleanup(func() {
		p.liveMu.Lock()
		if p.liveTicker != nil {
			p.liveTicker.Stop()
			close(p.liveStop)
			p.liveTicker = nil
		}
		p.liveMu.Unlock()
	})
}

// TestBuildPreheatResponse_ActivePreheat exercises buildPreheatResponse's
// "machine on, mid-preheat" branch — elapsed/remaining/pct must move
// together and stabilityReady must be present (even if false) once a
// switchOnAt exists.
func TestBuildPreheatResponse_ActivePreheat(t *testing.T) {
	fake := &fakeAdapter{}
	p, _ := newTestPoller(t, fake)

	onAt := time.Now().UnixMilli() - 5*60_000 // 5 minutes ago
	p.runtime.SetMachineOn(true)
	p.runtime.SetSwitchOnAt(&onAt)

	status := p.PreheatStatus()
	if status.Ready {
		t.Error("Ready = true, want false (only 5 of 20 default minutes elapsed)")
	}
	if status.Elapsed < 299 || status.Elapsed > 301 {
		t.Errorf("Elapsed = %d, want ~300s", status.Elapsed)
	}
	if status.StabilityReady == nil {
		t.Error("StabilityReady should be present (non-nil) once switchOnAt is set")
	}
	if status.Pct <= 0 || status.Pct >= 1 {
		t.Errorf("Pct = %v, want strictly between 0 and 1", status.Pct)
	}
}

// TestBuildPreheatResponse_ReadyOnceElapsedExceedsPreheatTime.
func TestBuildPreheatResponse_ReadyOnceElapsedExceedsPreheatTime(t *testing.T) {
	fake := &fakeAdapter{}
	p, _ := newTestPoller(t, fake)

	onAt := time.Now().UnixMilli() - 21*60_000 // past the 20-minute default
	p.runtime.SetMachineOn(true)
	p.runtime.SetSwitchOnAt(&onAt)

	status := p.PreheatStatus()
	if !status.Ready {
		t.Error("Ready = false, want true once elapsed exceeds preheatTime")
	}
	if status.Remaining != 0 {
		t.Errorf("Remaining = %d, want 0", status.Remaining)
	}
}

// TestSetReadyByTarget_RoundTrip exercises SetReadyByTarget's
// targetAt -> plannedSwitchOnAt derivation and the null-clears path.
func TestSetReadyByTarget_RoundTrip(t *testing.T) {
	fake := &fakeAdapter{}
	p, _ := newTestPoller(t, fake)

	target := time.Now().UnixMilli() + 30*60_000
	p.SetReadyByTarget(p.defaultTarget(), &target)

	status := p.PreheatStatus()
	if status.ReadyByTargetAt == nil || *status.ReadyByTargetAt != target {
		t.Fatalf("ReadyByTargetAt = %v, want %d", status.ReadyByTargetAt, target)
	}
	wantPlanned := target - int64(loadPreheatMinutes())*60_000
	if status.PlannedSwitchOnAt == nil || *status.PlannedSwitchOnAt != wantPlanned {
		t.Fatalf("PlannedSwitchOnAt = %v, want %d", status.PlannedSwitchOnAt, wantPlanned)
	}

	p.SetReadyByTarget(p.defaultTarget(), nil)
	status = p.PreheatStatus()
	if status.ReadyByTargetAt != nil || status.PlannedSwitchOnAt != nil {
		t.Errorf("expected both fields nil after clearing, got %v / %v", status.ReadyByTargetAt, status.PlannedSwitchOnAt)
	}
}

// TestCheckReadyByPreheat_FiresSwitchOnAndClearsTarget exercises
// _checkReadyByPreheat's one-shot auto turn-on.
func TestCheckReadyByPreheat_FiresSwitchOnAndClearsTarget(t *testing.T) {
	var calledPath string
	haSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calledPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
	}))
	defer haSrv.Close()
	t.Setenv("SUPERVISOR_TOKEN", "")
	t.Setenv("GLP_HA_URL", haSrv.URL)
	t.Setenv("GLP_HA_TOKEN", "test-token")
	haClient := ha.NewClientFromEnv()

	fake := &fakeAdapter{}
	sqlDB := newTestDB(t)
	registryDeps := newTestPollerWithHA(t, fake, sqlDB, haClient, "switch.machine")
	p := registryDeps

	past := time.Now().UnixMilli() - 1000
	p.SetReadyByTarget(p.defaultTarget(), nil) // no-op, ensures clean state
	p.state.mu.Lock()
	target := past + 60_000
	planned := past
	p.state.readyByTargetAt = &target
	p.state.plannedSwitchOnAt = &planned
	p.state.mu.Unlock()

	p.checkReadyByPreheat(context.Background())

	if calledPath != "/api/services/switch/turn_on" {
		t.Fatalf("HA path called = %q, want /api/services/switch/turn_on", calledPath)
	}
	status := p.PreheatStatus()
	if status.ReadyByTargetAt != nil || status.PlannedSwitchOnAt != nil {
		t.Error("expected the ready-by target to be cleared after firing")
	}
}

// TestBuildPreheatResponse_StandbyNoSwitchEntity pins #1498: with no switch
// entity configured, a machine that reports standby must read as off — ready
// false, elapsed 0, standby true — even once the preheat time has elapsed.
func TestBuildPreheatResponse_StandbyNoSwitchEntity(t *testing.T) {
	fake := &fakeAdapter{}
	p, _ := newTestPoller(t, fake)

	onAt := time.Now().UnixMilli() - 21*60_000 // past the 20-minute default
	p.runtime.SetSwitchOnAt(&onAt)
	p.runtime.SetStandby(true)

	status := p.PreheatStatus()
	if status.Ready {
		t.Error("Ready = true, want false while the machine is in standby")
	}
	if status.Elapsed != 0 {
		t.Errorf("Elapsed = %d, want 0 while the machine is in standby", status.Elapsed)
	}
	if !status.Standby {
		t.Error("Standby = false, want true")
	}
}

// TestBuildPreheatResponse_NoSwitchNoStandby_CountdownRuns is the Gaggiuino
// case: with no switch entity and no standby signal, behaviour is unchanged —
// the switchOnAt countdown still drives the response, so a switch-less
// Gaggiuino is not mistaken for "off". Without this, gating on MachineOn (never
// set when no switch entity is configured) would break every switch-less
// install (#1498).
func TestBuildPreheatResponse_NoSwitchNoStandby_CountdownRuns(t *testing.T) {
	fake := &fakeAdapter{}
	p, _ := newTestPoller(t, fake)

	onAt := time.Now().UnixMilli() - 5*60_000 // 5 of the 20 default minutes
	p.runtime.SetMachineOn(false)
	p.runtime.SetStandby(false)
	p.runtime.SetSwitchOnAt(&onAt)

	status := p.PreheatStatus()
	if status.Ready {
		t.Error("Ready = true, want false (5 of 20 minutes elapsed)")
	}
	if status.Standby {
		t.Error("Standby = true, want false")
	}
	if status.Elapsed < 299 || status.Elapsed > 301 {
		t.Errorf("Elapsed = %d, want ~300s (switch-less countdown must still run)", status.Elapsed)
	}
}

// TestApplyStandbyTransition_LeaveResetsClock pins #1498's wake-up path: a cold
// machine leaving standby restarts the preheat clock from now, so the countdown
// begins at zero instead of inheriting the pre-standby switchOnAt.
func TestApplyStandbyTransition_LeaveResetsClock(t *testing.T) {
	fake := &fakeAdapter{}
	p, _ := newTestPoller(t, fake)
	markLivePollingActive(t, p)

	cold := 30.0
	old := int64(0)
	p.runtime.SetCurrentTemps(&cold, nil)
	p.runtime.SetSwitchOnAt(&old)
	p.runtime.SetStandby(true)

	p.applyStandbyTransition(p.defaultTarget(), time.Now().UnixMilli(), false)

	snap := p.runtime.Get()
	if snap.Standby {
		t.Error("Standby = true, want false after leaving standby")
	}
	if snap.SwitchOnAt == nil || time.Now().UnixMilli()-*snap.SwitchOnAt > 2000 {
		t.Errorf("SwitchOnAt = %v, want reset to ~now for a cold machine", snap.SwitchOnAt)
	}
	status := p.PreheatStatus()
	if status.Ready {
		t.Error("Ready = true, want false right after the clock restarts")
	}
	if status.Elapsed < 0 || status.Elapsed > 2 {
		t.Errorf("Elapsed = %d, want ~0 (countdown restarted)", status.Elapsed)
	}
}

// TestApplyStandbyTransition_EnterResetsPreheatState pins the standby-entry
// bookkeeping (#1498): entering standby must mirror the switch-off path — close
// the open preheat run, clear the stability flag and the temp history — so a
// wake-up cannot report stabilityReady from a stale pre-standby session and the
// history is not polluted with cold standby samples.
func TestApplyStandbyTransition_EnterResetsPreheatState(t *testing.T) {
	fake := &fakeAdapter{}
	p := newPreheatHistoryPoller(t, fake)
	markLivePollingActive(t, p)

	onAt := time.Now().UnixMilli() - 5*60_000
	p.runtime.SetSwitchOnAt(&onAt)
	p.openPreheatRun(1, onAt)
	// A sample so this is a run worth recording: an empty one is discarded on
	// standby entry (see TestApplyStandbyTransition_EmptyStartRunDiscarded).
	p.recordPreheatSample(1, onAt+30_000, 92, 92)
	p.runtime.SetStabilityReady(true)
	for i := 0; i < tempStableMin; i++ {
		p.runtime.PushTempHistory(92.0)
	}
	if !p.runtime.IsTempStable() {
		t.Fatal("precondition: temp history should read as stable")
	}

	p.applyStandbyTransition(p.defaultTarget(), time.Now().UnixMilli(), true)

	snap := p.runtime.Get()
	if !snap.Standby {
		t.Error("Standby = false, want true after entering standby")
	}
	if snap.StabilityReady {
		t.Error("StabilityReady = true, want false (stale stability must clear on standby)")
	}
	if snap.SwitchOffAt == nil {
		t.Error("SwitchOffAt = nil, want set on entering standby")
	}
	if p.runtime.IsTempStable() {
		t.Error("temp history should be cleared on entering standby")
	}
	runs := p.PreheatHistory()
	if len(runs) == 0 {
		t.Fatal("expected the open preheat run to be closed and recorded")
	}
	if runs[0].SwitchOffAt == nil {
		t.Error("newest run is still open, want it closed on entering standby")
	}
}

// TestApplyStandbyTransition_WakeHotBoilerStartsNewSession pins the #1498
// review fix: a hot boiler waking from a short standby must still start a new
// preheat session. GaggiMate turns its heater off in standby, so keeping the
// pre-standby clock would understate the warm-up; the old IsStillWarm shortcut
// is gone and ready must read false right after waking.
func TestApplyStandbyTransition_WakeHotBoilerStartsNewSession(t *testing.T) {
	fake := &fakeAdapter{}
	p := newPreheatHistoryPoller(t, fake)
	markLivePollingActive(t, p)

	hot := 90.0
	old := time.Now().UnixMilli() - 30*60_000
	offAt := time.Now().UnixMilli() - 60_000 // 1 minute of standby (< 5)
	p.runtime.SetCurrentTemps(&hot, nil)
	p.runtime.SetSwitchOnAt(&old)
	p.runtime.SetSwitchOffAt(&offAt)
	p.runtime.SetStandby(true)
	if !p.runtime.IsStillWarm(time.Now().UnixMilli()) {
		t.Fatal("precondition: a hot boiler after a short standby should read as still warm")
	}

	before := len(p.PreheatHistory())
	p.applyStandbyTransition(p.defaultTarget(), time.Now().UnixMilli(), false)

	snap := p.runtime.Get()
	if snap.Standby {
		t.Error("Standby = true, want false after leaving standby")
	}
	if snap.SwitchOnAt == nil || *snap.SwitchOnAt == old {
		t.Fatalf("SwitchOnAt = %v, want a fresh value, not the pre-standby %d", snap.SwitchOnAt, old)
	}
	if time.Now().UnixMilli()-*snap.SwitchOnAt > 2000 {
		t.Errorf("SwitchOnAt = %v, want reset to ~now even for a hot boiler", snap.SwitchOnAt)
	}
	runs := p.PreheatHistory()
	if len(runs) <= before {
		t.Fatalf("history len = %d, want a new run opened (was %d)", len(runs), before)
	}
	if runs[0].SwitchOffAt != nil {
		t.Error("newest run should be open right after waking")
	}
	if status := p.PreheatStatus(); status.Ready {
		t.Error("Ready = true, want false right after waking")
	}
}

// TestApplyStandbyTransition_NoLivePollingNoop pins the #1498 review fix:
// applyStandbyTransition must do nothing once live polling has stopped, so a
// late status can never open a run or move the clock after stopLivePolling
// ended the session.
func TestApplyStandbyTransition_NoLivePollingNoop(t *testing.T) {
	fake := &fakeAdapter{}
	p := newPreheatHistoryPoller(t, fake)

	old := time.Now().UnixMilli() - 30*60_000
	p.runtime.SetSwitchOnAt(&old)
	before := len(p.PreheatHistory())

	p.applyStandbyTransition(p.defaultTarget(), time.Now().UnixMilli(), true)

	snap := p.runtime.Get()
	if snap.Standby {
		t.Error("Standby = true, want false (transition must no-op without live polling)")
	}
	if snap.SwitchOnAt == nil || *snap.SwitchOnAt != old {
		t.Errorf("SwitchOnAt = %v, want unchanged %d", snap.SwitchOnAt, old)
	}
	if got := len(p.PreheatHistory()); got != before {
		t.Errorf("history len = %d, want unchanged %d", got, before)
	}
}

// TestApplyStandbyTransition_EmptyStartRunDiscarded pins the #1498 follow-up:
// when the app starts while the GaggiMate is already in standby, the session
// startLivePolling opens is ended by the first standby poll a second later — an
// empty run must be dropped rather than recorded as a one-second history entry.
func TestApplyStandbyTransition_EmptyStartRunDiscarded(t *testing.T) {
	fake := &fakeAdapter{}
	p := newPreheatHistoryPoller(t, fake)
	markLivePollingActive(t, p)

	p.beginPreheatSession(p.defaultTarget(), time.Now().UnixMilli())
	if len(p.PreheatHistory()) != 1 {
		t.Fatal("precondition: the started session should have left an open run")
	}

	p.applyStandbyTransition(p.defaultTarget(), time.Now().UnixMilli(), true)

	if got := len(p.PreheatHistory()); got != 0 {
		t.Fatalf("history len = %d, want 0 (the empty run dropped)", got)
	}
}

// TestApplyStandbyTransition_RunWithSamplesFinalised pins that the discard is
// scoped to empty runs: a session that already recorded a sample is still
// closed and recorded when the machine enters standby.
func TestApplyStandbyTransition_RunWithSamplesFinalised(t *testing.T) {
	fake := &fakeAdapter{}
	p := newPreheatHistoryPoller(t, fake)
	markLivePollingActive(t, p)

	onAt := time.Now().UnixMilli() - 60_000
	p.openPreheatRun(1, onAt)
	p.recordPreheatSample(1, onAt+30_000, 90, 93)

	p.applyStandbyTransition(p.defaultTarget(), time.Now().UnixMilli(), true)

	runs := p.PreheatHistory()
	if len(runs) != 1 {
		t.Fatalf("history len = %d, want the one finalised run", len(runs))
	}
	if runs[0].SwitchOffAt == nil {
		t.Error("run with samples should still be finalised on entering standby")
	}
	if len(runs[0].Samples) != 1 {
		t.Errorf("samples = %d, want the 1 recorded sample kept", len(runs[0].Samples))
	}
}

// TestLoadPreheatState_DropsStaleReadyByTarget pins #1611: a ready-by target
// that passed while the app was offline (here 2h ago) is discarded on load, and
// the tick after does not switch the machine on.
func TestLoadPreheatState_DropsStaleReadyByTarget(t *testing.T) {
	fake := &fakeAdapter{}
	p, calls := newPreheatStatePollerWithHA(t, fake)

	past := time.Now().UnixMilli() - 2*60*60_000
	writePreheatStateFile(t, preheatStateFileShape{
		ReadyByTargetAt:   &past,
		PlannedSwitchOnAt: &past,
	})
	p.loadPreheatState()

	status := p.PreheatStatus()
	if status.ReadyByTargetAt != nil || status.PlannedSwitchOnAt != nil {
		t.Fatalf("stale ready-by pair restored: %v / %v", status.ReadyByTargetAt, status.PlannedSwitchOnAt)
	}
	p.checkReadyByPreheat(context.Background())
	if *calls != 0 {
		t.Errorf("HA service calls = %d, want 0 for a stale target", *calls)
	}
}

// TestLoadPreheatState_KeepsReadyByTargetWithinGrace pins the legitimate case
// that must keep working: a target only 3 minutes in the past (within
// readyByGrace) is restored, and the tick still switches the machine on late.
func TestLoadPreheatState_KeepsReadyByTargetWithinGrace(t *testing.T) {
	fake := &fakeAdapter{}
	p, calls := newPreheatStatePollerWithHA(t, fake)

	target := time.Now().UnixMilli() - 3*60_000
	planned := time.Now().UnixMilli() - 10*60_000 // planned switch-on long past
	writePreheatStateFile(t, preheatStateFileShape{
		ReadyByTargetAt:   &target,
		PlannedSwitchOnAt: &planned,
	})
	p.loadPreheatState()

	if status := p.PreheatStatus(); status.ReadyByTargetAt == nil {
		t.Fatal("a target within the grace window should have been restored")
	}
	p.checkReadyByPreheat(context.Background())
	if *calls != 1 {
		t.Errorf("HA service calls = %d, want exactly 1 for a within-grace target", *calls)
	}
}

// TestPreheatState_KeepsWarmupMinutes (#2549): each machine's own warm-up
// setting survives a restart, and a machine without one, or one that stopped
// reporting it, uses preheat_time.
func TestPreheatState_KeepsWarmupMinutes(t *testing.T) {
	minutes := 30
	fake := &fakeAdapter{getSettingsFn: func(_ context.Context, m *machines.Machine, _ string) (json.RawMessage, error) {
		if m.ID == 2 {
			return json.RawMessage(`{"warmupMinutes":45}`), nil
		}
		return json.RawMessage(`{"warmupMinutes":` + strconv.Itoa(minutes) + `}`), nil
	}}
	p := newPreheatHistoryPoller(t, fake)
	useTempPreheatStateFile(t)
	for _, id := range []int64{1, 2} {
		p.maybeFetchWarmupMinutes(context.Background(), &machines.Machine{ID: id}, fake)
	}

	restarted := newPreheatHistoryPoller(t, fake)
	restarted.loadPreheatState()
	for id, want := range map[int64]int{1: 30, 2: 45, 3: loadPreheatMinutes()} {
		if got := restarted.preheatMinutesFor(id); got != want {
			t.Errorf("machine %d: %d min after the restart, want %d", id, got, want)
		}
	}
	target := time.Now().UnixMilli() + 120*60_000
	restarted.SetReadyByTarget(restarted.defaultTarget(), &target)
	if at := restarted.PreheatStatus().PlannedSwitchOnAt; at == nil || *at != target-30*60_000 {
		t.Errorf("planned switch-on = %v, want 30 min before %d", at, target)
	}

	minutes = 0 // the setting is gone
	restarted.maybeFetchWarmupMinutes(context.Background(), &machines.Machine{ID: 1}, fake)
	again := newPreheatHistoryPoller(t, fake)
	again.loadPreheatState()
	if got := again.preheatMinutesFor(1); got != loadPreheatMinutes() {
		t.Errorf("cleared setting = %d min, want preheat_time", got)
	}
}

// TestCheckReadyByPreheat_ClearsTargetExpiredWhileRunning pins #1611's runtime
// path: a pair that turns stale while the app is up is cleared with no HA call.
func TestCheckReadyByPreheat_ClearsTargetExpiredWhileRunning(t *testing.T) {
	fake := &fakeAdapter{}
	p, calls := newPreheatStatePollerWithHA(t, fake)

	target := time.Now().UnixMilli() - 60*60_000
	planned := target - int64(loadPreheatMinutes())*60_000
	p.state.mu.Lock()
	p.state.readyByTargetAt = &target
	p.state.plannedSwitchOnAt = &planned
	p.state.mu.Unlock()

	p.checkReadyByPreheat(context.Background())

	if *calls != 0 {
		t.Errorf("HA service calls = %d, want 0 for an expired target", *calls)
	}
	if status := p.PreheatStatus(); status.ReadyByTargetAt != nil || status.PlannedSwitchOnAt != nil {
		t.Errorf("expired pair not cleared: %v / %v", status.ReadyByTargetAt, status.PlannedSwitchOnAt)
	}
}

// TestSavePreheatState_ConcurrentSavesLeaveNoTempFile pins the interleave fix:
// many goroutines saving at once share preheatSaveMu, so the last writer wins
// with a complete file and no *.tmp file is left behind. Before the mutex and
// per-call temp file, concurrent callers could rename a stale snapshot last or
// leave a temp file (or a rename failure) behind.
func TestSavePreheatState_ConcurrentSavesLeaveNoTempFile(t *testing.T) {
	fake := &fakeAdapter{}
	p, _ := newTestPoller(t, fake)
	useTempPreheatStateFile(t)

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			target := time.Now().UnixMilli() + int64(i)*60_000
			planned := target - int64(loadPreheatMinutes())*60_000
			p.state.mu.Lock()
			p.state.readyByTargetAt = &target
			p.state.plannedSwitchOnAt = &planned
			p.state.mu.Unlock()
			p.savePreheatState()
		}(i)
	}
	wg.Wait()

	data, err := os.ReadFile(preheatStateFile)
	if err != nil {
		t.Fatalf("reading state file after concurrent saves: %v", err)
	}
	var s preheatStateFileShape
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatalf("state file is not valid JSON: %v (%s)", err, data)
	}

	tmps, err := filepath.Glob(filepath.Join(filepath.Dir(preheatStateFile), "*.tmp"))
	if err != nil {
		t.Fatalf("globbing temp files: %v", err)
	}
	if len(tmps) != 0 {
		t.Fatalf("leftover temp files after concurrent saves: %v", tmps)
	}
}

// TestCheckReadyByPreheat_SwitchesTheTargetMachineOn (#2247): a due ready-by
// target of another machine turns on that machine's own switch and is
// consumed, the default machine's switch is left alone.
func TestCheckReadyByPreheat_SwitchesTheTargetMachineOn(t *testing.T) {
	p, _, _, other, entities := newTwoMachineHAHandlers(t, "switch.default", "switch.other")
	target := time.Now().UnixMilli() + int64(loadPreheatMinutes())*60_000 - 1000
	p.SetReadyByTarget(targetOf(other), &target)

	p.checkReadyByPreheat(context.Background())

	if len(*entities) != 1 || (*entities)[0] != "switch.other" {
		t.Fatalf("HA calls = %v, want exactly one turn_on for switch.other", *entities)
	}
	if st := p.buildPreheatResponseFor(targetOf(other)); st.ReadyByTargetAt != nil {
		t.Errorf("other machine's target not consumed: %v", *st.ReadyByTargetAt)
	}
}

// TestPreheatState_OtherMachineSurvivesRestart (#2247): another machine's
// ready-by target is persisted next to the default machine's fields and
// restored for that machine only.
func TestPreheatState_OtherMachineSurvivesRestart(t *testing.T) {
	p, _, _, other, _ := newTwoMachineHAHandlers(t, "switch.default", "switch.other")
	target := time.Now().UnixMilli() + 60*60_000
	p.SetReadyByTarget(targetOf(other), &target)

	restarted := NewPoller(p.registry, p.adapters, newHubForTest(), p.ha)
	restarted.loadPreheatState()

	if st := restarted.buildPreheatResponseFor(targetOf(other)); st.ReadyByTargetAt == nil || *st.ReadyByTargetAt != target {
		t.Errorf("other machine's restored target = %v, want %d", st.ReadyByTargetAt, target)
	}
	if st := restarted.buildPreheatResponse(); st.ReadyByTargetAt != nil {
		t.Errorf("default machine got a target %v, want none", *st.ReadyByTargetAt)
	}
}

// warmupStatus is a fresh machine status carrying the #2512 warm-up countdown.
func warmupStatus(elapsed, remaining int) *MachineStatus {
	return &MachineStatus{UpdatedAt: time.Now().UnixMilli(), WarmupElapsedSeconds: &elapsed, WarmupRemainingSeconds: &remaining}
}

// TestBuildPreheatResponse_MachineCountdown (#2512): a machine that reports
// its own warm-up countdown drives elapsed, remaining, pct and ready instead
// of GLP's preheat window, and PreheatInfo follows the same status.
func TestBuildPreheatResponse_MachineCountdown(t *testing.T) {
	p, _ := newTestPoller(t, &fakeAdapter{})
	onAt := time.Now().UnixMilli() - 2*60_000 // GLP's window alone: 18 min left
	p.runtime.SetMachineOn(true)
	p.runtime.SetSwitchOnAt(&onAt)
	p.runtime.SetMachineStatus(warmupStatus(300, 600))

	st := p.PreheatStatus()
	if st.Ready || st.Elapsed != 300 || st.Remaining != 600 {
		t.Fatalf("status = ready %v, elapsed %d, remaining %d; want false, 300, 600", st.Ready, st.Elapsed, st.Remaining)
	}
	if st.Pct < 0.333 || st.Pct > 0.334 {
		t.Fatalf("Pct = %v, want 1/3", st.Pct)
	}
	if st.StabilityReady == nil || *st.StabilityReady {
		t.Fatalf("StabilityReady = %v, want present and false", st.StabilityReady)
	}
	if ready, mins := p.PreheatInfo(); ready || mins != 10 {
		t.Fatalf("PreheatInfo() = (%v, %d), want (false, 10)", ready, mins)
	}

	p.runtime.SetMachineStatus(warmupStatus(900, 0))
	st = p.PreheatStatus()
	if !st.Ready || st.Remaining != 0 || st.Pct != 1 {
		t.Fatalf("done status = ready %v, remaining %d, pct %v; want true, 0, 1", st.Ready, st.Remaining, st.Pct)
	}
	if ready, mins := p.PreheatInfo(); !ready || mins != 1 {
		t.Fatalf("PreheatInfo() = (%v, %d), want (true, 1)", ready, mins)
	}

	// #2536: a stable boiler does not end a running countdown early.
	p.runtime.SetMachineStatus(warmupStatus(300, 600))
	p.runtime.SetStabilityReady(true)
	st = p.PreheatStatus()
	if st.Ready || st.Remaining != 600 || st.Pct < 0.333 || st.Pct > 0.334 || st.StabilityReady == nil || *st.StabilityReady {
		t.Fatalf("stable status = ready %v, remaining %d, pct %v, stabilityReady %v; want false, 600, 1/3, false", st.Ready, st.Remaining, st.Pct, st.StabilityReady)
	}

	// Once the countdown ends, the stable flag is reported as stabilityReady.
	p.runtime.SetMachineStatus(warmupStatus(900, 0))
	st = p.PreheatStatus()
	if !st.Ready || st.Remaining != 0 || st.Pct != 1 || st.StabilityReady == nil || !*st.StabilityReady {
		t.Fatalf("stable done status = ready %v, remaining %d, pct %v, stabilityReady %v; want true, 0, 1, true", st.Ready, st.Remaining, st.Pct, st.StabilityReady)
	}
}

// TestBuildPreheatResponse_MachineCountdownFallsBack (#2512): a stale, partial
// or negative countdown leaves GLP's own window in charge, and a machine in
// standby stays off whatever its last status said.
func TestBuildPreheatResponse_MachineCountdownFallsBack(t *testing.T) {
	p, _ := newTestPoller(t, &fakeAdapter{})
	onAt := time.Now().UnixMilli() - 2*60_000
	p.runtime.SetMachineOn(true)
	p.runtime.SetSwitchOnAt(&onAt)
	window := loadPreheatMinutes()*60 - 120

	stale := warmupStatus(300, 0)
	stale.UpdatedAt -= 11_000
	remainingOnly := warmupStatus(300, 0)
	remainingOnly.WarmupElapsedSeconds = nil
	for name, ms := range map[string]*MachineStatus{
		"stale":          stale,
		"remaining only": remainingOnly,
		"negative":       warmupStatus(300, -5),
		"older firmware": {UpdatedAt: time.Now().UnixMilli()},
	} {
		p.runtime.SetMachineStatus(ms)
		st := p.PreheatStatus()
		if st.Ready || st.Remaining < window-2 || st.Remaining > window {
			t.Errorf("%s: ready %v, remaining %d; want GLP's window (~%d s)", name, st.Ready, st.Remaining, window)
		}
	}

	p.runtime.SetMachineStatus(warmupStatus(900, 0))
	p.runtime.SetStandby(true)
	if st := p.PreheatStatus(); st.Ready || !st.Standby || st.Remaining != loadPreheatMinutes()*60 {
		t.Fatalf("standby status = ready %v, standby %v, remaining %d; want the off response", st.Ready, st.Standby, st.Remaining)
	}
}

// TestBuildPreheatResponse_MachineCountdownPerMachine (#2512): each machine's
// status reads its own countdown; the default machine without one keeps its
// window.
func TestBuildPreheatResponse_MachineCountdownPerMachine(t *testing.T) {
	p, _ := newTestPoller(t, &fakeAdapter{})
	onAt := time.Now().UnixMilli() - 2*60_000
	p.runtime.SetMachineOn(true)
	p.runtime.SetSwitchOnAt(&onAt)
	other := liveTarget{id: 2}
	p.runtimeFor(other).SetMachineStatus(warmupStatus(900, 0))

	if st := p.buildPreheatResponseFor(other); !st.Ready || st.MachineID != 2 {
		t.Fatalf("machine 2 status = ready %v, machine %d; want true, 2", st.Ready, st.MachineID)
	}
	if st := p.PreheatStatus(); st.Ready || st.Remaining < loadPreheatMinutes()*60-122 {
		t.Fatalf("default status = ready %v, remaining %d; want its own window", st.Ready, st.Remaining)
	}
}

// TestSetReadyByTarget_UsesMachineWarmupMinutes (#2512): ready-by plans the
// switch-on the machine's own warm-up time ahead when known, preheat_time
// ahead otherwise, per machine.
func TestSetReadyByTarget_UsesMachineWarmupMinutes(t *testing.T) {
	p, _ := newTestPoller(t, &fakeAdapter{})
	def := p.defaultTarget()
	p.state.mu.Lock()
	p.state.machine(def.id).warmupMinutes = 15
	p.state.mu.Unlock()

	target := time.Now().UnixMilli() + 60*60_000
	p.SetReadyByTarget(def, &target)
	if st := p.PreheatStatus(); st.PlannedSwitchOnAt == nil || *st.PlannedSwitchOnAt != target-15*60_000 {
		t.Fatalf("PlannedSwitchOnAt = %v, want target - 15 min", st.PlannedSwitchOnAt)
	}

	other := liveTarget{id: 2}
	p.SetReadyByTarget(other, &target)
	want := target - int64(loadPreheatMinutes())*60_000
	if st := p.buildPreheatResponseFor(other); st.PlannedSwitchOnAt == nil || *st.PlannedSwitchOnAt != want {
		t.Fatalf("machine 2 PlannedSwitchOnAt = %v, want target - preheat_time", st.PlannedSwitchOnAt)
	}
}

// TestCheckReadyByPreheat_AlreadyOnConsumesTarget: a machine switched on by
// hand before the planned time meets the target. The target must not survive to
// switch the machine on again after the user turns it off.
func TestCheckReadyByPreheat_AlreadyOnConsumesTarget(t *testing.T) {
	p, calls := newPreheatStatePollerWithHA(t, &fakeAdapter{})
	def := p.defaultTarget()
	set := func(planned int64) {
		target := planned + 20*60_000
		p.state.mu.Lock()
		p.state.readyByTargetAt, p.state.plannedSwitchOnAt = &target, &planned
		p.state.mu.Unlock()
	}

	// On, but before the planned time: the target stays.
	p.runtimeFor(def).SetMachineOn(true)
	set(time.Now().UnixMilli() + 5*60_000)
	p.checkReadyByPreheat(context.Background())
	if p.PreheatStatus().ReadyByTargetAt == nil {
		t.Fatal("target cleared before the planned time")
	}

	// On at the planned time, then switched off by hand.
	set(time.Now().UnixMilli() - 1000)
	p.checkReadyByPreheat(context.Background())
	p.runtimeFor(def).SetMachineOn(false)
	p.checkReadyByPreheat(context.Background())
	if *calls != 0 {
		t.Errorf("HA service calls = %d, want 0 after the user switched off", *calls)
	}
	if p.PreheatStatus().ReadyByTargetAt != nil {
		t.Error("target still pending although the machine was on at the planned time")
	}
}
