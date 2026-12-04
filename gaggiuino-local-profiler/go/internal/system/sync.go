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

	// #2315: check for a counter reset before the cursor is used, both when
	// the machine's latest sits below the shots GLP holds in this epoch (its
	// newest shots were deleted on the machine, GaggiMate's latest is the
	// highest id in its index, #1826, or its counter was reset) and whenever
	// there is something to import: after a reset the user may brew as many
	// shots as GLP holds before the next sync, and then latest is not below
	// them. A reset starts a new epoch whose shots continue after every id
	// this epoch used, stored or blocklisted.
	effectiveMax := effectiveSyncMax(machineID, epoch.Offset, maxLocalID, blocklist)
	if latestNative > 0 && maxLocalID > 0 && (maxLocalID > latestNative || latestNative > effectiveMax) {
		reset, recordErr, rerr := p.counterReset(ctx, machineID, epoch, latestNative, maxLocalID, fetch, logs)
		if rerr != nil {
			return recordErr, rerr
		}
		if reset {
			offset := epoch.Offset + effectiveMax
			next, serr := p.shots.StartShotEpoch(machineID, offset)
			if serr != nil {
				return false, serr
			}
			log.Printf("%s: machine shot counter reset (latest %d, local shots up to %d) — new shots continue after shot %d (epoch %d)", logs.prefix, latestNative, maxLocalID, offset, next.Epoch)
			epoch, maxLocalID = next, 0
			effectiveMax = effectiveSyncMax(machineID, epoch.Offset, maxLocalID, blocklist)
		}
	}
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
	return false, nil
}

// resetProbeKey identifies one counter-reset probe of a machine (#2315):
// the epoch, the machine's latest id and the native id that was read.
type resetProbeKey struct {
	epoch, latest, native int64
}

// counterReset reports whether machineID's shot counter was reset (#2315).
// It compares one shot the machine serves with GLP's stored copy by
// timestamp, a shot's identity (#1162); duration and values may change on a
// re-sync (#1609).
//   - Normally the probe is the stored shot with the highest native id
//     <= latestNative in this epoch: another timestamp at the same number
//     is a reset.
//   - When GLP holds none of this epoch's ids at or below latestNative
//     (deleted or blocklisted), the probe is the machine's shot latestNative:
//     it is a reset only when that shot is newer than GLP's newest shot of
//     this epoch (stored at maxLocalID). Without a reset a lower number is an
//     older shot; timestamps rise with the shot number on real machines.
//
// A 404, an empty/malformed body, or a timestamp that is missing, not a
// JSON number or 0 on either side (shots.TimestampOf, the parser the stored
// value came from) cannot be compared and is not a reset. A "no reset"
// verdict read from the machine is remembered per machine for the same
// probe key, so an unchanged state is downloaded once, not every cycle.
// recordErr follows backfillShots: true only for a transport error.
func (p *Poller) counterReset(
	ctx context.Context,
	machineID int64, epoch shots.ShotEpoch, latestNative, maxLocalID int64,
	fetch func(ctx context.Context, native int64) (map[string]any, int, error),
	logs backfillLogs,
) (reset, recordErr bool, err error) {
	probe, storedTS, ok, err := p.shots.StoredShotAtOrBelow(machineID, epoch.Epoch, latestNative)
	if err != nil {
		return false, false, err
	}
	newerOnly := false
	if !ok {
		_, storedTS, ok, err = p.shots.StoredShotAtOrBelow(machineID, epoch.Epoch, maxLocalID)
		if err != nil {
			return false, false, err
		}
		if !ok {
			return false, false, nil
		}
		probe, newerOnly = latestNative, true
	}
	key := resetProbeKey{epoch: epoch.Epoch, latest: latestNative, native: probe}
	if cached, hit := p.resetProbeOK.Load(machineID); hit && cached == key {
		return false, false, nil
	}
	shot, status, ferr := fetch(ctx, probe)
	if ferr != nil {
		if status == http.StatusNotFound || errors.Is(ferr, errMalformedShot) {
			log.Printf("%s: shot %d could not be read to check for a counter reset (%v) — checking again next cycle", logs.prefix, probe, ferr)
			return false, false, nil
		}
		return false, true, ferr
	}
	ts := shots.TimestampOf(shot)
	if ts <= 0 || storedTS <= 0 {
		log.Printf("%s: shot %d has no comparable timestamp (machine %d, stored %d) — not a counter reset", logs.prefix, probe, ts, storedTS)
		p.resetProbeOK.Store(machineID, key)
		return false, false, nil
	}
	if newerOnly {
		reset = ts > storedTS
	} else {
		reset = ts != storedTS
	}
	if !reset {
		p.resetProbeOK.Store(machineID, key)
	}
	return reset, false, nil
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
			p.stampShotFirmware(machine.ID, shot)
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
		if !p.beginOtherMachineSync(machine.ID) {
			continue
		}
		err := p.syncOneOtherMachine(ctx, machine)
		p.endOtherMachineSync(machine.ID)
		if err != nil {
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

// beginOtherMachineSync/endOtherMachineSync are the #773 per-machine
// single-run guard behind otherSyncInFlight — the same locking pattern as
// defaultSyncInFlight, but keyed by machine id.
func (p *Poller) beginOtherMachineSync(machineID int64) bool {
	p.state.mu.Lock()
	defer p.state.mu.Unlock()
	if p.state.otherSyncInFlight[machineID] {
		return false
	}
	if p.state.otherSyncInFlight == nil {
		p.state.otherSyncInFlight = map[int64]bool{}
	}
	p.state.otherSyncInFlight[machineID] = true
	return true
}

func (p *Poller) endOtherMachineSync(machineID int64) {
	p.state.mu.Lock()
	defer p.state.mu.Unlock()
	delete(p.state.otherSyncInFlight, machineID)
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

	recordErr, err := p.backfillShots(ctx, machine.ID, *latestNativeID,
		func(ctx context.Context, native int64) (map[string]any, int, error) {
			return p.fetchShot(ctx, machineURL, native)
		},
		func(shot map[string]any, native int64) (bool, error) {
			// #1142: some firmware reports the shot id as a JSON string. An
			// unparseable one isn't a shot we can key, so skip it.
			if _, ok := jsNumberToInt64(shot["id"]); !ok {
				log.Printf("system: sync (%s): shot %d has unparseable id %#v — skipped", machine.Name, native, shot["id"])
				return false, nil
			}
			p.stampShotFirmware(machine.ID, shot)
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
			p.stampShotFirmware(machine.ID, shot)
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

// captureMachineVersionFromShot sniffs a firmware version out of a freshly
// pulled shot, keyed by the machine the shot came from. It only sets the
// version when none is cached yet (#1201).
func (p *Poller) captureMachineVersionFromShot(machineID int64, shot map[string]any) {
	p.state.mu.Lock()
	defer p.state.mu.Unlock()
	ms := p.state.machine(machineID)
	if ms.version != nil {
		return
	}
	for _, key := range []string{"softwareVersion", "firmware", "buildNumber", "buildDate", "version"} {
		if v, ok := shot[key]; ok {
			if s := jsStringify(v); s != "" {
				ms.version = &s
				log.Printf("system: Gaggiuino firmware (from shot, machine %d): %s", machineID, s)
				return
			}
		}
	}
}

// machineVersion returns machineID's cached firmware version, nil when none
// has been sniffed yet.
func (p *Poller) machineVersion(machineID int64) *string {
	p.state.mu.Lock()
	defer p.state.mu.Unlock()
	ms := p.state.machines[machineID]
	if ms == nil {
		return nil
	}
	return ms.version
}

// stampShotFirmware stamps shot with machineID's cached firmware version
// (#1197 point 3, #1201) so a shot carries the firmware of the machine that
// pulled it, not another machine's.
func (p *Poller) stampShotFirmware(machineID int64, shot map[string]any) {
	p.captureMachineVersionFromShot(machineID, shot)
	if ver := p.machineVersion(machineID); ver != nil {
		shot["glpFirmwareVersion"] = *ver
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
