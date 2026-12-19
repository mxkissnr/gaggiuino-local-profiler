package achievements

import (
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/maintenance"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/orders"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// #2454: "Connected" unlocks on the machine's first answer, not when a host
// is saved for a machine that cannot be reached.
func TestFirstConnect_NeedsAnAnswerFromTheMachine(t *testing.T) {
	env := newTestEnv(t)
	registry := machines.NewRegistry(env.db)
	reached := false
	libRepo := library.NewRepository(env.db)
	env.svc = NewService(NewRepository(env.db), Deps{
		Shots:       shots.NewRepository(env.db),
		Library:     libRepo,
		Orders:      orders.NewRepository(env.db),
		Maintenance: maintenance.NewRepository(env.db, libRepo),
		Registry:    registry,
		VersionFn:   func() VersionCache { return env.version },
		ReachedFn:   func(int64) bool { return reached },
	})
	env.handler = NewHandlers(env.svc)

	list, err := registry.ListMachines()
	if err != nil || len(list) == 0 {
		t.Fatalf("ListMachines: %v (%d machines)", err, len(list))
	}
	host := "192.0.2.10"
	if _, err := registry.UpdateMachine(list[0].ID, machines.MachineInput{Host: &host}, nil); err != nil {
		t.Fatalf("UpdateMachine: %v", err)
	}

	if got := badgeByID(env.get(t, "en"))["first_connect"]["unlocked"]; got != false {
		t.Fatalf("first_connect unlocked for a saved but unreachable host (got %v)", got)
	}

	// The poller's first answer moves only in-memory state; the next read
	// must still pick it up.
	reached = true
	if got := badgeByID(env.get(t, "en"))["first_connect"]["unlocked"]; got != true {
		t.Fatalf("first_connect should unlock after the machine answered (got %v)", got)
	}
}

// A machine without a host never counts, whatever the poller says.
func TestFirstConnect_HostlessMachineNeverCounts(t *testing.T) {
	list := []machines.Machine{{ID: 1, Host: ""}}
	if got := reachedMachines(func(int64) bool { return true }, list); len(got) != 0 {
		t.Fatalf("reachedMachines = %v, want none for a host-less machine", got)
	}
}
