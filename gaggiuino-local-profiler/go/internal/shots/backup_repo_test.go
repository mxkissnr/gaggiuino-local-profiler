package shots

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"
	"testing"
)

func TestForEachShotForBackup_OrderAndBatching(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)

	dur := int64(300)
	// Insert deliberately out of insertion order; two share a timestamp so
	// the id tiebreak is exercised.
	insertShot(t, sqlDB, 5, 3000, &dur, "V60", nil, nil)
	insertShot(t, sqlDB, 2, 1000, &dur, "V60", nil, nil)
	insertShot(t, sqlDB, 9, 2000, &dur, "V60", nil, nil)
	insertShot(t, sqlDB, 4, 2000, &dur, "V60", nil, nil)
	insertShot(t, sqlDB, 1, 500, &dur, "V60", nil, nil)

	want := []int64{1, 2, 4, 9, 5} // (ts,id) ASC: (500,1)(1000,2)(2000,4)(2000,9)(3000,5)

	for _, batch := range []int{1, 2, 3, 100} {
		var got []int64
		if err := repo.ForEachShotForBackup(batch, func(s Shot) error {
			got = append(got, s.id())
			return nil
		}); err != nil {
			t.Fatalf("batch=%d: %v", batch, err)
		}
		if len(got) != len(want) {
			t.Fatalf("batch=%d: got %v, want %v", batch, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("batch=%d: got %v, want %v", batch, got, want)
			}
		}
	}
}

func TestForEachShotForBackup_MatchesFindAllOrder(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	dur := int64(300)
	for i := int64(1); i <= 20; i++ {
		insertShot(t, sqlDB, i, (21-i)*100, &dur, "V60", nil, nil)
	}
	all, err := repo.FindAll()
	if err != nil {
		t.Fatal(err)
	}
	var streamed []int64
	if err := repo.ForEachShotForBackup(7, func(s Shot) error {
		streamed = append(streamed, s.id())
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(streamed) != len(all) {
		t.Fatalf("streamed %d shots, FindAll returned %d", len(streamed), len(all))
	}
	for i := range all {
		if all[i].id() != streamed[i] {
			t.Fatalf("order mismatch at %d: FindAll=%d stream=%d", i, all[i].id(), streamed[i])
		}
	}
}

func TestTrashMap(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	dur := int64(300)
	insertShot(t, sqlDB, 1, 1000, &dur, "V60", nil, nil)
	insertShot(t, sqlDB, 2, 2000, &dur, "V60", nil, nil)
	insertShot(t, sqlDB, 3, 3000, &dur, "V60", nil, nil)

	insertTrashEntry(t, sqlDB, 1, 111)
	insertTrashEntry(t, sqlDB, 3, 333)
	// Orphan trash row (no shots row) must be excluded by the JOIN.
	insertTrashEntry(t, sqlDB, 999, 999)

	m, err := repo.TrashMap()
	if err != nil {
		t.Fatalf("TrashMap: %v", err)
	}
	if len(m) != 2 || m["1"] != 111 || m["3"] != 333 {
		t.Fatalf("TrashMap = %+v; want {1:111, 3:333}", m)
	}
}

// TestRestoreShots_RollbackOnStreamError feeds a shot stream that fails
// part-way through; the whole restore tx (wipe + the shots written so far)
// must roll back, leaving the pre-restore shots table untouched.
func TestRestoreShots_RollbackOnStreamError(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	dur := int64(300)
	insertShot(t, sqlDB, 1, 1000, &dur, "Pre A", nil, nil)
	insertShot(t, sqlDB, 2, 2000, &dur, "Pre B", nil, nil)
	insertShot(t, sqlDB, 3, 3000, &dur, "Pre C", nil, nil)

	boom := errors.New("boom mid-stream")
	err := repo.RestoreShots(RestoreInput{
		Shots: func(yield func(Shot) error) error {
			if err := yield(Shot{"id": float64(100), "timestamp": float64(9000), "profileName": "New"}); err != nil {
				return err
			}
			if err := yield(Shot{"id": float64(101), "timestamp": float64(9100), "profileName": "New"}); err != nil {
				return err
			}
			return boom
		},
		Blocklist: []string{"42"},
	})
	if !errors.Is(err, boom) {
		t.Fatalf("RestoreShots err = %v; want the mid-stream error", err)
	}

	n, err := repo.Count()
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("shots count after rolled-back restore = %d; want 3 (pre-restore rows intact)", n)
	}
	for _, id := range []int64{1, 2, 3} {
		s, err := repo.FindByID(id)
		if err != nil || s == nil {
			t.Fatalf("pre-restore shot %d missing after rollback: err=%v", id, err)
		}
	}
	if s, _ := repo.FindByID(100); s != nil {
		t.Fatalf("half-written shot 100 survived the rollback")
	}
	bl, _ := repo.GetBlocklist()
	if len(bl) != 0 {
		t.Fatalf("blocklist mutated by a rolled-back restore: %v", bl)
	}
}

// TestRestoreShots_CommitsAllSideData is the happy path: one tx writes
// shots + annotations + trash (filtered to restored ids) + blocklist +
// library.
func TestRestoreShots_CommitsAllSideData(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	dur := int64(300)
	insertShot(t, sqlDB, 7, 1, &dur, "old", nil, nil) // wiped by the restore

	err := repo.RestoreShots(RestoreInput{
		Shots: func(yield func(Shot) error) error {
			for _, id := range []float64{10, 11} {
				if err := yield(Shot{"id": id, "timestamp": id * 1000, "profileName": "P"}); err != nil {
					return err
				}
			}
			return nil
		},
		Annotations: map[string]map[string]any{"10": {"coffee": "Bean X"}},
		Trash:       map[string]int64{"11": 555, "999": 1}, // 999 not restored -> skipped
		Blocklist:   []string{"1", "2"},
		LibraryJSON: []byte(`{"beans":[{"id":1,"name":"B"}]}`),
	})
	if err != nil {
		t.Fatalf("RestoreShots: %v", err)
	}

	if s, _ := repo.FindByID(7); s != nil {
		t.Errorf("pre-restore shot 7 not wiped")
	}
	s10, _ := repo.FindByID(10)
	if s10 == nil {
		t.Fatal("shot 10 not restored")
	}
	if ann, _ := s10["annotation"].(map[string]any); ann["coffee"] != "Bean X" {
		t.Errorf("annotation not restored: %+v", s10["annotation"])
	}
	tm, _ := repo.TrashMap()
	if len(tm) != 1 || tm["11"] != 555 {
		t.Errorf("trash = %+v; want {11:555} (999 filtered out)", tm)
	}
	bl, _ := repo.GetBlocklist()
	if len(bl) != 2 {
		t.Errorf("blocklist = %v; want 2 entries", bl)
	}
	var libData string
	if err := sqlDB.QueryRow(`SELECT data FROM library WHERE key = 'main'`).Scan(&libData); err != nil {
		t.Fatalf("library row: %v", err)
	}
}

// TestRestoreShots_SkipsAnnotationForMissingShot covers #1526: a backup
// whose annotations name a shot it does not bundle (a rating left behind for
// a shot deleted before the export) must not abort the restore with a
// FOREIGN KEY failure — the orphan annotation is skipped while the rest of
// the backup restores. A trash entry for the same missing shot is skipped
// too (trash.shot_id has no FK, but the restore still filters to restored
// ids).
func TestRestoreShots_SkipsAnnotationForMissingShot(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	dur := int64(300)
	insertShot(t, sqlDB, 7, 1, &dur, "old", nil, nil) // wiped by the restore

	err := repo.RestoreShots(RestoreInput{
		Shots: func(yield func(Shot) error) error {
			return yield(Shot{"id": float64(10), "timestamp": float64(10000), "profileName": "P"})
		},
		Annotations: map[string]map[string]any{
			"10":       {"coffee": "Bean X"},
			"20000007": {"coffee": "Ghost"}, // no such shot -> skipped
		},
		Trash: map[string]int64{"10": 777, "20000007": 888}, // 20000007 -> skipped
	})
	if err != nil {
		t.Fatalf("RestoreShots: %v", err)
	}

	s10, _ := repo.FindByID(10)
	if s10 == nil {
		t.Fatal("shot 10 not restored")
	}
	if ann, _ := s10["annotation"].(map[string]any); ann["coffee"] != "Bean X" {
		t.Errorf("annotation for the restored shot not applied: %+v", s10["annotation"])
	}
	var orphan int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM annotations WHERE shot_id = 20000007`).Scan(&orphan); err != nil {
		t.Fatalf("counting orphan annotation: %v", err)
	}
	if orphan != 0 {
		t.Errorf("orphan annotation 20000007 was written")
	}
	tm, _ := repo.TrashMap()
	if len(tm) != 1 || tm["10"] != 777 {
		t.Errorf("trash = %+v; want {10:777} (20000007 filtered out)", tm)
	}
}

// TestRestoreShots_ValidatesEmbeddedAnnotation covers the embedded-annotation
// gap: a shot's own `annotation` object skipped the validation the separate
// top-level `annotations` map gets (see buildRestorePlan in internal/backup),
// so a backup could restore an annotation the annotation API would reject.
// The shot must still restore; only the invalid annotation is dropped, and a
// sibling shot's valid embedded annotation must survive untouched.
func TestRestoreShots_ValidatesEmbeddedAnnotation(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)

	err := repo.RestoreShots(RestoreInput{
		Shots: func(yield func(Shot) error) error {
			if err := yield(Shot{
				"id": float64(10), "timestamp": float64(1000), "profileName": "P",
				"annotation": map[string]any{"rating": float64(9)}, // out of the 1..5 range
			}); err != nil {
				return err
			}
			return yield(Shot{
				"id": float64(11), "timestamp": float64(2000), "profileName": "P",
				"annotation": map[string]any{"coffee": "Bean X", "rating": float64(4)},
			})
		},
	})
	if err != nil {
		t.Fatalf("RestoreShots: %v", err)
	}

	s10, _ := repo.FindByID(10)
	if s10 == nil {
		t.Fatal("shot 10 with the invalid embedded annotation was not restored")
	}
	var n int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM annotations WHERE shot_id = 10`).Scan(&n); err != nil {
		t.Fatalf("counting annotation for shot 10: %v", err)
	}
	if n != 0 {
		t.Errorf("invalid embedded annotation for shot 10 was written (%d rows)", n)
	}

	s11, _ := repo.FindByID(11)
	if s11 == nil {
		t.Fatal("shot 11 not restored")
	}
	if ann, _ := s11["annotation"].(map[string]any); ann["coffee"] != "Bean X" {
		t.Errorf("valid embedded annotation for shot 11 not restored: %+v", s11["annotation"])
	}
}

// TestRestoreShots_DuplicateShotIDKeepsAnnotation covers a backup that lists
// the same shot id twice. The shots insert must not be INSERT OR REPLACE
// (#1150): a REPLACE deletes the first row, and foreign_keys=ON fires
// annotations' ON DELETE CASCADE, silently dropping the annotation written
// for the first occurrence. ON CONFLICT DO UPDATE keeps one row and its
// annotation row.
func TestRestoreShots_DuplicateShotIDKeepsAnnotation(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)

	err := repo.RestoreShots(RestoreInput{
		Shots: func(yield func(Shot) error) error {
			for i := 0; i < 2; i++ {
				if err := yield(Shot{
					"id": float64(10), "timestamp": float64(1000 + i), "profileName": "P",
					"annotation": map[string]any{"coffee": "Bean X"},
				}); err != nil {
					return err
				}
			}
			return nil
		},
	})
	if err != nil {
		t.Fatalf("RestoreShots: %v", err)
	}

	var shots int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM shots WHERE id = 10`).Scan(&shots); err != nil {
		t.Fatalf("counting shots: %v", err)
	}
	if shots != 1 {
		t.Fatalf("shot rows for id 10 = %d; want 1", shots)
	}
	s, _ := repo.FindByID(10)
	if s == nil {
		t.Fatal("shot 10 missing after a duplicate-id restore")
	}
	if ann, _ := s["annotation"].(map[string]any); ann["coffee"] != "Bean X" {
		t.Errorf("annotation lost to the cascade on a duplicate shot id: %+v", s["annotation"])
	}
}

// TestRestoreShots_DuplicateBlocklistEntries covers a backup whose blocklist
// repeats a value: blocklist.value is UNIQUE, so a plain INSERT aborts the
// whole restore. INSERT OR IGNORE keeps the first and dedupes.
func TestRestoreShots_DuplicateBlocklistEntries(t *testing.T) {
	_, repo, _ := newTestHandlers(t)

	err := repo.RestoreShots(RestoreInput{
		Shots: func(yield func(Shot) error) error {
			return yield(Shot{"id": float64(1), "timestamp": float64(1000), "profileName": "P"})
		},
		Blocklist: []string{"a", "a", "b"},
	})
	if err != nil {
		t.Fatalf("RestoreShots with a duplicate blocklist entry: %v", err)
	}

	bl, err := repo.GetBlocklist()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, v := range bl {
		got[v] = true
	}
	if len(bl) != 2 || !got["a"] || !got["b"] {
		t.Fatalf("blocklist = %v; want exactly {a, b}", bl)
	}
}

// TestRestoreShots_RebuildsShotEpochs covers #2315's restore half: the wipe
// clears shot_epochs, and the restored epoch > 0 shots rebuild each machine's
// epoch offsets from their stored native ids (offset = GLP number - native id).
func TestRestoreShots_RebuildsShotEpochs(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)

	if _, err := sqlDB.Exec(`INSERT INTO shot_epochs (machine_id, epoch, id_offset) VALUES (3, 1, 50)`); err != nil {
		t.Fatalf("pre-inserting shot_epochs: %v", err)
	}

	err := repo.RestoreShots(RestoreInput{
		Shots: func(yield func(Shot) error) error {
			if err := yield(Shot{"id": float64(5), "timestamp": float64(5000)}); err != nil {
				return err
			}
			return yield(Shot{
				"id": float64(205), "timestamp": float64(9000),
				"machineShotId": float64(5), "shotEpoch": float64(1),
			})
		},
	})
	if err != nil {
		t.Fatalf("RestoreShots: %v", err)
	}

	rows, err := sqlDB.Query(`SELECT machine_id, epoch, id_offset FROM shot_epochs ORDER BY machine_id, epoch`)
	if err != nil {
		t.Fatalf("reading shot_epochs: %v", err)
	}
	defer rows.Close()
	type epochRow struct{ machineID, epoch, offset int64 }
	var got []epochRow
	for rows.Next() {
		var r epochRow
		if err := rows.Scan(&r.machineID, &r.epoch, &r.offset); err != nil {
			t.Fatalf("scanning shot_epochs: %v", err)
		}
		got = append(got, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("reading shot_epochs: %v", err)
	}
	want := []epochRow{{1, 1, 200}}
	if len(got) != len(want) {
		t.Fatalf("shot_epochs = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("shot_epochs = %#v, want %#v", got, want)
		}
	}

	shot, err := repo.FindByID(205)
	if err != nil {
		t.Fatalf("FindByID(205): %v", err)
	}
	if shot == nil {
		t.Fatalf("shot 205 missing after restore")
	}
	if shot["machineShotId"] != int64(5) || shot["shotEpoch"] != int64(1) {
		t.Fatalf("shot 205 machineShotId/shotEpoch = %#v/%#v, want 5/1", shot["machineShotId"], shot["shotEpoch"])
	}

	plain, err := repo.FindByID(5)
	if err != nil {
		t.Fatalf("FindByID(5): %v", err)
	}
	if plain == nil {
		t.Fatalf("shot 5 missing after restore")
	}
	if _, ok := plain["machineShotId"]; ok {
		t.Fatalf("epoch-0 shot 5 has machineShotId = %#v", plain["machineShotId"])
	}
}

// TestRestoreShots_OldBackupShotIsEpochZero restores a pre-#2315 export (the
// shot carries nativeId, no machineShotId/shotEpoch): it must land in epoch 0
// with the derived native id, leave shot_epochs empty, and keep nativeId out of
// the stored data blob (it is a column, not free-form data).
func TestRestoreShots_OldBackupShotIsEpochZero(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)

	err := repo.RestoreShots(RestoreInput{
		Shots: func(yield func(Shot) error) error {
			return yield(Shot{
				"id": float64(20_000_007), "machineId": float64(2),
				"nativeId": float64(7), "timestamp": float64(1),
			})
		},
	})
	if err != nil {
		t.Fatalf("RestoreShots: %v", err)
	}

	var nativeID, epoch int64
	if err := sqlDB.QueryRow(`SELECT native_id, epoch FROM shots WHERE id = 20_000_007`).Scan(&nativeID, &epoch); err != nil {
		t.Fatalf("reading native_id/epoch: %v", err)
	}
	if nativeID != 7 || epoch != 0 {
		t.Fatalf("stored native_id/epoch = %d/%d, want 7/0", nativeID, epoch)
	}

	var n int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM shot_epochs`).Scan(&n); err != nil {
		t.Fatalf("counting shot_epochs: %v", err)
	}
	if n != 0 {
		t.Fatalf("shot_epochs has %d rows, want 0", n)
	}

	var blobNativeID any
	if err := sqlDB.QueryRow(`SELECT json_extract(data, '$.nativeId') FROM shots WHERE id = 20_000_007`).Scan(&blobNativeID); err != nil {
		t.Fatalf("reading blob nativeId: %v", err)
	}
	if blobNativeID != nil {
		t.Fatalf("nativeId leaked into the data blob: %#v", blobNativeID)
	}

	shot, err := repo.FindByID(20_000_007)
	if err != nil {
		t.Fatalf("FindByID(20_000_007): %v", err)
	}
	if shot == nil {
		t.Fatalf("shot 20_000_007 missing after restore")
	}
	if shot["nativeId"] != int64(7) {
		t.Fatalf("nativeId = %#v, want 7", shot["nativeId"])
	}
}

// restoredShotEpochs returns shot_epochs as "machine/epoch/offset" strings.
func restoredShotEpochs(t *testing.T, sqlDB *sql.DB) []string {
	t.Helper()
	rows, err := sqlDB.Query(`SELECT machine_id, epoch, id_offset FROM shot_epochs ORDER BY machine_id, epoch`)
	if err != nil {
		t.Fatalf("reading shot_epochs: %v", err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var m, e, o int64
		if err := rows.Scan(&m, &e, &o); err != nil {
			t.Fatalf("scanning shot_epochs: %v", err)
		}
		got = append(got, fmt.Sprintf("%d/%d/%d", m, e, o))
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("reading shot_epochs: %v", err)
	}
	return got
}

// restoreEpochShots restores the given shots and captures the log.
func restoreEpochShots(t *testing.T, repo *Repository, shots ...Shot) string {
	t.Helper()
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })
	err := repo.RestoreShots(RestoreInput{
		Shots: func(yield func(Shot) error) error {
			for _, s := range shots {
				if err := yield(s); err != nil {
					return err
				}
			}
			return nil
		},
	})
	if err != nil {
		t.Fatalf("RestoreShots: %v", err)
	}
	return buf.String()
}

// assertNativeAndEpoch fails unless the stored row of id has the given
// native_id and epoch columns.
func assertNativeAndEpoch(t *testing.T, sqlDB *sql.DB, id, native, epoch int64) {
	t.Helper()
	var n, e int64
	if err := sqlDB.QueryRow(`SELECT native_id, epoch FROM shots WHERE id = ?`, id).Scan(&n, &e); err != nil {
		t.Fatalf("reading shot %d: %v", id, err)
	}
	if n != native || e != epoch {
		t.Fatalf("shot %d native_id/epoch = %d/%d, want %d/%d", id, n, e, native, epoch)
	}
}

// TestRestoreShots_DropsEpochWithDisagreeingOffsets is the review nit: two
// shots of epoch 1 claim offsets 100 and 200. Before the fix the rebuild
// kept the smaller one; now the epoch is dropped, logged, and its shots
// become first-counter shots with unchanged ids.
func TestRestoreShots_DropsEpochWithDisagreeingOffsets(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	out := restoreEpochShots(t, repo,
		Shot{"id": float64(3), "timestamp": float64(3000)},
		Shot{"id": float64(105), "timestamp": float64(5000), "machineShotId": float64(5), "shotEpoch": float64(1)},
		Shot{"id": float64(207), "timestamp": float64(7000), "machineShotId": float64(7), "shotEpoch": float64(1)},
	)
	if got := restoredShotEpochs(t, sqlDB); len(got) != 0 {
		t.Fatalf("shot_epochs = %v, want empty", got)
	}
	assertNativeAndEpoch(t, sqlDB, 105, 105, 0)
	assertNativeAndEpoch(t, sqlDB, 207, 207, 0)
	if !strings.Contains(out, "dropped counter epoch 1 of machine 1") {
		t.Fatalf("restore log has no dropped-epoch line:\n%s", out)
	}
}

// TestRestoreShots_DropsEpochOverlappingAnEarlierOne is the review nit:
// epoch 1 (offset 10) starts below epoch 0's shot 20, so the sync would
// number a new shot onto it. Epoch 1 and the later epoch 2 are dropped.
func TestRestoreShots_DropsEpochOverlappingAnEarlierOne(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	restoreEpochShots(t, repo,
		Shot{"id": float64(20), "timestamp": float64(2000)},
		Shot{"id": float64(12), "timestamp": float64(3000), "machineShotId": float64(2), "shotEpoch": float64(1)},
		Shot{"id": float64(53), "timestamp": float64(4000), "machineShotId": float64(3), "shotEpoch": float64(2)},
	)
	if got := restoredShotEpochs(t, sqlDB); len(got) != 0 {
		t.Fatalf("shot_epochs = %v, want empty", got)
	}
	assertNativeAndEpoch(t, sqlDB, 12, 12, 0)
	assertNativeAndEpoch(t, sqlDB, 53, 53, 0)
}

// TestRestoreShots_KeepsEpochAfterAGap pins the gap rule: epoch 1's shots
// were all deleted before the backup, so it holds epochs 0 and 2 only.
// Epoch 2 still lies above epoch 0 and is kept with its own number.
func TestRestoreShots_KeepsEpochAfterAGap(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	restoreEpochShots(t, repo,
		Shot{"id": float64(5), "timestamp": float64(1000)},
		Shot{"id": float64(207), "timestamp": float64(9000), "machineShotId": float64(7), "shotEpoch": float64(2)},
	)
	got := restoredShotEpochs(t, sqlDB)
	if len(got) != 1 || got[0] != "1/2/200" {
		t.Fatalf("shot_epochs = %v, want [1/2/200]", got)
	}
	assertNativeAndEpoch(t, sqlDB, 207, 7, 2)
}

// TestGLPShotNumberSQLMatchesToNativeShotID pins the one SQL copy of the
// GLP-number rule to the Go one for machine 1 and another machine.
func TestGLPShotNumberSQLMatchesToNativeShotID(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	for _, s := range []Shot{
		{"id": int64(42), "timestamp": int64(1)},
		{"id": ToGlobalShotID(3, 42), "timestamp": int64(2), "machineId": int64(3)},
	} {
		if err := repo.Upsert(s); err != nil {
			t.Fatalf("Upsert: %v", err)
		}
	}
	rows, err := sqlDB.Query(`SELECT machine_id, id, ` + glpShotNumberSQL + ` FROM shots ORDER BY id`)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var machineID, id, number int64
		if err := rows.Scan(&machineID, &id, &number); err != nil {
			t.Fatalf("scan: %v", err)
		}
		if want := toNativeShotID(machineID, id); number != want {
			t.Fatalf("SQL GLP number of shot %d = %d, want %d", id, number, want)
		}
		n++
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}
	if n != 2 {
		t.Fatalf("read %d rows, want 2", n)
	}
}

