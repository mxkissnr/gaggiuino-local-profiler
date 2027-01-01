package db

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/datadir"

	_ "modernc.org/sqlite"
)

// DefaultPath is the default on-disk location of the database, under
// datadir.Root (the real data directory in production, a per-test directory
// under `go test`). A var, not a const, so it is resolved through the data-dir
// seam. Callers needing an isolated database (tests, primarily) pass their own
// path to Open instead.
var DefaultPath = datadir.Path("glp.db")

// Open opens (creating if necessary) the SQLite database at path, brings it
// to the current schema, and runs the additive migrations needed on every
// start — everything except the legacy flat-JSON-to-SQLite migration, which
// is deliberately not implemented: it only ever mattered for installs
// upgrading from a pre-SQLite version, and every install this binary can
// possibly run against is already on SQLite.
//
// modernc.org/sqlite is a database/sql driver, so database/sql pools
// multiple connections. The pragmas this database needs on every connection
// (journal_mode, foreign_keys, busy_timeout, synchronous) are therefore set
// through the connection URL — modernc.org/sqlite applies each `_pragma=`
// query parameter to every physical connection it opens, so a pooled
// connection can never end up with a stale pragma state.
//
// With WAL + per-connection busy_timeout that lets the pool run several
// concurrent readers: SQLite/WAL allows readers to proceed while another
// connection reads or writes, so a slow full-table scan on one connection
// (the periodic sync loop, achievements, a big list response) no longer
// head-of-line-blocks every other HTTP request behind the one shared
// handle (#956). Writes are still serialised by SQLite itself; a writer
// that meets a brief WAL lock retries internally for up to busy_timeout
// rather than erroring with SQLITE_BUSY.
//
// Schema creation and the additive migrations below run before the pool is
// opened up — on a single connection (SetMaxOpenConns(1)) — so a
// multi-statement ALTER never races a concurrent reader.
func Open(path string) (*sql.DB, error) {
	if dir := filepath.Dir(path); dir != "." && dir != "/" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("db: creating data dir %s: %w", dir, err)
		}
	}

	// journal_mode = WAL + foreign_keys = ON, plus busy_timeout/synchronous
	// (NORMAL) WAL tuning (#956). Applied per connection by the driver, so
	// every pooled connection is identical.
	dsn := "file:" + path +
		"?_pragma=busy_timeout(5000)" +
		"&_pragma=journal_mode(WAL)" +
		"&_pragma=foreign_keys(ON)" +
		"&_pragma=synchronous(NORMAL)"

	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("db: opening %s: %w", path, err)
	}

	// Schema + migrations on a single connection before widening the pool
	// (see doc comment).
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)

	if err := InitSchema(sqlDB); err != nil {
		sqlDB.Close()
		return nil, err
	}
	if err := FixSchema(sqlDB); err != nil {
		sqlDB.Close()
		return nil, err
	}
	// The flat-JSON-to-SQLite migration is intentionally not implemented —
	// see doc comment above.
	if err := MigrateMachineColumns(sqlDB, path); err != nil {
		sqlDB.Close()
		return nil, err
	}
	if err := MigrateMachineTheme(sqlDB); err != nil {
		sqlDB.Close()
		return nil, err
	}
	if err := MigrateMachineWaterSensor(sqlDB); err != nil {
		sqlDB.Close()
		return nil, err
	}
	if err := MigrateMachineTypeOther(sqlDB); err != nil {
		sqlDB.Close()
		return nil, err
	}
	if err := BackfillShotProfileNames(sqlDB); err != nil {
		sqlDB.Close()
		return nil, err
	}
	if err := DedupeAutoSyncedMaintenanceLog(sqlDB); err != nil {
		sqlDB.Close()
		return nil, err
	}
	if err := MigrateShotNativeIDs(sqlDB); err != nil {
		sqlDB.Close()
		return nil, err
	}
	if err := RepairMillisecondDurations(sqlDB); err != nil {
		sqlDB.Close()
		return nil, err
	}
	if _, err := EnsureInstallID(sqlDB); err != nil {
		sqlDB.Close()
		return nil, err
	}

	// Migrations done — open the pool for concurrent reads.
	poolSize := runtime.NumCPU()
	if poolSize < 4 {
		poolSize = 4
	}
	// One more than poolSize: WatchChanges keeps one connection for its
	// data_version question, so the rest of the app still has poolSize.
	sqlDB.SetMaxOpenConns(poolSize + 1)
	sqlDB.SetMaxIdleConns(4)
	sqlDB.SetConnMaxIdleTime(5 * time.Minute)

	return sqlDB, nil
}

// schemaSQL defines the app's base tables, columns and indexes. Those
// definitions are pinned against the frozen schema fixture by
// db_schema_test.go (see its header and internal/db/doc.go).
const schemaSQL = `
	CREATE TABLE IF NOT EXISTS shots (
		id          INTEGER PRIMARY KEY,
		timestamp   INTEGER NOT NULL,
		duration    INTEGER,
		profile_name TEXT,
		data        TEXT NOT NULL DEFAULT '{}',
		machine_id  INTEGER NOT NULL DEFAULT 1
	);
	CREATE INDEX IF NOT EXISTS idx_shots_timestamp ON shots(timestamp);

	-- Multi-machine registry (#317). shots.id stays a single global integer:
	-- the default machine (id 1) keeps its native machine shot ids unchanged
	-- (backward compat -- existing URLs/images/annotations keep working
	-- untouched), additional machines get a synthetic id
	-- (machineId * MACHINE_ID_OFFSET + nativeId) so no PRIMARY KEY rebuild
	-- is needed anywhere.
	-- theme (#594): nullable JSON string, one of
	--   {"preset":"<key>"}        -- one of the 8 approved preset keys
	--   {"a":"#rrggbb","b":"#rrggbb"} -- custom colour; b === a for a flat
	--                                colour, b !== a for a two-stop gradient
	-- NULL = no theme set, current default appearance. This is the
	-- cross-repo contract the Lovelace cards consume in a later round --
	-- see DOCS.md "Machine themes".
	CREATE TABLE IF NOT EXISTS machines (
		id            INTEGER PRIMARY KEY AUTOINCREMENT,
		name          TEXT NOT NULL,
		type          TEXT NOT NULL CHECK(type IN ('gaggiuino','gaggimate','other')),
		host          TEXT NOT NULL,
		switch_entity TEXT,
		theme         TEXT,
		is_default    INTEGER NOT NULL DEFAULT 0,
		enabled       INTEGER NOT NULL DEFAULT 1,
		created_at    INTEGER NOT NULL
	);

	CREATE TABLE IF NOT EXISTS annotations (
		shot_id     INTEGER PRIMARY KEY REFERENCES shots(id) ON DELETE CASCADE,
		data        TEXT NOT NULL DEFAULT '{}'
	);

	CREATE TABLE IF NOT EXISTS trash (
		shot_id     INTEGER PRIMARY KEY,
		deleted_at  INTEGER NOT NULL
	);

	CREATE TABLE IF NOT EXISTS blocklist (
		id          INTEGER PRIMARY KEY AUTOINCREMENT,
		value       TEXT NOT NULL UNIQUE
	);

	CREATE TABLE IF NOT EXISTS library (
		key         TEXT PRIMARY KEY,
		data        TEXT NOT NULL DEFAULT '{}'
	);

	CREATE TABLE IF NOT EXISTS maintenance (
		machine_id  INTEGER NOT NULL DEFAULT 1,
		key         TEXT NOT NULL,
		data        TEXT NOT NULL DEFAULT '{}',
		PRIMARY KEY (machine_id, key)
	);

	CREATE TABLE IF NOT EXISTS maintenance_log (
		id          INTEGER PRIMARY KEY,
		ts          INTEGER NOT NULL,
		date        TEXT NOT NULL,
		task        TEXT NOT NULL,
		machine     TEXT DEFAULT '',
		shot_count  INTEGER DEFAULT 0,
		notes       TEXT DEFAULT '',
		machine_id  INTEGER NOT NULL DEFAULT 1
	);
	CREATE INDEX IF NOT EXISTS idx_maint_log_ts ON maintenance_log(ts DESC);

	CREATE TABLE IF NOT EXISTS orders (
		id          TEXT PRIMARY KEY,
		data        TEXT NOT NULL DEFAULT '{}',
		machine_id  INTEGER NOT NULL DEFAULT 1
	);

	CREATE TABLE IF NOT EXISTS kv (
		key         TEXT PRIMARY KEY,
		value       TEXT NOT NULL DEFAULT '{}'
	);

	-- #812: achievements stamp card. One row per badge id, written once on
	-- unlock and never updated again except progress (e.g. "7 of 10") while
	-- still locked.
	-- No machine_id column, deliberately: the collection is per-install,
	-- shared across every machine registered in this app -- see the
	-- registry file's header comment for why that's the right scope.
	-- unlocked_at is Unix SECONDS (NULL while locked), matching
	-- shots.timestamp's convention elsewhere in this file.
	CREATE TABLE IF NOT EXISTS achievements (
		id          TEXT PRIMARY KEY,
		unlocked_at INTEGER,
		progress    INTEGER
	);
`

// InitSchema creates every table/index used by the app if it doesn't already
// exist and turns on foreign-key enforcement. Extracted so tests can stand up
// an isolated database with the same schema instead of duplicating this SQL.
//
// Open() also sets foreign_keys via the connection DSN (per pooled
// connection); the Exec here is kept so callers that open a raw *sql.DB
// without that DSN (a custom driver in tests, an in-memory probe) still get
// enforcement. It runs while Open() holds a single connection, so it is not
// the "pragma on one random pooled connection" anti-pattern.
func InitSchema(sqlDB *sql.DB) error {
	if _, err := sqlDB.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		return fmt.Errorf("db: enabling foreign_keys: %w", err)
	}
	if _, err := sqlDB.Exec(schemaSQL); err != nil {
		return fmt.Errorf("db: creating schema: %w", err)
	}
	return nil
}

// FixSchema fixes early installs that created `orders` with an INTEGER
// PRIMARY KEY id before order ids were known to be strings. Safe to drop and
// recreate because the JSON migration only ever set kv.migrated after
// succeeding, so a still-INTEGER orders table is always empty when this runs.
func FixSchema(sqlDB *sql.DB) error {
	var colType string
	err := sqlDB.QueryRow(
		`SELECT type FROM pragma_table_info('orders') WHERE name = 'id'`,
	).Scan(&colType)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return fmt.Errorf("db: inspecting orders.id: %w", err)
	}
	if colType != "INTEGER" {
		return nil
	}
	if _, err := sqlDB.Exec(`DROP TABLE IF EXISTS orders`); err != nil {
		return fmt.Errorf("db: dropping legacy orders table: %w", err)
	}
	if _, err := sqlDB.Exec(
		`CREATE TABLE orders (id TEXT PRIMARY KEY, data TEXT NOT NULL DEFAULT '{}')`,
	); err != nil {
		return fmt.Errorf("db: recreating orders table: %w", err)
	}
	return nil
}

// migrationTables is the closed set of table names this file's migration
// helpers are ever allowed to interpolate into a query string. SQLite's
// pragma_table_info() table-valued function and ALTER TABLE both refuse a
// bound parameter for the table name, so those two spots build SQL with
// fmt.Sprintf — every call site passes a compile-time literal, and
// assertKnownTable() turns "someone later passes a request-derived name
// here" from a silent injection into an immediate panic at startup.
var migrationTables = map[string]struct{}{
	"shots":           {},
	"orders":          {},
	"maintenance":     {},
	"maintenance_log": {},
	"machines":        {},
}

func assertKnownTable(table string) {
	if _, ok := migrationTables[table]; !ok {
		panic(fmt.Sprintf("db: migration helper called with unknown table name %q", table))
	}
}

// hasColumn reports whether table has the named column. table is always an
// internal literal from migrationTables (asserted below, never user input),
// so building the pragma_table_info() query directly (that table-valued
// function can't take a bound parameter for its own name) is safe; col is
// still bound.
func hasColumn(sqlDB *sql.DB, table, col string) (bool, error) {
	assertKnownTable(table)
	var one int
	err := sqlDB.QueryRow(
		fmt.Sprintf(`SELECT 1 FROM pragma_table_info('%s') WHERE name = ?`, table),
		col,
	).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("db: checking column %s.%s: %w", table, col, err)
	}
	return true, nil
}

// MigrateMachineColumns adds the machine_id scoping column (#317) to
// shots/orders/maintenance_log, and rebuilds maintenance onto a composite
// (machine_id, key) primary key — without ever rebuilding
// shots'/orders'/maintenance_log's PRIMARY KEY. dbPath is the on-disk file
// backing sqlDB; it is only used to snapshot the file before a migration that
// touches real shot/order history actually runs (never on a fresh install
// with no file yet, never again once machine_id already exists everywhere) —
// passed explicitly so tests can point it at a throwaway file instead of the
// real DefaultPath.
func MigrateMachineColumns(sqlDB *sql.DB, dbPath string) error {
	needsMigration := false
	for _, t := range []string{"shots", "orders", "maintenance_log"} {
		ok, err := hasColumn(sqlDB, t, "machine_id")
		if err != nil {
			return err
		}
		if !ok {
			needsMigration = true
		}
	}
	if !needsMigration {
		ok, err := hasColumn(sqlDB, "maintenance", "machine_id")
		if err != nil {
			return err
		}
		needsMigration = !ok
	}

	if needsMigration {
		if _, err := os.Stat(dbPath); err == nil {
			backupPath := filepath.Join(filepath.Dir(dbPath),
				fmt.Sprintf("pre-v2-migration-%d.db", time.Now().UnixMilli()))
			// VACUUM INTO takes a consistent copy through the open connection:
			// it includes committed WAL content a plain file copy would miss,
			// and it streams instead of loading the whole database into memory.
			if _, err := sqlDB.Exec(`VACUUM INTO ?`, backupPath); err != nil {
				return fmt.Errorf("db: writing pre-migration backup: %w", err)
			}
		}
	}

	// Decide which tables still need the column before opening the transaction:
	// Open holds this handle to a single connection, so a hasColumn query issued
	// while the transaction is open would deadlock on that same connection.
	var missing []string
	for _, table := range []string{"shots", "orders", "maintenance_log"} {
		ok, err := hasColumn(sqlDB, table, "machine_id")
		if err != nil {
			return err
		}
		if !ok {
			missing = append(missing, table)
		}
	}

	// The ADD COLUMN statements run in one transaction so a failure part-way
	// cannot leave some tables migrated and some not.
	tx, err := sqlDB.Begin()
	if err != nil {
		return fmt.Errorf("db: starting machine-columns migration tx: %w", err)
	}
	for _, table := range missing {
		// table is already asserted by the hasColumn call above.
		stmt := fmt.Sprintf(`ALTER TABLE %s ADD COLUMN machine_id INTEGER NOT NULL DEFAULT 1`, table)
		if _, err := tx.Exec(stmt); err != nil {
			tx.Rollback()
			return fmt.Errorf("db: adding machine_id to %s: %w", table, err)
		}
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_shots_machine ON shots(machine_id)`); err != nil {
		tx.Rollback()
		return fmt.Errorf("db: creating idx_shots_machine: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("db: committing machine-columns migration: %w", err)
	}

	// shot_score_cache (#957): a Go-only read-through cache for the shot
	// score, so GET /api/shots's keyset-paginated list — and the frontend's
	// background walk of every page to build S.allShots — don't re-parse each
	// shot's datapoints blob to re-score it on every request. Deliberately
	// NOT in schemaSQL: that constant is pinned by db_schema_test.go, and the
	// frozen schema has no equivalent table. An additive CREATE TABLE IF NOT
	// EXISTS Exec here (same pattern as idx_shots_machine just above) keeps
	// the pinned schema intact while still giving every Go install the table.
	// fingerprint is a cheap SQL-recomputable digest of the inputs to
	// CalcShotScoreDetail (length(data) || timestamp || length(annotation));
	// a mismatch on read means the row is stale and gets recomputed +
	// rewritten. See internal/shots/repository.go's FindPageExcludingTrash.
	if _, err := sqlDB.Exec(`CREATE TABLE IF NOT EXISTS shot_score_cache (
		shot_id          INTEGER PRIMARY KEY,
		score            INTEGER,
		used_bean_target INTEGER NOT NULL DEFAULT 0,
		fingerprint      TEXT NOT NULL,
		computed_at      INTEGER NOT NULL
	)`); err != nil {
		return fmt.Errorf("db: creating shot_score_cache: %w", err)
	}

	// idx_shots_ts_id (#957): the keyset order GET /api/shots pages by
	// (timestamp DESC, id DESC). idx_shots_timestamp covers only the
	// timestamp column, so the id-tiebreak sort and the "one page from the
	// tail" scan aren't fully index-served; this composite makes each page a
	// bounded covered range scan regardless of history size. Go-only,
	// additive, same rationale as shot_score_cache above.
	if _, err := sqlDB.Exec(`CREATE INDEX IF NOT EXISTS idx_shots_ts_id ON shots(timestamp DESC, id DESC)`); err != nil {
		return fmt.Errorf("db: creating idx_shots_ts_id: %w", err)
	}

	// machine_profiles: local-first offline cache/outbox for machine
	// profiles (Go-only, absent from the frozen schema — same "additive Exec,
	// not in schemaSQL" reasoning as shot_score_cache above). Profiles used to
	// live exclusively on the physical machine with zero local persistence, so
	// editing one while the machine was unreachable hard-failed outright
	// (2026-09-09 bug report). Every write now lands here first (can never
	// fail due to the machine being offline) and gets pushed to the machine
	// opportunistically; sync_status tracks whether that push has happened
	// yet. remote_id is NULL for a profile created while offline (the
	// machine hasn't assigned a real id yet) — see
	// internal/machines/profiles_repo.go's local: id-prefix scheme for how
	// the HTTP layer addresses such a row before it has one.
	if _, err := sqlDB.Exec(`CREATE TABLE IF NOT EXISTS machine_profiles (
		local_id        INTEGER PRIMARY KEY,
		machine_id      INTEGER NOT NULL,
		remote_id       TEXT,
		name            TEXT NOT NULL DEFAULT '',
		data            TEXT NOT NULL DEFAULT '{}',
		utility         INTEGER NOT NULL DEFAULT 0,
		sync_status     TEXT NOT NULL DEFAULT 'synced',
		last_sync_error TEXT,
		created_at      INTEGER NOT NULL,
		updated_at      INTEGER NOT NULL
	)`); err != nil {
		return fmt.Errorf("db: creating machine_profiles: %w", err)
	}
	if _, err := sqlDB.Exec(`CREATE INDEX IF NOT EXISTS idx_machine_profiles_machine ON machine_profiles(machine_id)`); err != nil {
		return fmt.Errorf("db: creating idx_machine_profiles_machine: %w", err)
	}
	if _, err := sqlDB.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_machine_profiles_remote ON machine_profiles(machine_id, remote_id) WHERE remote_id IS NOT NULL`); err != nil {
		return fmt.Errorf("db: creating idx_machine_profiles_remote: %w", err)
	}

	// machine_firmware (#2700): the firmware each machine reported the last
	// time it was read, shown while the machine is off.
	if _, err := sqlDB.Exec(`CREATE TABLE IF NOT EXISTS machine_firmware (
		machine_id         INTEGER PRIMARY KEY,
		type               TEXT NOT NULL,
		host               TEXT NOT NULL,
		installed          TEXT NOT NULL,
		installed_frontend TEXT,
		read_at            INTEGER NOT NULL
	)`); err != nil {
		return fmt.Errorf("db: creating machine_firmware: %w", err)
	}

	// machine_backups (#1878): the versioned list of machine settings backups,
	// Go-only and additive like machine_profiles above. created_at is unix
	// seconds; data is the canonical JSON document with the machine's secrets
	// already removed — never write a secret here. Deliberately no foreign key
	// to machines: RestoreMachines deletes and re-inserts every machine row, and
	// a cascade would wipe all machine backups on each GLP restore.
	if _, err := sqlDB.Exec(`CREATE TABLE IF NOT EXISTS machine_backups (
		id                INTEGER PRIMARY KEY,
		machine_id        INTEGER NOT NULL,
		created_at        INTEGER NOT NULL,
		kind              TEXT NOT NULL CHECK (kind IN ('manual','scheduled','pre_update','uploaded')),
		firmware_core     TEXT NOT NULL DEFAULT '',
		firmware_frontend TEXT NOT NULL DEFAULT '',
		profile_count     INTEGER NOT NULL DEFAULT 0,
		size_bytes        INTEGER NOT NULL DEFAULT 0,
		content_hash      TEXT NOT NULL,
		note              TEXT NOT NULL DEFAULT '',
		data              TEXT NOT NULL
	)`); err != nil {
		return fmt.Errorf("db: creating machine_backups: %w", err)
	}
	if _, err := sqlDB.Exec(`CREATE INDEX IF NOT EXISTS idx_machine_backups_machine ON machine_backups(machine_id, created_at)`); err != nil {
		return fmt.Errorf("db: creating idx_machine_backups_machine: %w", err)
	}

	// energy_days (#2511): energy a machine's own meter counted per local day,
	// fed by the live poll. price_kwh is the machine's own price that day,
	// NULL without one. Go-only and additive like machine_backups above.
	if _, err := sqlDB.Exec(`CREATE TABLE IF NOT EXISTS energy_days (
		machine_id INTEGER NOT NULL,
		day        TEXT NOT NULL,
		wh         REAL NOT NULL,
		price_kwh  REAL,
		PRIMARY KEY (machine_id, day)
	)`); err != nil {
		return fmt.Errorf("db: creating energy_days: %w", err)
	}

	// Open interface (#2602), Go-only and additive like the tables above.
	// ingest_tokens holds the SHA-256 of a machine's write-only token.
	// machine_created_at ties it to that very machine: a restored backup may
	// give the id to another one. ingest_shots maps the firmware's own shot id
	// to GLP's; a row outlives its shot, so a deleted shot sent again does not
	// come back.
	if _, err := sqlDB.Exec(`CREATE TABLE IF NOT EXISTS ingest_tokens (
		machine_id         INTEGER PRIMARY KEY,
		machine_created_at INTEGER NOT NULL,
		token_hash         TEXT NOT NULL UNIQUE,
		created_at         INTEGER NOT NULL
	);
	CREATE TABLE IF NOT EXISTS ingest_shots (
		machine_id   INTEGER NOT NULL,
		external_id  TEXT NOT NULL,
		content_hash TEXT NOT NULL,
		shot_id      INTEGER NOT NULL,
		PRIMARY KEY (machine_id, external_id)
	)`); err != nil {
		return fmt.Errorf("db: creating ingest tables: %w", err)
	}

	ok, err := hasColumn(sqlDB, "maintenance", "machine_id")
	if err != nil {
		return err
	}
	if !ok {
		tx, err := sqlDB.Begin()
		if err != nil {
			return fmt.Errorf("db: starting maintenance migration tx: %w", err)
		}
		_, err = tx.Exec(`
			CREATE TABLE maintenance_new (
				machine_id  INTEGER NOT NULL DEFAULT 1,
				key         TEXT NOT NULL,
				data        TEXT NOT NULL DEFAULT '{}',
				PRIMARY KEY (machine_id, key)
			);
			INSERT INTO maintenance_new (machine_id, key, data)
				SELECT 1, key, data FROM maintenance;
			DROP TABLE maintenance;
			ALTER TABLE maintenance_new RENAME TO maintenance;
		`)
		if err != nil {
			tx.Rollback()
			return fmt.Errorf("db: migrating maintenance table: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("db: committing maintenance migration: %w", err)
		}
	}

	return nil
}

// MigrateMachineTheme adds the machines.theme column (#594) for installs that
// created the machines table before this column existed. NULL theme means "no
// theme set" — nothing changes visually for existing machines.
func MigrateMachineTheme(sqlDB *sql.DB) error {
	ok, err := hasColumn(sqlDB, "machines", "theme")
	if err != nil {
		return err
	}
	if ok {
		return nil
	}
	if _, err := sqlDB.Exec(`ALTER TABLE machines ADD COLUMN theme TEXT`); err != nil {
		return fmt.Errorf("db: adding theme column to machines: %w", err)
	}
	return nil
}

// MigrateMachineWaterSensor adds the machines.has_water_sensor column for
// installs that created the machines table before this column existed.
// Default 0 (false) means "no sensor" — existing GaggiMate machines will show
// no water level until the user enables the flag in Settings.
func MigrateMachineWaterSensor(sqlDB *sql.DB) error {
	ok, err := hasColumn(sqlDB, "machines", "has_water_sensor")
	if err != nil {
		return err
	}
	if ok {
		return nil
	}
	if _, err := sqlDB.Exec(`ALTER TABLE machines ADD COLUMN has_water_sensor INTEGER NOT NULL DEFAULT 0`); err != nil {
		return fmt.Errorf("db: adding has_water_sensor column to machines: %w", err)
	}
	return nil
}

// MigrateMachineTypeOther lets machines.type hold 'other' (#2602). SQLite
// cannot change a CHECK constraint, so the table is rebuilt once from its own
// stored definition, which keeps every column and its order. The
// AUTOINCREMENT counter moves along: a deleted machine's id must never be
// given out again, because shot ids derive from it.
func MigrateMachineTypeOther(sqlDB *sql.DB) error {
	const oldTypes, newTypes = `('gaggiuino','gaggimate')`, `('gaggiuino','gaggimate','other')`
	var def string
	if err := sqlDB.QueryRow(`SELECT sql FROM sqlite_master WHERE type = 'table' AND name = 'machines'`).Scan(&def); err != nil {
		return fmt.Errorf("db: reading machines definition: %w", err)
	}
	open := strings.Index(def, "(")
	if open < 0 || !strings.Contains(def, oldTypes) {
		return nil
	}
	tx, err := sqlDB.Begin()
	if err != nil {
		return fmt.Errorf("db: starting machine type migration: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op once committed
	for _, stmt := range []string{
		`CREATE TABLE machines_new ` + strings.Replace(def[open:], oldTypes, newTypes, 1),
		`INSERT INTO machines_new SELECT * FROM machines`,
		`DELETE FROM sqlite_sequence WHERE name = 'machines_new'`,
		`INSERT INTO sqlite_sequence (name, seq) SELECT 'machines_new', seq FROM sqlite_sequence WHERE name = 'machines'`,
		`DROP TABLE machines`,
		`ALTER TABLE machines_new RENAME TO machines`,
	} {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("db: migrating machine types: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("db: committing machine type migration: %w", err)
	}
	return nil
}

// BackfillShotProfileNames fills shots.profile_name from the stored shot
// payload's profile.name for rows that have none (#1989). The Gaggiuino
// history sync stored those shots before shotInsertArgs learned to read
// profile.name, so the column-based lookups (FindPreviousByProfile, the
// comparative candidates) and the MCP tools never saw their profile. Only
// NULL or empty names are touched and a non-text or empty profile.name is
// left alone, so re-running it on every start is a no-op.
func BackfillShotProfileNames(sqlDB *sql.DB) error {
	if _, err := sqlDB.Exec(`
		UPDATE shots
		   SET profile_name = json_extract(data, '$.profile.name')
		 WHERE (profile_name IS NULL OR profile_name = '')
		   AND json_valid(data)
		   AND json_type(data, '$.profile.name') = 'text'
		   AND json_extract(data, '$.profile.name') <> ''
	`); err != nil {
		return fmt.Errorf("db: backfilling shots.profile_name: %w", err)
	}
	return nil
}

// RepairMillisecondDurations rescales GaggiMate shots stored before v2.2.3,
// whose duration is in milliseconds instead of tenths of a second. Such a
// duration is about 100 times the shot's last sample time; from 20 times on it
// cannot be anything else. The lower bound keeps the check from parsing the
// curves of ordinary shots, and a repaired row no longer matches.
func RepairMillisecondDurations(sqlDB *sql.DB) error {
	if _, err := sqlDB.Exec(`
		UPDATE shots
		   SET duration = CAST(ROUND(duration / 100.0) AS INTEGER)
		 WHERE duration >= 3000
		   AND json_valid(data)
		   AND json_extract(data, '$.machineType') = 'gaggimate'
		   AND json_extract(data, '$.datapoints.timeInShot[#-1]') > 0
		   AND duration > 20 * json_extract(data, '$.datapoints.timeInShot[#-1]')
	`); err != nil {
		return fmt.Errorf("db: repairing millisecond shot durations: %w", err)
	}
	return nil
}

// DedupeAutoSyncedMaintenanceLog collapses repeated machine auto-sync rows
// in maintenance_log (#2271). Before the fix, every backflush cycle of one
// cleaning session added its own "Auto-synced from machine" row at the same
// shot count. This keeps the oldest row (lowest id) per machine, task and
// shot count and deletes the rest. Manual entries (any other notes text) are
// never touched, and once no duplicates are left re-running it on every
// start is a no-op. The notes text must match the maintenance package's
// autoSyncNote.
func DedupeAutoSyncedMaintenanceLog(sqlDB *sql.DB) error {
	if _, err := sqlDB.Exec(`
		DELETE FROM maintenance_log
		 WHERE notes = 'Auto-synced from machine'
		   AND id NOT IN (
		       SELECT MIN(id) FROM maintenance_log
		        WHERE notes = 'Auto-synced from machine'
		        GROUP BY machine_id, task, shot_count)
	`); err != nil {
		return fmt.Errorf("db: collapsing duplicate auto-synced maintenance log rows: %w", err)
	}
	return nil
}

// MigrateShotNativeIDs gives every shot its own native id and counter epoch
// (#2315). A machine whose shot counter is reset numbers its new shots from 1
// again, so the machine's own shot number can no longer be derived from the
// global id. shots.native_id is the number the machine itself gave the shot,
// shots.epoch the stretch of its counter the shot belongs to (0 = the first
// one). shot_epochs holds every later stretch with the offset its native ids
// are shifted by to get the GLP shot number. The columns are added once, in
// one transaction, and filled from the old derivation (machine 1 keeps its
// ids, every other machine's native id is the global id minus
// machineID*10,000,000), so every existing shot sits in epoch 0 and keeps its
// id. shot_epochs and its index are Go-only (db_schema_test.go goOnly lists).
func MigrateShotNativeIDs(sqlDB *sql.DB) error {
	ok, err := hasColumn(sqlDB, "shots", "native_id")
	if err != nil {
		return err
	}
	if !ok {
		tx, err := sqlDB.Begin()
		if err != nil {
			return fmt.Errorf("db: starting shot native id migration: %w", err)
		}
		for _, stmt := range []string{
			`ALTER TABLE shots ADD COLUMN native_id INTEGER`,
			`ALTER TABLE shots ADD COLUMN epoch INTEGER NOT NULL DEFAULT 0`,
			// Frozen copy of the shots package's glpShotNumberSQL: a migration
			// never changes after it shipped (#2315).
			`UPDATE shots SET native_id = CASE WHEN machine_id = 1 THEN id ELSE id - machine_id * 10000000 END`,
		} {
			if _, err := tx.Exec(stmt); err != nil {
				tx.Rollback()
				return fmt.Errorf("db: migrating shot native ids (%s): %w", stmt, err)
			}
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("db: committing shot native id migration: %w", err)
		}
	}
	if _, err := sqlDB.Exec(`CREATE TABLE IF NOT EXISTS shot_epochs (
		machine_id INTEGER NOT NULL,
		epoch      INTEGER NOT NULL,
		id_offset  INTEGER NOT NULL,
		PRIMARY KEY (machine_id, epoch)
	)`); err != nil {
		return fmt.Errorf("db: creating shot_epochs: %w", err)
	}
	if _, err := sqlDB.Exec(`CREATE INDEX IF NOT EXISTS idx_shots_machine_epoch_native ON shots(machine_id, epoch, native_id)`); err != nil {
		return fmt.Errorf("db: creating idx_shots_machine_epoch_native: %w", err)
	}
	return nil
}

// EnsureInstallID returns a random id, generated once per DB file and stored
// in kv, that lets the frontend tell "this is still the install I already
// onboarded" apart from "this DB was just (re-)created" (the HA-Supervisor
// wipe scenario this exists for, #751). The value is stored JSON-encoded (a
// quoted string), since other kv rows (e.g. 'migrated') follow the same
// convention and any future reader of this table must decode it the same way.
//
// A syntactically valid but wrongly-shaped stored value (e.g. kv.value is
// "{}" or "123" instead of a JSON-encoded string) must not prevent the
// server from starting: the stored value is never type-checked. This decodes
// into interface{} and tolerantly coerces via installIDString instead of
// failing the unmarshal on a type mismatch, so Open() always succeeds here
// regardless of what's actually stored.
func EnsureInstallID(sqlDB *sql.DB) (string, error) {
	var value string
	err := sqlDB.QueryRow(`SELECT value FROM kv WHERE key = 'install_id'`).Scan(&value)
	if err == nil {
		var raw interface{}
		if err := json.Unmarshal([]byte(value), &raw); err != nil {
			return "", fmt.Errorf("db: decoding install_id: %w", err)
		}
		return installIDString(raw), nil
	}
	if err != sql.ErrNoRows {
		return "", fmt.Errorf("db: reading install_id: %w", err)
	}

	id, err := newUUIDv4()
	if err != nil {
		return "", fmt.Errorf("db: generating install_id: %w", err)
	}
	encodedBytes, err := json.Marshal(id)
	if err != nil {
		return "", fmt.Errorf("db: encoding install_id: %w", err)
	}
	encoded := string(encodedBytes)
	if _, err := sqlDB.Exec(
		`INSERT OR REPLACE INTO kv (key, value) VALUES ('install_id', ?)`, encoded,
	); err != nil {
		return "", fmt.Errorf("db: storing install_id: %w", err)
	}
	return id, nil
}

// installIDString tolerantly coerces a decoded kv.value for install_id into
// a string: the expected case (the JSON-decoded value is itself a string) is
// returned directly; anything else (a number, bool, object, array, null --
// kv.value was malformed or written by something other than this code path)
// falls back to its JSON representation rather than erroring, so a broken
// stored value can never fail Open().
func installIDString(raw interface{}) string {
	if s, ok := raw.(string); ok {
		return s
	}
	if encoded, err := json.Marshal(raw); err == nil {
		return string(encoded)
	}
	return fmt.Sprintf("%v", raw)
}

// GetKVBool reads a boolean flag from the kv table, JSON-decoded like every
// other kv row. A missing key or a value that is not a JSON `true` reads as
// false — callers use this for "has one-time task X already run" gates
// where only an explicit true should skip the work.
func GetKVBool(sqlDB *sql.DB, key string) (bool, error) {
	var value string
	err := sqlDB.QueryRow(`SELECT value FROM kv WHERE key = ?`, key).Scan(&value)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var b bool
	if json.Unmarshal([]byte(value), &b) != nil {
		return false, nil
	}
	return b, nil
}

// SetKVBool stores a boolean flag in the kv table, JSON-encoded to match
// the convention every other kv row follows (see EnsureInstallID).
func SetKVBool(sqlDB *sql.DB, key string, v bool) error {
	encoded, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = sqlDB.Exec(`INSERT OR REPLACE INTO kv (key, value) VALUES (?, ?)`, key, string(encoded))
	return err
}

// newUUIDv4 generates a random RFC 4122 version-4 UUID. Implemented directly
// against crypto/rand rather than pulling in a UUID library for one call
// site.
func newUUIDv4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 10xx
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
