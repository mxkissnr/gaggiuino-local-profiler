package system

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/ha"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/httputil"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines/proto"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/maintenance"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/sse"
)

// LiveTransport is the WS-vs-MQTT dispatch seam (#608) — *mqtt.Transport
// satisfies it. Each method's second return is true when MQTT is the active
// transport for this machine (only ever a default Gaggiuino machine, #1447,
// and only when the Settings toggle is on MQTT with a broker configured): the
// poller then uses the returned value (possibly nil, if the MQTT cache is
// stale/empty) instead of the adapter's WS session. An interface (not a
// direct internal/mqtt import) keeps this central package decoupled from the
// transport implementation, the same pattern AdapterProvider already
// follows here.
type LiveTransport interface {
	SensorSnapshot(isDefaultMachine bool) (*proto.SensorStateSnapshotDto, bool)
	SystemState(isDefaultMachine bool) (*proto.SystemStateDto, bool)
}

// This file implements the 1s live-polling loop plus
// checkAndApplyMachinePower/backgroundHaCheck, the 30s HA-switch-state watcher
// that starts/stops it. The shot-sync triggers are in sync_triggers.go.

// liveDatapoints is the fixed set of per-tenth-second arrays the brew
// accumulator fills during a brew — the exact shape GET /api/shots/:id already
// stores for a finished shot, reused here unchanged for the in-progress
// GET /api/live/data / live-snapshot SSE payload.
type liveDatapoints struct {
	TimeInShot        []int `json:"timeInShot"`
	Pressure          []int `json:"pressure"`
	Temperature       []int `json:"temperature"`
	ShotWeight        []int `json:"shotWeight"`
	WeightFlow        []int `json:"weightFlow"`
	PumpFlow          []int `json:"pumpFlow"`
	TargetTemperature []int `json:"targetTemperature"`
}

type liveAccumState struct {
	startTime   int64
	profileName string
	prevWeight  float64
	// #2511: meter reading at brew start (nil = not reported) and the live-power integral over the brew.
	startWh      *float64
	powerWh      float64
	powerAt      int64
	powerMissing bool
	datapoints   liveDatapoints
}

// modeDatapoints is the simpler per-tick datapoint set #902's steam/flush
// live sessions accumulate — timeInMode/pressure/temperature only, no
// weight/flow (neither mode moves the scale).
type modeDatapoints struct {
	TimeInMode  []int `json:"timeInMode"`
	Pressure    []int `json:"pressure"`
	Temperature []int `json:"temperature"`
}

// modeAccumState is the same start/accumulate/stop lifecycle as
// liveAccumState, minus the brew-only profileName/prevWeight.
type modeAccumState struct {
	startTime  int64
	datapoints modeDatapoints
}

// LiveData is openapi.yaml's LiveData schema exactly — GET /api/live/data's
// response and the live-snapshot SSE event's payload, both built by
// buildLiveDataResponse() (#736: single source of truth for both).
type LiveData struct {
	IsLive           bool            `json:"isLive"`
	ProfileName      string          `json:"profileName"`
	Datapoints       *liveDatapoints `json:"datapoints"`
	Seq              int             `json:"seq"`
	MachineReachable *bool           `json:"machineReachable"`

	// #902: steam/flush live sessions — same shape as the brew fields
	// above, kept separate from isLive/datapoints since isLive's meaning
	// (brew-only) is relied on by the frontend's post-brew shot-list reload
	// and must not fire on steam/flush end.
	IsSteaming      bool            `json:"isSteaming"`
	SteamSeq        int             `json:"steamSeq"`
	SteamDatapoints *modeDatapoints `json:"steamDatapoints"`
	IsFlushing      bool            `json:"isFlushing"`
	FlushSeq        int             `json:"flushSeq"`
	FlushDatapoints *modeDatapoints `json:"flushDatapoints"`
	// #983: descale live sessions, same shape as steam/flush above.
	IsDescaling       bool            `json:"isDescaling"`
	DescaleSeq        int             `json:"descaleSeq"`
	DescaleDatapoints *modeDatapoints `json:"descaleDatapoints"`

	// #902: idle stats — always present (not gated behind isLive), so the
	// Live tab can show current readings while nothing is running. Sourced
	// from the already-populated per-tick machineStatus, no extra sensor
	// calls. null (nil) until the first successful poll populates it.
	Temperature       *float64 `json:"temperature"`
	TargetTemperature *float64 `json:"targetTemperature"`
	Pressure          *float64 `json:"pressure"`
	WaterLevel        *int     `json:"waterLevel"`
	// #2511: the machine's current electrical load in W, null when it reports
	// none.
	PowerW *float64 `json:"powerW"`
	// #1409: GaggiMate active warnings and firmware-update flag, carried
	// from the merged evt:status via MachineStatus. machineWarnings is
	// always a JSON array (empty for Gaggiuino, which reports neither).
	MachineWarnings        []string `json:"machineWarnings"`
	MachineUpdateAvailable bool     `json:"machineUpdateAvailable"`
	// #2139: the default machine's GaggiMate display system state when it is
	// not ready (starting, waiting, updating, autotuning, mismatch, error), ""
	// otherwise. #2513: a warmed-up Gaggiuino reports "reheating" or "cooling"
	// here (warmSystemState). machineSystemErrorCode is the controller
	// error code for "error", else 0. Always present, like every LiveData key.
	MachineSystemState     string `json:"machineSystemState"`
	MachineSystemErrorCode int    `json:"machineSystemErrorCode"`
	// #1324: opt-in machine-control snapshot for the default machine, null
	// when machine control is unsupported, its setting is off, or the machine
	// is unreachable.
	MachineControl *machines.ControlState `json:"machineControl"`

	// #2247: the machine this payload describes. Always sent; a client that
	// reads a payload without it treats it as the default machine's.
	MachineID int64 `json:"machineId"`
}

// pollGlobalState holds package-level polling state (as opposed to the
// per-machine RuntimeState) — mutex-guarded for the same reason RuntimeState
// is (see its own header comment). See RuntimeState's doc comment for this
// struct's mu's fixed lock ordering relative to RuntimeState.mu
// (RuntimeState.mu first, this one second).
type pollGlobalState struct {
	mu sync.Mutex

	// machines holds the former default-only poll scalars (#1201) keyed by
	// machine id, so every machine reports its own reachability, last error
	// and cached firmware version. Lazily populated by machine().
	machines      map[int64]*machinePollState
	isPollRunning bool
	// liveSlots are the default machine's live-session and ready-by slots;
	// every other machine keeps its own in others (#2247).
	liveSlots
	others map[int64]*otherLive
	// readyByFor is the machine id the default slots' ready-by pair was set
	// for (#2247). The default slots outlive a default-machine change, a
	// pending target must not: HandleDefaultMachineChange hands it back to
	// that machine's own slots.
	readyByFor int64

	// defaultRunFor is the machine id the default loop's current preheat run
	// was opened for (#2256), 0 when that loop has no open run of its own.
	// stopLivePolling closes that run, not the run of whatever machine is the
	// default by then: after a default-machine change the registry already
	// names the new default, and the old default's run would stay open until
	// that machine's next switch-on. It is cleared when the run is closed and
	// when the loop starts without opening one, so a stale id can never end
	// another machine's run.
	defaultRunFor int64

	// Manual-sync (POST /api/sync) progress. lastManualSync backs the 30s
	// cooldown; lastSyncTime/lastSyncError are reported by GET /api/status.
	// defaultSyncInFlight is the #773 single-run guard.
	lastManualSync      time.Time
	lastSyncTime        *string
	lastSyncError       *string
	defaultSyncInFlight bool
	// defaultSyncRerun is set when a trigger arrives while a default sync is
	// already running (#1409): the run does one more pass afterwards instead of
	// the trigger being dropped. Read and cleared by syncDefaultMachineShots,
	// guarded by mu like defaultSyncInFlight.
	defaultSyncRerun bool
	// otherSyncInFlight is the #773 per-machine single-run guard for non-default
	// machines (syncOtherMachines, #1146), keyed by machine id — one slot per
	// machine, so a slow backfill on one machine never blocks another's. An
	// entry means a sync runs; true asks it to run once more (a new shot).
	// Lazy-initialized: nil until the first sync.
	otherSyncInFlight map[int64]bool
}

// liveSlots is one machine's live-session and ready-by state (#2247): the
// brew/steam/flush/descale accumulators with their sequence counters, the
// pending ready-by pair and the preheat-ready push latch. The default machine
// keeps its slots embedded in pollGlobalState, every other machine its own in
// pollGlobalState.others, so two machines never share a counter. Guarded by
// pollGlobalState.mu.
type liveSlots struct {
	liveAccum *liveAccumState
	liveSeq   int
	// #902: steam/flush live sessions, same slot pattern as liveAccum/liveSeq.
	steamAccum *modeAccumState
	steamSeq   int
	flushAccum *modeAccumState
	flushSeq   int
	// #983: descale live sessions, same slot pattern.
	descaleAccum *modeAccumState
	descaleSeq   int

	readyByTargetAt   *int64
	plannedSwitchOnAt *int64
	// preheatNotifiedFor is the switch-on time (unix ms, 0 = none) the
	// preheat-ready push (#1671) was delivered for. Compared against the current
	// SwitchOnAt so a standby wake-up of the same run is not announced twice,
	// while a fresh switch-on re-arms it. Cleared on machine-off, like the run
	// it identifies.
	preheatNotifiedFor int64
}

// otherLive is a non-default machine's live state (#2247): its own slots and
// its own RuntimeState, created on first use by otherLocked. pollRunning is
// its single-tick guard, the counterpart of pollGlobalState.isPollRunning.
type otherLive struct {
	liveSlots
	runtime     *RuntimeState
	pollRunning bool
}

// otherLocked returns non-default machine id's live state, creating it on
// demand. Caller holds p.state.mu.
func (s *pollGlobalState) otherLocked(id int64) *otherLive {
	if s.others == nil {
		s.others = map[int64]*otherLive{}
	}
	o := s.others[id]
	if o == nil {
		o = &otherLive{runtime: NewRuntimeState()}
		s.others[id] = o
	}
	return o
}

// slotsLocked returns t's live slots. Caller holds p.state.mu.
func (s *pollGlobalState) slotsLocked(t liveTarget) *liveSlots {
	if t.isDefault {
		return &s.liveSlots
	}
	return &s.otherLocked(t.id).liveSlots
}

// liveTarget names the machine a live or preheat operation is about (#2247):
// its id, whether it is the default machine (whose state stays in the
// original single slots and Poller.runtime) and its HA switch entity.
type liveTarget struct {
	id           int64
	isDefault    bool
	switchEntity string
}

func targetOf(m *machines.Machine) liveTarget {
	return liveTarget{id: m.ID, isDefault: m.IsDefault, switchEntity: switchEntityOf(m)}
}

// scope is the sse.Event.MachineID t's pushes carry: 0 (every subscriber,
// exactly as before #2247) for the default machine, its id otherwise (only
// the subscribers watching it).
func (t liveTarget) scope() int64 {
	if t.isDefault {
		return 0
	}
	return t.id
}

// machineLogTag names a machine in a log line (#2254), in one form for every
// live-polling, preheat, standby, power and post-brew sync line:
// `machine <id> "<name>"`, or `machine <id>` when the name is unknown.
func machineLogTag(id int64, name string) string {
	if name == "" {
		return fmt.Sprintf("machine %d", id)
	}
	return fmt.Sprintf("machine %d %q", id, name)
}

// machineTag is machineLogTag for a machine known only by its id: the name
// comes from the registry, a machine that no longer exists is logged without
// one.
func (p *Poller) machineTag(id int64) string {
	name := ""
	if m, err := p.registry.GetMachine(id); err == nil && m != nil {
		name = m.Name
	}
	return machineLogTag(id, name)
}

// defaultTarget resolves the configured default machine, with id 0 when the
// registry has none.
func (p *Poller) defaultTarget() liveTarget {
	m, err := p.registry.GetDefaultMachine()
	if err != nil || m == nil {
		return liveTarget{isDefault: true}
	}
	return targetOf(m)
}

// runtimeFor returns t's RuntimeState: Poller.runtime for the default
// machine, the machine's own one otherwise.
func (p *Poller) runtimeFor(t liveTarget) *RuntimeState {
	if t.isDefault {
		return p.runtime
	}
	p.state.mu.Lock()
	defer p.state.mu.Unlock()
	return p.state.otherLocked(t.id).runtime
}

// machinePollState is one machine's slice of the former default-only poll
// scalars (#1201): its reachability, last error/success and cached firmware
// version. Guarded by pollGlobalState.mu, the same lock ordering documented
// on RuntimeState.
type machinePollState struct {
	reachable    *bool   // nil = never checked (#274)
	wasReachable *bool   // #725's tri-state: nil = never polled
	lastError    *string // last poll/sync error, redacted
	lastSuccess  *int64
	version      *string // cached firmware version, nil = not sniffed yet
	// #1454: firmwareName is the name the machine reports in its own settings
	// (GET /api/settings/system's "machineName"), nil when the firmware does
	// not report one. firmwareNameFetched records that the one-off fetch
	// finished (with a name or with none), so it is not repeated every tick;
	// firmwareNameAttempt (unix ms) throttles the retry after a failed fetch.
	// Both reset on an unreachable->reachable transition (markReachableLocked)
	// so a rename while the machine was away is picked up.
	firmwareName        *string
	firmwareNameFetched bool
	firmwareNameAttempt int64
	// #2700: the same pair for storing the installed firmware version.
	firmwareStored       bool
	firmwareStoreAttempt int64
	// #2512: warmupMinutes is the machine's own warm-up setting
	// (GET /api/settings/display "warmupMinutes"), 0 = unknown. Fetched once
	// per reachable stretch, only from a Gaggiuino that reports its warm-up
	// state; the value is kept while the machine is off so a ready-by target
	// set then still uses it.
	warmupMinutes        int
	warmupMinutesFetched bool
	warmupMinutesAttempt int64
	// #2511: the machine's electricity price (display "energyCostPerKwh"),
	// read with the same request; nil = unknown or not set.
	pricePerKwh *float64
	energyMeter energyMeter // energy_days.go
	// control is the #1324 opt-in machine-control snapshot for this machine,
	// refreshed on every successful status poll and cleared on a failed poll
	// or when live polling stops. nil when the machine has no machine control,
	// the opt-in setting is off, or it is unreachable.
	control *machines.ControlState
	// #2511: the last brewEnergyKeep finished brews' energy meter windows, oldest first; stampShotEnergy matches an imported shot to one. Memory only, not reset on reconnect.
	brewEnergy []brewEnergyWindow
	// #2296: live-poll failure bookkeeping. lastPollError is the redacted
	// error the poller last logged, so a machine that keeps failing the same
	// way logs one line instead of one per tick; failStreak counts failed
	// polls in a row and nextPollAfter (unix ms) is the earliest time the
	// poll loop asks the machine again. markReachableLocked resets all three.
	lastPollError string
	failStreak    int
	nextPollAfter int64
	// syncUndecided counts the sync cycles in a row whose counter-reset
	// check gave no verdict (#2351); from syncStallCycles on the machine's
	// sync is stalled. Not reset on reconnect: it describes the sync, not
	// the connection.
	syncUndecided int
}

// pollBackoffSteps is the wait after the n-th failed live poll in a row
// (#2296); every failure after the last step waits the last step.
var pollBackoffSteps = [...]time.Duration{
	time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 15 * time.Second, 30 * time.Second,
}

// pollBackoff returns the wait after failStreak failed live polls in a row.
func pollBackoff(failStreak int) time.Duration {
	if failStreak < 1 {
		return 0
	}
	if failStreak > len(pollBackoffSteps) {
		return pollBackoffSteps[len(pollBackoffSteps)-1]
	}
	return pollBackoffSteps[failStreak-1]
}

// machine returns id's poll state, creating it on demand. Caller holds
// p.state.mu.
func (s *pollGlobalState) machine(id int64) *machinePollState {
	if s.machines == nil {
		s.machines = map[int64]*machinePollState{}
	}
	m := s.machines[id]
	if m == nil {
		m = &machinePollState{}
		s.machines[id] = m
	}
	return m
}

// markReachableLocked records a successful contact with one machine. An
// unreachable->reachable transition clears the machine's cached firmware
// version (#1197 point 3, #1201) so a version that changed while it was away
// is re-sniffed from the next status poll or shot, and re-arms the #1454
// firmware-name fetch so a rename made while the machine was away is picked
// up. Caller holds p.state.mu.
func markReachableLocked(m *machinePollState, now int64) {
	wasDown := (m.reachable != nil && !*m.reachable) || (m.wasReachable != nil && !*m.wasReachable)
	if wasDown {
		m.version = nil
		m.firmwareNameFetched = false
		m.firmwareNameAttempt = 0
		m.firmwareStored = false
		m.firmwareStoreAttempt = 0
		m.warmupMinutesFetched = false
		m.warmupMinutesAttempt = 0
	}
	reachable := true
	m.reachable = &reachable
	m.lastError = nil
	m.lastSuccess = &now
	m.lastPollError = ""
	m.failStreak = 0
	m.nextPollAfter = 0
}

// SetFirmwareStore wires the function that reads a reachable machine's firmware
// version and stores it for the time the machine is off (#2700). It reports
// whether that worked. nil (the default) stores nothing.
func (p *Poller) SetFirmwareStore(fn func(ctx context.Context, m *machines.Machine) bool) {
	p.storeFirmware = fn
}

// maybeStoreFirmware runs the firmware store once per reachable stretch, with
// the firmware-name fetch's timeout and retry spacing. It works in the
// background, because a GaggiMate may take seconds to answer.
func (p *Poller) maybeStoreFirmware(ctx context.Context, machine *machines.Machine) {
	if p.storeFirmware == nil {
		return
	}
	now := time.Now().UnixMilli()
	p.state.mu.Lock()
	ms := p.state.machine(machine.ID)
	if ms.firmwareStored ||
		(ms.firmwareStoreAttempt != 0 && now-ms.firmwareStoreAttempt < firmwareNameRetryInterval.Milliseconds()) {
		p.state.mu.Unlock()
		return
	}
	ms.firmwareStoreAttempt = now
	p.state.mu.Unlock()

	httputil.SafeGo("system: storing firmware version", func() {
		fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), firmwareNameFetchTimeout)
		defer cancel()
		if !p.storeFirmware(fctx, machine) {
			return
		}
		p.state.mu.Lock()
		defer p.state.mu.Unlock()
		// A newer stretch has reset the attempt and reads the version again.
		if ms := p.state.machine(machine.ID); ms.firmwareStoreAttempt == now {
			ms.firmwareStored = true
		}
	})
}

// maybeFetchFirmwareName reads a Gaggiuino's user-chosen machine name from its
// firmware settings once per reachable stretch (#1454). The GET runs outside
// p.state.mu because it is a network call; a failure leaves firmwareNameFetched
// false so the next poll retries, throttled by firmwareNameRetryInterval so a
// persistently erroring settings endpoint never costs one extra request per 1s
// tick. A GaggiMate reports no such name, so it is skipped entirely.
func (p *Poller) maybeFetchFirmwareName(ctx context.Context, machine *machines.Machine, adapter machines.Adapter) {
	if machine.Type != "gaggiuino" {
		return
	}
	now := time.Now().UnixMilli()
	p.state.mu.Lock()
	ms := p.state.machine(machine.ID)
	if ms.firmwareNameFetched ||
		(ms.firmwareNameAttempt != 0 && now-ms.firmwareNameAttempt < firmwareNameRetryInterval.Milliseconds()) {
		p.state.mu.Unlock()
		return
	}
	ms.firmwareNameAttempt = now
	p.state.mu.Unlock()

	fctx, cancel := context.WithTimeout(ctx, firmwareNameFetchTimeout)
	defer cancel()
	raw, err := adapter.GetSettings(fctx, machine, "system")
	if err != nil {
		debugLogf("system: firmware name fetch failed for machine %d: %v", machine.ID, err)
		return
	}
	var parsed struct {
		MachineName *string `json:"machineName"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		debugLogf("system: firmware name settings unmarshal failed for machine %d: %v", machine.ID, err)
		return
	}
	var name *string
	if parsed.MachineName != nil {
		if trimmed := strings.TrimSpace(*parsed.MachineName); trimmed != "" {
			name = &trimmed
		}
	}

	p.state.mu.Lock()
	ms = p.state.machine(machine.ID)
	ms.firmwareNameFetched = true
	ms.firmwareName = name
	p.state.mu.Unlock()
}

// maybeFetchWarmupMinutes reads a Gaggiuino's own warm-up setting once per
// reachable stretch (#2512), with the firmware-name fetch's timeout and retry
// spacing. The caller only calls it for a machine that reports its warm-up
// state. A missing or out-of-range value (outside 1..120) clears the cache, so
// ready-by falls back to preheat_time; a failed request keeps the old value
// and retries.
func (p *Poller) maybeFetchWarmupMinutes(ctx context.Context, machine *machines.Machine, adapter machines.Adapter) {
	now := time.Now().UnixMilli()
	p.state.mu.Lock()
	ms := p.state.machine(machine.ID)
	if ms.warmupMinutesFetched ||
		(ms.warmupMinutesAttempt != 0 && now-ms.warmupMinutesAttempt < firmwareNameRetryInterval.Milliseconds()) {
		p.state.mu.Unlock()
		return
	}
	ms.warmupMinutesAttempt = now
	p.state.mu.Unlock()

	fctx, cancel := context.WithTimeout(ctx, firmwareNameFetchTimeout)
	defer cancel()
	raw, err := adapter.GetSettings(fctx, machine, "display")
	if err != nil {
		debugLogf("system: warm-up setting fetch failed for machine %d: %v", machine.ID, err)
		return
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		debugLogf("system: warm-up setting unmarshal failed for machine %d: %v", machine.ID, err)
		return
	}
	minutes := 0
	if v, ok := jsNumberToInt64(parsed["warmupMinutes"]); ok && validWarmupMinutes(v) {
		minutes = int(v)
	}
	price := looseFloatPtr(parsed["energyCostPerKwh"])
	if price != nil && !shots.ValidPricePerKwh(*price) {
		price = nil
	}

	p.state.mu.Lock()
	ms = p.state.machine(machine.ID)
	ms.warmupMinutesFetched = true
	changed := ms.warmupMinutes != minutes
	ms.warmupMinutes = minutes
	ms.pricePerKwh = price
	p.state.mu.Unlock()
	if changed {
		p.savePreheatState()
	}
}

// validWarmupMinutes is the range a machine's warm-up setting is used in.
func validWarmupMinutes(v int64) bool { return v >= 1 && v <= 120 }

// preheatMinutesFor is machine id's warm-up window for ready-by planning and
// the preheat history's predicted ready time: the machine's own warm-up
// setting when known (#2512), else preheat_time.
func (p *Poller) preheatMinutesFor(id int64) int {
	p.state.mu.Lock()
	minutes := p.state.machine(id).warmupMinutes
	p.state.mu.Unlock()
	if minutes > 0 {
		return minutes
	}
	return loadPreheatMinutes()
}

// AdapterProvider is the subset of *machines.Handlers this package
// depends on — an interface (not *machines.Handlers directly) so tests can
// supply a fake Adapter without constructing the machines package's full
// HTTP surface (registry, both concrete adapters, firmware checker, ...).
type AdapterProvider interface {
	GetAdapter(m *machines.Machine) (machines.Adapter, error)
}

// Poller is the module-level polling loop as a struct so cmd/server can own
// one instance instead of a module singleton (same rationale as
// machines.gaggiuinoLiveClient).
type Poller struct {
	registry *machines.Registry
	adapters AdapterProvider
	hub      *sse.Hub
	ha       *ha.Client

	runtime *RuntimeState
	state   pollGlobalState
	// preheatHist records finished preheat runs (preheat_history.go) — its own
	// lock, see preheatHistoryStore's doc comment.
	preheatHist preheatHistoryStore

	// leases are the REST watch leases (#2253, watch_lease.go), own lock.
	leases watchLeaseStore

	// storeFirmware is set via SetFirmwareStore.
	storeFirmware func(ctx context.Context, m *machines.Machine) bool

	// shots is the sync-target Repository, wired via SetShotsRepo (sync.go)
	// rather than NewPoller so the existing NewPoller call sites stay
	// unchanged. nil until cmd/server sets it — RunManualSync no-ops then.
	shots *shots.Repository

	// maintenance is the maintenance Repository the machine-native service-log
	// sync writes into, wired via SetMaintenanceRepo
	// (maintenance_sync.go) — same rationale as shots above. nil until
	// cmd/server sets it — syncNativeMaintenance no-ops then.
	maintenance *maintenance.Repository

	// serviceLogUnsupportedLogged holds the machine IDs whose "firmware has no
	// service log" case (ErrServiceLogUnsupported, a 404 on older Gaggiuino
	// firmware) has already been logged, so the per-sync failure isn't logged
	// on every cycle. sync.Map because several machines sync concurrently
	// (sync_triggers.go); see syncNativeMaintenance (maintenance_sync.go).
	serviceLogUnsupportedLogged sync.Map
	// resetProbe remembers, per machine id, the last counter-reset check (a
	// resetProbeState, sync.go): a "no reset" verdict, so an unchanged state
	// is not downloaded again every cycle, or where the walk over GLP's
	// stored shots resumes (#2315).
	resetProbe sync.Map
	// epochMu serialises starting a counter epoch (startNextShotEpoch,
	// sync.go), so two answers to one stalled sync start one epoch (#2351).
	epochMu sync.Mutex

	// profilesRepo is the offline-profile-editor local cache/outbox, wired
	// via SetProfilesRepo (profile_sync.go) — same rationale as shots
	// above. nil until cmd/server sets it — every profile_sync.go function
	// no-ops then.
	profilesRepo *machines.ProfilesRepository

	// onProfilesChanged, when set, runs once after a sweep changed profile rows (see profile_sync.go); nil is a no-op.
	onProfilesChanged func()

	// liveTransport is the optional MQTT live-data override (#608), wired via
	// SetLiveTransport. nil in tests and when MQTT support isn't compiled in
	// — the poller then always reads live data through the adapter's WS path,
	// exactly as before this hook existed.
	liveTransport LiveTransport

	liveMu     sync.Mutex
	liveTicker *time.Ticker
	liveStop   chan struct{}
	// #2247: stop channels of the non-default machines polled right now,
	// guarded by liveMu.
	otherLoops map[int64]chan struct{}

	// lifeCtx is Start()'s context — the parent for every auto-sync
	// goroutine (sync_triggers.go) so they die with the poller. nil until
	// Start runs; syncCtx() falls back to context.Background() for unit
	// tests that drive a trigger directly.
	lifeCtx context.Context
	// syncIntervalOverride, when > 0, replaces loadSyncIntervalMinutes()
	// for the periodic scheduler — tests only.
	syncIntervalOverride time.Duration
	// syncFn, when set, replaces syncDefaultMachineShots for the automatic
	// triggers (sync_triggers.go) — tests only, so a trigger's behavior can
	// be observed without a live machine.
	syncFn func(context.Context) error

	// bg tracks the fire-and-forget sync goroutines the trigger methods start
	// (sync_triggers.go), so a test can join them before its DB/temp dirs are
	// torn down (#1599). Production never waits on it: each goroutine is bounded
	// by its own delay and the poller-lifetime context.
	bg sync.WaitGroup
	// loops counts Start's tickers and the live-poll loops, see Wait.
	loops sync.WaitGroup
}

// NewPoller wires registry (the default machine's host/switch-entity source of
// truth) + adapters (machines.Handlers.GetAdapter) + hub (live-snapshot/
// preheat-update SSE producer) + haClient (switch-state reads, the ready-by
// auto turn-on call) into one Poller.
func NewPoller(registry *machines.Registry, adapters AdapterProvider, hub *sse.Hub, haClient *ha.Client) *Poller {
	return &Poller{registry: registry, adapters: adapters, hub: hub, ha: haClient, runtime: NewRuntimeState()}
}

// Runtime exposes the default machine's RuntimeState to handlers.go
// (GET /api/machine/status) and preheat.go.
func (p *Poller) Runtime() *RuntimeState { return p.runtime }

// SetLiveTransport wires the #608 MQTT live-data override — cmd/server calls
// this with *mqtt.Transport after NewPoller, the same post-construction
// pattern as SetShotsRepo. nil-safe: never set in tests.
func (p *Poller) SetLiveTransport(lt LiveTransport) { p.liveTransport = lt }

// StatusInfo is the subset of the default machine's poll state GET
// /api/status reports. Its top-level fields stay default-machine aliases
// (#1201) — glp-integration and the machine cards read them.
type StatusInfo struct {
	MachineReachable     *bool
	LastMachineError     *string
	LastMachineSuccess   *int64
	CachedMachineVersion *string
}

// MachinePollStatus is one machine's poll state, reported per entry in GET
// /api/status's machines[] array (#1201).
type MachinePollStatus struct {
	Reachable       *bool
	LastError       *string
	FirmwareVersion *string
	FirmwareName    *string
	// SyncStalled is true while the machine's sync has given no counter-reset
	// verdict for syncStallCycles cycles in a row (#2351).
	SyncStalled bool
}

// defaultMachineID resolves the configured default machine's id, or 0 when
// none exists.
func (p *Poller) defaultMachineID() (int64, bool) {
	m, err := p.registry.GetDefaultMachine()
	if err != nil || m == nil {
		return 0, false
	}
	return m.ID, true
}

// StatusInfo snapshots the default machine's poll state.
func (p *Poller) StatusInfo() StatusInfo {
	id, _ := p.defaultMachineID()
	p.state.mu.Lock()
	defer p.state.mu.Unlock()
	ms := p.state.machines[id]
	if ms == nil {
		return StatusInfo{}
	}
	return StatusInfo{
		MachineReachable:     ms.reachable,
		LastMachineError:     ms.lastError,
		LastMachineSuccess:   ms.lastSuccess,
		CachedMachineVersion: ms.version,
	}
}

// MachineStatus returns machine id's own poll state (#1201), with zero-value
// fields when nothing has been observed for it yet.
func (p *Poller) MachineStatus(id int64) MachinePollStatus {
	p.state.mu.Lock()
	defer p.state.mu.Unlock()
	ms := p.state.machines[id]
	if ms == nil {
		return MachinePollStatus{}
	}
	return MachinePollStatus{Reachable: ms.reachable, LastError: ms.lastError, FirmwareVersion: ms.version, FirmwareName: ms.firmwareName, SyncStalled: ms.syncUndecided >= syncStallCycles}
}

// MachineKnownOffline reports whether machine id can be treated as known
// offline without a live probe (#1572), so the profiles and firmware-version
// handlers can skip their fetch timeouts.
//
// A definite unreachability answer wins: Reachable set and false is offline,
// Reachable set and true is not (a machine that answers is never offline, even
// if its switch reads off). Only when reachability is still unknown (nil) does
// the default machine's switch decide — a configured switch that reads off
// means live polling never started, so the machine is offline. That is exactly
// the machine-off condition the preheat logic uses (preheat.go); a machine
// reporting its own standby is still reachable and is NOT offline. Every other
// case (non-default machine with no poll state, no switch configured, switch
// on) stays false so the live path runs unchanged.
func (p *Poller) MachineKnownOffline(id int64) bool {
	if st := p.MachineStatus(id); st.Reachable != nil {
		return !*st.Reachable
	}
	defID, ok := p.defaultMachineID()
	if !ok || id != defID {
		return false
	}
	return p.defaultSwitchEntity() != "" && !p.runtime.Get().MachineOn
}

// Start runs this domain's startup sequence: load any persisted preheat
// session, run one unconditional checkAndApplyMachinePower (the call that
// actually starts live polling on a fresh boot for the common
// no-HA-switch-control install, see checkAndApplyMachinePower's own comment),
// then launch the 30s HA-check and 30s preheat-watch tickers. Cancelling ctx
// ends these loops, the live-poll loops and any running sync; Wait joins them.
func (p *Poller) Start(ctx context.Context) {
	p.lifeCtx = ctx
	p.hub.SetWatchListener(p.reconcileOtherPolling)
	p.loadPreheatState()
	if err := p.checkAndApplyMachinePower(ctx); err != nil {
		log.Printf("system: machine power check failed on startup: %v", err)
	}
	// #953: the periodic shot-history pull. A no-op until SetShotsRepo has been
	// called (cmd/server does; tests generally don't).
	p.goLoop("system: scheduled sync", func() { p.runScheduledSync(ctx) })
	p.goLoop("system: background HA check", func() {
		p.runTicker(ctx, backgroundHaCheckInterval, func() {
			if err := p.checkAndApplyMachinePower(ctx); err != nil {
				log.Printf("system: background HA check failed: %v", err)
			}
		})
	})
	p.goLoop("system: preheat watch", func() {
		p.runTicker(ctx, preheatWatchInterval, func() { p.preheatWatchTick(ctx) })
	})
	// #profile-sync: catches every machine besides the default one —
	// maybeCatchUpAfterRecovery/scheduleSyncAfterBrew (sync_triggers.go)
	// only ever run for the default machine, so a second registered machine
	// with pending offline profile edits has no other trigger to reach it.
	p.goLoop("system: profile sync sweep", func() {
		p.runTicker(ctx, profilesSyncInterval, func() { p.runProfileSyncSweep(ctx) })
	})
}

// goLoop runs one of the poller's long-lived loops, panic-safe and counted for
// Wait.
func (p *Poller) goLoop(logCtx string, fn func()) {
	p.loops.Add(1)
	httputil.SafeGo(logCtx, func() {
		defer p.loops.Done()
		fn()
	})
}

// Wait blocks until every loop and background sync has ended after Start's ctx
// was cancelled, so the caller can close the database behind them. The preheat
// session stays as it is: an app restart does not switch the machine off.
func (p *Poller) Wait() {
	p.loops.Wait()
	p.bg.Wait()
}

func (p *Poller) runTicker(ctx context.Context, interval time.Duration, fn func()) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			fn()
		}
	}
}

// checkAndApplyMachinePower's early-exit branch fires on EITHER no switch
// entity configured OR no HA integration at all (a switch entity configured
// but no token to read it with is just as unable to tell GLP the machine's
// power state), and always just ensures live polling is running, treating the
// machine as permanently "on" since nothing in this install can tell GLP
// otherwise. That branch is also what Start() above relies on to begin polling
// on a fresh boot for the common case (no HA switch-control configured):
// calling this repeatedly on that path is a harmless no-op once live polling
// is already active, so the HA-token gate has no separate equivalent here —
// this function is safe to call unconditionally on every 30s tick. #901 code
// review: this used to check only `entity == ""` and fall through to
// GetSwitchState otherwise, which always returns nil when no token is
// configured (ha/client.go's `!c.enabled()` guard) — live polling then never
// started for an entity-configured-but-tokenless install, for the entire
// process lifetime.
func (p *Poller) checkAndApplyMachinePower(ctx context.Context) error {
	// #2247: every return path also handles the other machines' switches.
	defer p.applyOtherMachinePower(ctx)
	machine, err := p.registry.GetDefaultMachine()
	if err != nil {
		return err
	}
	var entity string
	if machine != nil && machine.SwitchEntity != nil {
		entity = *machine.SwitchEntity
	}
	if entity == "" || !p.ha.Enabled() {
		if !p.livePollActive() {
			p.startLivePolling()
		}
		return nil
	}
	isOn := p.ha.GetSwitchState(ctx, entity)
	if isOn == nil {
		return nil
	}
	snap := p.runtime.Get()
	if *isOn == snap.MachineOn {
		return nil
	}
	p.runtime.SetMachineOn(*isOn)
	if *isOn {
		log.Printf("system: %s: machine on -- live polling resumed", machineLogTag(machine.ID, machine.Name))
		p.startLivePolling()
		// #1153: pull right after the machine comes on instead of waiting for the
		// next interval.
		p.scheduleSyncSoonAfterPowerOn()
	} else {
		log.Printf("system: %s: machine off -- live polling paused", machineLogTag(machine.ID, machine.Name))
		p.stopLivePolling()
		p.state.mu.Lock()
		p.state.preheatNotifiedFor = 0
		p.state.mu.Unlock()
	}
	return nil
}

func (p *Poller) livePollActive() bool {
	p.liveMu.Lock()
	defer p.liveMu.Unlock()
	return p.liveTicker != nil
}

// endPreheatSession ends t's current preheat session: stamps the switch-off
// time, closes the open preheat run, clears the stability flag and the temp
// history, then persists. Shared by stopLivePolling and applyStandbyTransition
// so both end a session the same way.
func (p *Poller) endPreheatSession(t liveTarget, now int64) {
	rt := p.runtimeFor(t)
	rt.SetSwitchOffAt(&now)
	p.closePreheatRun(t.id, now)
	if t.isDefault {
		// The default loop's run is closed: forget its id, so a later
		// stopLivePolling cannot close another machine's run with it (#2256).
		p.state.mu.Lock()
		p.state.defaultRunFor = 0
		p.state.mu.Unlock()
	}
	rt.SetStabilityReady(false)
	rt.ClearTempHistory()
	p.savePreheatState()
}

// beginPreheatSession starts a fresh preheat session for t at now: stamps
// the switch-on time, opens a new preheat run, clears the temp history and
// persists. Shared by startLivePolling and applyStandbyTransition's
// leave-standby path.
func (p *Poller) beginPreheatSession(t liveTarget, now int64) {
	rt := p.runtimeFor(t)
	rt.SetSwitchOnAt(&now)
	p.openPreheatRun(t.id, now)
	if t.isDefault {
		p.state.mu.Lock()
		p.state.defaultRunFor = t.id
		p.state.mu.Unlock()
	}
	rt.ClearTempHistory()
	p.savePreheatState()
}

// startLivePolling starts the 1s live-poll ticker.
func (p *Poller) startLivePolling() {
	p.liveMu.Lock()
	if p.liveTicker != nil {
		p.liveMu.Unlock()
		return
	}
	now := time.Now().UnixMilli()
	def := p.defaultTarget()
	snap := p.runtime.Get()
	p.state.mu.Lock()
	p.state.defaultRunFor = 0
	p.state.mu.Unlock()
	if snap.SwitchOnAt == nil || !p.runtime.IsStillWarm(now) {
		p.beginPreheatSession(def, now)
	} else {
		p.runtime.ClearTempHistory()
	}
	log.Printf("system: %s: live polling started", p.machineTag(def.id))
	ticker := time.NewTicker(pollInterval)
	stop := make(chan struct{})
	p.liveTicker = ticker
	p.liveStop = stop
	p.liveMu.Unlock()

	done := p.syncCtx().Done()
	p.goLoop("system: live poll loop", func() {
		for {
			select {
			case <-ticker.C:
				p.pollTick()
			case <-stop:
				return
			case <-done:
				return
			}
		}
	})

	p.hub.Publish(sse.Event{Type: sse.EventPreheatUpdate, Data: p.buildPreheatResponse()})
}

// stopLivePolling stops the 1s live-poll ticker: the #655 machineReachable
// flip is unconditional, applied even when there was no active live-poll ticker
// to stop — nothing else can ever flip this back to false on its own once a
// runtime never reaches startLivePolling.
func (p *Poller) stopLivePolling() {
	defaultID, hasDefault := p.defaultMachineID()
	if hasDefault {
		reachable := false
		p.state.mu.Lock()
		p.state.machine(defaultID).reachable = &reachable
		p.state.mu.Unlock()
	}

	p.liveMu.Lock()
	if p.liveTicker != nil {
		p.liveTicker.Stop()
		close(p.liveStop)
		p.liveTicker = nil
		p.state.mu.Lock()
		runFor := p.state.defaultRunFor
		p.state.defaultRunFor = 0
		p.state.liveAccum = nil
		// #902/#983: a powered-off machine can't be mid-steam/flush/descale
		// either.
		p.state.steamAccum = nil
		p.state.flushAccum = nil
		p.state.descaleAccum = nil
		// #1324: neither can it report a machine-control snapshot.
		if hasDefault {
			p.state.machine(defaultID).control = nil
		}
		p.state.mu.Unlock()
		// #1498: a switched-off machine is not in standby.
		p.runtime.SetStandby(false)
		// #2256: close the run the default loop opened, which belongs to the
		// previous default when this runs for a default-machine change.
		if runFor == 0 {
			runFor = defaultID
		}
		p.endPreheatSession(liveTarget{id: runFor, isDefault: true}, time.Now().UnixMilli())
		log.Printf("system: %s: live polling stopped", p.machineTag(runFor))
	}
	p.liveMu.Unlock()

	p.hub.Publish(sse.Event{Type: sse.EventPreheatUpdate, Data: p.buildPreheatResponse()})
	p.emitLiveSnapshot()
}

// applyStandbyTransition reconciles t's runtime standby flag with the
// adapter's latest status (#1498). GaggiMate reports m == 0 (standby) while
// still reachable, so live polling keeps running in standby; this flag is what
// tells buildPreheatResponse the machine is off and restarts the preheat clock
// when it wakes. Entering standby ends the session exactly like
// stopLivePolling; leaving it always starts a fresh session — GaggiMate turns
// its heater off in standby, so the old clock must never be kept (the temp
// stability check marks preheat complete quickly if the boiler is still hot).
//
// The bookkeeping runs under liveMu and is skipped when live polling is not
// active, so a late transition cannot open a run after stopLivePolling ended
// the session. The SSE event is published after releasing the lock.
func (p *Poller) applyStandbyTransition(t liveTarget, now int64, standby bool) {
	p.liveMu.Lock()
	if !p.livePollActiveLocked(t) {
		p.liveMu.Unlock()
		return
	}
	rt := p.runtimeFor(t)
	snap := rt.Get()
	if standby == snap.Standby {
		p.liveMu.Unlock()
		return
	}
	rt.SetStandby(standby)
	if standby {
		// End the running preheat, drop the stale stability flag and the temp
		// window, so a later wake-up cannot report stabilityReady from the
		// pre-standby session and cold standby readings never land in the open
		// run's samples.
		// A session opened while the machine was already in standby has no
		// samples yet; drop it rather than finalising an empty one-second run.
		p.discardEmptyPreheatRun(t.id)
		p.endPreheatSession(t, now)
		// The session is over and the machine is off, so drop the switch-on time
		// too: a later poll error clears the standby flag, and without this
		// buildPreheatResponse would count down the ended session's stale clock.
		rt.SetSwitchOnAt(nil)
		p.savePreheatState()
		log.Printf("system: %s: machine standby -- preheat clock held", p.machineTag(t.id))
	} else {
		p.beginPreheatSession(t, now)
		log.Printf("system: %s: machine left standby -- preheat session started", p.machineTag(t.id))
	}
	p.liveMu.Unlock()
	p.publishPreheat(t)
}

// livePollActiveLocked reports whether t's live polling is running: the
// default loop for the default machine, the machine's own loop otherwise
// (#2247). Caller holds p.liveMu.
func (p *Poller) livePollActiveLocked(t liveTarget) bool {
	if t.isDefault {
		return p.liveTicker != nil
	}
	_, ok := p.otherLoops[t.id]
	return ok
}

// HandleDefaultMachineChange drops the previous default's live state when the
// configured default machine changes (#1543, #1551) and re-evaluates the new
// default from scratch: live polling is stopped (ending the session), the
// switch-on time and the on/standby flags are cleared, then the power check
// runs at once. It starts live polling and a fresh preheat session when the
// new default is on or has no switch entity, and leaves polling stopped when
// its switch is off, so the next switch-on is a real off->on transition.
// Carrying the old flags over left the countdown stuck at the full window:
// polling kept running for an off machine, so its later switch-on found the
// ticker already running and never started a session. Wired from the
// set-default handler through machines.Handlers.SetOnDefaultChanged.
//
// #2247: the new default's own other-machine loop stops first and its state
// is dropped (the default loop and slots take over); every pending ready-by
// target stays with its machine. The power check at the end also lets the old
// default be polled as another machine when it is watched or switched on.
func (p *Poller) HandleDefaultMachineChange() {
	newDef := p.defaultTarget()
	p.stopOtherLivePolling(liveTarget{id: newDef.id})
	p.handOverDefaultSlots(newDef.id)
	p.stopLivePolling()
	p.runtime.SetSwitchOnAt(nil)
	p.runtime.SetMachineOn(false)
	p.runtime.SetStandby(false)
	p.savePreheatState()
	if err := p.checkAndApplyMachinePower(p.syncCtx()); err != nil {
		log.Printf("system: machine power check after default change failed: %v", err)
	}
	p.hub.Publish(sse.Event{Type: sse.EventPreheatUpdate, Data: p.buildPreheatResponse()})
}

// pollTick is the isPollRunning mutex guard around one pollViaGaggiuinoStatus
// call, so a slow poll (e.g. a machine taking >1s to answer) can never overlap
// with the next tick.
func (p *Poller) pollTick() {
	p.state.mu.Lock()
	if p.state.isPollRunning {
		p.state.mu.Unlock()
		return
	}
	p.state.isPollRunning = true
	p.state.mu.Unlock()

	defer func() {
		p.state.mu.Lock()
		p.state.isPollRunning = false
		p.state.mu.Unlock()
	}()

	ctx, cancel := context.WithTimeout(p.syncCtx(), 3*time.Second)
	defer cancel()
	p.pollViaGaggiuinoStatus(ctx)
}

// handOverDefaultSlots keeps every pending ready-by target with its own
// machine across a default-machine change (#2247): the previous default's
// pair moves from the default slots into that machine's own slots, the new
// default's pair moves from its own slots into the default slots, and the new
// default's other-machine state is dropped. Persisted by the caller.
func (p *Poller) handOverDefaultSlots(newDefaultID int64) {
	p.state.mu.Lock()
	defer p.state.mu.Unlock()
	var nextAt, nextPlanned *int64
	if o := p.state.others[newDefaultID]; o != nil {
		nextAt, nextPlanned = o.readyByTargetAt, o.plannedSwitchOnAt
		delete(p.state.others, newDefaultID)
	}
	prevID := p.state.readyByFor
	if prevID == newDefaultID {
		return
	}
	at, planned := p.state.readyByTargetAt, p.state.plannedSwitchOnAt
	p.state.readyByTargetAt, p.state.plannedSwitchOnAt = nextAt, nextPlanned
	p.state.readyByFor = newDefaultID
	// An unstamped pair (prevID 0) has no machine to go back to; dropping it
	// never switches the wrong machine on.
	if at != nil && prevID != 0 {
		o := p.state.otherLocked(prevID)
		o.readyByTargetAt, o.plannedSwitchOnAt = at, planned
	}
}

// reconcileOtherPolling starts or stops every non-default machine's live
// loop (#2247): a machine is polled while it is enabled and configured and
// either its own HA switch reads on (when it has one and HA is configured) or
// at least one connection watches it or a REST read holds a watch lease on it
// (#2253). Nothing else polls another machine, so
// a machine nobody needs gets no request. Safe to call from any goroutine;
// start and stop are idempotent.
func (p *Poller) reconcileOtherPolling() {
	list, err := p.registry.ListMachines()
	if err != nil {
		return
	}
	watched := p.hub.WatchedMachines()
	leased := p.leasedMachines()
	haOn := p.ha.Enabled()
	known := map[int64]bool{}
	for i := range list {
		m := &list[i]
		if m.IsDefault {
			continue
		}
		known[m.ID] = true
		t := targetOf(m)
		need := watched[m.ID] || leased[m.ID]
		if t.switchEntity != "" && haOn {
			need = p.runtimeFor(t).Get().MachineOn
		}
		if need && m.Enabled && strings.TrimSpace(m.Host) != "" {
			p.startOtherLivePolling(m)
		} else {
			p.stopOtherLivePolling(t)
		}
	}
	// A deleted machine's loop stops too.
	p.liveMu.Lock()
	var gone []int64
	for id := range p.otherLoops {
		if !known[id] {
			gone = append(gone, id)
		}
	}
	p.liveMu.Unlock()
	for _, id := range gone {
		p.stopOtherLivePolling(liveTarget{id: id})
	}
}

// startOtherLivePolling starts machine m's own 1s live loop unless it runs.
func (p *Poller) startOtherLivePolling(m *machines.Machine) {
	t := targetOf(m)
	p.liveMu.Lock()
	if _, ok := p.otherLoops[m.ID]; ok {
		p.liveMu.Unlock()
		return
	}
	if p.otherLoops == nil {
		p.otherLoops = map[int64]chan struct{}{}
	}
	stop := make(chan struct{})
	p.otherLoops[m.ID] = stop
	now := time.Now().UnixMilli()
	rt := p.runtimeFor(t)
	if rt.Get().SwitchOnAt == nil || !rt.IsStillWarm(now) {
		p.beginPreheatSession(t, now)
	} else {
		rt.ClearTempHistory()
	}
	p.liveMu.Unlock()
	log.Printf("system: %s: live polling started", machineLogTag(m.ID, m.Name))

	id := m.ID
	done := p.syncCtx().Done()
	p.goLoop("system: other machine live poll loop", func() {
		ticker := time.NewTicker(pollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				p.pollOtherTick(id)
			case <-stop:
				return
			case <-done:
				return
			}
		}
	})
	p.publishPreheat(t)
}

// pollOtherTick is one tick of a non-default machine's loop, with that
// machine's own single-tick guard. The machine is re-read every tick, so a
// host or switch edit applies at once; a machine that became the default
// is left to the default loop.
func (p *Poller) pollOtherTick(id int64) {
	m, err := p.registry.ResolveMachine(&id)
	if err != nil || m == nil || m.IsDefault {
		return
	}
	p.state.mu.Lock()
	o := p.state.otherLocked(id)
	if o.pollRunning {
		p.state.mu.Unlock()
		return
	}
	o.pollRunning = true
	p.state.mu.Unlock()
	defer func() {
		p.state.mu.Lock()
		p.state.otherLocked(id).pollRunning = false
		p.state.mu.Unlock()
	}()
	ctx, cancel := context.WithTimeout(p.syncCtx(), 3*time.Second)
	defer cancel()
	p.pollMachine(ctx, m)
}

// stopOtherLivePolling stops a non-default machine's loop: ends its preheat
// session, drops its running accumulators and pushes its final state to its
// watchers. No-op when the machine is not polled.
func (p *Poller) stopOtherLivePolling(t liveTarget) {
	p.liveMu.Lock()
	stop, ok := p.otherLoops[t.id]
	if !ok {
		p.liveMu.Unlock()
		return
	}
	close(stop)
	delete(p.otherLoops, t.id)
	p.state.mu.Lock()
	sl := p.state.slotsLocked(t)
	sl.liveAccum, sl.steamAccum, sl.flushAccum, sl.descaleAccum = nil, nil, nil, nil
	p.state.machine(t.id).control = nil
	p.state.mu.Unlock()
	p.runtimeFor(t).SetStandby(false)
	p.endPreheatSession(t, time.Now().UnixMilli())
	p.liveMu.Unlock()
	log.Printf("system: %s: live polling stopped", p.machineTag(t.id))
	p.publishPreheat(t)
	p.emitLiveSnapshotFor(t)
}

// applyOtherMachinePower reads every other machine's own HA switch (#2247),
// stores on/off in that machine's runtime and re-evaluates which machines
// are polled. Without HA every machine stays switch-less (watch only).
func (p *Poller) applyOtherMachinePower(ctx context.Context) {
	if p.ha.Enabled() {
		if list, err := p.registry.ListMachines(); err == nil {
			for i := range list {
				m := &list[i]
				t := targetOf(m)
				if m.IsDefault || t.switchEntity == "" {
					continue
				}
				if isOn := p.ha.GetSwitchState(ctx, t.switchEntity); isOn != nil {
					p.runtimeFor(t).SetMachineOn(*isOn)
				}
			}
		}
	}
	p.reconcileOtherPolling()
}
