package orders

import (
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
)

// Two edits at once must both survive.
func TestMenu_ConcurrentChangesAreAllKept(t *testing.T) {
	h, repo, _ := newTestHandlers(t)
	mux := newMux(h)
	before, err := repo.GetMenu()
	if err != nil {
		t.Fatalf("GetMenu: %v", err)
	}
	const n = 20
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			doJSON(t, mux, http.MethodPost, "/api/orders/menu", fmt.Appendf(nil, `{"name":"Drink %d"}`, i))
		})
	}
	wg.Wait()
	after, err := repo.GetMenu()
	if err != nil {
		t.Fatalf("GetMenu: %v", err)
	}
	ids := map[any]bool{}
	for _, item := range after {
		ids[item["id"]] = true
	}
	if len(after) != len(before)+n || len(ids) != len(after) {
		t.Errorf("menu has %d items with %d ids, want %d", len(after), len(ids), len(before)+n)
	}
}

// The Order Card's machine option takes a name or an id.
func TestResolveMachineID_AcceptsTheID(t *testing.T) {
	h, _, sqlDB := newTestHandlers(t)
	registry := machines.NewRegistry(sqlDB)
	if err := registry.EnsureDefaultMachine(); err != nil {
		t.Fatalf("EnsureDefaultMachine: %v", err)
	}
	name, typ, host := "Office", "gaggiuino", "192.168.1.60"
	m, err := registry.CreateMachine(machines.MachineInput{Name: &name, Type: &typ, Host: &host})
	if err != nil {
		t.Fatalf("CreateMachine: %v", err)
	}
	for in, want := range map[string]int64{"office": m.ID, fmt.Sprint(m.ID): m.ID, "unknown": 1, "": 1} {
		if got, err := h.service.resolveMachineID(in); err != nil || got != want {
			t.Errorf("%q = %d, %v; want %d", in, got, err, want)
		}
	}
}
