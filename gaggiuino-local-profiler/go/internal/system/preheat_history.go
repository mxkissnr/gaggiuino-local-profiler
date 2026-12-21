package system

import (
	"encoding/json"
	"log"
	"os"
	"sync"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/datadir"
)

// This file records finished preheat runs so the MCP get_preheat_history tool
// (a later slice of #1196) has data to read. preheat.go only ever persisted
// the CURRENT preheat state (preheat_state.json); a finished run's timeline —
// when the machine really switched on, how the temperature climbed, when it
// stabilised against the target and when it switched off — was discarded.
// Closed runs are kept oldest-first on disk and served newest-first by
// PreheatHistory.

const (
	// preheatHistoryMaxRuns is how many finished runs are retained on disk.
	preheatHistoryMaxRuns = 30
	// preheatHistoryMaxSamples caps one run's stored samples. The 30s spacing
	// plus the 60-minute recording window already bound a run to ~121 samples;
	// this is the hard ceiling the tick enforces regardless.
	preheatHistoryMaxSamples = 180
	// preheatSampleIntervalMS is the minimum gap between two stored samples.
	preheatSampleIntervalMS = 30_000
	// preheatRunMaxAgeMS stops sampling a run older than 60 minutes (a run
	// that never stabilised and was never closed).
	preheatRunMaxAgeMS = 60 * 60 * 1000
	// lastReadyByAttachWindowMS is how soon after a ready-by run's planned
	// switch-on the run must open for the ready-by target to be attributed to
	// it.
	lastReadyByAttachWindowMS = 15 * 60 * 1000
)

// preheatHistoryFile mirrors PREHEAT_STATE_FILE's layout, under datadir.Root.
// A var, not a const, so tests can point it at a temp dir (same seam as
// config.OptionsFile).
var preheatHistoryFile = datadir.Path("preheat_history.json")

// PreheatSample is one temperature reading inside a run. TS is seconds since
// the run's real SwitchOnAt.
type PreheatSample struct {
	TS      float64 `json:"t_s"`
	TempC   float64 `json:"temp_c"`
	TargetC float64 `json:"target_c"`
}

// PreheatRun is one machine-on session recorded as a preheat. SwitchOnAt stays
// the real switch-on time even after the stability shortcut moves the
// runtime's own SwitchOnAt back to backdate "preheat complete".
type PreheatRun struct {
	// MachineID is the machine the run belongs to (#2247). A run recorded
	// before #2247 has none (0) and counts as the default machine's.
	MachineID         int64           `json:"machineId,omitempty"`
	SwitchOnAt        int64           `json:"switchOnAt"`
	SwitchOffAt       *int64          `json:"switchOffAt"`
	PreheatMinutes    int             `json:"preheatMinutes"`
	PredictedReadyAt  int64           `json:"predictedReadyAt"`
	StableAt          *int64          `json:"stableAt"`
	ReadyByTargetAt   *int64          `json:"readyByTargetAt"`
	PlannedSwitchOnAt *int64          `json:"plannedSwitchOnAt"`
	Samples           []PreheatSample `json:"samples"`
	// MachineReadyAt is when a Gaggiuino that reports its own warm-up state
	// (#2512) was first polled with its countdown at 0 during this run; a run
	// on an already warm machine gets its first poll's time. nil for machines
	// without that state.
	MachineReadyAt *int64 `json:"machineReadyAt,omitempty"`
	// MachineCountdown is true when the machine reported its own warm-up
	// countdown during this run (#2536), whether or not the countdown reached 0
	// before the run closed. A stable boiler does not end such a countdown.
	MachineCountdown bool `json:"machineCountdown,omitempty"`
}

// readyByPair is the ready-by target captured at the moment
// checkReadyByPreheat turned the machine on, held until the run it started
// opens and can claim it.
type readyByPair struct {
	readyByTargetAt   int64
	plannedSwitchOnAt int64
}

// preheatHistoryStore holds the closed runs of every machine (oldest first)
// plus, per machine (#2247), the open run and the pending ready-by pair. It
// has its own mutex rather than reusing
// Poller.state's: every access here is self-contained (it never needs a
// Poller.state or RuntimeState field), so a separate lock avoids adding a third
// participant to the documented RuntimeState.mu -> state.mu ordering.
type preheatHistoryStore struct {
	mu          sync.Mutex
	loaded      bool
	runs        []PreheatRun
	open        map[int64]*PreheatRun
	lastReadyBy map[int64]*readyByPair
}

// ensureLoadedLocked reads preheatHistoryFile once. A missing file is a normal
// first run, not a failure; any other error leaves an empty history and is
// logged exactly once (loaded is set before the read so it never retries).
func (s *preheatHistoryStore) ensureLoadedLocked() {
	if s.loaded {
		return
	}
	s.loaded = true
	data, err := os.ReadFile(preheatHistoryFile)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("system: preheat history load failed: %v", err)
		}
		return
	}
	var runs []PreheatRun
	if err := json.Unmarshal(data, &runs); err != nil {
		log.Printf("system: preheat history parse failed: %v", err)
		return
	}
	s.runs = runs
}

// saveLocked writes the closed runs atomically (tmp + rename, like
// savePreheatState). Best-effort: callers have nothing useful to do on error.
func (s *preheatHistoryStore) saveLocked() {
	b, err := json.Marshal(s.runs)
	if err != nil {
		return
	}
	tmp := preheatHistoryFile + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, preheatHistoryFile)
}

// finalizeOpenRunLocked stamps machine id's open run's switch-off, appends it
// to the history, trims that machine's oldest runs and persists. No-op when
// nothing is open for it.
func (s *preheatHistoryStore) finalizeOpenRunLocked(id int64, now int64) {
	run := s.open[id]
	if run == nil {
		return
	}
	at := now
	run.SwitchOffAt = &at
	s.runs = append(s.runs, *run)
	delete(s.open, id)
	s.trimRunsLocked(id)
	s.saveLocked()
}

// trimRunsLocked drops machine id's oldest closed runs beyond
// preheatHistoryMaxRuns. The cap is per machine (#2247), so a busy second
// machine never pushes the default machine's runs out; runs recorded before
// #2247 (no machine id) form their own group.
func (s *preheatHistoryStore) trimRunsLocked(id int64) {
	n := 0
	for _, r := range s.runs {
		if r.MachineID == id {
			n++
		}
	}
	drop := n - preheatHistoryMaxRuns
	if drop <= 0 {
		return
	}
	kept := s.runs[:0]
	for _, r := range s.runs {
		if r.MachineID == id && drop > 0 {
			drop--
			continue
		}
		kept = append(kept, r)
	}
	s.runs = kept
}

// openPreheatRun starts recording a run for machine id at the real switch-on
// time now.
func (p *Poller) openPreheatRun(id int64, now int64) {
	// #2512: the same window ready-by plans with (taken before the history
	// lock, which never nests with p.state.mu).
	minutes := p.preheatMinutesFor(id)
	p.preheatHist.mu.Lock()
	defer p.preheatHist.mu.Unlock()
	s := &p.preheatHist
	s.ensureLoadedLocked()
	// At most one open run per machine: a leftover one is finalised rather
	// than dropped.
	s.finalizeOpenRunLocked(id, now)
	run := PreheatRun{
		MachineID:        id,
		SwitchOnAt:       now,
		PreheatMinutes:   minutes,
		PredictedReadyAt: now + int64(minutes)*60_000,
		Samples:          []PreheatSample{},
	}
	if lr := s.lastReadyBy[id]; lr != nil {
		delete(s.lastReadyBy, id)
		diff := now - lr.plannedSwitchOnAt
		if diff < 0 {
			diff = -diff
		}
		if diff <= lastReadyByAttachWindowMS {
			ready := lr.readyByTargetAt
			planned := lr.plannedSwitchOnAt
			run.ReadyByTargetAt = &ready
			run.PlannedSwitchOnAt = &planned
		}
	}
	if s.open == nil {
		s.open = map[int64]*PreheatRun{}
	}
	s.open[id] = &run
}

// recordPreheatSample appends one sample to machine id's open run, at most
// every 30s, only before it stabilises and only while it is younger than 60
// minutes.
func (p *Poller) recordPreheatSample(id int64, now int64, temp, target float64) {
	if temp == 0 {
		return
	}
	p.preheatHist.mu.Lock()
	defer p.preheatHist.mu.Unlock()
	run := p.preheatHist.open[id]
	if run == nil || run.StableAt != nil {
		return
	}
	if now-run.SwitchOnAt >= preheatRunMaxAgeMS {
		return
	}
	if len(run.Samples) >= preheatHistoryMaxSamples {
		return
	}
	ts := float64(now-run.SwitchOnAt) / 1000
	if n := len(run.Samples); n > 0 && ts-run.Samples[n-1].TS < float64(preheatSampleIntervalMS)/1000 {
		return
	}
	run.Samples = append(run.Samples, PreheatSample{TS: ts, TempC: temp, TargetC: target})
}

// markPreheatStable stamps machine id's open run's stability time. Callers
// must do this BEFORE moving the runtime's SwitchOnAt backwards; the run's own
// SwitchOnAt deliberately stays the real switch-on time.
func (p *Poller) markPreheatStable(id int64, now int64) {
	p.preheatHist.mu.Lock()
	defer p.preheatHist.mu.Unlock()
	if run := p.preheatHist.open[id]; run != nil && run.StableAt == nil {
		at := now
		run.StableAt = &at
	}
}

// markMachineCountdown notes that machine id's open run is on a machine that
// reports its own warm-up countdown (#2536).
func (p *Poller) markMachineCountdown(id int64) {
	p.preheatHist.mu.Lock()
	defer p.preheatHist.mu.Unlock()
	if run := p.preheatHist.open[id]; run != nil {
		run.MachineCountdown = true
	}
}

// markMachineWarmupDone stamps machine id's open run's MachineReadyAt once,
// on the first poll whose machine warm-up countdown reads 0 (#2512).
func (p *Poller) markMachineWarmupDone(id int64, now int64) {
	p.preheatHist.mu.Lock()
	defer p.preheatHist.mu.Unlock()
	if run := p.preheatHist.open[id]; run != nil && run.MachineReadyAt == nil {
		at := now
		run.MachineReadyAt = &at
	}
}

// closePreheatRun finalises and persists machine id's open run at switch-off.
func (p *Poller) closePreheatRun(id int64, now int64) {
	p.preheatHist.mu.Lock()
	defer p.preheatHist.mu.Unlock()
	p.preheatHist.ensureLoadedLocked()
	p.preheatHist.finalizeOpenRunLocked(id, now)
}

// discardEmptyPreheatRun drops the open run without finalising it when it has
// no samples yet. A run opened by startLivePolling while the machine was
// already in standby is ended by the very next standby poll; without this it
// would leave an empty one-second entry in the history. A run that already has
// samples is left for closePreheatRun to finalise as usual (which entering
// standby does right after this). Returns true when an empty run was dropped.
func (p *Poller) discardEmptyPreheatRun(id int64) bool {
	p.preheatHist.mu.Lock()
	defer p.preheatHist.mu.Unlock()
	if run := p.preheatHist.open[id]; run != nil && len(run.Samples) == 0 {
		delete(p.preheatHist.open, id)
		return true
	}
	return false
}

// rememberLastReadyBy captures machine id's ready-by pair just before
// checkReadyByPreheat clears it, for the run that turn-on is about to start.
func (p *Poller) rememberLastReadyBy(id int64, readyByTargetAt, plannedSwitchOnAt *int64) {
	if readyByTargetAt == nil || plannedSwitchOnAt == nil {
		return
	}
	p.preheatHist.mu.Lock()
	defer p.preheatHist.mu.Unlock()
	if p.preheatHist.lastReadyBy == nil {
		p.preheatHist.lastReadyBy = map[int64]*readyByPair{}
	}
	p.preheatHist.lastReadyBy[id] = &readyByPair{
		readyByTargetAt:   *readyByTargetAt,
		plannedSwitchOnAt: *plannedSwitchOnAt,
	}
}

// PreheatHistory returns a deep copy of the default machine's recorded runs,
// newest first, with its currently open run (SwitchOffAt == nil) as the first
// element when one exists. Runs recorded before #2247 carry no machine id and
// count as the default machine's. The MCP get_preheat_history tool reads
// through this.
func (p *Poller) PreheatHistory() []PreheatRun {
	defaultID, _ := p.defaultMachineID()
	p.preheatHist.mu.Lock()
	defer p.preheatHist.mu.Unlock()
	p.preheatHist.ensureLoadedLocked()
	out := make([]PreheatRun, 0, len(p.preheatHist.runs)+1)
	if open := p.preheatHist.open[defaultID]; open != nil {
		out = append(out, copyPreheatRun(*open))
	}
	for i := len(p.preheatHist.runs) - 1; i >= 0; i-- {
		if r := p.preheatHist.runs[i]; r.MachineID == defaultID || r.MachineID == 0 {
			out = append(out, copyPreheatRun(r))
		}
	}
	return out
}

func copyPreheatRun(r PreheatRun) PreheatRun {
	out := r
	out.SwitchOffAt = copyInt64Ptr(r.SwitchOffAt)
	out.StableAt = copyInt64Ptr(r.StableAt)
	out.MachineReadyAt = copyInt64Ptr(r.MachineReadyAt)
	out.ReadyByTargetAt = copyInt64Ptr(r.ReadyByTargetAt)
	out.PlannedSwitchOnAt = copyInt64Ptr(r.PlannedSwitchOnAt)
	if r.Samples != nil {
		out.Samples = make([]PreheatSample, len(r.Samples))
		copy(out.Samples, r.Samples)
	}
	return out
}

func copyInt64Ptr(v *int64) *int64 {
	if v == nil {
		return nil
	}
	c := *v
	return &c
}
