package backup

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

func ingestTestHash(r rune) string { return strings.Repeat(string(r), 64) }

func ingestTestShot(id int64) shots.Shot {
	return shots.Shot{
		"id": float64(id), "machineId": float64(2), "timestamp": float64(1700000000),
		"duration": float64(30000), "profileName": "Ingest Profile",
	}
}

func ingestRows(t *testing.T, sqlDB *sql.DB) []string {
	t.Helper()
	rows, err := sqlDB.Query(`SELECT machine_id, external_id, content_hash, shot_id FROM ingest_shots ORDER BY machine_id, external_id`)
	if err != nil {
		t.Fatalf("reading ingest_shots: %v", err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var machineID, shotID int64
		var externalID, contentHash string
		if err := rows.Scan(&machineID, &externalID, &contentHash, &shotID); err != nil {
			t.Fatalf("scanning ingest_shots: %v", err)
		}
		out = append(out, fmt.Sprintf("%d|%s|%s|%d", machineID, externalID, contentHash, shotID))
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("reading ingest_shots: %v", err)
	}
	return out
}

func bundleWithShotsAndIngest(t *testing.T, shotID int64, ingest any) map[string]any {
	t.Helper()
	b := map[string]any{
		"glp_backup": true,
		"sections":   []any{"shots"},
		"shots": []any{
			map[string]any{"id": float64(shotID), "machineId": float64(2), "timestamp": float64(1700000000), "duration": float64(30000), "profileName": "Ingest Profile"},
		},
	}
	if ingest != nil {
		b["ingest_shots"] = ingest
	}
	return b
}

func TestRestore_IngestIDsKeepDuplicates(t *testing.T) {
	h, deps, _ := newTestHandlers(t)
	mux := newMux(h)
	hash := ingestTestHash('a')

	row := map[string]any{"machineId": float64(2), "externalId": "ext-1", "contentHash": hash, "shotId": float64(20000001)}
	rec := doJSON(t, mux, http.MethodPost, "/api/restore", mustMarshal(t, bundleWithShotsAndIngest(t, 20000001, []any{row})))
	if rec.Code != http.StatusOK {
		t.Fatalf("restore status = %d; body=%s", rec.Code, rec.Body.String())
	}

	id, stored, err := deps.ShotsRepo.StoreIngested(2, "ext-1", hash, ingestTestShot(0))
	if err != nil || stored || id != 20000001 {
		t.Fatalf("StoreIngested(same) = (%d, %v, %v), want (20000001, false, nil)", id, stored, err)
	}

	_, _, err = deps.ShotsRepo.StoreIngested(2, "ext-1", ingestTestHash('b'), ingestTestShot(0))
	if !errors.Is(err, shots.ErrIngestIDReused) {
		t.Fatalf("StoreIngested(reused id, other hash) err = %v, want ErrIngestIDReused", err)
	}

	id, stored, err = deps.ShotsRepo.StoreIngested(2, "ext-2", ingestTestHash('b'), ingestTestShot(0))
	if err != nil || !stored || id != 20000002 {
		t.Fatalf("StoreIngested(new id) = (%d, %v, %v), want (20000002, true, nil)", id, stored, err)
	}
}

func TestRestore_IngestIDsSkipUnusable(t *testing.T) {
	h, _, sqlDB := newTestHandlers(t)
	mux := newMux(h)
	good := map[string]any{"machineId": float64(2), "externalId": "ext-good", "contentHash": ingestTestHash('a'), "shotId": float64(20000001)}
	bundle := bundleWithShotsAndIngest(t, 20000001, []any{
		"not an object",
		map[string]any{"machineId": float64(2), "externalId": "ext-nohash", "shotId": float64(20000001)},
		map[string]any{"machineId": float64(2), "externalId": "ext-foreign", "contentHash": ingestTestHash('c'), "shotId": float64(5)},
		good,
	})
	rec := doJSON(t, mux, http.MethodPost, "/api/restore", mustMarshal(t, bundle))
	if rec.Code != http.StatusOK {
		t.Fatalf("restore status = %d; body=%s", rec.Code, rec.Body.String())
	}
	got := ingestRows(t, sqlDB)
	if len(got) != 1 || got[0] != "2|ext-good|"+ingestTestHash('a')+"|20000001" {
		t.Fatalf("ingest rows after restore = %v, want only the good row", got)
	}

	// A bundle whose ingest_shots holds only broken entries leaves the table alone.
	onlyBroken := bundleWithShotsAndIngest(t, 20000001, []any{map[string]any{"machineId": float64(2), "externalId": "ext-foreign", "contentHash": ingestTestHash('c'), "shotId": float64(5)}})
	rec = doJSON(t, mux, http.MethodPost, "/api/restore", mustMarshal(t, onlyBroken))
	if rec.Code != http.StatusOK {
		t.Fatalf("restore (all broken) status = %d; body=%s", rec.Code, rec.Body.String())
	}
	if got = ingestRows(t, sqlDB); len(got) != 1 || got[0] != "2|ext-good|"+ingestTestHash('a')+"|20000001" {
		t.Fatalf("ingest rows after all-broken restore = %v, want the previous row kept", got)
	}
}

func TestRestore_WithoutIngestIDs(t *testing.T) {
	h, _, sqlDB := newTestHandlers(t)
	mux := newMux(h)
	if _, err := sqlDB.Exec(`INSERT INTO ingest_shots (machine_id, external_id, content_hash, shot_id) VALUES (2, 'kept', ?, 20000005)`, ingestTestHash('d')); err != nil {
		t.Fatalf("seeding ingest row: %v", err)
	}
	rec := doJSON(t, mux, http.MethodPost, "/api/restore", mustMarshal(t, bundleWithShotsAndIngest(t, 20000001, nil)))
	if rec.Code != http.StatusOK {
		t.Fatalf("restore status = %d; body=%s", rec.Code, rec.Body.String())
	}
	got := ingestRows(t, sqlDB)
	if len(got) != 1 || got[0] != "2|kept|"+ingestTestHash('d')+"|20000005" {
		t.Fatalf("ingest rows after restore without key = %v, want the existing row kept", got)
	}
}
