package system

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/redact"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// This file implements the shot-history pull loop POST /api/sync triggers for
// the default machine: the `${machineUrl}/latest` probe + `${machineUrl}/{id}`
// backfill, including the #341/#1147 machine scoping and #719 oversized-id
// guard on the local max-id it catches up from, the #721 404 -> blocklist skip,
// and the state.lastSyncTime/lastSyncError writes GET /api/status reports. The
// GaggiMate default machine path (syncGaggiMateShots) is scoped to that
// machine's own id range too (#1147), so a GaggiMate set as the default imports
// its shots under its own machine instead of the first machine's.
//
// #1146 adds syncOtherMachines() on top: after the default machine, every other
// enabled registered machine is pulled up from its own last-synced native shot
// id — a GaggiMate through syncGaggiMateShots, a Gaggiuino through
// syncGaggiuinoMachineShots (the same /api/shots REST surface as the default
// path, re-keyed under the machine's own global id range, #341). One machine
// failing never stops the others; a non-default machine records its own
// reachability/error/firmware state (#1201) but never the default-only
// lastSyncTime/lastSyncError.
//
// syncNativeMaintenance() (#578/#1639) is called here too: after a Gaggiuino
// machine's shots are pulled, its native service log is mirrored onto the
// descale/backflush maintenance tasks (maintenance_sync.go).
//
// Deliberately still NOT implemented here (see doc.go's "Deliberately not
// implemented"):
//
//   - syncProgress — the backfill still runs, but nothing tracks or streams
//     its progress, so there is no progress bar.

// manualSyncCooldown is the minimum gap between manual syncs.
const manualSyncCooldown = 30 * time.Second

// syncHTTPTimeout is the per-request timeout for sync fetches.
const syncHTTPTimeout = 10 * time.Second

// syncClient is a dedicated client so the per-request timeout above is
// explicit and independent of ha.Client / adapter clients. It dials
// through machines.NewGuardedHTTPClient (#1049) rather than a bare
// *http.Client: fetchLatestShotID/fetchShot hit the default machine's own
// BaseURLFor host, the same SSRF-guarded threat model as every other
// machine call in this app, and a bare client's http.DefaultTransport
// would re-resolve that hostname unguarded at connect time.
var syncClient = machines.NewGuardedHTTPClient(syncHTTPTimeout)

// errMalformedShot tags a fully received 200 response whose body json.Unmarshal
// could not read (#1151). The sync loop catches it and skips that one shot
// instead of aborting the whole sync and leaving every newer shot unimported
// forever. It is deliberately NOT the same as a transport error: a dropped
// connection or a cancelled ctx aborts the sync instead, so the next run
// retries — otherwise a later shot landing above this one would hide it for
// good.
var errMalformedShot = errors.New("malformed shot body")

// errEmptyShot tags a 200 whose body was completely empty (#1824) — the
// reporter's machine answered that way for shots 70 and 72 while its SD card
// was failing. It is wrapped under errMalformedShot, so every existing
// errors.Is(err, errMalformedShot) skip path applies unchanged; the sync only
// special-cases it to log "empty response" instead of a JSON decode error.
var errEmptyShot = errors.New("empty response")

// errAllShotsNotFound is the #1824 all-404 signal: a run that could read no
// shot at all is a machine/storage failure, not "these shots were deleted", so
// nothing is blocklisted and the caller stamps a sync error. The next cycle
// retries from the same cursor.
var errAllShotsNotFound = errors.New("machine returned 404 for every shot")

// syncBaseURLFor resolves a machine's base URL for the pull loop. A
// package-level var (rather than machines.BaseURLFor called inline) so a
// test can point the loop at an httptest fake machine: BaseURLFor's SSRF
// guard deliberately rejects loopback hosts, and machines' own
// allowLoopbackMachineHost test seam is unexported and unreachable here.
var syncBaseURLFor = machines.BaseURLFor

// syncFetchGaggiMateIndex/syncFetchGaggiMateShot are the GaggiMate history
// seams, package-level vars for the same reason as syncBaseURLFor above: a
// test backs the pull loop with in-process fakes instead of the real HTTP
// fetchers.
var syncFetchGaggiMateIndex = machines.FetchGaggiMateIndex
var syncFetchGaggiMateShot = machines.FetchGaggiMateShot

// syncImageDir is where the shot photo files live. Another package-level var
// so a test can point the #1162 misfiled-shot move at a t.TempDir();
// production keeps the shared image directory.
var syncImageDir = shots.DefaultImageDir

// SetShotsRepo wires the shots Repository the manual-sync pull loop
// persists into. Kept a setter (not a NewPoller parameter) so the three
// existing NewPoller call sites — none of which exercise sync — stay
// unchanged; cmd/server calls this once at startup. A nil repo (every test
// that doesn't set it) makes RunManualSync a logged no-op rather than a
// panic.
func (p *Poller) SetShotsRepo(repo *shots.Repository) { p.shots = repo }

// SyncState is the subset of pollGlobalState GET /api/status's
// lastSync/lastSyncError fields read.
type SyncState struct {
	LastSync      *string
	LastSyncError *string
}

// SyncState snapshots the lastSync/lastSyncError fields.
func (p *Poller) SyncState() SyncState {
	p.state.mu.Lock()
	defer p.state.mu.Unlock()
	return SyncState{LastSync: p.state.lastSyncTime, LastSyncError: p.state.lastSyncError}
}

// tryStartManualSync performs the cooldown check and the lastManualSync claim
// as one atomic step. Returns false when a sync ran less than 30s ago.
func (p *Poller) tryStartManualSync() bool {
	p.state.mu.Lock()
	defer p.state.mu.Unlock()
	now := time.Now()
	if !p.state.lastManualSync.IsZero() && now.Sub(p.state.lastManualSync) < manualSyncCooldown {
		return false
	}
	p.state.lastManualSync = now
	return true
}

// RunManualSync runs the default machine's pull loop, then every other enabled
// registered machine (#1146). Safe to call in a goroutine (postSync fires it
// un-awaited after responding 200). Retry/backoff is unaffected by other
// machines' outcomes — they only log.
func (p *Poller) RunManualSync(ctx context.Context) {
	if p.shots == nil {
		log.Printf("system: manual sync requested but no shots repo wired — skipping")
		return
	}
	if err := p.syncDefaultMachineShots(ctx); err != nil {
		log.Printf("system: manual sync error: %v", err)
	}
	p.syncOtherMachines(ctx)
}

// backfillShots is the one catch-up loop both sync paths run: read the
// blocklist, resume after the highest native id already stored locally for
// machineID, then fetch every id up to latestNative, blocklisting 404s,
// skipping malformed bodies and shots without id/datapoints, and passing each
// fetched shot through prepare for that path's own re-keying before Upsert.
// It deliberately writes no sync state — recordSyncSuccess/recordSyncError/
// recordMachineReachable/recordMachineError stay in the callers, so the
// per-machine reachability stamping is unchanged.
//
// #1824/#2315: a counter reset is handled before the cursor is computed — see
// the two blocks below. A run that reads no shot at all and gets 404s is a
// machine/storage failure and blocklists nothing.
//
// The first return value reports whether the error is one the caller should
// stamp as a sync error: true for a fetch transport error, an Upsert failure
// or an all-404 run (the machine/sync failed), false for a local DB error
// (GetBlocklist, CurrentShotEpoch, MaxNativeShotID, StoredShotAtOrBelow,
// StartShotEpoch, RemoveFromBlocklist, AppendToBlocklist, prepare), which must
// not flip a reachable machine offline.
func (p *Poller) backfillShots(
	ctx context.Context,
	machineID, latestNative int64,
	fetch func(ctx context.Context, native int64) (map[string]any, int, error),
	prepare func(shot map[string]any, native int64) (bool, error),
	logs backfillLogs,
) (recordErr bool, err error) {
	blocklist, err := p.shots.GetBlocklist()
	if err != nil {
		return false, err
	}
	epoch, err := p.shots.CurrentShotEpoch(machineID)
	if err != nil {
		return false, err
	}
	maxLocalID, err := p.shots.MaxNativeShotID(machineID)
	if err != nil {
		return false, err
	}

	// #1824: a machine of which GLP holds no shot in the current counter
	// epoch but has blocklisted ids above its latest re-issued old ids after a
	// counter reset, so every one of its entries in this epoch is stale and
	// would wedge the cursor. Nothing is stored that the new shots could
	// collide with, so the entries are cleared. Other machines' entries, older
	// epochs, demo ids and out-of-range values are untouched (#1147/#1148). A
	// transient latest 0 is not a reset (#1826).
	if owned, highestOwned := ownedBlocklist(machineID, epoch.Offset, blocklist); len(owned) > 0 && latestNative > 0 &&
		highestOwned > latestNative && maxLocalID == 0 {
		log.Printf("%s: machine shot counter reset (latest %d is below blocklisted shot %d) — clearing this machine's %d blocklist entries", logs.prefix, latestNative, highestOwned, len(owned))
		if rerr := p.shots.RemoveFromBlocklist(owned); rerr != nil {
			return false, rerr
		}
		blocklist = withoutBlocklistValues(blocklist, owned)
	}

	// #2315: a machine of which GLP holds shots in this counter epoch is
	// checked for a counter reset on every cycle before the cursor is used,
	// also when there seems to be nothing to import: after a reset the user
	// may have brewed as many shots as GLP holds or blocklisted. Shots go into
	// the current epoch only after a "no reset" verdict; without a verdict
	// nothing is imported this cycle (a delayed import, never a wrong one). A
	// reset starts a new epoch whose shots continue after every id this epoch
	// used, stored or blocklisted.
	effectiveMax := effectiveSyncMax(machineID, epoch.Offset, maxLocalID, blocklist)
	if latestNative > 0 && maxLocalID > 0 {
		verdict, recordErr, rerr := p.counterReset(ctx, machineID, epoch, latestNative, fetch)
		if rerr != nil {
			return recordErr, rerr
		}
		switch verdict {
		case resetUnknown:
			log.Printf("%s: cannot tell whether the machine's shot counter was reset (latest %d, local shots up to %d) — nothing imported this cycle", logs.prefix, latestNative, maxLocalID)
			p.noteResetVerdict(machineID, false)
			return false, nil
		case resetYes:
			next, started, serr := p.startNextShotEpoch(machineID, epoch, effectiveMax)
			if serr != nil {
				return false, serr
			}
			if !started {
				log.Printf("%s: the shot counter epoch changed during this cycle (now epoch %d) — nothing imported this cycle", logs.prefix, next.Epoch)
				return false, nil
			}
			log.Printf("%s: machine shot counter reset (latest %d, local shots up to %d) — new shots continue after shot %d (epoch %d)", logs.prefix, latestNative, maxLocalID, next.Offset, next.Epoch)
			epoch, maxLocalID = next, 0
			effectiveMax = effectiveSyncMax(machineID, epoch.Offset, maxLocalID, blocklist)
		}
	}
	p.noteResetVerdict(machineID, true)
	if epoch.Offset+latestNative >= shots.MachineIDOffset {
		log.Printf("%s: latest %d after offset %d leaves this machine's id range — skipped", logs.prefix, latestNative, epoch.Offset)
		return false, nil
	}

	if effectiveMax >= latestNative {
		owned, _ := ownedBlocklist(machineID, epoch.Offset, blocklist)
		log.Printf("%s: already up to date (latest %d, cursor %d, local shots up to %d, %d blocklisted)", logs.prefix, latestNative, effectiveMax, maxLocalID, len(owned))
		return false, nil
	}

	var notFound []int64
	readAny := false
	for i := effectiveMax + 1; i <= latestNative; i++ {
		shot, status, err := fetch(ctx, i)
		if err != nil {
			if status == http.StatusNotFound {
				if i == latestNative {
					// #1197: the machine reports its newest id a moment before
					// that shot is readable. Blocklisting it here would skip it
					// for good, so retry next cycle instead. Safe without extra
					// state: the next run starts again at effectiveMax+1, and
					// once a newer shot exists this id is no longer latestNative,
					// so a genuinely missing shot still gets blocklisted then.
					log.Printf("%s: newest shot %d not readable yet (404) — retrying next cycle", logs.prefix, i)
					continue
				}
				// #721: shot permanently gone — blocklist it and skip past. The
				// entry is written after the loop (#1824): an all-404 run must
				// blocklist nothing, which is only known once the run is over.
				log.Printf("%s: shot %d not found%s (404) — marking permanently missing", logs.prefix, i, logs.notFoundSuffix)
				notFound = append(notFound, i)
				continue
			}
			if errors.Is(err, errMalformedShot) {
				// #1151: one damaged shot must not stop the shots above it
				// importing. No blocklist entry — that means "permanently
				// missing on the machine", which we cannot know here.
				if errors.Is(err, errEmptyShot) {
					// #1824: a 200 with no body is the machine failing to read
					// its storage, not a deleted shot.
					log.Printf("%s: shot %d has an empty response — skipped", logs.prefix, i)
					continue
				}
				log.Printf("%s: shot %d has malformed data (%v) — skipped", logs.prefix, i, err)
				continue
			}
			// A transport error aborts the run, and the 404s collected so far
			// stay unblocklisted: the run was not healthy, so the next cycle
			// must re-decide instead of permanently marking shots that may only
			// be unreadable while the machine is failing (#1824).
			return true, err
		}
		readAny = true
		if shot["id"] == nil || shot["datapoints"] == nil {
			log.Printf("%s: shot %d %s — skipped", logs.prefix, i, logs.invalidReason)
			continue
		}
		keep, perr := prepare(shot, i)
		if perr != nil {
			return false, perr
		}
		if !keep {
			continue
		}
		// #2511: the machine's energy meter around this brew, when the live poll saw it.
		p.stampShotEnergy(machineID, shot)
		// #2315: the loop owns the shot's identity: the machine's own number,
		// its counter epoch and the global id they give.
		shot["id"] = shots.ToGlobalShotID(machineID, epoch.Offset+i)
		shot["machineId"] = machineID
		shot["machineShotId"] = i
		shot["shotEpoch"] = epoch.Epoch
		// Annotations are app-owned; a machine payload must never replace them.
		delete(shot, "annotation")
		if uerr := p.shots.Upsert(shots.Shot(shot)); uerr != nil {
			return true, uerr
		}
	}

	if len(notFound) > 0 {
		// #1824: an all-404 run means the machine could not serve a single shot
		// it claims to have (storage/SD failure), not that those shots were
		// deleted. Blocklisting them would hide every shot behind a counter
		// reset for good, so report a retryable sync error instead. An empty or
		// malformed body does not make the run healthy either — only a readable
		// shot does.
		if !readAny {
			log.Printf("%s: all %d fetched shots returned 404 — not blocklisting, retrying next cycle", logs.prefix, len(notFound))
			return true, errAllShotsNotFound
		}
		for _, i := range notFound {
			if aerr := p.shots.AppendToBlocklist(strconv.FormatInt(shots.ToGlobalShotID(machineID, epoch.Offset+i), 10)); aerr != nil {
				return false, aerr
			}
		}
	}

	log.Printf("%s complete: caught up to shot %d", logs.prefix, latestNative)
	// The shots just read are GLP's newest copies, so the next cycle with the
	// same latest has nothing to probe (#2315).
	if key, ok, kerr := p.resetProbeKeyFor(machineID, epoch, latestNative); kerr == nil && ok {
		p.resetProbe.Store(machineID, resetProbeState{key: key, noReset: true})
	}
	return false, nil
}

// startNextShotEpoch starts machineID's next counter epoch, whose numbers
// continue after every number the current epoch used, stored or blocklisted
// (effectiveMax, #2315). It is the one way an epoch starts: the automatic
// reset in backfillShots and the user's answer to a stalled sync (#2351)
// both call it. epoch is the epoch the caller decided on; when another call
// started a newer one meanwhile (a double click, or a sync that found the
// reset at the same time), nothing is started and started is false, so two
// answers to one stall never start two epochs. A started epoch ends the
// machine's stall.
func (p *Poller) startNextShotEpoch(machineID int64, epoch shots.ShotEpoch, effectiveMax int64) (next shots.ShotEpoch, started bool, err error) {
	p.epochMu.Lock()
	defer p.epochMu.Unlock()
	return p.startNextShotEpochLocked(machineID, epoch, effectiveMax)
}

// startNextShotEpochLocked is startNextShotEpoch's body; the caller holds
// epochMu. The user path holds the lock across its own stall check, so no
// request can slip in between that check and the epoch comparison below.
func (p *Poller) startNextShotEpochLocked(machineID int64, epoch shots.ShotEpoch, effectiveMax int64) (next shots.ShotEpoch, started bool, err error) {
	cur, err := p.shots.CurrentShotEpoch(machineID)
	if err != nil {
		return shots.ShotEpoch{}, false, err
	}
	if cur != epoch {
		return cur, false, nil
	}
	next, err = p.shots.StartShotEpoch(machineID, epoch.Offset+effectiveMax)
	if err != nil {
		return shots.ShotEpoch{}, false, err
	}
	p.noteResetVerdict(machineID, true)
	return next, true, nil
}

// resetVerdict is counterReset's answer (#2315).
type resetVerdict int

const (
	resetUnknown resetVerdict = iota // no evidence either way: import nothing this cycle
	resetNo                          // a machine shot matches GLP's stored copy
	resetYes                         // the machine re-issued shot numbers
)

// resetProbeMaxReads caps the machine shots one counterReset call reads, so
// a machine that lost many of GLP's shots (or a failing SD card, #1824) is
// not asked for hundreds of shots on every cycle.
const resetProbeMaxReads = 5

// resetProbeKey holds everything a counter-reset verdict depends on: the
// epoch and its offset, the machine's latest id, GLP's newest native id of
// the epoch and GLP's stored shot at or below latest (native id, timestamp).
// A restore or an import that changes any of them changes the key.
type resetProbeKey struct {
	epoch, offset, latest, maxLocal, native, storedTS int64
}

// resetProbeState is the per-machine memory of the last check: noReset is a
// "no reset" verdict for key; otherwise below is the native id the walk over
// GLP's stored shots resumes at on the next cycle.
type resetProbeState struct {
	key     resetProbeKey
	noReset bool
	below   int64
}

// resetProbeKeyFor builds the probe key of machineID's current state. ok is
// false when GLP holds no shot of the epoch at or below latestNative.
func (p *Poller) resetProbeKeyFor(machineID int64, epoch shots.ShotEpoch, latestNative int64) (resetProbeKey, bool, error) {
	maxLocalID, err := p.shots.MaxNativeShotID(machineID)
	if err != nil {
		return resetProbeKey{}, false, err
	}
	native, storedTS, ok, err := p.shots.StoredShotAtOrBelow(machineID, epoch.Epoch, latestNative)
	if err != nil {
		return resetProbeKey{}, false, err
	}
	return resetProbeKey{epoch.Epoch, epoch.Offset, latestNative, maxLocalID, native, storedTS}, ok, nil
}

// counterReset decides whether machineID's shot counter was reset (#2315).
// A shot's identity is its timestamp (#1162; duration and values may change
// on a re-sync, #1609), read on both sides with shots.TimestampOf: a
// missing, quoted or 0 timestamp cannot be compared.
//   - Same number: GLP's stored shots at or below latestNative are probed
//     newest first. The first machine shot that can be compared decides:
//     the same timestamp is "no reset", another one is a reset. A 404, a
//     malformed body or a timestamp that cannot be compared moves on to the
//     next lower stored shot, at most resetProbeMaxReads per call; the next
//     cycle continues below them.
//   - By time, only when GLP holds no shot of the epoch at or below latest:
//     a reset needs every readable machine shot 1..latest to be newer than
//     every shot GLP holds in this epoch. One older shot means the numbers
//     were not re-issued from 1 ("no reset"); there is nothing to import
//     then anyway, since latest lies below GLP's shots. Only real dates
//     (shots.DatedTimestamp) tell older from newer: a shot of a machine
//     whose clock is not set counts seconds since power-on, so it proves
//     neither (#2484).
//
// Anything else is resetUnknown. Only a "no reset" verdict is remembered;
// a reset changes the epoch, and an unknown answer is asked again.
// recordErr follows backfillShots: true only for a transport error.
func (p *Poller) counterReset(
	ctx context.Context,
	machineID int64, epoch shots.ShotEpoch, latestNative int64,
	fetch func(ctx context.Context, native int64) (map[string]any, int, error),
) (verdict resetVerdict, recordErr bool, err error) {
	key, ok, err := p.resetProbeKeyFor(machineID, epoch, latestNative)
	if err != nil {
		return resetUnknown, false, err
	}
	state := resetProbeState{key: key, below: latestNative}
	if cached, hit := p.resetProbe.Load(machineID); hit && cached.(resetProbeState).key == key {
		state = cached.(resetProbeState)
		if state.noReset {
			return resetNo, false, nil
		}
	}
	if !ok {
		verdict, recordErr, err = p.counterResetByTime(ctx, machineID, epoch, latestNative, fetch)
	} else {
		verdict, recordErr, err = p.counterResetBySameNumber(ctx, machineID, epoch, &state, fetch)
	}
	if err != nil {
		return resetUnknown, recordErr, err
	}
	switch verdict {
	case resetNo:
		p.resetProbe.Store(machineID, resetProbeState{key: key, noReset: true})
	case resetUnknown:
		p.resetProbe.Store(machineID, state)
	}
	return verdict, false, nil
}

// counterResetBySameNumber is counterReset's same-number rule; it moves
// state.below past every stored shot it tried.
func (p *Poller) counterResetBySameNumber(
	ctx context.Context,
	machineID int64, epoch shots.ShotEpoch, state *resetProbeState,
	fetch func(ctx context.Context, native int64) (map[string]any, int, error),
) (resetVerdict, bool, error) {
	for range resetProbeMaxReads {
		native, storedTS, ok, err := p.shots.StoredShotAtOrBelow(machineID, epoch.Epoch, state.below)
		if err != nil {
			return resetUnknown, false, err
		}
		if !ok {
			// Every stored shot was tried: start again from the top.
			state.below = state.key.latest
			return resetUnknown, false, nil
		}
		state.below = native - 1
		if storedTS <= 0 {
			continue
		}
		shot, status, ferr := fetch(ctx, native)
		if ferr != nil {
			if status == http.StatusNotFound || errors.Is(ferr, errMalformedShot) {
				continue
			}
			return resetUnknown, true, ferr
		}
		if ts := shots.TimestampOf(shot); ts > 0 {
			if ts == storedTS {
				return resetNo, false, nil
			}
			return resetYes, false, nil
		}
	}
	return resetUnknown, false, nil
}

// counterResetByTime is counterReset's time rule.
func (p *Poller) counterResetByTime(
	ctx context.Context,
	machineID int64, epoch shots.ShotEpoch, latestNative int64,
	fetch func(ctx context.Context, native int64) (map[string]any, int, error),
) (resetVerdict, bool, error) {
	newest, err := p.shots.NewestStoredTimestamp(machineID, epoch.Epoch)
	if err != nil || !shots.DatedTimestamp(newest) {
		return resetUnknown, false, err
	}
	readNewer, readUndated := false, false
	for native := int64(1); native <= latestNative; native++ {
		if native > resetProbeMaxReads {
			return resetUnknown, false, nil
		}
		shot, status, ferr := fetch(ctx, native)
		if ferr != nil {
			if status == http.StatusNotFound || errors.Is(ferr, errMalformedShot) {
				continue
			}
			return resetUnknown, true, ferr
		}
		ts := shots.TimestampOf(shot)
		if !shots.DatedTimestamp(ts) {
			readUndated = true
			continue
		}
		if ts <= newest {
			return resetNo, false, nil
		}
		readNewer = true
	}
	if readNewer && !readUndated {
		return resetYes, false, nil
	}
	return resetUnknown, false, nil
}

// backfillLogs carries each sync path's existing log wording into the shared
// loop: the prefix names the path, and the suffix/reason keep the 404 and
// invalid-shot lines byte-for-byte as they read before the two loops merged.
type backfillLogs struct {
	prefix         string
	notFoundSuffix string
	invalidReason  string
}

// syncDefaultMachineShots runs the default machine branch only. Like the other
// two paths it is scoped to the default machine's own id range (#1162): before
// that fix a Gaggiuino whose id is not 1 but which is the default machine had
// its whole history filed under machine 1.
func (p *Poller) syncDefaultMachineShots(ctx context.Context) error {
	// #655: skip (without touching lastSyncTime/lastSyncError) when the
	// machine is known off — checkAndApplyMachinePower already drove the
	// status dot red, and stamping "synced now" here would lie.
	snap := p.runtime.Get()
	switchEntity := p.defaultSwitchEntity()
	if !snap.MachineOn && switchEntity != "" {
		return nil
	}

	// #773: one sync at a time. A trigger that arrives mid-run is merged into
	// one follow-up pass (#1409) instead of being dropped.
	p.state.mu.Lock()
	if p.state.defaultSyncInFlight {
		p.state.defaultSyncRerun = true
		p.state.mu.Unlock()
		return nil
	}
	p.state.defaultSyncInFlight = true
	p.state.mu.Unlock()

	for {
		lastErr := p.syncDefaultMachineShotsOnce(ctx)
		p.state.mu.Lock()
		rerun := p.state.defaultSyncRerun
		p.state.defaultSyncRerun = false
		if rerun && ctx.Err() == nil {
			p.state.mu.Unlock()
			continue
		}
		p.state.defaultSyncInFlight = false
		p.state.mu.Unlock()
		return lastErr
	}
}

// syncDefaultMachineShotsOnce is the single-pass body of
// syncDefaultMachineShots: resolve the default machine and pull its history.
// The caller holds the defaultSyncInFlight guard.
func (p *Poller) syncDefaultMachineShotsOnce(ctx context.Context) error {
	machine, err := p.registry.GetDefaultMachine()
	if err != nil || machine == nil {
		return err
	}
	// #718: no host configured anywhere — nothing to sync.
	if machine.Host == "" {
		return nil
	}

	// #952 Part B: GaggiMate uses binary index.bin/.slog history files, not
	// the Gaggiuino /api/shots REST surface. Dispatch to dedicated sync path.
	if machine.Type == "gaggimate" {
		return p.syncGaggiMateShots(ctx, machine)
	}

	base, err := syncBaseURLFor(ctx, machine)
	if err != nil {
		return fmt.Errorf("resolving machine URL: %w", err)
	}
	machineURL := base + "/api/shots"

	latestMachineID, err := p.fetchLatestShotID(ctx, machineURL)
	if err != nil {
		p.recordSyncError(machine.ID, err)
		return err
	}
	p.recordMachineReachable(machine.ID)
	p.maybeStoreFirmware(ctx, machine)
	if latestMachineID == nil {
		log.Printf("system: sync: machine /latest returned no lastShotId — skipped")
		return nil
	}

	recordErr, err := p.backfillShots(ctx, machine.ID, *latestMachineID,
		func(ctx context.Context, native int64) (map[string]any, int, error) {
			return p.fetchShot(ctx, machineURL, native)
		},
		func(shot map[string]any, native int64) (bool, error) {
			// Some firmware reports the shot id as a JSON string; normalize it to
			// int64 so shotInsertArgs stores the real id instead of 0 (which would
			// make every shot overwrite the previous one).
			if _, ok := jsNumberToInt64(shot["id"]); !ok {
				log.Printf("system: sync: shot %d has unparseable id %#v — skipped", native, shot["id"])
				return false, nil
			}
			p.stampShotFirmware(machine.ID, shot, native == *latestMachineID)
			// A shot this machine already filed under machine 1 (same native id and
			// timestamp) is moved to its new global id rather than upserted as a
			// duplicate. The move preserves the row's stored data (image, firmware
			// version), so skip the Upsert that would overwrite it.
			if machine.ID != 1 {
				if ts, ok := jsNumberToInt64(shot["timestamp"]); ok {
					moved, merr := p.shots.MoveMisfiledShot(native, ts, machine.ID)
					if merr != nil {
						return false, merr
					}
					if moved {
						globalID := shots.ToGlobalShotID(machine.ID, native)
						// #1162 follow-up: the moved row keeps its image key, so carry
						// its photo files to the new id too. Best-effort — a missing
						// photo or a failed rename must not fail the sync.
						if ext, eerr := p.shots.ImageExtFor(globalID); eerr != nil {
							log.Printf("system: sync: reading image ext for moved shot %d: %v", globalID, eerr)
						} else {
							shots.MoveShotImageFiles(syncImageDir, native, globalID, ext)
						}
						log.Printf("system: sync: moved shot %d filed under machine 1 to machine %d (#1162)", native, machine.ID)
						return false, nil
					}
				}
			}
			return true, nil
		},
		backfillLogs{prefix: "system: sync", notFoundSuffix: " on machine", invalidReason: "has invalid data"})
	if err != nil {
		if recordErr {
			p.recordSyncError(machine.ID, err)
		}
		return err
	}
	p.syncNativeMaintenance(ctx, machine)
	p.recordSyncSuccess()
	return nil
}

// syncOtherMachines (#341, #1146): after the default machine's own pull, catch
// up every OTHER enabled registered machine from its own last-synced native
// shot id. A GaggiMate goes through syncGaggiMateShots, a Gaggiuino through
// syncGaggiuinoMachineShots. Each machine's error is logged on its own and the
// loop moves on, so one machine failing never stops the others — the caller's
// retry/backoff stays driven by the default machine's result alone.
func (p *Poller) syncOtherMachines(ctx context.Context) {
	list, err := p.registry.ListMachines()
	if err != nil {
		log.Printf("system: sync: listing machines: %v", err)
		return
	}
	for i := range list {
		machine := &list[i]
		// #718: an unconfigured machine has no host to dial.
		if !machine.Enabled || machine.IsDefault || machine.Host == "" {
			continue
		}
		// #773: one sync per machine at a time — a different machine's id is
		// unaffected.
		if err := p.syncOtherMachineOnce(ctx, machine, false); err != nil {
			log.Printf("system: sync (%s): %v", machine.Name, err)
		}
	}
}

// syncOneOtherMachine dispatches one non-default machine to its type's pull
// loop.
func (p *Poller) syncOneOtherMachine(ctx context.Context, machine *machines.Machine) error {
	if machine.Type == "gaggimate" {
		return p.syncGaggiMateShots(ctx, machine)
	}
	return p.syncGaggiuinoMachineShots(ctx, machine)
}

// syncOtherMachineOnce runs one pull per machine at a time (#773). When one is
// already running and newShot is set, that run is followed by another: it may
// have asked the machine before the new shot was stored (as #1409 does for the
// default machine).
func (p *Poller) syncOtherMachineOnce(ctx context.Context, machine *machines.Machine, newShot bool) error {
	p.state.mu.Lock()
	if _, running := p.state.otherSyncInFlight[machine.ID]; running {
		if newShot {
			p.state.otherSyncInFlight[machine.ID] = true
		}
		p.state.mu.Unlock()
		return nil
	}
	if p.state.otherSyncInFlight == nil {
		p.state.otherSyncInFlight = map[int64]bool{}
	}
	p.state.otherSyncInFlight[machine.ID] = false
	p.state.mu.Unlock()

	for {
		err := p.syncOneOtherMachine(ctx, machine)
		p.state.mu.Lock()
		if p.state.otherSyncInFlight[machine.ID] && ctx.Err() == nil {
			p.state.otherSyncInFlight[machine.ID] = false
			p.state.mu.Unlock()
			continue
		}
		delete(p.state.otherSyncInFlight, machine.ID)
		p.state.mu.Unlock()
		return err
	}
}

// syncGaggiuinoMachineShots pulls a non-default Gaggiuino machine: the same
// `${machineUrl}/latest` probe + `/api/shots/{id}` backfill as
// syncDefaultMachineShots, except each fetched shot is re-keyed under the
// machine's own global id range and stamped with its machine id (#341). It
// records this machine's own reachability/error/firmware state (#1201) but
// writes none of the default-only lastSyncTime/lastSyncError (the
// backfillShots helper writes no state either).
func (p *Poller) syncGaggiuinoMachineShots(ctx context.Context, machine *machines.Machine) error {
	base, err := syncBaseURLFor(ctx, machine)
	if err != nil {
		return fmt.Errorf("resolving machine URL: %w", err)
	}
	machineURL := base + "/api/shots"

	latestNativeID, err := p.fetchLatestShotID(ctx, machineURL)
	if err != nil {
		p.recordMachineError(machine.ID, err)
		return err
	}
	if latestNativeID == nil {
		log.Printf("system: sync (%s): machine /latest returned no lastShotId — skipped", machine.Name)
		return nil
	}
	// The machine answered /latest on its own (#1201) — record only this
	// machine's state, never the default-only lastSyncTime/lastSyncError.
	p.recordMachineReachable(machine.ID)
	p.maybeStoreFirmware(ctx, machine)

	recordErr, err := p.backfillShots(ctx, machine.ID, *latestNativeID,
		func(ctx context.Context, native int64) (map[string]any, int, error) {
			return p.fetchShot(ctx, machineURL, native)
		},
		func(shot map[string]any, native int64) (bool, error) {
			if p.machineDeleted(machine.ID) {
				return false, errMachineDeleted
			}
			// #1142: some firmware reports the shot id as a JSON string. An
			// unparseable one isn't a shot we can key, so skip it.
			if _, ok := jsNumberToInt64(shot["id"]); !ok {
				log.Printf("system: sync (%s): shot %d has unparseable id %#v — skipped", machine.Name, native, shot["id"])
				return false, nil
			}
			p.stampShotFirmware(machine.ID, shot, native == *latestNativeID)
			return true, nil
		},
		backfillLogs{prefix: "system: sync (" + machine.Name + ")", notFoundSuffix: " on machine", invalidReason: "has invalid data"})
	if err != nil {
		if recordErr {
			p.recordMachineError(machine.ID, err)
		}
		return err
	}
	p.syncNativeMaintenance(ctx, machine)
	return nil
}

// errMachineDeleted stops an import whose machine was deleted while it ran
// (#2316): the delete removed the machine's shots, and importing on would
// leave rows no machine owns.
var errMachineDeleted = errors.New("machine was deleted during the import")

// machineDeleted reports whether the registry no longer has the machine. A
// failed lookup is not a delete, so the import goes on.
func (p *Poller) machineDeleted(id int64) bool {
	m, err := p.registry.GetMachine(id)
	return err == nil && m == nil
}

// syncGaggiMateShots pulls a GaggiMate (#952 Part B): probes reachability via
// the WS adapter (live cache), then fetches /api/history/index.bin to find the
// latest shot ID and pulls missing .slog files — same blocklist/404 logic as
// the Gaggiuino path above. HTTP unreachable is not an error: the adapter probe
// already recorded reachability, so we return nil and skip the sync (the next
// scheduled tick will retry).
func (p *Poller) syncGaggiMateShots(ctx context.Context, machine *machines.Machine) error {
	// Probe via adapter (WS cache) — this sets MachineReachable independent of
	// whether the HTTP history endpoint is up.
	adapter, err := p.adapters.GetAdapter(machine)
	if err == nil {
		if _, serr := adapter.GetStatus(ctx, machine); serr == nil {
			p.recordMachineReachable(machine.ID)
			p.maybeStoreFirmware(ctx, machine)
		}
	}

	base, berr := syncBaseURLFor(ctx, machine)
	if berr != nil {
		log.Printf("system: gaggimate sync: machine URL unresolvable: %v", berr)
		return nil
	}

	latestMachineID, err := syncFetchGaggiMateIndex(ctx, base)
	if err != nil {
		// HTTP unreachable — machine may still be live via WS (e.g. only HTTP
		// is blocked). Not a hard error: return nil so the caller doesn't stamp
		// a sync failure and the next tick retries.
		log.Printf("system: gaggimate sync: history unreachable: %v", err)
		return nil
	}
	if latestMachineID == 0 {
		log.Printf("system: gaggimate sync: no shots on machine")
		if machine.IsDefault {
			p.recordSyncSuccess()
		}
		return nil
	}

	recordErr, err := p.backfillShots(ctx, machine.ID, latestMachineID,
		func(ctx context.Context, native int64) (map[string]any, int, error) {
			shot, status, err := syncFetchGaggiMateShot(ctx, base, native)
			if errors.Is(err, machines.ErrGaggiMateBadSlog) {
				// #2076: an unreadable .slog is one damaged shot, not a failing
				// machine: skip it like a malformed Gaggiuino shot (#1151).
				err = fmt.Errorf("shot %d: %w: %w", native, errMalformedShot, err)
			}
			return shot, status, err
		},
		func(shot map[string]any, native int64) (bool, error) {
			if p.machineDeleted(machine.ID) {
				return false, errMachineDeleted
			}
			p.stampShotFirmware(machine.ID, shot, native == latestMachineID)
			return true, nil
		},
		backfillLogs{prefix: "system: gaggimate sync", invalidReason: "has no id/datapoints"})
	if err != nil {
		if recordErr {
			if machine.IsDefault {
				p.recordSyncError(machine.ID, err)
			} else {
				p.recordMachineError(machine.ID, err)
			}
		}
		return err
	}
	if machine.IsDefault {
		p.recordSyncSuccess()
	}
	return nil
}

// fetchLatestShotID probes `${machineUrl}/latest`. A nil return means the
// machine reported no lastShotId (a valid, non-error "nothing to sync" state).
func (p *Poller) fetchLatestShotID(ctx context.Context, machineURL string) (*int64, error) {
	debugLogf("GET %s/latest", machineURL) // #714
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, machineURL+"/latest", nil)
	if err != nil {
		return nil, err
	}
	resp, err := syncClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("machine /latest returned HTTP %d", resp.StatusCode)
	}
	var rows []map[string]any
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rows); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	id, ok := jsNumberToInt64(rows[0]["lastShotId"])
	if !ok {
		return nil, nil
	}
	// A bogus/corrupted id from the machine would send backfillShots looping
	// over millions of ids (blocklisting each 404), and a native id >=
	// MachineIDOffset would collide with another machine's global id range.
	if id < 0 || id >= shots.MachineIDOffset {
		log.Printf("system: sync: machine reported out-of-range lastShotId %d — ignored", id)
		return nil, nil
	}
	debugLogf("/latest lastShotId=%d", id)
	return &id, nil
}

// fetchShot fetches `${machineUrl}/{i}`. status is the HTTP status on an error
// (0 for a transport error), so the caller can special-case 404.
func (p *Poller) fetchShot(ctx context.Context, machineURL string, id int64) (map[string]any, int, error) {
	shotStartedAt := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, machineURL+"/"+strconv.FormatInt(id, 10), nil)
	if err != nil {
		return nil, 0, err
	}
	resp, err := syncClient.Do(req)
	if err != nil {
		debugLogf("GET %s/%d failed after %dms: %v", machineURL, id, time.Since(shotStartedAt).Milliseconds(), err)
		return nil, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		debugLogf("GET %s/%d failed after %dms: HTTP %d", machineURL, id, time.Since(shotStartedAt).Milliseconds(), resp.StatusCode)
		return nil, resp.StatusCode, fmt.Errorf("machine returned HTTP %d for shot %d", resp.StatusCode, id)
	}
	// Read the whole body before decoding. A read failure means the response
	// was cut short — a dropped connection or a cancelled ctx, which surfaces
	// as io.ErrUnexpectedEOF rather than a net.Error — and must abort the sync
	// so the next run retries this shot. Tagging it as malformed would skip it
	// for good once a later shot lands above it (#1151).
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if len(body) == 0 {
		// #1824: a 200 with a zero-length body is as hopeless as a torn one — a
		// failing SD card answers this way — so it is skipped, never
		// blocklisted, and logged as an empty response.
		return nil, resp.StatusCode, fmt.Errorf("shot %d: %w: %w", id, errMalformedShot, errEmptyShot)
	}
	var shot map[string]any
	if err := json.Unmarshal(body, &shot); err != nil {
		// #1151: a fully received 200 whose body we still can't decode is
		// hopeless data, not a transient failure — tag it so the caller skips
		// only this shot and carries on.
		return nil, resp.StatusCode, fmt.Errorf("shot %d: %w: %v", id, errMalformedShot, err)
	}
	debugLogf("GET %s/%d -> %dms", machineURL, id, time.Since(shotStartedAt).Milliseconds())
	return shot, resp.StatusCode, nil
}

// shotFirmwareVersion returns the firmware version a shot reports itself
// (the first non-empty of softwareVersion, firmware, buildNumber, buildDate,
// version), or "" when it reports none.
func shotFirmwareVersion(shot map[string]any) string {
	for _, key := range []string{"softwareVersion", "firmware", "buildNumber", "buildDate", "version"} {
		if v, ok := shot[key]; ok {
			if s := jsStringify(v); s != "" {
				return s
			}
		}
	}
	return ""
}

// stampShotFirmware stamps shot with the firmware it was pulled with
// (#1197 point 3, #1201, #2317), keyed by the machine the shot came from. A
// version the shot reports itself wins and refreshes machineID's cached
// version, also while the machine stays reachable. Without one, only the
// newest shot of a sync run (newest) gets the cached version: an older shot
// imported in the same run may have been brewed before a firmware update, so
// it stays unstamped rather than carrying a version it was not brewed with.
func (p *Poller) stampShotFirmware(machineID int64, shot map[string]any, newest bool) {
	p.state.mu.Lock()
	defer p.state.mu.Unlock()
	ms := p.state.machine(machineID)
	if v := shotFirmwareVersion(shot); v != "" {
		if ms.version == nil || *ms.version != v {
			ms.version = &v
			log.Printf("system: firmware (from shot, machine %d): %s", machineID, v)
		}
		shot["glpFirmwareVersion"] = v
		return
	}
	if newest && ms.version != nil {
		shot["glpFirmwareVersion"] = *ms.version
	}
}

// recordMachineReachable records a successful contact with machineID. An
// unreachable->reachable transition also re-sniffs a dropped firmware version
// (markReachableLocked).
func (p *Poller) recordMachineReachable(machineID int64) {
	p.state.mu.Lock()
	defer p.state.mu.Unlock()
	markReachableLocked(p.state.machine(machineID), time.Now().UnixMilli())
}

func (p *Poller) recordSyncSuccess() {
	p.state.mu.Lock()
	defer p.state.mu.Unlock()
	now := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	p.state.lastSyncTime = &now
	p.state.lastSyncError = nil
}

// recordMachineError records a non-default machine's own sync failure
// (#1201): its reachability/error only, never the default-only lastSyncError/
// lastSyncTime.
func (p *Poller) recordMachineError(machineID int64, err error) {
	p.state.mu.Lock()
	defer p.state.mu.Unlock()
	msg := redact.Redact(err.Error())
	ms := p.state.machine(machineID)
	reachable := false
	ms.reachable = &reachable
	ms.lastError = &msg
}

// recordSyncError records a failed default-machine sync: its per-machine
// reachability/error plus the default-only lastSyncError/lastSyncTime GET
// /api/status reports.
func (p *Poller) recordSyncError(machineID int64, err error) {
	p.state.mu.Lock()
	defer p.state.mu.Unlock()
	msg := redact.Redact(err.Error())
	now := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	p.state.lastSyncError = &msg
	p.state.lastSyncTime = &now
	ms := p.state.machine(machineID)
	reachable := false
	ms.reachable = &reachable
	ms.lastError = &msg
}

// effectiveSyncMax returns the shot id (in the counter epoch whose offset is
// given, #2315) the sync should resume after for machineID: the highest
// native id already stored locally for that machine, advanced only by
// blocklist entries that belong to that machine's own native id range. A
// blocklist entry is a *global* id
// (machineID*shots.MachineIDOffset + nativeId), so another machine's or a
// demo id must not advance the cursor — otherwise it would push effectiveMax
// past every one of this machine's own ids for good (#1147, #1148). For
// machine 1 this is exactly the old 0 < n < 10M check.
func effectiveSyncMax(machineID, offset, maxLocalNative int64, blocklist []string) int64 {
	effectiveMax := maxLocalNative
	if _, highestOwned := ownedBlocklist(machineID, offset, blocklist); highestOwned > effectiveMax {
		effectiveMax = highestOwned
	}
	return effectiveMax
}

// ownedBlocklist returns the blocklist values owned by machineID's own native
// id range and epoch plus the highest native id among them. Unparseable
// values, other machines' ids, an earlier epoch's ids and demo/out-of-range
// ids are left out — the same ownership rule effectiveSyncMax applies
// (#1147/#1148/#2315).
func ownedBlocklist(machineID, offset int64, blocklist []string) ([]string, int64) {
	var values []string
	var highest int64
	for _, b := range blocklist {
		n, perr := strconv.ParseInt(b, 10, 64)
		if perr != nil {
			continue
		}
		native, ok := shots.NativeShotIDIfOwned(machineID, offset, n)
		if !ok {
			continue
		}
		values = append(values, b)
		if native > highest {
			highest = native
		}
	}
	return values, highest
}

// withoutBlocklistValues returns blocklist with every value in values dropped.
func withoutBlocklistValues(blocklist, values []string) []string {
	drop := make(map[string]struct{}, len(values))
	for _, v := range values {
		drop[v] = struct{}{}
	}
	out := make([]string, 0, len(blocklist))
	for _, v := range blocklist {
		if _, gone := drop[v]; !gone {
			out = append(out, v)
		}
	}
	return out
}

// jsNumberToInt64 accepts the float64 encoding/json produces for a JSON
// number, an int64, or a numeric JSON string (some firmware builds quote the
// id), tolerating whatever the machine's firmware sends.
func jsNumberToInt64(v any) (int64, bool) {
	switch t := v.(type) {
	case float64:
		return int64(t), true
	case int64:
		return t, true
	case json.Number:
		n, err := t.Int64()
		return n, err == nil
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(t), 10, 64)
		return n, err == nil
	}
	return 0, false
}

// jsStringify renders a firmware-field value: a JSON string stays itself, a
// JSON number prints without a trailing ".0".
func jsStringify(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'g', -1, 64)
	case bool:
		return strconv.FormatBool(t)
	}
	return ""
}
