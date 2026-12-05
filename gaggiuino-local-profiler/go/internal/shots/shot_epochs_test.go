package shots

import (
	"bytes"
	"database/sql"
	"fmt"
	"log"
	"strings"
	"testing"
)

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
