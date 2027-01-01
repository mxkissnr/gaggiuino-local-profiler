package db

import (
	"database/sql"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func openRaw(t *testing.T, path string) *sql.DB {
	t.Helper()
	sqlDB, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { sqlDB.Close() })
	return sqlDB
}

func TestOpen_CreatesDataDirAndIsIdempotent(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "nested", "glp.db")

	sqlDB, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	sqlDB.Close()

	// Re-opening an already-initialized DB must not error and must not
	// duplicate/alter anything (every step is IF NOT EXISTS / column-guarded).
	sqlDB2, err := Open(dbPath)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	defer sqlDB2.Close()

	var count int
	if err := sqlDB2.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='shots'`).Scan(&count); err != nil {
		t.Fatalf("querying shots table: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected exactly one shots table, got %d", count)
	}
}

// TestDedupeAutoSyncedMaintenanceLog collapses repeated machine auto-sync
// rows to the oldest one per machine, task and shot count (#2271) and leaves
// manual rows and distinct auto-sync rows alone.
func TestDedupeAutoSyncedMaintenanceLog(t *testing.T) {
	sqlDB, err := Open(filepath.Join(t.TempDir(), "glp.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { sqlDB.Close() })

	const auto = "Auto-synced from machine"
	rows := []struct {
		id        int64
		task      string
		shotCount int64
		notes     string
		machineID int64
	}{
		{100, "backflush", 287, auto, 1},     // oldest duplicate: kept
		{400, "backflush", 287, auto, 1},     // duplicate: deleted
		{460, "backflush", 287, auto, 1},     // duplicate: deleted
		{500, "backflush", 287, "manual", 1}, // manual at the same count: kept
		{600, "backflush", 287, "manual", 1}, // second manual: kept
		{700, "backflush", 300, auto, 1},     // new shot count: kept
		{800, "descaling", 287, auto, 1},     // other task: kept
		{900, "backflush", 287, auto, 2},     // other machine: kept
	}
	for _, r := range rows {
		if _, err := sqlDB.Exec(
			`INSERT INTO maintenance_log (id, ts, date, task, machine, shot_count, notes, machine_id) VALUES (?, ?, '2026-11-21', ?, 'gaggiuino', ?, ?, ?)`,
			r.id, r.id, r.task, r.shotCount, r.notes, r.machineID); err != nil {
			t.Fatalf("seeding log row %d: %v", r.id, err)
		}
	}

	for run := 1; run <= 2; run++ { // second run must be a no-op
		if err := DedupeAutoSyncedMaintenanceLog(sqlDB); err != nil {
			t.Fatalf("DedupeAutoSyncedMaintenanceLog run %d: %v", run, err)
		}
	}

	got, err := sqlDB.Query(`SELECT id FROM maintenance_log ORDER BY id`)
	if err != nil {
		t.Fatalf("reading log: %v", err)
	}
	defer got.Close()
	var ids []int64
	for got.Next() {
		var id int64
		if err := got.Scan(&id); err != nil {
			t.Fatalf("scanning id: %v", err)
		}
		ids = append(ids, id)
	}
	want := []int64{100, 500, 600, 700, 800, 900}
	if len(ids) != len(want) {
		t.Fatalf("log ids = %v, want %v", ids, want)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("log ids = %v, want %v", ids, want)
		}
	}
}

var uuidV4Pattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestEnsureInstallID_StableAcrossCalls(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "glp.db")
	sqlDB, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer sqlDB.Close()

	id1, err := EnsureInstallID(sqlDB)
	if err != nil {
		t.Fatalf("EnsureInstallID (1st): %v", err)
	}
	if !uuidV4Pattern.MatchString(id1) {
		t.Fatalf("install id %q is not a v4 UUID", id1)
	}

	id2, err := EnsureInstallID(sqlDB)
	if err != nil {
		t.Fatalf("EnsureInstallID (2nd): %v", err)
	}
	if id1 != id2 {
		t.Fatalf("install id changed across calls: %q != %q", id1, id2)
	}
}

// TestEnsureInstallID_TolerantOfMalformedStoredValue pins #901: a
// syntactically valid but wrongly-shaped kv.value for install_id (e.g. "{}"
// or "123" instead of a JSON-encoded string, which is what a hand-edited or
// corrupted DB might contain) must not make Open() fail. The stored value is
// never type-checked, so this pins the "never abort the server on this"
// behavior instead of propagating a json.UnmarshalTypeError up through
// Open().
func TestEnsureInstallID_TolerantOfMalformedStoredValue(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "glp.db")

	sqlDB, err := Open(dbPath)
	if err != nil {
		t.Fatalf("initial Open: %v", err)
	}
	for _, malformed := range []string{`{}`, `123`} {
		if _, err := sqlDB.Exec(
			`INSERT OR REPLACE INTO kv (key, value) VALUES ('install_id', ?)`, malformed,
		); err != nil {
			t.Fatalf("seeding malformed install_id %q: %v", malformed, err)
		}

		id, err := EnsureInstallID(sqlDB)
		if err != nil {
			t.Fatalf("EnsureInstallID with malformed value %q: %v", malformed, err)
		}
		if id != malformed {
			t.Errorf("EnsureInstallID(%q) = %q, want %q", malformed, id, malformed)
		}
	}
	sqlDB.Close()

	// Also confirm a full Open() (which calls EnsureInstallID internally)
	// against a DB file that already has a malformed stored value succeeds,
	// not just a direct EnsureInstallID call against an already-open handle.
	sqlDB2, err := Open(dbPath)
	if err != nil {
		t.Fatalf("re-Open with malformed install_id already on disk: %v", err)
	}
	sqlDB2.Close()
}

// TestMigrateMachineColumns_LegacySchema builds a pre-#317 database by hand
// (a schema without machine_id) and checks MigrateMachineColumns brings it up
// to the current shape: additive machine_id columns on
// shots/orders/maintenance_log, the idx_shots_machine index, maintenance
// rebuilt onto a (machine_id, key) composite primary key with its one existing
// row preserved under machine_id=1, and a pre-migration backup file written
// next to the DB.
func TestMigrateMachineColumns_LegacySchema(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "glp.db")
	sqlDB := openRaw(t, dbPath)

	if _, err := sqlDB.Exec(`
		CREATE TABLE shots (id INTEGER PRIMARY KEY, timestamp INTEGER NOT NULL, duration INTEGER, profile_name TEXT, data TEXT NOT NULL DEFAULT '{}');
		CREATE TABLE orders (id TEXT PRIMARY KEY, data TEXT NOT NULL DEFAULT '{}');
		CREATE TABLE maintenance_log (id INTEGER PRIMARY KEY, ts INTEGER NOT NULL, date TEXT NOT NULL, task TEXT NOT NULL, machine TEXT DEFAULT '', shot_count INTEGER DEFAULT 0, notes TEXT DEFAULT '');
		CREATE TABLE maintenance (key TEXT PRIMARY KEY, data TEXT NOT NULL DEFAULT '{}');
		INSERT INTO maintenance (key, data) VALUES ('descaling', '{"lastDate":123}');
	`); err != nil {
		t.Fatalf("seeding legacy schema: %v", err)
	}
	// A real file must exist on disk for the backup step to trigger — write
	// something after the in-memory exec above by touching the file (Open
	// already created it via sql.Open, but force a flush/checkpoint isn't
	// needed: the backup step only checks os.Stat, and MigrateMachineColumns
	// itself is what we're testing here, driven directly, not through Open).
	if _, err := os.Stat(dbPath); err != nil {
		t.Fatalf("expected db file to exist before migration: %v", err)
	}

	if err := MigrateMachineColumns(sqlDB, dbPath); err != nil {
		t.Fatalf("MigrateMachineColumns: %v", err)
	}

	for _, table := range []string{"shots", "orders", "maintenance_log", "maintenance"} {
		ok, err := hasColumn(sqlDB, table, "machine_id")
		if err != nil {
			t.Fatalf("hasColumn(%s): %v", table, err)
		}
		if !ok {
			t.Errorf("expected %s.machine_id to exist after migration", table)
		}
	}

	var idxCount int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name='idx_shots_machine'`).Scan(&idxCount); err != nil {
		t.Fatalf("checking idx_shots_machine: %v", err)
	}
	if idxCount != 1 {
		t.Errorf("expected idx_shots_machine to be created, got count %d", idxCount)
	}

	var data string
	var machineID int
	if err := sqlDB.QueryRow(`SELECT machine_id, data FROM maintenance WHERE key = 'descaling'`).Scan(&machineID, &data); err != nil {
		t.Fatalf("querying migrated maintenance row: %v", err)
	}
	if machineID != 1 {
		t.Errorf("expected preserved maintenance row to get machine_id=1, got %d", machineID)
	}
	if data != `{"lastDate":123}` {
		t.Errorf("expected maintenance row data preserved, got %q", data)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("reading temp dir: %v", err)
	}
	foundBackup := false
	for _, e := range entries {
		if regexp.MustCompile(`^pre-v2-migration-\d+\.db$`).MatchString(e.Name()) {
			foundBackup = true
		}
	}
	if !foundBackup {
		t.Errorf("expected a pre-v2-migration-*.db backup file in %s, found: %v", dir, entries)
	}

	// Re-running must be a no-op (idempotent) — no second backup, no error.
	if err := MigrateMachineColumns(sqlDB, dbPath); err != nil {
		t.Fatalf("second MigrateMachineColumns: %v", err)
	}
	entriesAfter, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("reading temp dir after second run: %v", err)
	}
	if len(entriesAfter) != len(entries) {
		t.Errorf("expected no new backup on idempotent re-run: before=%v after=%v", entries, entriesAfter)
	}
}

func TestMigrateMachineTheme_AddsColumn(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "glp.db")
	sqlDB := openRaw(t, dbPath)

	if _, err := sqlDB.Exec(`
		CREATE TABLE machines (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, type TEXT NOT NULL, host TEXT NOT NULL, switch_entity TEXT, is_default INTEGER NOT NULL DEFAULT 0, enabled INTEGER NOT NULL DEFAULT 1, created_at INTEGER NOT NULL);
	`); err != nil {
		t.Fatalf("seeding legacy machines table: %v", err)
	}

	if err := MigrateMachineTheme(sqlDB); err != nil {
		t.Fatalf("MigrateMachineTheme: %v", err)
	}
	ok, err := hasColumn(sqlDB, "machines", "theme")
	if err != nil {
		t.Fatalf("hasColumn: %v", err)
	}
	if !ok {
		t.Fatal("expected machines.theme to exist after migration")
	}

	// Idempotent re-run.
	if err := MigrateMachineTheme(sqlDB); err != nil {
		t.Fatalf("second MigrateMachineTheme: %v", err)
	}
}

func TestFixSchema_RecreatesIntegerOrdersTable(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "glp.db")
	sqlDB := openRaw(t, dbPath)

	if _, err := sqlDB.Exec(`CREATE TABLE orders (id INTEGER PRIMARY KEY, data TEXT NOT NULL DEFAULT '{}')`); err != nil {
		t.Fatalf("seeding legacy INTEGER-pk orders table: %v", err)
	}

	if err := FixSchema(sqlDB); err != nil {
		t.Fatalf("FixSchema: %v", err)
	}

	var colType string
	if err := sqlDB.QueryRow(`SELECT type FROM pragma_table_info('orders') WHERE name = 'id'`).Scan(&colType); err != nil {
		t.Fatalf("inspecting orders.id: %v", err)
	}
	if colType != "TEXT" {
		t.Fatalf("expected orders.id to become TEXT, got %s", colType)
	}

	// A TEXT-pk orders table must be left untouched.
	if err := FixSchema(sqlDB); err != nil {
		t.Fatalf("second FixSchema: %v", err)
	}
	if _, err := sqlDB.Exec(`INSERT INTO orders (id, data) VALUES ('abc', '{}')`); err != nil {
		t.Fatalf("inserting into fixed orders table: %v", err)
	}
	if err := FixSchema(sqlDB); err != nil {
		t.Fatalf("third FixSchema (with data present): %v", err)
	}
	var n int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM orders`).Scan(&n); err != nil {
		t.Fatalf("counting orders: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected FixSchema to leave a TEXT-pk orders table's data alone, got %d rows", n)
	}
}

// TestBackfillShotProfileNames fills profile_name from data.profile.name for
// Gaggiuino history shots stored without one (#1989), and leaves every other
// row alone.
func TestBackfillShotProfileNames(t *testing.T) {
	sqlDB, err := Open(filepath.Join(t.TempDir(), "glp.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { sqlDB.Close() })

	rows := []struct {
		id          int64
		profileName any
		data        string
	}{
		{1, nil, `{"profile":{"name":"IUIUIU Classic"}}`}, // synced, no column value
		{2, "", `{"profile":{"name":"Londinium"}}`},       // empty column value
		{3, "Live name", `{"profile":{"name":"Other"}}`},  // already set: untouched
		{4, nil, `{"datapoints":{}}`},                     // no profile: stays NULL
		{5, nil, `{"profile":{"name":""}}`},               // empty name: stays NULL
		{6, nil, `{"profile":{"name":42}}`},               // not text: stays NULL
	}
	for _, r := range rows {
		if _, err := sqlDB.Exec(`INSERT INTO shots (id, timestamp, profile_name, data) VALUES (?, ?, ?, ?)`,
			r.id, r.id*1000, r.profileName, r.data); err != nil {
			t.Fatalf("seeding shot %d: %v", r.id, err)
		}
	}

	for run := 1; run <= 2; run++ { // second run must be a no-op
		if err := BackfillShotProfileNames(sqlDB); err != nil {
			t.Fatalf("BackfillShotProfileNames run %d: %v", run, err)
		}
	}

	want := map[int64]sql.NullString{
		1: {String: "IUIUIU Classic", Valid: true},
		2: {String: "Londinium", Valid: true},
		3: {String: "Live name", Valid: true},
		4: {},
		5: {},
		6: {},
	}
	for id, w := range want {
		var got sql.NullString
		if err := sqlDB.QueryRow(`SELECT profile_name FROM shots WHERE id = ?`, id).Scan(&got); err != nil {
			t.Fatalf("reading shot %d: %v", id, err)
		}
		if got != w {
			t.Errorf("shot %d profile_name = %+v, want %+v", id, got, w)
		}
	}
}

// TestMigrateShotNativeIDs pins #2315's backfill: every existing shot gets
// the native id the old derivation gave it and sits in epoch 0; a second
// run changes nothing.
func TestMigrateShotNativeIDs(t *testing.T) {
	sqlDB := openRaw(t, filepath.Join(t.TempDir(), "glp.db"))
	if err := InitSchema(sqlDB); err != nil {
		t.Fatalf("InitSchema: %v", err)
	}
	for _, r := range []struct{ id, machineID int64 }{{5, 1}, {20_000_007, 2}, {900_000_001, 1}} {
		if _, err := sqlDB.Exec(`INSERT INTO shots (id, timestamp, data, machine_id) VALUES (?, ?, '{}', ?)`, r.id, r.id, r.machineID); err != nil {
			t.Fatalf("seeding shot %d: %v", r.id, err)
		}
	}
	for run := 1; run <= 2; run++ {
		if err := MigrateShotNativeIDs(sqlDB); err != nil {
			t.Fatalf("MigrateShotNativeIDs run %d: %v", run, err)
		}
	}
	for id, want := range map[int64]int64{5: 5, 20_000_007: 7, 900_000_001: 900_000_001} {
		var native sql.NullInt64
		var epoch int64
		if err := sqlDB.QueryRow(`SELECT native_id, epoch FROM shots WHERE id = ?`, id).Scan(&native, &epoch); err != nil {
			t.Fatalf("reading shot %d: %v", id, err)
		}
		if !native.Valid || native.Int64 != want || epoch != 0 {
			t.Errorf("shot %d native_id/epoch = %+v/%d, want %d/0", id, native, epoch, want)
		}
	}
	var n int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM shot_epochs`).Scan(&n); err != nil {
		t.Fatalf("counting shot_epochs: %v", err)
	}
	if n != 0 {
		t.Errorf("shot_epochs has %d rows, want 0 (epoch 0 has no row)", n)
	}
}

func TestRepairMillisecondDurations(t *testing.T) {
	sqlDB := openRaw(t, filepath.Join(t.TempDir(), "glp.db"))
	if err := InitSchema(sqlDB); err != nil {
		t.Fatalf("InitSchema: %v", err)
	}
	const curve = `{"machineType":"gaggimate","datapoints":{"timeInShot":[0,270,273]}}`
	for _, r := range []struct {
		id, duration int64
		data         string
	}{
		{1, 28169, curve},
		{2, 282, curve},
		{3, 28169, `{"datapoints":{"timeInShot":[0,270,273]}}`},
		{4, 4000, `{"machineType":"gaggimate","datapoints":{"timeInShot":[0,3990]}}`},
		{5, 28169, `{"machineType":"gaggimate"}`},
	} {
		if _, err := sqlDB.Exec(`INSERT INTO shots (id, timestamp, duration, data, machine_id) VALUES (?, 1, ?, ?, 2)`, r.id, r.duration, r.data); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := RepairMillisecondDurations(sqlDB); err != nil {
			t.Fatal(err)
		}
	}
	for id, want := range map[int64]int64{1: 282, 2: 282, 3: 28169, 4: 4000, 5: 28169} {
		var got int64
		if err := sqlDB.QueryRow(`SELECT duration FROM shots WHERE id = ?`, id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("shot %d duration = %d, want %d", id, got, want)
		}
	}
}

// #2602: a database from before type 'other' keeps its machines and the id
// counter, so a deleted machine's id is never given out again.
func TestMigrateMachineTypeOther(t *testing.T) {
	path := filepath.Join(t.TempDir(), "glp.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(strings.Replace(schemaSQL, "'gaggimate','other'", "'gaggimate'", 1) + `
		INSERT INTO machines (id, name, type, host, theme, is_default, created_at) VALUES (1, 'A', 'gaggiuino', 'h', '{"preset":"x"}', 1, 5), (9, 'B', 'gaggimate', 'i', NULL, 0, 6);
		DELETE FROM machines WHERE id = 9`); err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO machines (name, type, host, created_at) VALUES ('C', 'other', '', 7)`); err == nil {
		t.Fatal("the old table already takes type other; the test proves nothing")
	}
	raw.Close()
	for range 2 { // the second start finds nothing to do
		sqlDB, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		var name, theme string
		if err := sqlDB.QueryRow(`SELECT name, theme FROM machines WHERE id = 1 AND is_default = 1 AND created_at = 5`).Scan(&name, &theme); err != nil || name != "A" || theme != `{"preset":"x"}` {
			t.Errorf("machine 1 = %q %q, %v", name, theme, err)
		}
		sqlDB.Close()
	}
	sqlDB, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	res, err := sqlDB.Exec(`INSERT INTO machines (name, type, host, created_at) VALUES ('C', 'other', '', 7)`)
	if err != nil {
		t.Fatal(err)
	}
	if id, _ := res.LastInsertId(); id != 10 {
		t.Errorf("new machine id = %d, want 10", id)
	}
	if _, err := sqlDB.Exec(`INSERT INTO machines (name, type, host, created_at) VALUES ('D', 'nonsense', '', 7)`); err == nil {
		t.Error("the CHECK on type is gone")
	}
}
