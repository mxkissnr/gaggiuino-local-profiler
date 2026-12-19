package system

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// syncCounter is a syncFn seam that records how many times an auto-trigger
// invoked a sync, and can be told to fail the first n calls.
type syncCounter struct {
	mu        sync.Mutex
	calls     int
	failUntil int
}

func (c *syncCounter) fn(context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	if c.calls <= c.failUntil {
		return errors.New("sync failed")
	}
	return nil
}

func (c *syncCounter) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.calls
}

func waitFor(t *testing.T, d time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("condition not met within %s", d)
}

func withShortDelays(t *testing.T) {
	t.Helper()
	origBrew, origRetry, origPowerOn := syncAfterBrewDelay, syncRetryDelays, syncAfterPowerOnDelay
	syncAfterBrewDelay = 15 * time.Millisecond
	syncRetryDelays = []time.Duration{10 * time.Millisecond, 10 * time.Millisecond, 10 * time.Millisecond}
	syncAfterPowerOnDelay = 15 * time.Millisecond
	t.Cleanup(func() { syncAfterBrewDelay, syncRetryDelays, syncAfterPowerOnDelay = origBrew, origRetry, origPowerOn })
}

// waitBackground blocks until every background sync goroutine started by the
// trigger methods has returned. It exists for tests (#1599) that must not tear
// down their DB and temp dirs while a catch-up/post-brew sync is still writing;
// nothing in production calls it.
func (p *Poller) waitBackground() { p.bg.Wait() }

func TestScheduleSyncAfterBrew_FiresAfterDelay(t *testing.T) {
	withShortDelays(t)
	fake := &fakeAdapter{}
	p, sqlDB := newTestPoller(t, fake)
	p.SetShotsRepo(shots.NewRepository(sqlDB))
	var c syncCounter
	p.syncFn = c.fn

	p.scheduleSyncAfterBrew()

	// Not fired before the delay elapses.
	time.Sleep(5 * time.Millisecond)
	if c.count() != 0 {
		t.Fatalf("sync fired before the post-brew delay: %d calls", c.count())
	}
	waitFor(t, time.Second, func() bool { return c.count() == 1 })
}

func TestBrewFinished_TriggersPostBrewSync(t *testing.T) {
	withShortDelays(t)
	fake := &fakeAdapter{}
	p, sqlDB := newTestPoller(t, fake)
	p.SetShotsRepo(shots.NewRepository(sqlDB))
	var c syncCounter
	p.syncFn = c.fn

	// Brewing tick, then a not-brewing tick — the brew-finished transition.
	fake.setStatus(okStatus(t, `{}`, 93, 94, 9, 5, true, "Test Profile", 1), nil)
	p.pollViaGaggiuinoStatus(context.Background())
	fake.setStatus(okStatus(t, `{}`, 93, 94, 0, 9, false, "Test Profile", 1), nil)
	p.pollViaGaggiuinoStatus(context.Background())

	waitFor(t, time.Second, func() bool { return c.count() == 1 })

	// A steady not-brewing tick must NOT trigger another sync.
	time.Sleep(30 * time.Millisecond)
	p.pollViaGaggiuinoStatus(context.Background())
	time.Sleep(30 * time.Millisecond)
	if c.count() != 1 {
		t.Fatalf("post-brew sync fired %d times, want exactly 1", c.count())
	}
}

func TestRunScheduledSync_PeriodicWithRetryBackoff(t *testing.T) {
	withShortDelays(t)
	fake := &fakeAdapter{}
	p, sqlDB := newTestPoller(t, fake)
	p.SetShotsRepo(shots.NewRepository(sqlDB))
	// Keep the regular interval clearly above the retry delays so the two
	// cadences are distinguishable in the recorded gaps.
	const interval = 500 * time.Millisecond
	p.syncIntervalOverride = interval

	var mu sync.Mutex
	var attempts []time.Time
	p.syncFn = func(context.Context) error {
		mu.Lock()
		defer mu.Unlock()
		attempts = append(attempts, time.Now())
		if len(attempts) <= 2 { // first two scheduled runs fail, then succeed
			return errors.New("sync failed")
		}
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { p.runScheduledSync(ctx); close(done) }()

	// Immediate run fails -> retry 1 (10ms) fails -> retry 2 (10ms) succeeds
	// -> the regular cadence, which keeps ticking.
	waitFor(t, 3*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(attempts) >= 4
	})
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("runScheduledSync did not exit after context cancel")
	}

	mu.Lock()
	got := append([]time.Time(nil), attempts...)
	mu.Unlock()
	if len(got) < 4 {
		t.Fatalf("recorded %d sync attempts, want >= 4", len(got))
	}

	// The two gaps leading into the successful third attempt are the configured
	// backoff: at least the retry delay and well under the regular interval.
	for i := 0; i < 2; i++ {
		gap, delay := got[i+1].Sub(got[i]), syncRetryDelays[i]
		if gap < delay {
			t.Errorf("retry gap %d = %s, want >= the configured retry delay %s", i+1, gap, delay)
		}
		if gap >= interval {
			t.Errorf("retry gap %d = %s, want < the regular interval %s", i+1, gap, interval)
		}
	}
	// After the success the cadence returns to the regular interval.
	if gap := got[3].Sub(got[2]); gap < interval {
		t.Errorf("gap after the successful retry = %s, want >= the regular interval %s", gap, interval)
	}
}

func TestRunScheduledSync_NoopWithoutShotsRepo(t *testing.T) {
	fake := &fakeAdapter{}
	p, _ := newTestPoller(t, fake)
	var ran atomic.Bool
	p.syncFn = func(context.Context) error { ran.Store(true); return nil }

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { p.runScheduledSync(ctx); close(done) }()
	select {
	case <-done: // returns immediately: p.shots is nil
	case <-time.After(time.Second):
		t.Fatal("runScheduledSync should return immediately without a shots repo")
	}
	if ran.Load() {
		t.Fatal("sync ran despite no shots repo wired")
	}
}

func TestSyncDefaultMachineShots_GaggiMateProbesInsteadOfHammering(t *testing.T) {
	fake := &fakeAdapter{}
	fake.setStatus(okStatus(t, `{}`, 92, 93, 0, 0, false, "Espresso", 1), nil)
	p, sqlDB := newTestPoller(t, fake)
	p.SetShotsRepo(shots.NewRepository(sqlDB))

	gm := "gaggimate"
	if _, err := machines.NewRegistry(sqlDB).UpdateMachine(1, machines.MachineInput{Type: &gm}, nil); err != nil {
		t.Fatalf("set machine type: %v", err)
	}

	if err := p.syncDefaultMachineShots(context.Background()); err != nil {
		t.Fatalf("syncDefaultMachineShots: %v", err)
	}

	// Reachability recorded from the adapter probe, but nothing was synced.
	if r := p.StatusInfo().MachineReachable; r == nil || !*r {
		t.Errorf("MachineReachable = %v, want true after a successful GaggiMate probe", r)
	}
	if ss := p.SyncState(); ss.LastSync != nil {
		t.Errorf("LastSync = %v, want nil (a probe is not a sync)", *ss.LastSync)
	}
}

func TestMaybeCatchUpAfterRecovery(t *testing.T) {
	trueV, falseV := true, false
	ts := "2026-09-02T00:00:00.000Z"
	errMsg := "boom"

	cases := []struct {
		name          string
		prevReachable *bool
		lastSyncError *string
		lastSyncTime  *string
		wantSync      bool
	}{
		{"recovery with an outstanding error", &falseV, &errMsg, &ts, true},
		{"recovery, never synced", &falseV, nil, nil, true},
		{"recovery but last sync succeeded", &falseV, nil, &ts, false},
		{"was already reachable", &trueV, &errMsg, nil, false},
		{"first poll ever (nil)", nil, &errMsg, nil, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeAdapter{}
			p, sqlDB := newTestPoller(t, fake)
			p.SetShotsRepo(shots.NewRepository(sqlDB))
			var c syncCounter
			p.syncFn = c.fn
			// Join the catch-up goroutine before the DB/temp dirs are torn down.
			t.Cleanup(p.waitBackground)

			p.state.mu.Lock()
			p.state.lastSyncError = tc.lastSyncError
			p.state.lastSyncTime = tc.lastSyncTime
			p.state.mu.Unlock()

			p.maybeCatchUpAfterRecovery(tc.prevReachable)

			if tc.wantSync {
				waitFor(t, time.Second, func() bool { return c.count() == 1 })
			} else {
				time.Sleep(40 * time.Millisecond)
				if c.count() != 0 {
					t.Fatalf("catch-up sync fired (%d calls) when it should not have", c.count())
				}
			}
		})
	}
}

// TestRunScheduledSync_SyncsImmediatelyOnStart is the #1153 regression test:
// the scheduler must run one sync pass right away instead of waiting a full
// interval for the first one.
func TestRunScheduledSync_SyncsImmediatelyOnStart(t *testing.T) {
	fake := &fakeAdapter{}
	p, sqlDB := newTestPoller(t, fake)
	p.SetShotsRepo(shots.NewRepository(sqlDB))
	p.syncIntervalOverride = time.Hour // only the immediate pass can fire within this test
	var c syncCounter
	p.syncFn = c.fn

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { p.runScheduledSync(ctx); close(done) }()

	waitFor(t, time.Second, func() bool { return c.count() == 1 })
	// The next pull is a full interval away, so nothing else may fire.
	time.Sleep(50 * time.Millisecond)
	if c.count() != 1 {
		t.Fatalf("scheduled sync fired %d times, want exactly 1 (the immediate start pass)", c.count())
	}

	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("runScheduledSync did not exit after context cancel")
	}
}

// TestCheckAndApplyMachinePower_SyncsAfterPowerOn is the #1153 regression
// test: the off->on transition schedules exactly one default-machine sync
// after the power-on delay, while on->on and on->off schedule none.
func TestCheckAndApplyMachinePower_SyncsAfterPowerOn(t *testing.T) {
	withShortDelays(t)
	syncAfterPowerOnDelay = 100 * time.Millisecond // long enough to assert "not before"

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
	sqlDB := newTestDB(t)
	p := newTestPollerWithHA(t, fake, sqlDB, haClient, "switch.machine")
	p.SetShotsRepo(shots.NewRepository(sqlDB))
	var c syncCounter
	p.syncFn = c.fn

	// off -> on: exactly one sync, and only after the delay.
	switchState.Store("on")
	if err := p.checkAndApplyMachinePower(context.Background()); err != nil {
		t.Fatalf("checkAndApplyMachinePower (off->on): %v", err)
	}
	time.Sleep(20 * time.Millisecond)
	if c.count() != 0 {
		t.Fatalf("sync fired before the power-on delay: %d calls", c.count())
	}
	waitFor(t, time.Second, func() bool { return c.count() == 1 })

	// on -> on: no further sync.
	if err := p.checkAndApplyMachinePower(context.Background()); err != nil {
		t.Fatalf("checkAndApplyMachinePower (on->on): %v", err)
	}

	// on -> off: no sync either.
	switchState.Store("off")
	if err := p.checkAndApplyMachinePower(context.Background()); err != nil {
		t.Fatalf("checkAndApplyMachinePower (on->off): %v", err)
	}
	time.Sleep(50 * time.Millisecond)
	if c.count() != 1 {
		t.Fatalf("sync fired %d times, want exactly 1 (only the off->on transition)", c.count())
	}
}

// TestSyncAfterShotSaved_FiresImmediately covers #1409's trigger: a saved-shot
// event from the default machine's session pulls the default machine right
// away (no delay), and a poller without a shots repo is a safe no-op.
func TestSyncAfterShotSaved_FiresImmediately(t *testing.T) {
	fake := &fakeAdapter{}
	p, sqlDB := newTestPoller(t, fake)
	p.SetShotsRepo(shots.NewRepository(sqlDB))
	var c syncCounter
	p.syncFn = c.fn

	p.SyncAfterShotSaved("http://fake-machine.invalid")
	waitFor(t, 100*time.Millisecond, func() bool { return c.count() == 1 })

	// A poller with no shots repo wired must not panic or sync.
	p2, _ := newTestPoller(t, fake)
	var c2 syncCounter
	p2.syncFn = c2.fn
	p2.SyncAfterShotSaved("http://fake-machine.invalid")
	time.Sleep(30 * time.Millisecond)
	if c2.count() != 0 {
		t.Fatalf("SyncAfterShotSaved synced %d times without a shots repo, want 0", c2.count())
	}
}

// TestSyncAfterShotSaved_SyncsTheSendingMachine covers #2421: with two
// machines, a saved-shot event from the non-default GaggiMate pulls that
// machine's history and leaves the default machine alone; the default
// machine's own event still pulls the default machine and its failure log
// names the machine; an event from a host no machine has syncs nothing.
func TestSyncAfterShotSaved_SyncsTheSendingMachine(t *testing.T) {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	p, sqlDB, defaultID := newTestPollerWithMachineID(t, &fakeAdapter{})
	p.SetShotsRepo(shots.NewRepository(sqlDB))
	c := syncCounter{failUntil: 1}
	p.syncFn = c.fn

	registry := machines.NewRegistry(sqlDB)
	name, typ, host := "GaggiMate", "gaggimate", "gaggimate.test"
	if _, err := registry.CreateMachine(machines.MachineInput{Name: &name, Type: &typ, Host: &host}); err != nil {
		t.Fatalf("CreateMachine: %v", err)
	}
	shotCalls := withGaggiMateSyncSeams(t, 1, func(_ context.Context, _ string, nativeID int64) (map[string]any, int, error) {
		return map[string]any{"id": nativeID, "timestamp": int64(1775000000), "datapoints": []any{}}, http.StatusOK, nil
	})

	p.SyncAfterShotSaved("http://gaggimate.test")
	p.waitBackground()
	if c.count() != 0 {
		t.Fatalf("the GaggiMate's event synced the default machine %d times, want 0", c.count())
	}
	if *shotCalls != 1 {
		t.Fatalf("the GaggiMate's event fetched %d GaggiMate shots, want 1", *shotCalls)
	}

	p.SyncAfterShotSaved("http://fake-machine.invalid")
	p.waitBackground()
	if c.count() != 1 {
		t.Fatalf("the default machine's event synced it %d times, want 1", c.count())
	}
	if want := p.machineTag(defaultID) + ": shot-saved sync failed"; !strings.Contains(buf.String(), want) {
		t.Fatalf("log %q lacks %q", buf.String(), want)
	}

	p.SyncAfterShotSaved("http://unknown.invalid")
	p.waitBackground()
	if c.count() != 1 || *shotCalls != 1 {
		t.Fatalf("an unknown host's event synced (default %d, GaggiMate shots %d), want nothing", c.count(), *shotCalls)
	}
}

// TestSyncDefaultMachineShots_CoalescesOverlappingTrigger covers #1409's
// merge rule: a trigger that lands while a default sync is running sets the
// rerun flag and returns immediately, and the in-flight run does exactly one
// more pass afterwards instead of dropping the trigger.
func TestSyncDefaultMachineShots_CoalescesOverlappingTrigger(t *testing.T) {
	sqlDB := newTestDB(t)
	registry := machines.NewRegistry(sqlDB)
	if err := registry.EnsureDefaultMachine(); err != nil {
		t.Fatalf("EnsureDefaultMachine: %v", err)
	}
	name, typ, host := "GaggiMate", "gaggimate", "gaggimate.test"
	gm, err := registry.CreateMachine(machines.MachineInput{Name: &name, Type: &typ, Host: &host})
	if err != nil {
		t.Fatalf("CreateMachine: %v", err)
	}
	if _, err := registry.SetDefaultMachine(gm.ID); err != nil {
		t.Fatalf("SetDefaultMachine(%d): %v", gm.ID, err)
	}

	p := NewPoller(registry, fakeAdapterProvider{adapter: &fakeAdapter{}}, newHubForTest(), newDisabledHAClient())
	p.SetShotsRepo(shots.NewRepository(sqlDB))

	withGaggiMateSyncSeams(t, 0, func(context.Context, string, int64) (map[string]any, int, error) {
		return nil, 0, nil
	})

	var indexCalls atomic.Int32
	release := make(chan struct{})
	syncFetchGaggiMateIndex = func(context.Context, string) (int64, error) {
		if indexCalls.Add(1) == 1 {
			<-release
		}
		return 0, nil
	}

	ctx := context.Background()
	go p.syncDefaultMachineShots(ctx)
	waitFor(t, time.Second, func() bool { return indexCalls.Load() == 1 })

	// A second trigger while the first run is in flight is merged, not queued as
	// a second concurrent run, and returns at once.
	if err := p.syncDefaultMachineShots(ctx); err != nil {
		t.Fatalf("overlapping syncDefaultMachineShots returned %v, want nil", err)
	}

	close(release)
	waitFor(t, time.Second, func() bool { return indexCalls.Load() == 2 })
	time.Sleep(30 * time.Millisecond)
	if n := indexCalls.Load(); n != 2 {
		t.Fatalf("history index fetched %d times, want exactly 2 (one follow-up pass)", n)
	}

	p.state.mu.Lock()
	inflight := p.state.defaultSyncInFlight
	p.state.mu.Unlock()
	if inflight {
		t.Fatal("defaultSyncInFlight still true after the follow-up pass finished")
	}
}

// TestScheduleSyncAfterBrew_LogsGLPNumberAfterCounterReset is the review nit:
// after a counter reset the machine numbers its shots from 1 again, so the
// post-brew check must compare GLP numbers. Shot 1 of epoch 1 (offset 100) is
// GLP number 101, newer than the 100 shots of epoch 0.
func TestScheduleSyncAfterBrew_LogsGLPNumberAfterCounterReset(t *testing.T) {
	withShortDelays(t)
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	p, sqlDB, machineID := newTestPollerWithMachineID(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)
	for i := int64(1); i <= 100; i++ {
		if err := repo.Upsert(shots.Shot{"id": shots.ToGlobalShotID(machineID, i), "timestamp": int64(1775000000 + i*600), "datapoints": []any{}, "machineId": machineID}); err != nil {
			t.Fatalf("Upsert(%d): %v", i, err)
		}
	}
	p.syncFn = func(context.Context) error {
		next, err := repo.StartShotEpoch(machineID, 100)
		if err != nil {
			return err
		}
		return repo.Upsert(shots.Shot{"id": shots.ToGlobalShotID(machineID, 101), "timestamp": int64(1790000000), "datapoints": []any{}, "machineId": machineID, "machineShotId": int64(1), "shotEpoch": next.Epoch})
	}

	p.scheduleSyncAfterBrew()
	p.waitBackground()

	if out := buf.String(); !strings.Contains(out, "post-brew sync: caught up to new shot #101") {
		t.Fatalf("post-brew log has no \"caught up to new shot #101\":\n%s", out)
	}
}

// #2429: a persistent outage keeps the last retry delay, but the logged retry
// number keeps counting instead of repeating "3/3" forever.
func TestRunScheduledSync_LogCountsEveryRetry(t *testing.T) {
	withShortDelays(t)
	fake := &fakeAdapter{}
	p, sqlDB := newTestPoller(t, fake)
	p.SetShotsRepo(shots.NewRepository(sqlDB))
	var attempts atomic.Int32
	p.syncFn = func(context.Context) error {
		attempts.Add(1)
		return errors.New("machine offline")
	}
	buf := captureLog(t)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { p.runScheduledSync(ctx); close(done) }()
	waitFor(t, 3*time.Second, func() bool { return attempts.Load() >= 5 })
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("runScheduledSync did not exit after context cancel")
	}

	out := buf.String()
	for _, want := range []string{"system: sync retry 1 in ", "system: sync retry 4 in "} {
		if !strings.Contains(out, want) {
			t.Errorf("log lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "/3 in") {
		t.Errorf("log still shows a capped retry counter:\n%s", out)
	}
}
