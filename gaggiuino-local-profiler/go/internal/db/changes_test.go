package db

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestChangeCounter(t *testing.T) {
	sqlDB, err := Open(filepath.Join(t.TempDir(), "glp.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	counter, err := WatchChanges(ctx, sqlDB)
	if err != nil {
		cancel()
		sqlDB.Close()
		t.Fatalf("WatchChanges: %v", err)
	}

	v1, err := counter.Version()
	if err != nil {
		cancel()
		sqlDB.Close()
		t.Fatalf("Version (first): %v", err)
	}
	v2, err := counter.Version()
	if err != nil {
		cancel()
		sqlDB.Close()
		t.Fatalf("Version (second): %v", err)
	}
	if v1 != v2 {
		t.Fatalf("data_version without a write = %d then %d, want equal", v1, v2)
	}

	if _, err := sqlDB.Exec(`INSERT INTO kv (key, value) VALUES ('change-counter-test', '1')`); err != nil {
		cancel()
		sqlDB.Close()
		t.Fatalf("insert: %v", err)
	}
	v3, err := counter.Version()
	if err != nil {
		cancel()
		sqlDB.Close()
		t.Fatalf("Version (after insert): %v", err)
	}
	if v3 == v2 {
		t.Fatalf("data_version after an insert = %d, want a new number", v3)
	}

	var value string
	if err := sqlDB.QueryRow(`SELECT value FROM kv WHERE key = 'change-counter-test'`).Scan(&value); err != nil {
		cancel()
		sqlDB.Close()
		t.Fatalf("read: %v", err)
	}
	v4, err := counter.Version()
	if err != nil {
		cancel()
		sqlDB.Close()
		t.Fatalf("Version (after read): %v", err)
	}
	if v4 != v3 {
		t.Fatalf("data_version after a read = %d, want %d", v4, v3)
	}

	cancel()
	deadline := time.Now().Add(time.Second)
	for {
		if _, err := counter.Version(); err != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("Version still succeeded after the WatchChanges context ended")
		}
		time.Sleep(time.Millisecond)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}
