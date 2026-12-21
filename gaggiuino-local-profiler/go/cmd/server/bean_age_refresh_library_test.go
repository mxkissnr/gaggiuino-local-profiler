package main

import (
	"testing"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/sse"
)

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
