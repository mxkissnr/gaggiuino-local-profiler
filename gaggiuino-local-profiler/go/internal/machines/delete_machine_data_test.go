package machines

import (
	"bytes"
	"database/sql"
	"log"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/img"
)

// seedMachineData writes one row per machine-keyed table for machineID, plus
// a shot (with a photo extension) whose annotation, trash entry and score
// cache row hang off it, and the machine's backup schedule entry. shotID is
// the shot's global id.
func seedMachineData(t *testing.T, sqlDB *sql.DB, machineID, shotID int64) {
	t.Helper()
	stmts := []struct {
		q    string
		args []any
	}{
		{`INSERT INTO shots (id, timestamp, data, machine_id) VALUES (?, 1000, '{"image":"jpg"}', ?)`, []any{shotID, machineID}},
		{`INSERT INTO annotations (shot_id, data) VALUES (?, '{"rating":4}')`, []any{shotID}},
		{`INSERT INTO trash (shot_id, deleted_at) VALUES (?, 1)`, []any{shotID}},
		{`INSERT INTO shot_score_cache (shot_id, score, fingerprint, computed_at) VALUES (?, 80, 'fp', 1)`, []any{shotID}},
		{`INSERT INTO maintenance (machine_id, key, data) VALUES (?, 'backflush', '{}')`, []any{machineID}},
		{`INSERT INTO maintenance_log (id, ts, date, task, machine_id) VALUES (?, 1, '2026-01-01', 'backflush', ?)`, []any{shotID, machineID}},
		{`INSERT INTO orders (id, data, machine_id) VALUES (?, '{}', ?)`, []any{"o" + strconv.FormatInt(shotID, 10), machineID}},
		{`INSERT INTO machine_firmware (machine_id, type, host, installed, read_at) VALUES (?, 'gaggiuino', 'h', 'a', 1)`, []any{machineID}},
		{`INSERT INTO machine_profiles (machine_id, name, created_at, updated_at) VALUES (?, 'P', 1, 1)`, []any{machineID}},
		{`INSERT INTO machine_backups (machine_id, created_at, kind, content_hash, data) VALUES (?, 1, 'manual', 'h', '{}')`, []any{machineID}},
		{`INSERT INTO shot_epochs (machine_id, epoch, id_offset) VALUES (?, 1, 0)`, []any{machineID}},
		{`INSERT INTO energy_days (machine_id, day, wh) VALUES (?, '2026-01-01', 5)`, []any{machineID}},
		{`INSERT INTO ingest_tokens (machine_id, machine_created_at, token_hash, created_at) VALUES (?, 1, 'h' || ?, 1)`, []any{machineID, machineID}},
		{`INSERT INTO ingest_shots (machine_id, external_id, content_hash, shot_id) VALUES (?, 'a', 'h', 1)`, []any{machineID}},
	}
	for _, s := range stmts {
		if _, err := sqlDB.Exec(s.q, s.args...); err != nil {
			t.Fatalf("seeding machine %d: %s: %v", machineID, s.q, err)
		}
	}
}

// rowsFor counts machineID's rows in every table a machine delete clears and
// the shot children of shotID (machine_backups is kept, see
// backupRowsFor).
func rowsFor(t *testing.T, sqlDB *sql.DB, machineID, shotID int64) map[string]int {
	t.Helper()
	out := map[string]int{}
	for _, table := range []string{"shots", "maintenance", "maintenance_log", "orders", "machine_profiles", "machine_firmware", "shot_epochs", "energy_days", "ingest_tokens", "ingest_shots"} {
		var n int
		if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE machine_id = ?`, machineID).Scan(&n); err != nil {
			t.Fatalf("counting %s: %v", table, err)
		}
		out[table] = n
	}
	for _, table := range []string{"annotations", "trash", "shot_score_cache"} {
		var n int
		if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE shot_id = ?`, shotID).Scan(&n); err != nil {
			t.Fatalf("counting %s: %v", table, err)
		}
		out[table] = n
	}
	return out
}

// backupRowsFor counts machineID's machine backups.
func backupRowsFor(t *testing.T, sqlDB *sql.DB, machineID int64) int {
	t.Helper()
	var n int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM machine_backups WHERE machine_id = ?`, machineID).Scan(&n); err != nil {
		t.Fatalf("counting machine_backups: %v", err)
	}
	return n
}

// usePhotoDir points the shared image directory at a temp dir for one test
// and creates a photo plus thumbnail for each given shot id.
func usePhotoDir(t *testing.T, shotIDs ...int64) string {
	t.Helper()
	dir := t.TempDir()
	orig := img.DefaultImageDir
	img.DefaultImageDir = dir
	t.Cleanup(func() { img.DefaultImageDir = orig })
	for _, id := range shotIDs {
		for _, p := range []string{img.Path(dir, id, "jpg", "shot-"), img.ThumbPath(dir, id, "jpg", "shot-")} {
			if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
				t.Fatalf("writing %s: %v", p, err)
			}
		}
	}
	return dir
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func TestDeleteMachineRemovesOnlyItsOwnData(t *testing.T) {
	reg, sqlDB := newTestRegistry(t)
	if err := reg.EnsureDefaultMachine(); err != nil {
		t.Fatalf("EnsureDefaultMachine: %v", err)
	}
	def, _ := reg.GetDefaultMachine()
	m2, err := reg.CreateMachine(MachineInput{Name: strPtr("Two"), Type: strPtr("gaggiuino"), Host: strPtr("two.local")})
	if err != nil {
		t.Fatalf("CreateMachine two: %v", err)
	}
	m3, err := reg.CreateMachine(MachineInput{Name: strPtr("Three"), Type: strPtr("gaggimate"), Host: strPtr("three.local")})
	if err != nil {
		t.Fatalf("CreateMachine three: %v", err)
	}
	shot1, shot2, shot3 := int64(7), m2.ID*10_000_000+7, m3.ID*10_000_000+7
	seedMachineData(t, sqlDB, def.ID, shot1)
	seedMachineData(t, sqlDB, m2.ID, shot2)
	seedMachineData(t, sqlDB, m3.ID, shot3)
	if _, err := sqlDB.Exec(`INSERT INTO kv (key, value) VALUES ('machine_backup_settings', ?)`,
		`{"`+strconv.FormatInt(m2.ID, 10)+`":{"schedule":"daily"},"`+strconv.FormatInt(m3.ID, 10)+`":{"schedule":"weekly"}}`); err != nil {
		t.Fatalf("seeding backup settings: %v", err)
	}
	dir := usePhotoDir(t, shot1, shot2, shot3)

	ok, err := reg.DeleteMachine(m2.ID, nil)
	if err != nil || !ok {
		t.Fatalf("DeleteMachine(two) = %v, %v; want true, nil", ok, err)
	}

	for table, n := range rowsFor(t, sqlDB, m2.ID, shot2) {
		if n != 0 {
			t.Errorf("deleted machine still has %d row(s) in %s", n, table)
		}
	}
	for _, keep := range []struct{ machine, shot int64 }{{def.ID, shot1}, {m3.ID, shot3}} {
		for table, n := range rowsFor(t, sqlDB, keep.machine, keep.shot) {
			if n != 1 {
				t.Errorf("machine %d has %d row(s) in %s after deleting another machine, want 1", keep.machine, n, table)
			}
		}
	}
	if m, _ := reg.GetMachine(m2.ID); m != nil {
		t.Errorf("machine %d still in the registry", m2.ID)
	}
	var settings string
	if err := sqlDB.QueryRow(`SELECT value FROM kv WHERE key = 'machine_backup_settings'`).Scan(&settings); err != nil {
		t.Fatalf("reading backup settings: %v", err)
	}
	if !strings.Contains(settings, `"`+strconv.FormatInt(m2.ID, 10)+`"`) || !strings.Contains(settings, `"`+strconv.FormatInt(m3.ID, 10)+`"`) {
		t.Errorf("backup settings after delete = %s, want both machines kept", settings)
	}
	for _, id := range []int64{def.ID, m2.ID, m3.ID} {
		if n := backupRowsFor(t, sqlDB, id); n != 1 {
			t.Errorf("machine %d has %d machine backup(s) after the delete, want 1 (backups are kept)", id, n)
		}
	}
	if fileExists(img.Path(dir, shot2, "jpg", "shot-")) || fileExists(img.ThumbPath(dir, shot2, "jpg", "shot-")) {
		t.Error("the deleted machine's shot photo is still on disk")
	}
	for _, id := range []int64{shot1, shot3} {
		if !fileExists(img.Path(dir, id, "jpg", "shot-")) {
			t.Errorf("photo of shot %d was removed with another machine", id)
		}
	}
}

func TestDeleteMachineRefusedKeepsAllData(t *testing.T) {
	reg, sqlDB := newTestRegistry(t)
	if err := reg.EnsureDefaultMachine(); err != nil {
		t.Fatalf("EnsureDefaultMachine: %v", err)
	}
	def, _ := reg.GetDefaultMachine()
	if _, err := reg.CreateMachine(MachineInput{Name: strPtr("Two"), Type: strPtr("gaggiuino"), Host: strPtr("two.local")}); err != nil {
		t.Fatalf("CreateMachine: %v", err)
	}
	seedMachineData(t, sqlDB, def.ID, 7)
	dir := usePhotoDir(t, 7)

	if _, err := reg.DeleteMachine(def.ID, nil); err != ErrCannotDeleteDefault {
		t.Fatalf("DeleteMachine(default) error = %v, want ErrCannotDeleteDefault", err)
	}
	for table, n := range rowsFor(t, sqlDB, def.ID, 7) {
		if n != 1 {
			t.Errorf("refused delete left %d row(s) in %s, want 1", n, table)
		}
	}
	if !fileExists(img.Path(dir, 7, "jpg", "shot-")) {
		t.Error("refused delete removed the default machine's photo")
	}
}

func TestLogOrphanedMachineDataReportsAndKeepsRows(t *testing.T) {
	var buf bytes.Buffer
	orig := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(orig) })

	// Before EnsureDefaultMachine seeds machine 1, every row of an older
	// database would look orphaned, so an empty registry must stay silent.
	emptyReg, emptyDB := newTestRegistry(t)
	seedMachineData(t, emptyDB, 9, 90_000_007)
	emptyReg.LogOrphanedMachineData()
	if buf.Len() != 0 {
		t.Fatalf("empty registry logged %q, want nothing", buf.String())
	}

	// A seeded registry whose machines own all their rows logs nothing.
	reg, sqlDB := newTestRegistry(t)
	if err := reg.EnsureDefaultMachine(); err != nil {
		t.Fatalf("EnsureDefaultMachine: %v", err)
	}
	reg.LogOrphanedMachineData()
	if buf.Len() != 0 {
		t.Fatalf("clean registry logged %q, want nothing", buf.String())
	}

	// Rows of a machine the registry never had are reported, one line,
	// and left in place.
	seedMachineData(t, sqlDB, 9, 90_000_007)
	reg.LogOrphanedMachineData()
	got := buf.String()
	const prefix = "machines: rows of deleted machines kept (not removed automatically): "
	if !strings.Contains(got, prefix) {
		t.Fatalf("orphan log %q lacks the prefix %q", got, prefix)
	}
	if n := strings.Count(strings.TrimRight(got, "\n"), "\n"); n != 0 {
		t.Errorf("orphan log is %d lines, want one: %q", n+1, got)
	}
	for _, want := range []string{"shots=1", "maintenance=1", "maintenance_log=1", "orders=1", "machine_profiles=1", "shot_epochs=1"} {
		if !strings.Contains(got, want) {
			t.Errorf("orphan log %q lacks %q", got, want)
		}
	}
	if strings.Contains(got, "machine_backups") {
		t.Errorf("orphan log %q counts machine backups, which are kept on purpose", got)
	}
	for table, n := range rowsFor(t, sqlDB, 9, 90_000_007) {
		if n != 1 {
			t.Errorf("orphan check changed %s to %d row(s), want 1", table, n)
		}
	}
	if n := backupRowsFor(t, sqlDB, 9); n != 1 {
		t.Errorf("orphan check changed machine_backups to %d row(s), want 1", n)
	}
}
