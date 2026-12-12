package system

import (
	"context"
	"log"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/httputil"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
)

// sync_triggers.go implements the automatic drivers of the default
// machine's shot-history pull (#953). Before this, sync.go only exposed
// RunManualSync (POST /api/sync), so a new shot never landed until the barista
// hit "Sync" by hand:
//
//   - scheduleSyncAfterBrew: 3s after a brew finishes, pull the shot the
//     machine just wrote.
//   - SyncAfterShotSaved: the GaggiMate firmware (v1.9.0+) reports a saved
//     shot via evt:history-shot-saved; pull the machine that sent it right
//     away instead of waiting for the post-brew timer or the next scheduled
//     tick (#2421: that machine, not always the default one).
//   - runScheduledSync: a periodic pull every sync_interval minutes, with a
//     short retry-backoff sequence on failure before falling back to the
//     regular cadence.
//   - #725 reachability recovery (maybeCatchUpAfterRecovery): when the machine
//     goes unreachable->reachable again and a sync is known to be outstanding,
//     catch up immediately instead of waiting for the next scheduled pull.
//
// syncOtherMachines (#1146) rides along with the scheduled loop (and with the
// manual trigger) — see sync.go; syncProgress stays unimplemented (see
// sync.go). The post-brew and reachability-recovery
// catch-up paths deliberately stay default-only: they pull the default machine
// alone.

// Tunables, package-level so tests can shrink them (restore with defer).
var (
	// syncAfterBrewDelay is how long to wait after a brew before pulling.
	syncAfterBrewDelay = 3 * time.Second
	// syncRetryDelays is the backoff sequence tried after a failed scheduled
	// sync before resuming the regular sync_interval cadence.
	syncRetryDelays = []time.Duration{30 * time.Second, 60 * time.Second, 120 * time.Second}
	// syncAfterPowerOnDelay is the wait before the first pull after a machine
	// off->on edge: 2s, because the physical machine can take a moment to bring
	// its own HTTP API up (a bounded 10s retry chain there is not implemented --
	// the scheduled loop already retries a failed sync on its own backoff).
	syncAfterPowerOnDelay = 2 * time.Second
)

// syncIntervalOverride, when non-zero, replaces loadSyncIntervalMinutes()
// for the periodic scheduler — tests set it so the loop fires in
// milliseconds instead of minutes.
func (p *Poller) regularSyncInterval() time.Duration {
	if p.syncIntervalOverride > 0 {
		return p.syncIntervalOverride
	}
	return time.Duration(loadSyncIntervalMinutes()) * time.Minute
}

// syncOnce runs one default-machine pull — syncDefaultMachineShots, unless
// a test has installed a syncFn seam.
func (p *Poller) syncOnce(ctx context.Context) error {
	if p.syncFn != nil {
		return p.syncFn(ctx)
	}
	return p.syncDefaultMachineShots(ctx)
}

// syncCtx returns the poller-lifetime context an auto-sync goroutine should
// run under — Start()'s ctx, or context.Background() when Start was never
// called (unit tests that drive triggers directly).
func (p *Poller) syncCtx() context.Context {
	if p.lifeCtx != nil {
		return p.lifeCtx
	}
	return context.Background()
}

// goBackground runs fn in a fire-and-forget goroutine that is both panic-safe
// (via httputil.SafeGo) and registered with the poller's bg WaitGroup, so a
// test can join it through waitBackground before its DB/temp dirs are closed.
// Used only for the trigger methods below; the long-lived Start() loops are
// deliberately not tracked (waitBackground would otherwise never return).
func (p *Poller) goBackground(logCtx string, fn func()) {
	p.bg.Add(1)
	httputil.SafeGo(logCtx, func() {
		defer p.bg.Done()
		fn()
	})
}

// scheduleSyncAfterBrew is fired from the brew-finished branch: wait 3s (the
// machine needs a moment to persist the shot), then pull, logging the new shot
// id(s). Single-flight is handled inside syncDefaultMachineShots
// (defaultSyncInFlight, #773).
func (p *Poller) scheduleSyncAfterBrew() {
	if p.shots == nil {
		return
	}
	ctx := p.syncCtx()
	p.goBackground("system: post-brew sync", func() {
		select {
		case <-time.After(syncAfterBrewDelay):
		case <-ctx.Done():
			return
		}
		// Compare against the registry's default machine, not a hard-coded
		// machine 1: syncOnce pulls the default machine's shots, so comparing
		// against a fixed id would report the wrong "caught up" shot (or none)
		// as soon as the default machine is not #1.
		defaultID, haveDefault := p.defaultMachineID()
		prevNumber := int64(0)
		if haveDefault {
			prevNumber = p.newestShotNumber(defaultID)
		}
		if err := p.syncOnce(ctx); err != nil {
			log.Printf("system: %s: post-brew sync failed: %v", p.machineTag(defaultID), err)
			return
		}
		if haveDefault {
			if newNumber := p.newestShotNumber(defaultID); newNumber > prevNumber {
				log.Printf("system: %s: post-brew sync: caught up to new shot #%d", p.machineTag(defaultID), newNumber)
			}
		}
		// A shot just finished syncing, so the machine is definitely
		// reachable right now — cheap opportunity to also flush any
		// profile edits made while it was offline, no extra network cost
		// beyond what already just happened.
		p.pushDirtyProfilesForDefaultMachine(ctx)
	})
}

// scheduleOtherSyncAfterBrew is scheduleSyncAfterBrew for a non-default
// machine (#2247): 3s after its brew ends, pull that machine's new shot so
// the Live tab's quick rating finds it. The per-machine single-run guard of
// syncOtherMachines applies; a sync already running for it covers the shot.
func (p *Poller) scheduleOtherSyncAfterBrew(m *machines.Machine) {
	if p.shots == nil {
		return
	}
	ctx := p.syncCtx()
	machine := *m
	p.goBackground("system: post-brew sync (other machine)", func() {
		select {
		case <-time.After(syncAfterBrewDelay):
		case <-ctx.Done():
			return
		}
		if !p.beginOtherMachineSync(machine.ID) {
			return
		}
		defer p.endOtherMachineSync(machine.ID)
		if err := p.syncOneOtherMachine(ctx, &machine); err != nil {
			log.Printf("system: %s: post-brew sync failed: %v", machineLogTag(machine.ID, machine.Name), err)
		}
	})
}

// scheduleSyncSoonAfterPowerOn is fired on the machine off->on edge, it waits
// 2s before the first post-power-on pull (the machine can still be bringing
// its API up), then syncs the default machine. Default machine only.
// Single-flight is handled inside syncDefaultMachineShots
// (defaultSyncInFlight, #773).
func (p *Poller) scheduleSyncSoonAfterPowerOn() {
	if p.shots == nil {
		return
	}
	ctx := p.syncCtx()
	p.goBackground("system: power-on sync", func() {
		select {
		case <-time.After(syncAfterPowerOnDelay):
		case <-ctx.Done():
			return
		}
		if err := p.syncOnce(ctx); err != nil {
			defaultID, _ := p.defaultMachineID()
			log.Printf("system: %s: power-on sync failed: %v", p.machineTag(defaultID), err)
		}
	})
}

// SyncAfterShotSaved pulls the shot history of the machine that reported
// evt:history-shot-saved (GaggiMate firmware v1.9.0+) right away. baseURL is
// the reporting live session's key; the registry resolves it to the machine
// (#2421: before, every event synced the default machine). SafeGo keeps the
// lookup and the pull off the live read loop that fires the hook. The default
// machine goes through syncOnce, whose single-flight merges an overlapping
// trigger into one follow-up run (defaultSyncInFlight/defaultSyncRerun,
// #773/#1409); another machine takes the per-machine guard of
// syncOtherMachines, so a sync already running for it covers the shot. An
// event from a host no machine has (deleted meanwhile) is ignored. The
// post-brew 3s sync stays for firmware that does not send the event.
func (p *Poller) SyncAfterShotSaved(baseURL string) {
	if p.shots == nil {
		return
	}
	ctx := p.syncCtx()
	p.goBackground("system: shot-saved sync", func() {
		machine, err := p.registry.MachineForBaseURL(baseURL)
		if err != nil {
			log.Printf("system: shot-saved sync: resolving the machine: %v", err)
			return
		}
		if machine == nil {
			log.Printf("system: shot-saved event from a host no machine has, ignored")
			return
		}
		tag := machineLogTag(machine.ID, machine.Name)
		if machine.IsDefault {
			if err := p.syncOnce(ctx); err != nil {
				log.Printf("system: %s: shot-saved sync failed: %v", tag, err)
			}
			return
		}
		if !machine.Enabled || !p.beginOtherMachineSync(machine.ID) {
			return
		}
		defer p.endOtherMachineSync(machine.ID)
		if err := p.syncOneOtherMachine(ctx, machine); err != nil {
			log.Printf("system: %s: shot-saved sync failed: %v", tag, err)
		}
	})
}

// pushDirtyProfilesForDefaultMachine resolves the default machine and pushes
// its pending profile edits — shared by scheduleSyncAfterBrew and
// maybeCatchUpAfterRecovery below, both of which only ever act on the
// default machine (see this file's header comment on that scope). A second,
// non-default machine is instead covered by profile_sync.go's periodic
// runProfileSyncSweep.
func (p *Poller) pushDirtyProfilesForDefaultMachine(ctx context.Context) {
	if p.profilesRepo == nil {
		return
	}
	machine, err := p.registry.GetDefaultMachine()
	if err != nil || machine == nil {
		return
	}
	if err := p.PushDirtyProfiles(ctx, machine.ID); err != nil {
		log.Printf("system: %s: post-brew profile sync failed: %v", machineLogTag(machine.ID, machine.Name), err)
	}
}

// maybeCatchUpAfterRecovery is called from the status-poll success path with
// the reachability value observed on the PREVIOUS poll. A false->true
// transition, plus either a recorded sync error or no successful sync ever,
// means the shot history is behind — pull now rather than waiting up to a full
// sync_interval. Fire-and-forget: it must never block or fail the live poll.
func (p *Poller) maybeCatchUpAfterRecovery(prevReachable *bool) {
	if p.shots == nil || prevReachable == nil || *prevReachable {
		return
	}
	p.state.mu.Lock()
	outstanding := p.state.lastSyncError != nil || p.state.lastSyncTime == nil
	p.state.mu.Unlock()
	if !outstanding {
		return
	}
	ctx := p.syncCtx()
	p.goBackground("system: catch-up sync", func() {
		if err := p.syncOnce(ctx); err != nil {
			log.Printf("system: catch-up sync after reachability recovery failed: %v", err)
		}
		// The machine just came back — flush any profile edits made while
		// it was gone. This is what makes "profiles sync alongside shots"
		// literally true for the default machine's reconnect path.
		p.pushDirtyProfilesForDefaultMachine(ctx)
	})
}

// runScheduledSync is a context-driven loop: sync every regularSyncInterval()
// (retry == 0); after a failure, retry on the syncRetryDelays sequence
// (30s / 60s / 120s), capping at the last delay for a persistent outage
// while the logged retry number keeps counting (#2429). A
// success resets to the regular cadence. The first pass runs immediately on
// start rather than after one interval (#1153). Started from Start(); exits on
// context cancel.
func (p *Poller) runScheduledSync(ctx context.Context) {
	if p.shots == nil {
		return
	}
	retry := 0
	// #1153: sync once immediately on start instead of waiting a whole
	// interval for the first one, then settle into the regular cadence.
	immediate := true
	for {
		if !immediate {
			var delay time.Duration
			if retry >= 1 && len(syncRetryDelays) > 0 {
				// #2429: retry counts every failed run in a row; the delay
				// stays at the last step once the sequence is used up.
				delay = syncRetryDelays[min(retry, len(syncRetryDelays))-1]
				log.Printf("system: sync retry %d in %s", retry, delay)
			} else {
				delay = p.regularSyncInterval()
			}

			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			}
		}
		immediate = false

		err := p.syncOnce(ctx)
		// #1146: the scheduler drives every enabled non-default machine too.
		// A test's syncFn seam replaces the default pull only, so it must bypass this.
		if p.syncFn == nil {
			p.syncOtherMachines(ctx)
		}
		if err != nil {
			log.Printf("system: scheduled sync failed: %v", err)
			retry++
			continue
		}
		retry = 0
	}
}

// newestShotNumber is the GLP number (the API's nativeId) of machineID's
// newest shot in its current counter epoch: the epoch's offset plus its
// highest native id (#2315). The machine's own numbers start again at 1
// after a counter reset, so they cannot tell whether a sync brought a new
// shot. 0 when the epoch holds no shot yet or on a read error.
func (p *Poller) newestShotNumber(machineID int64) int64 {
	epoch, err := p.shots.CurrentShotEpoch(machineID)
	if err != nil {
		return 0
	}
	n, err := p.shots.MaxNativeShotID(machineID)
	if err != nil || n == 0 {
		return 0
	}
	return epoch.Offset + n
}
