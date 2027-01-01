package shots

import (
	"database/sql"
	"errors"
	"math"
	"strconv"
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

func TestRestoreShots_IngestIDs(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	hashA := strings.Repeat("a", 64)
	hashB := strings.Repeat("b", 64)
	if _, err := sqlDB.Exec(`INSERT INTO ingest_shots (machine_id, external_id, content_hash, shot_id) VALUES (2, 'seeded', ?, 20000005)`, hashA); err != nil {
		t.Fatalf("seeding ingest row: %v", err)
	}
	empty := func(yield func(Shot) error) error { return nil }

	if err := repo.RestoreShots(RestoreInput{Shots: empty}); err != nil {
		t.Fatalf("RestoreShots with nil IngestIDs: %v", err)
	}
	rows := readIngestIDs(t, sqlDB)
	if len(rows) != 1 || rows[0] != "2|seeded|"+hashA+"|20000005" {
		t.Fatalf("after nil restore ingest rows = %v, want the seeded row unchanged", rows)
	}

	if err := repo.RestoreShots(RestoreInput{
		Shots: empty,
		IngestIDs: []IngestID{
			{MachineID: 2, ExternalID: "a", ContentHash: hashA, ShotID: 20000001},
			{MachineID: 2, ExternalID: "a", ContentHash: hashB, ShotID: 20000002},
			{MachineID: 1, ExternalID: "b", ContentHash: hashB, ShotID: 7},
		},
	}); err != nil {
		t.Fatalf("RestoreShots with ingest rows: %v", err)
	}
	rows = readIngestIDs(t, sqlDB)
	want := []string{"1|b|" + hashB + "|7", "2|a|" + hashA + "|20000001"}
	if len(rows) != len(want) {
		t.Fatalf("after restore ingest rows = %v, want %v", rows, want)
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Fatalf("after restore ingest rows = %v, want %v", rows, want)
		}
	}

	if err := repo.RestoreShots(RestoreInput{Shots: empty, IngestIDs: []IngestID{}}); err != nil {
		t.Fatalf("RestoreShots with empty IngestIDs: %v", err)
	}
	if rows = readIngestIDs(t, sqlDB); len(rows) != 0 {
		t.Fatalf("after empty restore ingest rows = %v, want none", rows)
	}
}

// #2674: a backup without ingest ids drops the rows of the shots it removes, so
// their machine can send them again, and keeps the row of a shot that was
// already deleted before.
func TestRestoreShots_WithoutIngestIDsFreesRemovedShots(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	hash := strings.Repeat("a", 64)
	send := func(externalID string) (int64, bool) {
		t.Helper()
		id, stored, err := repo.StoreIngested(2, externalID, hash, Shot{"timestamp": float64(1700000000), "duration": float64(300), "profileName": "P"})
		if err != nil {
			t.Fatalf("StoreIngested(%s): %v", externalID, err)
		}
		return id, stored
	}
	deleted, _ := send("deleted")
	kept, _ := send("kept")
	send("removed")
	if _, err := sqlDB.Exec(`DELETE FROM shots WHERE id = ?`, deleted); err != nil {
		t.Fatalf("deleting shot: %v", err)
	}

	onlyKept := func(yield func(Shot) error) error {
		return yield(Shot{"id": float64(kept), "machineId": float64(2), "timestamp": float64(1700000000), "duration": float64(300), "profileName": "P"})
	}
	if err := repo.RestoreShots(RestoreInput{Shots: onlyKept}); err != nil {
		t.Fatalf("RestoreShots: %v", err)
	}

	for externalID, want := range map[string]bool{"deleted": false, "kept": false, "removed": true} {
		if _, stored := send(externalID); stored != want {
			t.Errorf("sending %q again: stored = %v, want %v", externalID, stored, want)
		}
	}
}

func readIngestIDs(t *testing.T, sqlDB *sql.DB) []string {
	t.Helper()
	rows, err := sqlDB.Query(`SELECT machine_id, external_id, content_hash, shot_id FROM ingest_shots ORDER BY machine_id, external_id`)
	if err != nil {
		t.Fatalf("reading ingest_shots: %v", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var machineID, shotID int64
		var externalID, contentHash string
		if err := rows.Scan(&machineID, &externalID, &contentHash, &shotID); err != nil {
			t.Fatalf("scanning ingest_shots: %v", err)
		}
		out = append(out, strconv.FormatInt(machineID, 10)+"|"+externalID+"|"+contentHash+"|"+strconv.FormatInt(shotID, 10))
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("reading ingest_shots: %v", err)
	}
	return out
}

func TestIngestIDValid(t *testing.T) {
	hash := strings.Repeat("a", 64)
	valid := []struct {
		name string
		id   IngestID
	}{
		{"machine 2", IngestID{MachineID: 2, ExternalID: "a", ContentHash: hash, ShotID: 20000001}},
		{"machine 1", IngestID{MachineID: 1, ExternalID: "shot-1", ContentHash: hash, ShotID: 1}},
	}
	for _, tc := range valid {
		t.Run("valid/"+tc.name, func(t *testing.T) {
			if !tc.id.Valid() {
				t.Errorf("%+v should be valid", tc.id)
			}
		})
	}
	invalid := []struct {
		name string
		id   IngestID
	}{
		{"machine 0", IngestID{MachineID: 0, ExternalID: "a", ContentHash: hash, ShotID: 1}},
		{"empty external id", IngestID{MachineID: 2, ExternalID: "", ContentHash: hash, ShotID: 20000001}},
		{"external id too long", IngestID{MachineID: 2, ExternalID: strings.Repeat("a", 65), ContentHash: hash, ShotID: 20000001}},
		{"control character", IngestID{MachineID: 2, ExternalID: "a\nb", ContentHash: hash, ShotID: 20000001}},
		{"short hash", IngestID{MachineID: 2, ExternalID: "a", ContentHash: strings.Repeat("a", 63), ShotID: 20000001}},
		{"uppercase hash", IngestID{MachineID: 2, ExternalID: "a", ContentHash: strings.Repeat("A", 64), ShotID: 20000001}},
		{"shot of another machine", IngestID{MachineID: 2, ExternalID: "a", ContentHash: hash, ShotID: 5}},
		{"shot at range start", IngestID{MachineID: 2, ExternalID: "a", ContentHash: hash, ShotID: 20000000}},
		{"machine id overflows", IngestID{MachineID: math.MaxInt64, ExternalID: "a", ContentHash: hash, ShotID: 20000001}},
	}
	for _, tc := range invalid {
		t.Run("invalid/"+tc.name, func(t *testing.T) {
			if tc.id.Valid() {
				t.Errorf("%+v should be invalid", tc.id)
			}
		})
	}
}
