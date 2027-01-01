package system

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
)

// #2700: the firmware version is stored once per reachable stretch, and a
// failed attempt is not repeated on every poll.
func TestFirmwareStore_OncePerReachableStretch(t *testing.T) {
	p, _, fake, _ := newMultiMachinePoller(t)
	calls := make(chan int64, 10)
	var ok atomic.Bool
	p.SetFirmwareStore(func(_ context.Context, m *machines.Machine) bool { calls <- m.ID; return ok.Load() })
	expect := func(what string, want bool) {
		t.Helper()
		pollDefault(t, p, fake)
		wait := 50 * time.Millisecond
		if want {
			wait = 2 * time.Second
		}
		select {
		case <-calls:
			if !want {
				t.Fatalf("%s: stored again", what)
			}
		case <-time.After(wait):
			if want {
				t.Fatalf("%s: not stored", what)
			}
		}
	}
	expect("first poll", true)
	expect("right after a failure", false)

	p.state.mu.Lock()
	p.state.machine(1).firmwareStoreAttempt = time.Now().Add(-61 * time.Second).UnixMilli()
	p.state.mu.Unlock()
	ok.Store(true)
	expect("a minute after the failure", true)
	stored := func() bool {
		p.state.mu.Lock()
		defer p.state.mu.Unlock()
		ms := p.state.machine(1)
		if ms.firmwareStored {
			ms.firmwareStoreAttempt = 1 // long ago, so only the flag holds it back
		}
		return ms.firmwareStored
	}
	for end := time.Now().Add(2 * time.Second); !stored(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("a successful attempt was not recorded")
		}
	}
	expect("already stored", false)

	p.state.mu.Lock()
	down := false
	p.state.machine(1).reachable = &down
	p.state.mu.Unlock()
	expect("back online", true)
}
