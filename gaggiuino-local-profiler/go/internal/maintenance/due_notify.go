package maintenance

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"slices"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/httputil"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// dueNotifiedKey is the field in a task's stored row that says its current due
// state was already pushed (Unix milliseconds, #2587). It is internal:
// ComputeMaintenanceStats leaves it out of what the API serves.
const dueNotifiedKey = "dueNotifiedAt"

// DueTask is one task named in the "maintenance due" push.
type DueTask struct {
	Key         string
	Label       string // custom_* tasks: the user's label
	GrinderName string // grinder_* tasks
	MachineName string // set only with several machines, never for shared equipment
	MachineID   int64  // the machine id the task's row is stored under
}

type dueRowKey struct {
	machineID int64
	key       string
}

// CheckDue pushes the due maintenance tasks once per due state (#2587). When
// at least one due task has not been announced yet, notify gets every task due
// right now (the push replaces an older one on the phone, so it has to be
// complete). notify reports whether the push was delivered; only then are the
// tasks stamped, so a failed push is retried by the next check. A stamped task
// that is no longer due (done, paused, switched off, interval raised) loses
// its stamp and can be announced again.
func CheckDue(repo *Repository, shotsRepo *shots.Repository, registry *machines.Registry, notify func([]DueTask) bool) error {
	stats, err := ComputeAllMachinesMaintenance(repo, shotsRepo, registry)
	if err != nil {
		return err
	}
	var due []DueTask
	collect := func(machineID int64, machineName string, tasks map[string]Stat) {
		for _, key := range slices.Sorted(maps.Keys(tasks)) {
			stat := tasks[key]
			if disabled, _ := stat["disabled"].(bool); disabled || stat["status"] != "due" {
				continue
			}
			label, _ := stat["label"].(string)
			grinder, _ := stat["grinderName"].(string)
			due = append(due, DueTask{Key: key, Label: label, GrinderName: grinder, MachineName: machineName, MachineID: machineID})
		}
	}
	for _, m := range stats.Machines {
		if !m.enabled {
			continue // #2692: not in use
		}
		name := ""
		if len(stats.Machines) > 1 {
			name = m.MachineName
		}
		collect(m.MachineID, name, m.Tasks)
	}
	collect(globalMaintenanceMachineID, "", stats.Global)

	stamped, err := repo.dueStamps()
	if err != nil {
		return err
	}
	var fresh []dueRowKey
	for _, t := range due {
		row := dueRowKey{t.MachineID, t.Key}
		if !stamped[row] {
			fresh = append(fresh, row)
		}
		delete(stamped, row)
	}
	// What is left in stamped is no longer due.
	for row := range stamped {
		if err := repo.clearDueStamp(row); err != nil {
			return err
		}
	}
	if len(fresh) == 0 || !notify(due) {
		return nil
	}
	now := time.Now().UnixMilli()
	for _, row := range fresh {
		if err := repo.setDueStamp(row, now); err != nil {
			return err
		}
	}
	return nil
}

// dueStamps returns the stored tasks whose due state was already pushed.
func (r *Repository) dueStamps() (map[dueRowKey]bool, error) {
	rows, err := r.GetAllMaintenanceRaw()
	if err != nil {
		return nil, err
	}
	out := map[dueRowKey]bool{}
	for _, row := range rows {
		var t Task
		if err := json.Unmarshal(row.Data, &t); err != nil {
			continue
		}
		if t[dueNotifiedKey] != nil {
			out[dueRowKey{row.MachineID, row.Key}] = true
		}
	}
	return out, nil
}

// setDueStamp is a plain UPDATE rather than SaveTask's upsert, so it cannot
// bring back a task that was deleted while the push was on its way.
func (r *Repository) setDueStamp(row dueRowKey, atMs int64) error {
	if _, err := r.db.Exec(
		`UPDATE maintenance SET data = json_set(data, '$.`+dueNotifiedKey+`', ?) WHERE machine_id = ? AND key = ?`,
		atMs, row.machineID, row.key,
	); err != nil {
		return fmt.Errorf("maintenance: stamping due task %s: %w", row.key, err)
	}
	return nil
}

func (r *Repository) clearDueStamp(row dueRowKey) error {
	if _, err := r.db.Exec(
		`UPDATE maintenance SET data = json_remove(data, '$.`+dueNotifiedKey+`') WHERE machine_id = ? AND key = ?`,
		row.machineID, row.key,
	); err != nil {
		return fmt.Errorf("maintenance: clearing due stamp of %s: %w", row.key, err)
	}
	return nil
}

// inNotifyHours keeps the push out of the night: 08:00 up to 22:00 local time.
func inNotifyHours(t time.Time) bool {
	h := t.In(time.Local).Hour()
	return h >= 8 && h < 22
}

// StartDueCheck runs check on every tick inside the notify hours until ctx is
// cancelled. There is no check at startup, so an app restart sends nothing by
// itself.
func StartDueCheck(ctx context.Context, interval time.Duration, check func() error) {
	ticker := time.NewTicker(interval)
	httputil.SafeGo("maintenance: due check loop", func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				if !inNotifyHours(now) {
					continue
				}
				httputil.SafeCall("maintenance: due check", func() {
					if err := check(); err != nil {
						log.Printf("maintenance: due check failed: %v", err)
					}
				})
			}
		}
	})
}
