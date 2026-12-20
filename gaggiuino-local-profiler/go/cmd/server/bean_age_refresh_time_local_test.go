package main

import (
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/sse"
)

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
