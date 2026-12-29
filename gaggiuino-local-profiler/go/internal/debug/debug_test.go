package debug

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/auth"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/db"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
)

func openTestDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	sqlDB, err := db.Open(path)
	if err != nil {
		t.Fatalf("db.Open(%s): %v", path, err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	return sqlDB
}

func insertShot(t *testing.T, sqlDB *sql.DB, id int64, profile string) {
	t.Helper()
	if _, err := sqlDB.Exec(
		`INSERT INTO shots (id, timestamp, duration, profile_name, data, machine_id) VALUES (?,?,?,?,?,1)`,
		id, 1000, 300, profile, "{}",
	); err != nil {
		t.Fatalf("inserting shot %d: %v", id, err)
	}
}

func countShots(t *testing.T, path string) int {
	t.Helper()
	sqlDB, err := db.Open(path)
	if err != nil {
		t.Fatalf("reopening %s: %v", path, err)
	}
	defer sqlDB.Close()
	var n int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM shots`).Scan(&n); err != nil {
		t.Fatalf("counting shots: %v", err)
	}
	return n
}

func newMux(h *Handlers) *http.ServeMux {
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)
	return mux
}

// TestExportImportRoundTrip: export a DB with two shots, mutate it, then
// re-import the exported bytes and confirm the mutation is gone.
func TestExportImportRoundTrip(t *testing.T) {
	t.Setenv("GLP_DEV_BUILD", "dev")
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "glp.db")
	sqlDB := openTestDB(t, dbPath)
	insertShot(t, sqlDB, 1, "V60")
	insertShot(t, sqlDB, 2, "Espresso")

	h := NewHandlers(sqlDB, dbPath, nil)
	mux := newMux(h)

	// Export.
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/debug/export-db", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("export status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/octet-stream" {
		t.Errorf("export Content-Type = %q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !bytes.Contains([]byte(cd), []byte("attachment; filename=\"glp-db-export-")) {
		t.Errorf("export Content-Disposition = %q", cd)
	}
	exported := append([]byte(nil), rec.Body.Bytes()...)
	if !bytes.HasPrefix(exported, sqliteMagic) {
		t.Fatalf("exported bytes are not a SQLite file")
	}

	// Mutate the live DB.
	insertShot(t, sqlDB, 3, "Extra")
	if got := countShots(t, dbPath); got != 3 {
		t.Fatalf("pre-import shot count = %d, want 3", got)
	}

	// Import the earlier export back.
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/debug/import-db", bytes.NewReader(exported))
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("import status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("import response: %v", err)
	}
	if resp["ok"] != true || resp["restartRequired"] != true {
		t.Errorf("import response = %v", resp)
	}
	bp, _ := resp["backupPath"].(string)
	if bp == "" || filepath.Dir(bp) != "." {
		t.Errorf("backupPath = %q, want a bare filename", bp)
	}
	if _, err := os.Stat(filepath.Join(dir, bp)); err != nil {
		t.Errorf("backup file %s missing: %v", bp, err)
	}

	// The mutation is gone; the -wal/-shm sidecars of the old DB were removed.
	if got := countShots(t, dbPath); got != 2 {
		t.Errorf("post-import shot count = %d, want 2 (import should have restored the 2-shot export)", got)
	}
	for _, sfx := range []string{"-wal", "-shm"} {
		if _, err := os.Stat(dbPath + sfx); err == nil {
			t.Errorf("stale %s sidecar left behind after import", sfx)
		}
	}
}

// TestExportDB_RateLimited proves the dedicated export-db:<ip> feature
// limit (#999 / security audit #977 round 3 finding 3.2,
// exportDBRateLimitPerMin) — a tightening the Node route does not have.
// Every httptest.NewRequest shares one RemoteAddr, so they share one
// bucket: the first exportDBRateLimitPerMin requests stream the DB, the
// next one 429s.
func TestExportDB_RateLimited(t *testing.T) {
	t.Setenv("GLP_DEV_BUILD", "dev")
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "glp.db")
	sqlDB := openTestDB(t, dbPath)

	mux := newMux(NewHandlers(sqlDB, dbPath, nil))
	get := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/debug/export-db", nil))
		return rec
	}
	for i := 0; i < exportDBRateLimitPerMin; i++ {
		if rec := get(); rec.Code != http.StatusOK {
			t.Fatalf("request %d: status = %d, want 200 (limiter not yet tripped); body=%s", i, rec.Code, rec.Body.String())
		}
	}
	if rec := get(); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("request %d: status = %d, want 429", exportDBRateLimitPerMin, rec.Code)
	}

	// A non-dev build 404s before the limiter is even consulted — the
	// route must stay indistinguishable from an unregistered one.
	t.Setenv("GLP_DEV_BUILD", "")
	mux2 := newMux(NewHandlers(sqlDB, dbPath, nil))
	rec := httptest.NewRecorder()
	mux2.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/debug/export-db", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("non-dev build: status = %d, want 404", rec.Code)
	}
}

// TestExportDB_SetsContentLength: the raw-DB download must carry an
// accurate Content-Length so the frontend can render a determinate
// progress bar (#960) — it is expected to equal the streamed body length.
func TestExportDB_SetsContentLength(t *testing.T) {
	t.Setenv("GLP_DEV_BUILD", "dev")
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "glp.db")
	sqlDB := openTestDB(t, dbPath)
	insertShot(t, sqlDB, 1, "V60")
	insertShot(t, sqlDB, 2, "Espresso")

	mux := newMux(NewHandlers(sqlDB, dbPath, nil))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/debug/export-db", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body=%s", rec.Code, rec.Body.String())
	}
	cl, err := strconv.Atoi(rec.Header().Get("Content-Length"))
	if err != nil {
		t.Fatalf("Content-Length = %q; not an integer: %v", rec.Header().Get("Content-Length"), err)
	}
	if cl <= 0 {
		t.Errorf("Content-Length = %d; want > 0", cl)
	}
	if cl != rec.Body.Len() {
		t.Errorf("Content-Length = %d; want %d (streamed body length)", cl, rec.Body.Len())
	}
}

func TestImportDB_RejectsNonSQLiteBody(t *testing.T) {
	t.Setenv("GLP_DEV_BUILD", "dev")
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "glp.db")
	sqlDB := openTestDB(t, dbPath)
	mux := newMux(NewHandlers(sqlDB, dbPath, nil))

	for _, tc := range []struct {
		name string
		body []byte
		want string
	}{
		{"empty", nil, "No database file uploaded"},
		{"garbage", []byte("this is definitely not a sqlite database file, it is just text"), "Not a SQLite database file"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/debug/import-db", bytes.NewReader(tc.body)))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
			}
			var resp map[string]string
			json.Unmarshal(rec.Body.Bytes(), &resp)
			if resp["error"] != tc.want {
				t.Errorf("error = %q, want %q", resp["error"], tc.want)
			}
		})
	}
}

// TestImportDB_RejectsCorruptSQLite (#959): a truncated SQLite file keeps
// the 16-byte magic but fails PRAGMA integrity_check — it must be rejected
// with 400 and the live DB left completely untouched.
func TestImportDB_RejectsCorruptSQLite(t *testing.T) {
	t.Setenv("GLP_DEV_BUILD", "dev")
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "glp.db")
	sqlDB := openTestDB(t, dbPath)
	insertShot(t, sqlDB, 1, "V60")
	insertShot(t, sqlDB, 2, "Espresso")

	h := NewHandlers(sqlDB, dbPath, nil)
	mux := newMux(h)

	// A valid export, then truncated to half its length (magic intact,
	// pages missing).
	exp := httptest.NewRecorder()
	mux.ServeHTTP(exp, httptest.NewRequest(http.MethodGet, "/api/debug/export-db", nil))
	full := exp.Body.Bytes()
	corrupt := append([]byte(nil), full[:len(full)/2]...)
	if !bytes.HasPrefix(corrupt, sqliteMagic) {
		t.Fatalf("truncated body lost the SQLite magic; adjust the test")
	}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/debug/import-db", bytes.NewReader(corrupt)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
	var resp map[string]string
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["error"] != "Uploaded database failed validation" {
		t.Errorf("error = %q", resp["error"])
	}

	// Live DB untouched: same 2 shots, still passes its own integrity check,
	// no pre-import backup was written.
	if got := countShots(t, dbPath); got != 2 {
		t.Errorf("live shot count = %d, want 2 (unchanged)", got)
	}
	var ic string
	if err := sqlDB.QueryRow(`PRAGMA integrity_check`).Scan(&ic); err != nil || ic != "ok" {
		t.Errorf("live DB integrity_check = %q, err=%v", ic, err)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if bytes.Contains([]byte(e.Name()), []byte("pre-import-backup")) {
			t.Errorf("a pre-import backup (%s) was written for a rejected upload", e.Name())
		}
		if bytes.Contains([]byte(e.Name()), []byte(".importing-")) {
			t.Errorf("temp import file %s left behind after rejection", e.Name())
		}
	}
}

// TestImportDB_RejectsSQLiteMissingCoreTables (#959): a structurally valid
// SQLite file that isn't a GLP database (no `shots` table) is rejected.
func TestImportDB_RejectsSQLiteMissingCoreTables(t *testing.T) {
	t.Setenv("GLP_DEV_BUILD", "dev")
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "glp.db")
	sqlDB := openTestDB(t, dbPath)
	mux := newMux(NewHandlers(sqlDB, dbPath, nil))

	otherPath := filepath.Join(dir, "other.db")
	other, err := sql.Open("sqlite", otherPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.Exec(`CREATE TABLE foo (x INTEGER); INSERT INTO foo VALUES (1);`); err != nil {
		t.Fatal(err)
	}
	other.Close()
	body, err := os.ReadFile(otherPath)
	if err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/debug/import-db", bytes.NewReader(body)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
	if got := countShots(t, dbPath); got != 0 {
		t.Errorf("live DB touched by a rejected non-GLP upload")
	}
}

func TestImportDB_RejectsOversizedBody(t *testing.T) {
	t.Setenv("GLP_DEV_BUILD", "dev")
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "glp.db")
	sqlDB := openTestDB(t, dbPath)
	mux := newMux(NewHandlers(sqlDB, dbPath, nil))

	orig := importDBMaxBytes
	importDBMaxBytes = 32
	defer func() { importDBMaxBytes = orig }()

	body := append([]byte(nil), sqliteMagic...)
	body = append(body, bytes.Repeat([]byte("A"), 1024)...) // well over 32

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/debug/import-db", bytes.NewReader(body)))
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413; body=%s", rec.Code, rec.Body.String())
	}
}

func TestDebugRoutes_404WhenNotDevBuild(t *testing.T) {
	t.Setenv("GLP_DEV_BUILD", "")
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "glp.db")
	sqlDB := openTestDB(t, dbPath)
	mux := newMux(NewHandlers(sqlDB, dbPath, nil))

	for _, tc := range []struct {
		method, path string
	}{
		{http.MethodGet, "/api/debug/export-db"},
		{http.MethodPost, "/api/debug/import-db"},
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, bytes.NewReader(sqliteMagic)))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s: status = %d, want 404", tc.method, tc.path, rec.Code)
		}
		if rec.Body.Len() != 0 {
			t.Errorf("%s %s: body = %q, want empty", tc.method, tc.path, rec.Body.String())
		}
	}
}

func TestDebugMachine_NotRegisteredInProduction(t *testing.T) {
	t.Setenv("GLP_DEV_BUILD", "")
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "glp.db")
	sqlDB := openTestDB(t, dbPath)
	mux := newMux(NewHandlers(sqlDB, dbPath, nil))

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/debug/machine", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404 (route not registered when GLP_DEV_BUILD is unset)", rec.Code)
	}
}

func TestDebugMachine_ReportsUnreachableMachine(t *testing.T) {
	t.Setenv("GLP_DEV_BUILD", "dev")
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "glp.db")
	sqlDB := openTestDB(t, dbPath)

	h := NewHandlers(sqlDB, dbPath, nil)
	h.httpGet = func(_ context.Context, _ string) (*http.Response, error) {
		return nil, io.ErrUnexpectedEOF
	}
	// registry is nil -> defaultMachineBaseURL errors before httpGet, so
	// this still exercises the always-200 { ok:false } branch.
	mux := newMux(h)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/debug/machine", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (machine debug always answers 200)", rec.Code)
	}
	var resp map[string]any
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["ok"] != false {
		t.Errorf("ok = %v, want false", resp["ok"])
	}
}

// TestDebugMachine_ReturnsFetchedStatus covers the machine handler's fetch
// path (#1599): when the default machine's /api/system/status is reachable,
// the decoded JSON must come back as { ok:true, baseUrl, data }. Without this
// the only machine test exercised the failure branch, so a regression that
// dropped the fetched body would go unnoticed.
func TestDebugMachine_ReturnsFetchedStatus(t *testing.T) {
	t.Setenv("GLP_DEV_BUILD", "dev")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/system/status" {
			t.Errorf("fetched path = %q, want /api/system/status", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"firmware":"1.2.3","temperature":93}`)
	}))
	defer srv.Close()

	dir := t.TempDir()
	dbPath := filepath.Join(dir, "glp.db")
	sqlDB := openTestDB(t, dbPath)
	registry := machines.NewRegistry(sqlDB)
	if err := registry.EnsureDefaultMachine(); err != nil {
		t.Fatalf("EnsureDefaultMachine: %v", err)
	}
	// A private LAN address passes the machine SSRF guard (real machines live in
	// RFC1918 space) with no DNS lookup; the fetch itself is served by the test
	// server, so nothing is ever dialed.
	host := "192.168.1.50"
	if _, err := registry.UpdateMachine(1, machines.MachineInput{Host: &host}, nil); err != nil {
		t.Fatalf("UpdateMachine: %v", err)
	}

	h := NewHandlers(sqlDB, dbPath, registry)
	var gotURL string
	h.httpGet = func(_ context.Context, url string) (*http.Response, error) {
		gotURL = url
		return srv.Client().Get(srv.URL + "/api/system/status")
	}
	mux := newMux(h)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/debug/machine", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if resp["ok"] != true {
		t.Fatalf("ok = %v, want true (the fetched status must be returned; body=%s)", resp["ok"], rec.Body.String())
	}
	if want := "http://192.168.1.50/api/system/status"; gotURL != want {
		t.Errorf("fetch url = %q, want %q", gotURL, want)
	}
	data, _ := resp["data"].(map[string]any)
	if data["firmware"] != "1.2.3" {
		t.Errorf("returned data = %+v, want the fetched firmware 1.2.3", resp["data"])
	}
}

// #2648: under the Supervisor the API token is no proof of ownership, so the
// raw database is only served and replaced through Ingress. The spoofed case
// sends the Ingress header from a LAN address.
func TestDebugDB_NeedsOwnerRequest(t *testing.T) {
	ingress := auth.SupervisorIngressIP + ":1234"
	for _, tc := range []struct {
		name, supervisorToken, remoteAddr, ingressPath string
		allowed                                        bool
	}{
		{"direct port under the Supervisor", "tok", "192.168.1.20:1234", "", false},
		{"spoofed Ingress header", "tok", "192.168.1.20:1234", auth.HAIngressPrefix + "x", false},
		{"Ingress", "tok", ingress, auth.HAIngressPrefix + "x", true},
		{"standalone", "", "192.168.1.20:1234", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GLP_DEV_BUILD", "dev")
			t.Setenv("SUPERVISOR_TOKEN", tc.supervisorToken)
			dir := t.TempDir()
			dbPath := filepath.Join(dir, "glp.db")
			mux := newMux(NewHandlers(openTestDB(t, dbPath), dbPath, nil))
			do := func(method, path string, body []byte) *httptest.ResponseRecorder {
				req := httptest.NewRequest(method, path, bytes.NewReader(body))
				req.RemoteAddr = tc.remoteAddr
				if tc.ingressPath != "" {
					req.Header.Set("X-Ingress-Path", tc.ingressPath)
				}
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, req)
				return rec
			}

			want := http.StatusForbidden
			if tc.allowed {
				want = http.StatusOK
			}
			export := do(http.MethodGet, "/api/debug/export-db", nil)
			if export.Code != want {
				t.Errorf("export: status = %d, want %d", export.Code, want)
			}
			if leaked := bytes.Contains(export.Body.Bytes(), sqliteMagic); leaked != tc.allowed {
				t.Errorf("export: body holds a database = %v, want %v", leaked, tc.allowed)
			}

			upload, err := os.ReadFile(dbPath)
			if err != nil {
				t.Fatal(err)
			}
			if tc.allowed {
				upload = export.Body.Bytes()
			}
			if rec := do(http.MethodPost, "/api/debug/import-db", upload); rec.Code != want {
				t.Errorf("import: status = %d, want %d; body=%s", rec.Code, want, rec.Body.String())
			}
			backups, _ := filepath.Glob(filepath.Join(dir, "pre-import-backup-*.db"))
			if replaced := len(backups) > 0; replaced != tc.allowed {
				t.Errorf("import: database replaced = %v, want %v", replaced, tc.allowed)
			}
		})
	}
}
