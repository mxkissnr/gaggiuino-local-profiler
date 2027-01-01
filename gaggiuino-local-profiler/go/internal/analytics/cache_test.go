package analytics

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/db"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// countingShots is a fake ShotSource that counts its passes, can return an
// error and can bump the version during a pass.
type countingShots struct {
	rows   fakeShots
	passes int
	err    error
	onPass func()
}

func (c *countingShots) EachScoredExcludingTrash(_ func(shots.Shot) *shots.Bean, fn func(shots.Shot, *int) error) error {
	c.passes++
	if c.onPass != nil {
		c.onPass()
	}
	if c.err != nil {
		return c.err
	}
	return c.rows.EachScoredExcludingTrash(nil, fn)
}

func TestSamplesCache(t *testing.T) {
	src := &countingShots{rows: fakeShots{
		{shot: shots.Shot{"id": int64(1), "timestamp": jan2026 + 1, "duration": 300.0, "machineId": int64(1)}},
		{shot: shots.Shot{"id": int64(2), "timestamp": jan2026 + 2, "duration": 300.0, "machineId": int64(2)}},
	}}
	version := int64(1)
	var versionErr error
	svc := NewService(src, nil).WithCache(func() (int64, error) { return version, versionErr })

	// Same version: one pass for several calls, also across machines.
	one, err := svc.Samples(1, nil)
	if err != nil {
		t.Fatalf("Samples(1): %v", err)
	}
	two, err := svc.Samples(2, nil)
	if err != nil {
		t.Fatalf("Samples(2): %v", err)
	}
	all, err := svc.Samples(0, nil)
	if err != nil {
		t.Fatalf("Samples(0): %v", err)
	}
	if src.passes != 1 {
		t.Fatalf("passes = %d, want 1", src.passes)
	}
	if len(one) != 1 || one[0].ID != 1 || len(two) != 1 || two[0].ID != 2 || len(all) != 2 {
		t.Fatalf("cached samples per machine = %+v / %+v / %+v", one, two, all)
	}

	// Changing the returned slice does not change the next answer.
	one[0].ID = 99
	again, err := svc.Samples(1, nil)
	if err != nil {
		t.Fatalf("Samples(1) again: %v", err)
	}
	if again[0].ID != 1 {
		t.Fatalf("cached sample changed by caller mutation: id = %d, want 1", again[0].ID)
	}

	// New version: a new pass.
	version = 2
	if _, err := svc.Samples(1, nil); err != nil {
		t.Fatalf("Samples after new version: %v", err)
	}
	if src.passes != 2 {
		t.Fatalf("passes after new version = %d, want 2", src.passes)
	}

	// Version error: a pass on each call, right data.
	versionErr = errors.New("no version")
	if got, err := svc.Samples(1, nil); err != nil || len(got) != 1 || got[0].ID != 1 {
		t.Fatalf("Samples with version error = %+v, %v", got, err)
	}
	if _, err := svc.Samples(1, nil); err != nil {
		t.Fatalf("second Samples with version error: %v", err)
	}
	if src.passes != 4 {
		t.Fatalf("passes with version error = %d, want 4 (a pass per call)", src.passes)
	}

	// Pass error: returned, and the next call tries again.
	versionErr = nil
	version = 3
	src.err = errors.New("boom")
	if _, err := svc.Samples(1, nil); err == nil {
		t.Fatal("Samples with pass error succeeded")
	}
	src.err = nil
	if _, err := svc.Samples(1, nil); err != nil {
		t.Fatalf("Samples after pass error: %v", err)
	}
	if src.passes != 6 {
		t.Fatalf("passes after pass error = %d, want 6", src.passes)
	}

	// A version that changes during the pass leads to a new pass on the next call.
	version = 4
	src.onPass = func() {
		version++
		src.onPass = nil
	}
	if _, err := svc.Samples(1, nil); err != nil {
		t.Fatalf("Samples with version bump during pass: %v", err)
	}
	if _, err := svc.Samples(1, nil); err != nil {
		t.Fatalf("Samples after version bump: %v", err)
	}
	if src.passes != 8 {
		t.Fatalf("passes after version bump during pass = %d, want 8", src.passes)
	}

	// keep set: never cached.
	before := src.passes
	if _, err := svc.Samples(1, func(shot shots.Shot, _ []library.Entity) bool { return true }); err != nil {
		t.Fatalf("Samples with keep: %v", err)
	}
	if _, err := svc.Samples(1, func(shot shots.Shot, _ []library.Entity) bool { return true }); err != nil {
		t.Fatalf("second Samples with keep: %v", err)
	}
	if src.passes != before+2 {
		t.Fatalf("passes with keep = %d, want %d", src.passes, before+2)
	}
}

func TestSamplesCacheSeesWrites(t *testing.T) {
	sqlDB, err := db.Open(filepath.Join(t.TempDir(), "glp.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	ctx, cancel := context.WithCancel(context.Background())
	// The watcher gives its connection back in a goroutine after cancel. Wait
	// for it: it reads time.Local, which the next test may set (pinLocal).
	t.Cleanup(func() {
		cancel()
		for end := time.Now().Add(5 * time.Second); sqlDB.Stats().InUse > 0 && time.Now().Before(end); {
			time.Sleep(time.Millisecond)
		}
	})
	counter, err := db.WatchChanges(ctx, sqlDB)
	if err != nil {
		t.Fatalf("WatchChanges: %v", err)
	}

	shotsRepo := shots.NewRepository(sqlDB)
	shotsSvc := shots.NewService(shotsRepo)
	libRepo := library.NewRepository(sqlDB)
	svc := NewService(shotsSvc, libRepo).WithCache(counter.Version)

	shot := func(id, ts int64) shots.Shot {
		return shots.Shot{
			"id":         id,
			"timestamp":  ts,
			"duration":   int64(300),
			"machineId":  int64(1),
			"datapoints": []any{},
		}
	}
	if err := shotsRepo.Upsert(shot(1, jan2026+10)); err != nil {
		t.Fatalf("Upsert(1): %v", err)
	}
	if err := libRepo.SaveLibrary(library.Library{
		Beans: []library.Entity{{"id": int64(1), "name": "Kenia"}},
	}); err != nil {
		t.Fatalf("SaveLibrary: %v", err)
	}

	warm, err := svc.Samples(0, nil)
	if err != nil {
		t.Fatalf("Samples: %v", err)
	}
	if len(warm) != 1 {
		t.Fatalf("warm samples = %d, want 1", len(warm))
	}

	// A changed annotation shows up in the next call.
	if err := shotsRepo.SaveAnnotation(1, map[string]any{"coffee": "Kenia AA", "notes": "tasty"}); err != nil {
		t.Fatalf("SaveAnnotation: %v", err)
	}
	got, err := svc.Samples(0, nil)
	if err != nil {
		t.Fatalf("Samples after annotation: %v", err)
	}
	if len(got) != 1 || got[0].Coffee != "Kenia AA" {
		t.Fatalf("Samples after annotation = %+v, want coffee Kenia AA", got)
	}

	// A new shot shows up in the next call.
	if err := shotsRepo.Upsert(shot(2, jan2026+20)); err != nil {
		t.Fatalf("Upsert(2): %v", err)
	}
	got, err = svc.Samples(0, nil)
	if err != nil {
		t.Fatalf("Samples after new shot: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("Samples after new shot = %d, want 2", len(got))
	}

	// A changed bean name in the library shows up in the next call.
	if err := shotsRepo.SaveAnnotation(2, map[string]any{"beanId": int64(1), "coffee": "Kenia"}); err != nil {
		t.Fatalf("SaveAnnotation(2): %v", err)
	}
	got, err = svc.Samples(0, nil)
	if err != nil {
		t.Fatalf("Samples after bean annotation: %v", err)
	}
	if got[1].BeanName != "Kenia" {
		t.Fatalf("bean name = %q, want Kenia", got[1].BeanName)
	}
	if err := libRepo.Update(func(lib *library.Library) error {
		lib.Beans[0]["name"] = "Kenia AA Renamed"
		return nil
	}); err != nil {
		t.Fatalf("library Update: %v", err)
	}
	got, err = svc.Samples(0, nil)
	if err != nil {
		t.Fatalf("Samples after library change: %v", err)
	}
	if got[1].BeanName != "Kenia AA Renamed" {
		t.Fatalf("bean name after library change = %q, want Kenia AA Renamed", got[1].BeanName)
	}

	// A shot moved to the trash leaves the next call.
	if err := shotsRepo.MoveToTrash(1); err != nil {
		t.Fatalf("MoveToTrash: %v", err)
	}
	got, err = svc.Samples(0, nil)
	if err != nil {
		t.Fatalf("Samples after trash: %v", err)
	}
	if len(got) != 1 || got[0].ID != 2 {
		t.Fatalf("Samples after trash = %+v, want only shot 2", got)
	}
}
