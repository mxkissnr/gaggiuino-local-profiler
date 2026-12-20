package main

import (
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/sse"
)

// waitForKind reads sub until a data-changed event with the given kind arrives
// (true) or within runs out (false).
func waitForKind(t *testing.T, sub <-chan sse.Event, kind string, within time.Duration) bool {
	t.Helper()
	deadline := time.After(within)
	for {
		select {
		case ev := <-sub:
			if ev.Type != sse.EventDataChanged {
				continue
			}
			if dc, ok := ev.Data.(sse.DataChanged); ok && dc.Kind == kind {
				return true
			}
		case <-deadline:
			return false
		}
	}
}

// TestBeanAgeRefresherRederivesAfterLibraryChange: a library change moves the
// stored age of an older shot and publishes `shots` so every list refetches.
func TestBeanAgeRefresherRederivesAfterLibraryChange(t *testing.T) {
	sqlDB, libRepo := newBeanAgeRecomputeApp(t)
	seedShot(t, sqlDB, 1, map[string]any{"beanId": 1, "coffee": "Alpha", "beanAgeDays": 99})

	hub := sse.NewHub()
	changes := sse.NewDataChanges(hub, dataKinds)
	sub, unsub := hub.Subscribe()
	defer unsub()
	stop := startBeanAgeRefresher(hub, changes, shots.NewRepository(sqlDB), beanAgeLoader(libRepo), 10*time.Millisecond)
	defer stop()

	changes.Publish("library", "", "")
	if !waitForKind(t, sub, "shots", 2*time.Second) {
		t.Fatal("no shots data change after a library publish")
	}
	if got, ok := storedAge(t, sqlDB, 1); !ok || got != 115 {
		t.Fatalf("shot 1 stores %v (ok=%v), want 115", got, ok)
	}
}

// TestBeanAgeRefresherIgnoresOtherKinds: only library and all changes can move
// a stored bean age.
func TestBeanAgeRefresherIgnoresOtherKinds(t *testing.T) {
	sqlDB, libRepo := newBeanAgeRecomputeApp(t)
	seedShot(t, sqlDB, 1, map[string]any{"beanId": 1, "coffee": "Alpha", "beanAgeDays": 99})

	hub := sse.NewHub()
	changes := sse.NewDataChanges(hub, dataKinds)
	sub, unsub := hub.Subscribe()
	defer unsub()
	stop := startBeanAgeRefresher(hub, changes, shots.NewRepository(sqlDB), beanAgeLoader(libRepo), 10*time.Millisecond)
	defer stop()

	changes.Publish("shot", "", "")
	changes.Publish("settings", "", "")
	if waitForKind(t, sub, "shots", 300*time.Millisecond) {
		t.Fatal("shots published after non-library changes")
	}
	if got, ok := storedAge(t, sqlDB, 1); !ok || got != 99 {
		t.Fatalf("shot 1 stores %v (ok=%v), want the untouched 99", got, ok)
	}
}

// TestBeanAgeRefresherQuietWhenAgesMatch: a pass that changes no row publishes
// nothing.
func TestBeanAgeRefresherQuietWhenAgesMatch(t *testing.T) {
	sqlDB, libRepo := newBeanAgeRecomputeApp(t)
	seedShot(t, sqlDB, 1, map[string]any{"beanId": 1, "coffee": "Alpha", "beanAgeDays": 115})

	hub := sse.NewHub()
	changes := sse.NewDataChanges(hub, dataKinds)
	sub, unsub := hub.Subscribe()
	defer unsub()
	stop := startBeanAgeRefresher(hub, changes, shots.NewRepository(sqlDB), beanAgeLoader(libRepo), 10*time.Millisecond)
	defer stop()

	changes.Publish("library", "", "")
	if waitForKind(t, sub, "shots", 300*time.Millisecond) {
		t.Fatal("shots published although no stored age changed")
	}
	if got, ok := storedAge(t, sqlDB, 1); !ok || got != 115 {
		t.Fatalf("shot 1 stores %v (ok=%v), want 115", got, ok)
	}
}

// TestBeanAgeRefresherUsesServerZone: the stored age follows the server's zone
// (time.Local); in UTC+14 the 12:00 UTC shot falls on the next local day.
func TestBeanAgeRefresherUsesServerZone(t *testing.T) {
	loc, err := time.LoadLocation("Pacific/Kiritimati")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	prev := time.Local
	time.Local = loc
	t.Cleanup(func() { time.Local = prev })

	sqlDB, libRepo := newBeanAgeRecomputeApp(t)
	seedShot(t, sqlDB, 1, map[string]any{"beanId": 1, "coffee": "Alpha", "beanAgeDays": 99})

	hub := sse.NewHub()
	changes := sse.NewDataChanges(hub, dataKinds)
	sub, unsub := hub.Subscribe()
	defer unsub()
	stop := startBeanAgeRefresher(hub, changes, shots.NewRepository(sqlDB), beanAgeLoader(libRepo), 10*time.Millisecond)
	defer stop()

	changes.Publish("library", "", "")
	if !waitForKind(t, sub, "shots", 2*time.Second) {
		t.Fatal("no shots data change after a library publish")
	}
	if got, ok := storedAge(t, sqlDB, 1); !ok || got != 116 {
		t.Fatalf("shot 1 stores %v (ok=%v), want 116 (server zone UTC+14)", got, ok)
	}
}
