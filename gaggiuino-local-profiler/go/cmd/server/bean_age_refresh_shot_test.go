package main

import (
	"testing"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/sse"
)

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
