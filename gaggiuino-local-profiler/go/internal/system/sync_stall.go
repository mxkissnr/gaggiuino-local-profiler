package system

import (
	"context"
	"log"
	"net/http"
	"strconv"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/httputil"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// syncStallCycles is how many sync cycles in a row may end without a
// counter-reset verdict before the machine's sync counts as stalled (#2351):
// the machine no longer serves any shot GLP could compare, so without the
// user nothing would ever be imported again.
const syncStallCycles = 3

// noteResetVerdict records the outcome of one sync cycle's counter-reset
// check for machineID (#2351): decided false counts a cycle without a
// verdict, decided true ends the count. The moment the count reaches
// syncStallCycles is logged once.
func (p *Poller) noteResetVerdict(machineID int64, decided bool) {
	p.state.mu.Lock()
	defer p.state.mu.Unlock()
	ms := p.state.machine(machineID)
	if decided {
		ms.syncUndecided = 0
		return
	}
	ms.syncUndecided++
	if ms.syncUndecided == syncStallCycles {
		log.Printf("system: machine %d: sync stalled — no counter-reset verdict for %d cycles in a row, Settings → Machines asks the user", machineID, syncStallCycles)
	}
}

// startEpochForStalledSync is the user's answer to a stalled sync (#2351):
// it starts machineID's next counter epoch through startNextShotEpochLocked,
// the automatic reset's own code under epochMu, so the next sync imports the
// machine's shots under fresh GLP numbers and leaves every stored shot alone.
// It acts only while the sync is stalled; a second click, or a click after
// the sync found a verdict on its own, starts nothing and started is false.
//
// The stall check, the epoch read and the epoch comparison all run under
// epochMu. Two clicks that both saw the stall therefore cannot start two
// epochs: the winner compares its epoch and commits, and the loser then
// either fails the stall re-check or fails the epoch comparison. Ephemeral
// checks outside the lock would let a request read the epoch the winner had
// just committed, match it under the lock and start another epoch.
func (p *Poller) startEpochForStalledSync(machineID int64) (next shots.ShotEpoch, started bool, err error) {
	if p.shots == nil {
		return shots.ShotEpoch{}, false, nil
	}
	p.epochMu.Lock()
	defer p.epochMu.Unlock()
	if !p.MachineStatus(machineID).SyncStalled {
		return shots.ShotEpoch{}, false, nil
	}
	epoch, err := p.shots.CurrentShotEpoch(machineID)
	if err != nil {
		return shots.ShotEpoch{}, false, err
	}
	blocklist, err := p.shots.GetBlocklist()
	if err != nil {
		return shots.ShotEpoch{}, false, err
	}
	maxLocalID, err := p.shots.MaxNativeShotID(machineID)
	if err != nil {
		return shots.ShotEpoch{}, false, err
	}
	next, started, err = p.startNextShotEpochLocked(machineID, epoch, effectiveSyncMax(machineID, epoch.Offset, maxLocalID, blocklist))
	if err != nil || !started {
		return next, false, err
	}
	log.Printf("system: machine %d: the user started a new shot numbering for the stalled sync (local shots up to %d) — new shots continue after shot %d (epoch %d)", machineID, maxLocalID, next.Offset, next.Epoch)
	return next, true, nil
}

// postNewShotEpoch serves POST /api/machines/{id}/new-shot-epoch (#2351),
// the button at a stalled machine in Settings → Machines. 200 {ok, epoch}
// when a new epoch started, and a sync starts in the background; 409 {error, code: "not_stalled"} when the
// machine's sync is not stalled (nothing changes, so a double click starts
// one epoch); 400 for an id that is not a positive number; 404 for an
// unknown machine.
func (h *Handlers) postNewShotEpoch(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid machine id")
		return
	}
	m, err := h.poller.registry.GetMachine(id)
	if err != nil {
		internalError(w, err)
		return
	}
	if m == nil {
		writeError(w, http.StatusNotFound, "machine not found")
		return
	}
	next, started, err := h.poller.startEpochForStalledSync(m.ID)
	if err != nil {
		internalError(w, err)
		return
	}
	if !started {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "the sync of this machine is not stalled", "code": "not_stalled"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "epoch": next.Epoch})
	// #2585: import the new shots now, whenever the last manual sync ran.
	httputil.SafeGo("system: sync after a new shot numbering", func() { h.poller.RunManualSync(context.Background()) })
}
