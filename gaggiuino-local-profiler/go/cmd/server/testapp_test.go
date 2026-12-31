package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/config"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
)

// TestMain gives the whole package one options file, with orders enabled so
// their routes can be probed. The path is set once, before any app runs:
// background goroutines read it, so changing it per test is a data race.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "glp-testoptions-")
	if err != nil {
		log.Fatal(err)
	}
	config.OptionsFile = filepath.Join(dir, "options.json")
	if err := os.WriteFile(config.OptionsFile, []byte(`{"enable_orders": true}`), 0o600); err != nil {
		log.Fatal(err)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// newTestApp builds the full handler chain (buildApp) against a fresh throwaway
// data directory and returns the handler, the app's *sql.DB and that directory.
// cfg's dbPath/tokenPath are filled in here; every other field is used as given.
//
// The cleanup cancels the context, waits for the poller, closes the DB and then
// removes the directory. The other goroutines (trash purge, image migration)
// are not joined and may still hold a SQLite file for a moment, so the directory
// comes from os.MkdirTemp and is removed with a short retry (#1477).
func newTestApp(t *testing.T, cfg appConfig) (http.Handler, *sql.DB, string) {
	t.Helper()
	dir, err := os.MkdirTemp("", "glp-testapp-")
	if err != nil {
		t.Fatalf("creating test data dir: %v", err)
	}
	cfg.dbPath = filepath.Join(dir, "glp.db")
	cfg.tokenPath = filepath.Join(dir, "api_token.txt")

	ctx, cancel := context.WithCancel(context.Background())
	handler, sqlDB, waitBackground, err := buildApp(ctx, cfg)
	if err != nil {
		cancel()
		os.RemoveAll(dir)
		t.Fatalf("buildApp: %v", err)
	}
	t.Cleanup(func() {
		cancel()
		if !waitUpTo(10*time.Second, waitBackground) {
			t.Error("the poller did not end after its context was cancelled")
		}
		sqlDB.Close()
		removeAllRetry(t, dir)
	})
	return handler, sqlDB, dir
}

// removeAllRetry removes dir, retrying briefly so the still-exiting background
// goroutines can release or finish the files they hold or exchange (#1477).
func removeAllRetry(t *testing.T, dir string) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for {
		err := os.RemoveAll(dir)
		if err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Errorf("removing test data dir %s: %v", dir, err)
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestTestAppImageDirOutsideRealData guards the #1598 invariant where the full
// app is built: the image directory newTestApp's background orphan cleanup runs
// against must never be the real data mount, or on any host that has a /data
// directory (a HA host, a developer box) changing a real install's photos would
// look orphaned and be deleted with an empty test database.
func TestTestAppImageDirOutsideRealData(t *testing.T) {
	if strings.HasPrefix(library.DefaultImageDir, "/data/") {
		t.Fatalf("library.DefaultImageDir = %q; a test binary must not use the real /data directory", library.DefaultImageDir)
	}
}
