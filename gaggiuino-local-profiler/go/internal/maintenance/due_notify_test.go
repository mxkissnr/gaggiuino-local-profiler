package maintenance

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
)

// dueRecorder is a notify callback that records what CheckDue sends.
type dueRecorder struct {
	pushes  [][]DueTask
	deliver bool
}

func (d *dueRecorder) notify(tasks []DueTask) bool {
	d.pushes = append(d.pushes, tasks)
	return d.deliver
}

func daysAgo(n int) string {
	return time.Now().UTC().AddDate(0, 0, -n).Format(time.RFC3339)
}

func saveDueTask(t *testing.T, repo *Repository, machineID int64, key string, task Task) {
	t.Helper()
	if err := repo.SaveTask(machineID, key, task); err != nil {
		t.Fatalf("SaveTask %s: %v", key, err)
	}
}

func checkDue(t *testing.T, h *Handlers, notify func([]DueTask) bool) {
	t.Helper()
	if err := CheckDue(h.repo, h.shotsRepo, h.registry, notify); err != nil {
		t.Fatalf("CheckDue: %v", err)
	}
}

func dueKeys(tasks []DueTask) string {
	keys := make([]string, len(tasks))
	for i, task := range tasks {
		keys[i] = task.Key
	}
	return strings.Join(keys, ",")
}

func TestCheckDue_NotifiesOncePerDueState(t *testing.T) {
	h, repo, _, _ := newTestHandlers(t)
	saveDueTask(t, repo, 1, "descaling", Task{"lastDate": daysAgo(100)})
	rec := &dueRecorder{deliver: true}
	checkDue(t, h, rec.notify)
	checkDue(t, h, rec.notify)
	if len(rec.pushes) != 1 || dueKeys(rec.pushes[0]) != "descaling" {
		t.Fatalf("pushes = %+v; want one with descaling", rec.pushes)
	}
}

func TestCheckDue_RetriesWhenNotDelivered(t *testing.T) {
	h, repo, _, _ := newTestHandlers(t)
	saveDueTask(t, repo, 1, "descaling", Task{"lastDate": daysAgo(100)})
	rec := &dueRecorder{}
	checkDue(t, h, rec.notify)
	rec.deliver = true
	checkDue(t, h, rec.notify)
	checkDue(t, h, rec.notify)
	if len(rec.pushes) != 2 {
		t.Fatalf("pushes = %d; want 2 (the failed one and its retry)", len(rec.pushes))
	}
}

func TestCheckDue_RearmsAfterDone(t *testing.T) {
	h, repo, libRepo, _ := newTestHandlers(t)
	saveDueTask(t, repo, 1, "descaling", Task{"lastDate": daysAgo(100)})
	rec := &dueRecorder{deliver: true}
	checkDue(t, h, rec.notify)
	if _, err := MarkTaskDone(repo, h.shotsRepo, libRepo, h.registry, "descaling", "", 1); err != nil {
		t.Fatal(err)
	}
	checkDue(t, h, rec.notify)
	if len(rec.pushes) != 1 {
		t.Fatalf("pushes after done = %d; want still 1", len(rec.pushes))
	}
	saveDueTask(t, repo, 1, "descaling", Task{"lastDate": daysAgo(100)})
	checkDue(t, h, rec.notify)
	if len(rec.pushes) != 2 {
		t.Fatalf("pushes when due again = %d; want 2", len(rec.pushes))
	}
}

func TestCheckDue_ListsAllDueTasksWhenOneIsNew(t *testing.T) {
	h, repo, _, _ := newTestHandlers(t)
	saveDueTask(t, repo, 1, "descaling", Task{"lastDate": daysAgo(100)})
	rec := &dueRecorder{deliver: true}
	checkDue(t, h, rec.notify)
	saveDueTask(t, repo, 1, "waterfilter", Task{"lastDate": daysAgo(100)})
	checkDue(t, h, rec.notify)
	if len(rec.pushes) != 2 || dueKeys(rec.pushes[1]) != "descaling,waterfilter" {
		t.Fatalf("pushes = %+v; want the second with descaling and waterfilter", rec.pushes)
	}
}

func TestCheckDue_SkipsNeverPausedAndDisabled(t *testing.T) {
	h, repo, libRepo, _ := newTestHandlers(t)
	if err := libRepo.Update(func(l *library.Library) error {
		l.Grinders = append(l.Grinders, library.Entity{"id": int64(7), "name": "Niche"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	saveDueTask(t, repo, 1, "gaskets", Task{"lastDate": daysAgo(400), "pausedAt": time.Now().UnixMilli()})
	saveDueTask(t, repo, 1, "grinder_7", Task{"lastDate": daysAgo(400), "threshold_days": 30, "disabled": true})
	rec := &dueRecorder{deliver: true}
	checkDue(t, h, rec.notify)
	if len(rec.pushes) != 0 {
		t.Fatalf("pushes = %+v; want none", rec.pushes)
	}
	// The same grinder task switched on is due: the skip above is the switch.
	saveDueTask(t, repo, 1, "grinder_7", Task{"disabled": false})
	checkDue(t, h, rec.notify)
	want := [][]DueTask{{{Key: "grinder_7", GrinderName: "Niche", MachineID: 1}}}
	if !reflect.DeepEqual(rec.pushes, want) {
		t.Fatalf("pushes = %+v; want %+v", rec.pushes, want)
	}
}

func TestCheckDue_SharedTaskOnceAndMachineNames(t *testing.T) {
	h, repo, _, _ := newTestHandlers(t)
	if _, err := h.registry.GetDefaultMachine(); err != nil {
		t.Fatal(err)
	}
	m2, err := h.registry.CreateMachine(machines.MachineInput{
		Name: strPtr("Second"), Type: strPtr("gaggiuino"), Host: strPtr("http://secondmachine.local"),
	})
	if err != nil {
		t.Fatal(err)
	}
	saveDueTask(t, repo, m2.ID, "waterfilter", Task{"lastDate": daysAgo(100)})
	saveDueTask(t, repo, m2.ID, "descaling", Task{"lastDate": daysAgo(100)})
	rec := &dueRecorder{deliver: true}
	checkDue(t, h, rec.notify)
	checkDue(t, h, rec.notify)
	want := [][]DueTask{{
		{Key: "descaling", MachineName: "Second", MachineID: m2.ID},
		{Key: "waterfilter", MachineID: 1},
	}}
	if !reflect.DeepEqual(rec.pushes, want) {
		t.Fatalf("pushes = %+v; want %+v", rec.pushes, want)
	}
}

// #2692: a disabled machine announces nothing until it is enabled again.
func TestCheckDue_SkipsDisabledMachine(t *testing.T) {
	h, repo, _, _ := newTestHandlers(t)
	if _, err := h.registry.GetDefaultMachine(); err != nil {
		t.Fatal(err)
	}
	off, on := false, true
	m2, err := h.registry.CreateMachine(machines.MachineInput{
		Name: strPtr("Second"), Type: strPtr("gaggiuino"), Host: strPtr("http://secondmachine.local"), Enabled: &off,
	})
	if err != nil {
		t.Fatal(err)
	}
	saveDueTask(t, repo, m2.ID, "descaling", Task{"lastDate": daysAgo(100)})
	rec := &dueRecorder{deliver: true}
	checkDue(t, h, rec.notify)
	if len(rec.pushes) != 0 {
		t.Fatalf("pushes = %+v; want none for a disabled machine", rec.pushes)
	}
	if _, err := h.registry.UpdateMachine(m2.ID, machines.MachineInput{Enabled: &on}, nil); err != nil {
		t.Fatal(err)
	}
	checkDue(t, h, rec.notify)
	if len(rec.pushes) != 1 || dueKeys(rec.pushes[0]) != "descaling" {
		t.Fatalf("pushes = %+v; want one with descaling after enabling", rec.pushes)
	}
}

// A task deleted while the push is on its way must not come back as a row that
// holds only the stamp.
func TestCheckDue_DeletedTaskIsNotRecreated(t *testing.T) {
	h, repo, _, _ := newTestHandlers(t)
	saveDueTask(t, repo, 1, "custom_clean", Task{"label": "Clean", "lastDate": daysAgo(100), "threshold_days": 7})
	called := false
	checkDue(t, h, func(tasks []DueTask) bool {
		called = len(tasks) == 1 && tasks[0].Label == "Clean"
		if err := repo.DeleteCustomTask(1, "custom_clean"); err != nil {
			t.Fatal(err)
		}
		return true
	})
	if !called {
		t.Fatal("notify did not get the custom task with its label")
	}
	rows, err := repo.GetAllMaintenanceRaw()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("rows = %+v; want none", rows)
	}
}

func TestDueStampIsNotServed(t *testing.T) {
	h, repo, _, _ := newTestHandlers(t)
	saveDueTask(t, repo, 1, "descaling", Task{"lastDate": daysAgo(100)})
	checkDue(t, h, (&dueRecorder{deliver: true}).notify)
	if stamps, err := repo.dueStamps(); err != nil || len(stamps) != 1 {
		t.Fatalf("stamps = %v, %v; want one", stamps, err)
	}
	rec := doJSON(t, newMux(h), http.MethodGet, "/api/maintenance", nil)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), dueNotifiedKey) {
		t.Fatalf("status %d, body %s; want 200 without %s", rec.Code, rec.Body.String(), dueNotifiedKey)
	}
}

func TestInNotifyHours(t *testing.T) {
	for _, c := range []struct {
		h, m int
		want bool
	}{{3, 0, false}, {7, 59, false}, {8, 0, true}, {21, 59, true}, {22, 0, false}} {
		if got := inNotifyHours(time.Date(2026, 12, 23, c.h, c.m, 0, 0, time.Local)); got != c.want {
			t.Errorf("%02d:%02d = %v; want %v", c.h, c.m, got, c.want)
		}
	}
}
