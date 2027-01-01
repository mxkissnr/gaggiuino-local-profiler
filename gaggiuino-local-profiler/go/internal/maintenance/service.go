package maintenance

import (
	"errors"
	"fmt"
	"log"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// ErrUnknownTask is MarkTaskDone's error for a task name that doesn't
// canonicalize (see canonicalTask in model.go) — a static task typo, or a
// grinder_<id> for an id that isn't currently a real grinder.
var ErrUnknownTask = errors.New("unknown maintenance task")

// MarkTaskDone is POST /api/maintenance/:task/done's business logic
// (handlers.go's taskDone is a thin wrapper around this): validate the task,
// stamp lastDate, persist it, and add a maintenance_log entry — then return
// the freshly recomputed stats for machineID. Extracted into this
// service-layer function, not left as a REST-handler-only private method, so
// any caller gets the exact same maintenance_log side effect without
// silently missing it — the same service-layer-extraction fix applied to
// internal/orders' AcceptOrder/CompleteOrder/DeclineOrder (see that
// package's service.go). After the save it calls the repository's task-done
// hook (SetOnTaskDone, #2138), so both callers share it.
func MarkTaskDone(repo *Repository, shotsRepo *shots.Repository, libRepo *library.Repository, registry *machines.Registry, rawTask, notes string, machineID int64) (map[string]Stat, error) {
	maint, err := repo.GetMaintenance(machineID)
	if err != nil {
		return nil, err
	}
	task, valid := canonicalTask(libRepo, maint, rawTask)
	if !valid {
		return nil, ErrUnknownTask
	}
	t := maint[task]
	if t == nil {
		t = Task{}
	}
	// new Date().toISOString() — millisecond-precision UTC timestamp.
	lastDate := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	t["lastDate"] = lastDate
	maint[task] = t
	// Save only this task's lastDate (plus the paused-time reset); the in-memory
	// map above already carries it for the stats computed below, and writing the
	// one row rather than the whole snapshot keeps a concurrent edit to another
	// task intact.
	save := Task{"lastDate": lastDate}
	resetPausedTime(t, save)
	// Count before saving: a failed count must not leave a task marked done
	// without its log entry (#2318).
	shotCount, err := ShotCountFor(shotsRepo, task, machineID)
	if err != nil {
		return nil, err
	}
	if err := repo.SaveTask(machineID, task, save); err != nil {
		return nil, err
	}
	if _, err := repo.AddMaintenanceLogEntry(task, notes, machineHostnameFor(registry, machineID), shotCount, machineID, time.Now()); err != nil {
		return nil, err
	}
	// The task is saved: run the host's task-done hook (#2138, a GaggiMate
	// counter reset). It returns at once and cannot fail marking done.
	repo.notifyTaskDone(machineID, task)
	return ComputeMaintenanceStats(shotsRepo, libRepo, maint, machineID)
}

// autoSyncNote is the notes text of every log entry ApplyMachineServiceLog
// writes. The maintenance view matches it to show the entry as auto-synced,
// and the db package's DedupeAutoSyncedMaintenanceLog matches it in SQL, so
// it must not change.
const autoSyncNote = "Auto-synced from machine"

// ApplyMachineServiceLog applies one machine-recorded service event (#1639) to
// a maintenance task: task must be "descaling" or "backflush", and at is the
// machine's own timestamp for that event. The task's machineSyncedAt guards
// against applying the same event twice: a zero at, or one no newer than the
// last synced machine time, is a no-op. Otherwise machineSyncedAt is always
// advanced to at, and lastDate (plus one back-dated log entry) is moved to at
// only when that is later than the stored lastDate — so a newer manual "done"
// is never overwritten and lastDate never moves backwards. Returns whether
// the task was marked done.
//
// The firmware stamps lastBackflushTimestamp anew for every backflush cycle
// of one cleaning session, so several newer stamps can arrive with no shot
// in between (#2271). Each still advances lastDate and machineSyncedAt, but
// the log keeps one auto-sync entry per machine, task and shot count.
func ApplyMachineServiceLog(repo *Repository, shotsRepo *shots.Repository, registry *machines.Registry, machineID int64, task string, at time.Time) (bool, error) {
	if task != "descaling" && task != "backflush" {
		return false, ErrUnknownTask
	}
	if at.IsZero() {
		return false, nil
	}
	at = at.UTC()
	atMs := at.UnixMilli()

	maint, err := repo.GetMaintenance(machineID)
	if err != nil {
		return false, err
	}
	t := maint[task]
	if t == nil {
		t = Task{}
	}
	if synced, ok := jsPositiveInt(t["machineSyncedAt"]); ok && atMs <= synced {
		return false, nil
	}

	save := Task{"machineSyncedAt": atMs}
	var shotCount int64
	marked := false
	if lastDate, _ := t["lastDate"].(string); lastDate == "" {
		marked = true
	} else if lastTs, err := parseJSDate(lastDate); err != nil || atMs > lastTs {
		marked = true
	}
	if marked {
		save["lastDate"] = at.Format("2006-01-02T15:04:05.000Z")
		resetPausedTime(t, save)
		// Count before saving, so a failed count leaves the task untouched
		// and the next sync retries the event (#2318).
		if shotCount, err = ShotCountFor(shotsRepo, task, machineID); err != nil {
			return false, err
		}
	}
	if err := repo.SaveTask(machineID, task, save); err != nil {
		return false, err
	}
	if marked {
		logged, err := repo.hasAutoSyncEntry(machineID, task, shotCount)
		if err != nil {
			return false, err
		}
		if !logged {
			if _, err := repo.AddMaintenanceLogEntry(task, autoSyncNote, machineHostnameFor(registry, machineID), shotCount, machineID, at); err != nil {
				return false, err
			}
		}
	}
	return marked, nil
}

// Stat is one task's computed maintenance-due state — Task's fields plus
// daysSince/shotsSince/pct/status, mirroring
// `{ ...task, daysSince, shotsSince, pct, status }`.
type Stat = map[string]any

// ComputeMaintenanceStats returns per-task days/shots since last done,
// percent-to-threshold, and a due/soon/ok/never/paused status. A paused task
// is always "paused", never due, and its day count excludes the paused time
// (PausedMsSince). Shot and gram counts keep counting: a shot pulled during a
// pause still happened.
// descaling/backflush/grouphead/gaskets scope shot counts to the active
// machine; waterfilter/grinder_* (shared equipment, #338) count shots
// across every machine. A grinder_* task counts only its own grinder's
// shots and grams once the library holds two or more grinders.
func ComputeMaintenanceStats(shotsRepo *shots.Repository, libRepo *library.Repository, maint map[string]Task, machineID int64) (map[string]Stat, error) {
	// Only each shot's timestamp is read below, so load just those instead
	// of every shot with its curve blob (#1616).
	globalShots, err := shotsRepo.TimestampsExcludingTrash()
	if err != nil {
		return nil, err
	}
	scopedShots, err := shotsRepo.TimestampsExcludingTrashByMachine(machineID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UnixMilli()

	// grinder_* tasks fold the per-shot grinder rows; only load them when a
	// grinder task exists. How many grinders the library holds decides whether
	// every shot belongs to the one grinder or only the shots naming it, so the
	// count comes from the library rather than the number of grinder tasks.
	var grinderUses []shots.GrinderUse
	grinderCount := 0
	if hasGrinderTask(maint) {
		lib, err := libRepo.GetLibrary()
		if err != nil {
			return nil, err
		}
		grinderCount = len(lib.Grinders)
		if grinderUses, err = shotsRepo.GrinderUses(); err != nil {
			return nil, err
		}
	}

	result := make(map[string]Stat, len(maint))
	for key, task := range maint {
		var lastTs int64
		lastDateValid := false
		if lastDate, _ := task["lastDate"].(string); lastDate != "" {
			if t, err := parseJSDate(lastDate); err == nil {
				lastTs = t
				lastDateValid = true
			} else {
				logInvalidLastDate(machineID, key, lastDate)
			}
		}
		var daysSince any
		if lastTs != 0 {
			elapsed := now - lastTs
			if elapsed > 0 {
				elapsed -= min(elapsed, PausedMsSince(task, lastTs, now))
			}
			daysSince = jsFloorDivDays(elapsed)
		}
		var shotsSince int
		var gramsSince float64
		if strings.HasPrefix(key, "grinder_") {
			shotsSince, gramsSince = library.GrinderUsesSince(grinderUses, lastTs, grinderMatcher(key, task, grinderCount))
		} else {
			shotList := scopedShots
			if IsGlobalTask(key) {
				shotList = globalShots
			}
			for _, ts := range shotList {
				if ts*1000 > lastTs {
					shotsSince++
				}
			}
		}

		thresholdShots, hasShots := jsPositiveInt(task["threshold_shots"])
		thresholdDays, hasDays := jsPositiveInt(task["threshold_days"])
		thresholdG, hasG := jsPositiveInt(task["threshold_g"])
		// Progress is the highest share over every configured threshold
		// (#2318): a gram threshold counts next to shots and days.
		var pct float64
		if hasShots {
			pct = max(pct, float64(shotsSince)/float64(thresholdShots))
		}
		if hasDays && daysSince != nil {
			pct = max(pct, float64(daysSince.(int64))/float64(thresholdDays))
		}
		if hasG {
			pct = max(pct, gramsSince/float64(thresholdG))
		}

		// An unparseable lastDate counts as never done (#2318, logged above).
		status := "never"
		if lastDateValid {
			switch {
			case pct >= 1:
				status = "due"
			case pct >= 0.8:
				status = "soon"
			default:
				status = "ok"
			}
		}
		if _, paused := pausedAt(task); paused {
			status = "paused"
		}
		if pct > 1 {
			pct = 1
		}

		stat := Stat{}
		for k, v := range task {
			if k != dueNotifiedKey {
				stat[k] = v
			}
		}
		stat["daysSince"] = daysSince
		stat["shotsSince"] = shotsSince
		stat["pct"] = pct
		stat["status"] = status
		// #2353: Go decides which tasks are shared equipment; the dashboard
		// only reads this flag for its tiles and "shared" tag.
		stat["global"] = IsGlobalTask(key)
		if strings.HasPrefix(key, "grinder_") {
			stat["gramsSince"] = int64(math.Round(gramsSince))
		}
		result[key] = stat
	}
	return result, nil
}

// loggedInvalidLastDates remembers which unparseable lastDate values were
// already logged, so a stats read every few seconds logs each one once.
var loggedInvalidLastDates sync.Map

// logInvalidLastDate logs a task whose lastDate cannot be parsed (#2318);
// ComputeMaintenanceStats then treats the task as never done.
func logInvalidLastDate(machineID int64, key, lastDate string) {
	if _, seen := loggedInvalidLastDates.LoadOrStore(fmt.Sprintf("%d|%s|%s", machineID, key, lastDate), true); seen {
		return
	}
	log.Printf("maintenance: task %s (machine %d) has an unreadable last date %q, treated as never done", key, machineID, lastDate)
}

// hasGrinderTask reports whether maint holds at least one grinder_* task.
func hasGrinderTask(maint map[string]Task) bool {
	for key := range maint {
		if strings.HasPrefix(key, "grinder_") {
			return true
		}
	}
	return false
}

// grinderMatcher decides which shots count for a grinder_* task. With one
// grinder in the library every shot is that grinder's, which also covers the
// shots that name no grinder at all. With several, only a shot that matches
// this grinder counts. A shot that stores a grinder id counts by that id
// (#2328).
func grinderMatcher(key string, task Task, grinderCount int) func(shots.GrinderUse) bool {
	if grinderCount == 1 {
		return func(shots.GrinderUse) bool { return true }
	}
	name, _ := task["grinderName"].(string)
	id, _ := strconv.ParseInt(strings.TrimPrefix(key, "grinder_"), 10, 64)
	if name == "" && id <= 0 {
		return func(shots.GrinderUse) bool { return false }
	}
	return library.GrinderMatch(id, name)
}

// parseJSDate parses lastDate's two string shapes: a full ISO timestamp
// (POST .../done writes one) or a plain "YYYY-MM-DD" restore/import value.
func parseJSDate(s string) (int64, error) {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UnixMilli(), nil
		}
	}
	return 0, errBadDate
}

var errBadDate = errors.New("unparseable date")

// jsFloorDivDays divides deltaMs by a day, rounding toward -infinity. Go's
// integer division truncates toward zero, which diverges for a negative
// deltaMs (lastTs in the future — clock skew, or a hand-edited/restored
// backup) whenever the division isn't exact, e.g. -1.5 days truncates to -1
// in Go but must floor to -2 (#901 code review).
func jsFloorDivDays(deltaMs int64) int64 {
	const dayMs = 86400000
	q := deltaMs / dayMs
	if deltaMs%dayMs != 0 && deltaMs < 0 {
		q--
	}
	return q
}

// PausedMsSince returns how much of the time since lastMs was paused: the
// closed pauses plus a pause still running at nowMs. A running pause only
// counts from lastMs on, so a task finished during a pause restarts at zero.
func PausedMsSince(t Task, lastMs, nowMs int64) int64 {
	paused, _ := jsPositiveInt(t["pausedMs"])
	if paused < 0 {
		paused = 0
	}
	if at, ok := pausedAt(t); ok {
		if at < lastMs {
			at = lastMs
		}
		if nowMs > at {
			paused += nowMs - at
		}
	}
	return paused
}

func pausedAt(t Task) (int64, bool) {
	at, ok := jsPositiveInt(t["pausedAt"])
	return at, ok && at > 0
}

// resetPausedTime clears the closed pauses when lastDate moves: they counted
// against the old date. A running pause keeps going.
func resetPausedTime(t, save Task) {
	if _, ok := jsPositiveInt(t["pausedMs"]); ok {
		delete(t, "pausedMs")
		save["pausedMs"] = nil
	}
}

// applyPause starts or ends a task's pause and returns the stored-row delta.
// Asking for the state it is already in changes nothing, so a double click
// cannot restart the clock or count the same time twice.
func applyPause(t Task, paused bool, nowMs int64) Task {
	_, isPaused := pausedAt(t)
	if paused == isPaused {
		return Task{}
	}
	if paused {
		t["pausedAt"] = nowMs
		return Task{"pausedAt": nowMs}
	}
	var lastMs int64
	if lastDate, _ := t["lastDate"].(string); lastDate != "" {
		if ms, err := parseJSDate(lastDate); err == nil {
			lastMs = ms
		}
	}
	total := PausedMsSince(t, lastMs, nowMs)
	delete(t, "pausedAt")
	t["pausedMs"] = total
	return Task{"pausedAt": nil, "pausedMs": total}
}

// jsPositiveInt ports the `task.threshold_shots`/`task.threshold_days`
// truthiness check (`if (task.threshold_shots)`): present, non-nil, and
// non-zero.
func jsPositiveInt(v any) (int64, bool) {
	switch t := v.(type) {
	case int64:
		return t, t != 0
	case float64:
		return int64(t), t != 0
	case int:
		return int64(t), t != 0
	default:
		return 0, false
	}
}

// AllMachinesResult is the shape ComputeAllMachinesMaintenance returns.
type AllMachinesResult struct {
	All      bool                 `json:"all"`
	Machines []MachineMaintenance `json:"machines"`
	Global   map[string]Stat      `json:"global"`
}

// MachineMaintenance is one entry of AllMachinesResult.Machines.
type MachineMaintenance struct {
	MachineID   int64           `json:"machineId"`
	MachineName string          `json:"machineName"`
	Tasks       map[string]Stat `json:"tasks"`

	enabled bool // for CheckDue, not served
}

// ComputeAllMachinesMaintenance (#392) groups per-machine-scoped tasks
// under `machines[]` and computes shared-equipment tasks once under `global`.
func ComputeAllMachinesMaintenance(repo *Repository, shotsRepo *shots.Repository, registry *machines.Registry) (AllMachinesResult, error) {
	if err := registry.EnsureDefaultMachine(); err != nil {
		return AllMachinesResult{}, err
	}
	all, err := registry.ListMachines()
	if err != nil {
		return AllMachinesResult{}, err
	}

	perMachine := make([]MachineMaintenance, 0, len(all))
	for _, m := range all {
		maint, err := repo.GetMaintenance(m.ID)
		if err != nil {
			return AllMachinesResult{}, err
		}
		stats, err := ComputeMaintenanceStats(shotsRepo, repo.libRepo, maint, m.ID)
		if err != nil {
			return AllMachinesResult{}, err
		}
		tasks := map[string]Stat{}
		for key, val := range stats {
			if !IsGlobalTask(key) {
				tasks[key] = val
			}
		}
		perMachine = append(perMachine, MachineMaintenance{MachineID: m.ID, MachineName: m.Name, Tasks: tasks, enabled: m.Enabled})
	}

	referenceMachineID := int64(1)
	if len(all) > 0 {
		referenceMachineID = all[0].ID
	}
	referenceMaint, err := repo.GetMaintenance(referenceMachineID)
	if err != nil {
		return AllMachinesResult{}, err
	}
	referenceStats, err := ComputeMaintenanceStats(shotsRepo, repo.libRepo, referenceMaint, referenceMachineID)
	if err != nil {
		return AllMachinesResult{}, err
	}
	global := map[string]Stat{}
	for key, val := range referenceStats {
		if IsGlobalTask(key) {
			global[key] = val
		}
	}

	return AllMachinesResult{All: true, Machines: perMachine, Global: global}, nil
}
