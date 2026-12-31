package system

import (
	"context"
	"testing"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// TestPollerWait_EndsRunningSyncAndKeepsPreheat covers an app stop (#2684):
// cancelling Start's ctx ends the loops and a running sync, and the preheat
// session of a machine that is still on survives the restart.
func TestPollerWait_EndsRunningSyncAndKeepsPreheat(t *testing.T) {
	useTempPreheatStateFile(t)
	p, sqlDB := newTestPoller(t, &fakeAdapter{})
	p.SetShotsRepo(shots.NewRepository(sqlDB))
	running := make(chan struct{}, 2)
	p.syncFn = func(ctx context.Context) error {
		running <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p.Start(ctx)
	<-running // the first scheduled sync
	p.goBackground("test: triggered sync", func() { _ = p.syncOnce(p.syncCtx()) })
	<-running

	ended := make(chan struct{})
	go func() {
		p.Wait()
		close(ended)
	}()
	select {
	case <-ended:
		t.Fatal("Wait returned while a sync was still running")
	case <-time.After(50 * time.Millisecond):
	}

	cancel()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("Wait did not return after the context was cancelled")
	}
	if s := p.runtime.Get(); s.SwitchOnAt == nil || s.SwitchOffAt != nil {
		t.Fatalf("preheat session after shutdown: on=%v off=%v, want it still running", s.SwitchOnAt, s.SwitchOffAt)
	}
}
