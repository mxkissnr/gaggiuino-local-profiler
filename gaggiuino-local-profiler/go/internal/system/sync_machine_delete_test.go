package system

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// machineShotCount counts the stored shots (trashed ones included) of one
// machine.
func machineShotCount(t *testing.T, repo *shots.Repository, machineID int64) int {
	t.Helper()
	all, err := repo.FindAll()
	if err != nil {
		t.Fatalf("FindAll: %v", err)
	}
	n := 0
	for _, s := range all {
		if mid, _ := s["machineId"].(int64); mid == machineID {
			n++
		}
	}
	return n
}

// TestSyncOtherMachines_ReaddedMachineImportsHistoryOnce is the #2316 proof:
// a machine deleted and added again with the same host imports its history
// once under the new id, and no copy under the old id is left behind.
func TestSyncOtherMachines_ReaddedMachineImportsHistoryOnce(t *testing.T) {
	p, registry, repo := newOtherMachinesPoller(t)
	if err := repo.Upsert(shots.Shot{"id": int64(300), "timestamp": int64(3000), "datapoints": []any{}, "machineId": int64(1)}); err != nil {
		t.Fatalf("seeding machine-1 shot 300: %v", err)
	}
	srv := newSyncFakeMachine(t, `[{"lastShotId":3}]`, map[string]string{
		"1": shotJSON(`1`, "1000"),
		"2": shotJSON(`2`, "2000"),
		"3": shotJSON(`3`, "3000"),
	})

	first := addOtherMachine(t, registry, "Second", "gaggiuino", "machine2.test", true)
	withOtherMachineSyncServer(t, map[int64]string{first.ID: srv.URL})
	p.syncOtherMachines(context.Background())
	if got := machineShotCount(t, repo, first.ID); got != 3 {
		t.Fatalf("first import stored %d shots, want 3", got)
	}

	if ok, err := registry.DeleteMachine(first.ID, nil); err != nil || !ok {
		t.Fatalf("DeleteMachine = %v, %v; want true, nil", ok, err)
	}
	if n, err := repo.Count(); err != nil || n != 1 {
		t.Fatalf("shot count after delete = %d, %v; want 1 (only machine 1's shot)", n, err)
	}

	again := addOtherMachine(t, registry, "Second", "gaggiuino", "machine2.test", true)
	withOtherMachineSyncServer(t, map[int64]string{again.ID: srv.URL})
	p.syncOtherMachines(context.Background())

	if got := machineShotCount(t, repo, again.ID); got != 3 {
		t.Errorf("re-added machine stored %d shots, want 3", got)
	}
	if got := machineShotCount(t, repo, first.ID); got != 0 {
		t.Errorf("deleted machine id still owns %d shots, want 0", got)
	}
	if n, err := repo.Count(); err != nil || n != 4 {
		t.Errorf("total shot count = %d, %v; want 4 (machine 1 + three shots once)", n, err)
	}
}

// TestSyncOtherMachines_DeleteDuringImportStopsImport deletes the machine
// while its history import runs: the shots fetched after the delete are not
// stored, so no row is left for a machine that no longer exists.
func TestSyncOtherMachines_DeleteDuringImportStopsImport(t *testing.T) {
	p, registry, repo := newOtherMachinesPoller(t)
	m2 := addOtherMachine(t, registry, "Second", "gaggiuino", "machine2.test", true)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		native := strings.TrimPrefix(r.URL.Path, "/api/shots/")
		switch {
		case r.URL.Path == "/api/shots/latest":
			fmt.Fprint(w, `[{"lastShotId":3}]`)
		case native == "1" || native == "2" || native == "3":
			if native == "2" {
				if _, err := registry.DeleteMachine(m2.ID, nil); err != nil {
					t.Errorf("DeleteMachine during import: %v", err)
				}
			}
			fmt.Fprint(w, shotJSON(native, native+"000"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	withOtherMachineSyncServer(t, map[int64]string{m2.ID: srv.URL})

	p.syncOtherMachines(context.Background())

	if got := machineShotCount(t, repo, m2.ID); got != 0 {
		t.Errorf("deleted machine has %d stored shots after the import, want 0", got)
	}
}
