package shots

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
)

// This file holds the three ShotRepository methods the backup domain's
// streaming export/import (#959) needs: a batched, keyset-scanned iterator
// that never materialises the whole shots table, a lightweight trash
// id->timestamp map, and RestoreShots — the single-transaction structured
// shots restore (wipe + upserts + annotations + trash + blocklist +
// library) that replaces backup.applyRestore's per-shot Upsert loop.

// backupShotBatch is ForEachShotForBackup's default page size — how many
// hydrated shots the keyset scan pulls per round trip. Small enough that a
// page's worth of hydrated shots is a bounded allocation regardless of
// history size, large enough that the per-query overhead stays negligible.
const backupShotBatch = 200

// ForEachShotForBackup streams every shot (trashed ones included, matching
// FindAll's scope) to fn one hydrated Shot at a time, in the same
// timestamp-ASC, id-ASC order FindAll returns — so the exported file's shot
// order is unchanged. It keyset-paginates (WHERE (timestamp > ?) OR
// (timestamp = ? AND id > ?) LIMIT batch) instead of one unbounded query,
// so peak retention is one page, not the whole table with every
// datapoints blob resident (#959). idx_shots_ts_id serves the scan.
func (r *Repository) ForEachShotForBackup(batch int, fn func(Shot) error) error {
	if batch <= 0 {
		batch = backupShotBatch
	}
	var lastTS, lastID int64
	first := true
	for {
		var (
			rows *sql.Rows
			err  error
		)
		if first {
			rows, err = r.db.Query(selectBase+` ORDER BY s.timestamp ASC, s.id ASC LIMIT ?`, batch)
		} else {
			rows, err = r.db.Query(
				selectBase+` WHERE (s.timestamp > ?) OR (s.timestamp = ? AND s.id > ?) ORDER BY s.timestamp ASC, s.id ASC LIMIT ?`,
				lastTS, lastTS, lastID, batch,
			)
		}
		if err != nil {
			return fmt.Errorf("shots: paging shots for backup: %w", err)
		}

		n := 0
		for rows.Next() {
			shot, err := hydrateRow(rows)
			if err != nil {
				rows.Close()
				return err
			}
			lastTS, _ = shot["timestamp"].(int64)
			lastID = shot.id()
			n++
			if err := fn(shot); err != nil {
				rows.Close()
				return err
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()

		first = false
		if n < batch {
			return nil
		}
	}
}

// ForEachImageRef streams (shot id, photo extension) for every shot that has
// a stored photo, trashed shots included. It reads only the id and the
// `image` field of the JSON blob via json_extract, so unlike FindAll it never
// hydrates a shot's datapoints — #1525's referenced-image set is built on the
// backup export's O(1)-memory path. fn is called once per shot that has a
// non-empty image extension.
func (r *Repository) ForEachImageRef(fn func(id int64, ext string) error) error {
	rows, err := r.db.Query(`SELECT id, json_extract(data, '$.image') FROM shots`)
	if err != nil {
		return fmt.Errorf("shots: listing image refs: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			id  int64
			ext sql.NullString
		)
		if err := rows.Scan(&id, &ext); err != nil {
			return fmt.Errorf("shots: scanning image ref: %w", err)
		}
		if !ext.Valid || ext.String == "" {
			continue
		}
		if err := fn(id, ext.String); err != nil {
			return err
		}
	}
	return rows.Err()
}

// TrashMap ports the export path's trash id->deleted_at collection without
// FindTrashed's full per-row hydration: SELECT ... FROM trash JOIN shots
// keeps FindTrashed's "only entries whose shot row still exists" semantics
// while reading two integer columns instead of every trashed shot's blob.
// Keys are the decimal shot id (the backup bundle's `trash` object keys).
func (r *Repository) TrashMap() (map[string]int64, error) {
	rows, err := r.db.Query(`SELECT t.shot_id, t.deleted_at FROM trash t JOIN shots s ON s.id = t.shot_id`)
	if err != nil {
		return nil, fmt.Errorf("shots: reading trash map: %w", err)
	}
	defer rows.Close()

	out := map[string]int64{}
	for rows.Next() {
		var id, deletedAt int64
		if err := rows.Scan(&id, &deletedAt); err != nil {
			return nil, fmt.Errorf("shots: scanning trash map row: %w", err)
		}
		out[strconv.FormatInt(id, 10)] = deletedAt
	}
	return out, rows.Err()
}

// RestoreInput is everything RestoreShots writes in one transaction. Every
// field is pre-validated/pre-resolved by the caller (internal/backup):
// Annotations holds already-schema-checked annotation objects keyed by
// decimal shot id; Trash holds resolved deleted_at millis keyed the same
// way (filtered here to ids that were actually restored); LibraryJSON is
// the marshalled library.Library blob (nil = do not touch the library);
// IngestIDs are the validated rows of the open interface's ingest_shots table
// (nil = do not touch it, non-nil — also empty — replaces it).
type RestoreInput struct {
	Shots       func(yield func(Shot) error) error
	Annotations map[string]map[string]any
	Trash       map[string]int64
	Blocklist   []string
	LibraryJSON []byte
	IngestIDs   []IngestID
}

// RestoreShots is the Option B-lite transactional structured restore
// (#959): wipe + every shot upsert + annotations + trash + blocklist +
// library-save all commit as ONE *sql.Tx, so a failure part-way through
// the shots section rolls the whole section back and leaves the
// pre-restore shots intact — the "thousands of un-transacted single-row
// INSERTs" and "half-applied shots table" problems backup.applyRestore
// had. Orders/maintenance/machines/kv restore stay their own txs (each
// already atomic on its own); cross-section atomicity is still not
// Node-identical — see internal/backup/restore.go's header.
func (r *Repository) RestoreShots(in RestoreInput) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("shots: starting restore tx: %w", err)
	}
	defer func() {
		if tx != nil {
			tx.Rollback()
		}
	}()

	var ingested []int64
	if in.IngestIDs == nil {
		if ingested, err = ingestedShotIDs(tx); err != nil {
			return err
		}
	}

	for _, stmt := range []string{
		`DELETE FROM annotations`, `DELETE FROM trash`,
		`DELETE FROM shot_score_cache`, `DELETE FROM shots`, `DELETE FROM shot_epochs`,
	} {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("shots: restore wipe (%s): %w", stmt, err)
		}
	}

	// ON CONFLICT DO UPDATE, never INSERT OR REPLACE (#1150): a backup that
	// lists the same shot id twice would otherwise delete the first row and,
	// with foreign_keys=ON, fire annotations' ON DELETE CASCADE — silently
	// dropping the annotation the first occurrence wrote. Updating in place
	// keeps one row and its annotation row.
	shotStmt, err := tx.Prepare(
		`INSERT INTO shots (id, timestamp, duration, profile_name, data, machine_id, native_id, epoch) VALUES (?,?,?,?,?,?,?,?)` +
			` ON CONFLICT(id) DO UPDATE SET timestamp=excluded.timestamp, duration=excluded.duration,` +
			` profile_name=excluded.profile_name, data=excluded.data, machine_id=excluded.machine_id,` +
			` native_id=excluded.native_id, epoch=excluded.epoch`,
	)
	if err != nil {
		return fmt.Errorf("shots: preparing restore insert: %w", err)
	}
	defer shotStmt.Close()
	annStmt, err := tx.Prepare(`INSERT OR REPLACE INTO annotations (shot_id, data) VALUES (?, ?)`)
	if err != nil {
		return fmt.Errorf("shots: preparing restore annotation insert: %w", err)
	}
	defer annStmt.Close()

	restored := map[int64]bool{}
	skippedInvalidAnnotations := 0
	if in.Shots != nil {
		err = in.Shots(func(s Shot) error {
			row, err := shotInsertArgs(s)
			if err != nil {
				return err
			}
			if _, err := shotStmt.Exec(row.id, row.timestamp, row.duration, row.profileName, row.data, row.machineID, row.nativeID, row.epoch); err != nil {
				return fmt.Errorf("shots: restoring shot %d: %w", row.id, err)
			}
			restored[row.id] = true
			if ann, ok := s["annotation"]; ok {
				annMap, _ := ann.(map[string]any)
				if annMap == nil {
					annMap = map[string]any{}
				}
				// A shot's embedded annotation skips the validation the separate
				// top-level `annotations` map gets in internal/backup. Writing it
				// raw could bring back a payload the annotation API rejects (e.g.
				// rating 9, a 5000-char note, a string beanId), which later breaks
				// views or makes the next edit of that shot fail validation. Drop
				// just the bad annotation; the shot itself is still restored.
				DropUnusableFields(annMap)
				if issues := ValidateAnnotation(annMap); len(issues) > 0 {
					skippedInvalidAnnotations++
					return nil
				}
				b, err := json.Marshal(annMap)
				if err != nil {
					return fmt.Errorf("shots: encoding restored annotation for shot %d: %w", row.id, err)
				}
				if _, err := annStmt.Exec(row.id, string(b)); err != nil {
					return fmt.Errorf("shots: restoring annotation for shot %d: %w", row.id, err)
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}

	// A backup's annotations can name a shot it does not bundle (a rating
	// left behind for a shot that was deleted before the export). The shots
	// table was just wiped and repopulated from in.Shots, so `restored` is
	// exactly the set of shots present now: an annotation outside it would
	// trip annotations' FK to shots and abort the whole restore. Skip it.
	skippedAnnotations := 0
	for idStr, m := range in.Annotations {
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			continue
		}
		if !restored[id] {
			skippedAnnotations++
			continue
		}
		b, err := json.Marshal(m)
		if err != nil {
			return fmt.Errorf("shots: encoding restored annotation %s: %w", idStr, err)
		}
		if _, err := annStmt.Exec(id, string(b)); err != nil {
			return fmt.Errorf("shots: restoring annotation %s: %w", idStr, err)
		}
	}
	if skippedAnnotations > 0 {
		log.Printf("shots: restore skipped %d annotation(s) for shots not in the backup", skippedAnnotations)
	}
	if skippedInvalidAnnotations > 0 {
		log.Printf("shots: restore skipped %d shot annotation(s) that failed validation", skippedInvalidAnnotations)
	}

	trashStmt, err := tx.Prepare(`INSERT OR REPLACE INTO trash (shot_id, deleted_at) VALUES (?, ?)`)
	if err != nil {
		return fmt.Errorf("shots: preparing restore trash insert: %w", err)
	}
	defer trashStmt.Close()
	for idStr, deletedAt := range in.Trash {
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil || !restored[id] {
			continue
		}
		if _, err := trashStmt.Exec(id, deletedAt); err != nil {
			return fmt.Errorf("shots: restoring trash entry %s: %w", idStr, err)
		}
	}

	// #2315: rebuild each machine's counter epochs from the restored shots.
	if err := rebuildShotEpochs(tx); err != nil {
		return err
	}

	if in.Blocklist != nil {
		if _, err := tx.Exec(`DELETE FROM blocklist`); err != nil {
			return fmt.Errorf("shots: clearing blocklist: %w", err)
		}
		// blocklist.value is UNIQUE, so a backup that repeats a value (or
		// bundles one already in the table) would abort the whole restore on a
		// plain INSERT. OR IGNORE keeps the first occurrence and moves on.
		blkStmt, err := tx.Prepare(`INSERT OR IGNORE INTO blocklist (value) VALUES (?)`)
		if err != nil {
			return fmt.Errorf("shots: preparing blocklist insert: %w", err)
		}
		defer blkStmt.Close()
		for _, v := range in.Blocklist {
			if _, err := blkStmt.Exec(v); err != nil {
				return fmt.Errorf("shots: restoring blocklist entry %q: %w", v, err)
			}
		}
	}

	// #2674: a backup without ingest ids leaves the table alone, except for the
	// rows of shots this restore removed: their machine could never send them
	// again. A row whose shot was already gone stays, it keeps a deleted shot
	// from coming back.
	for _, id := range ingested {
		if restored[id] {
			continue
		}
		if _, err := tx.Exec(`DELETE FROM ingest_shots WHERE shot_id = ?`, id); err != nil {
			return fmt.Errorf("shots: dropping the ingest id of removed shot %d: %w", id, err)
		}
	}

	if in.IngestIDs != nil {
		if _, err := tx.Exec(`DELETE FROM ingest_shots`); err != nil {
			return fmt.Errorf("shots: clearing ingest ids: %w", err)
		}
		// The primary key is (machine_id, external_id), so a backup that repeats
		// a key would abort the whole restore on a plain INSERT. OR IGNORE keeps
		// the first occurrence and moves on. A row whose shot is not in the backup
		// is still valid: it keeps a deleted shot from coming back.
		ingestStmt, err := tx.Prepare(`INSERT OR IGNORE INTO ingest_shots (machine_id, external_id, content_hash, shot_id) VALUES (?, ?, ?, ?)`)
		if err != nil {
			return fmt.Errorf("shots: preparing ingest id insert: %w", err)
		}
		defer ingestStmt.Close()
		for _, row := range in.IngestIDs {
			if _, err := ingestStmt.Exec(row.MachineID, row.ExternalID, row.ContentHash, row.ShotID); err != nil {
				return fmt.Errorf("shots: restoring ingest id %q: %w", row.ExternalID, err)
			}
		}
	}

	if in.LibraryJSON != nil {
		if _, err := tx.Exec(
			`INSERT OR REPLACE INTO library (key, data) VALUES ('main', ?)`, string(in.LibraryJSON),
		); err != nil {
			return fmt.Errorf("shots: restoring library: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("shots: committing restore: %w", err)
	}
	tx = nil
	return nil
}

// ingestedShotIDs lists the stored shots that came in through the open interface.
func ingestedShotIDs(tx *sql.Tx) ([]int64, error) {
	rows, err := tx.Query(`SELECT shot_id FROM ingest_shots WHERE shot_id IN (SELECT id FROM shots)`)
	if err != nil {
		return nil, fmt.Errorf("shots: reading ingested shots: %w", err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("shots: reading ingested shots: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// rebuildShotEpochs refills shot_epochs from the restored shots (#2315). A
// shot of epoch > 0 sits at its native id plus the epoch's offset, so the
// offset is its GLP number minus its native id; older backups have only
// epoch-0 shots and leave the table empty. A backup is user data, so an
// epoch is kept only when all its shots agree on one offset and that offset
// is at or above every GLP number of the machine's kept earlier epochs: then
// the sync can never number a new shot onto an older one. The first epoch
// that fails drops itself and every later epoch of that machine; their shots
// keep their ids and become first-counter shots (epoch 0, native id = GLP
// number, the fallback shotInsertArgs applies to an unusable machineShotId).
// Epoch numbers may have gaps: an epoch whose every shot was deleted is not
// in the backup.
//
// A drop after a kept epoch > 0 leaves that epoch current, and the reset
// probe and MaxNativeShotID only read the current epoch, so the moved shots'
// higher GLP numbers would be invisible: the next sync could number new
// shots onto them and Upsert would overwrite them. The restore therefore
// opens one empty epoch above every restored epoch of that machine, with the
// machine's highest restored GLP number as offset: its first new shot is
// offset+1, above every restored id. When no epoch > 0 is kept, epoch 0 stays
// current and its maximum already covers the moved shots.
func rebuildShotEpochs(tx *sql.Tx) error {
	type epochStats struct{ machineID, epoch, minOffset, maxOffset, maxNumber int64 }
	rows, err := tx.Query(`SELECT machine_id, epoch, MIN(` + glpShotNumberSQL + ` - native_id), MAX(` + glpShotNumberSQL + ` - native_id), MAX(` + glpShotNumberSQL + `)
		  FROM shots WHERE native_id IS NOT NULL
		 GROUP BY machine_id, epoch ORDER BY machine_id, epoch`)
	if err != nil {
		return fmt.Errorf("shots: reading restored shot epochs: %w", err)
	}
	var stats []epochStats
	for rows.Next() {
		var e epochStats
		if err := rows.Scan(&e.machineID, &e.epoch, &e.minOffset, &e.maxOffset, &e.maxNumber); err != nil {
			rows.Close()
			return fmt.Errorf("shots: reading restored shot epochs: %w", err)
		}
		stats = append(stats, e)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("shots: reading restored shot epochs: %w", err)
	}
	rows.Close()

	// highest holds the highest GLP number of each machine's kept epochs and
	// maxGLP that of all its restored shots; maxEpoch is its highest restored
	// epoch, keptAboveZero whether it kept one above 0.
	highest := map[int64]int64{}
	maxGLP := map[int64]int64{}
	maxEpoch := map[int64]int64{}
	keptAboveZero := map[int64]bool{}
	dropped := map[int64]bool{}
	var droppedOrder []int64
	for _, e := range stats {
		if e.maxNumber > maxGLP[e.machineID] {
			maxGLP[e.machineID] = e.maxNumber
		}
		if e.epoch > maxEpoch[e.machineID] {
			maxEpoch[e.machineID] = e.epoch
		}
		if dropped[e.machineID] {
			continue
		}
		if e.epoch == 0 {
			highest[e.machineID] = e.maxNumber
			continue
		}
		if e.minOffset != e.maxOffset || e.minOffset < highest[e.machineID] {
			droppedOrder = append(droppedOrder, e.machineID)
			dropped[e.machineID] = true
			log.Printf("shots: restore: dropped counter epoch %d of machine %d and every later one (offsets %d..%d, earlier shots up to %d) — their shots keep their ids as first-counter shots; if the machine still counts in a dropped epoch, the next sync imports them again under new ids", e.epoch, e.machineID, e.minOffset, e.maxOffset, highest[e.machineID])
			if _, err := tx.Exec(`UPDATE shots SET epoch = 0, native_id = `+glpShotNumberSQL+` WHERE machine_id = ? AND epoch >= ?`, e.machineID, e.epoch); err != nil {
				return fmt.Errorf("shots: dropping restored shot epoch %d of machine %d: %w", e.epoch, e.machineID, err)
			}
			continue
		}
		if _, err := tx.Exec(`INSERT INTO shot_epochs (machine_id, epoch, id_offset) VALUES (?, ?, ?)`, e.machineID, e.epoch, e.minOffset); err != nil {
			return fmt.Errorf("shots: rebuilding shot epoch %d of machine %d: %w", e.epoch, e.machineID, err)
		}
		highest[e.machineID] = e.maxNumber
		keptAboveZero[e.machineID] = true
	}

	for _, machineID := range droppedOrder {
		if !keptAboveZero[machineID] {
			// Epoch 0 is current; its maximum already covers the moved shots.
			continue
		}
		epoch, offset := maxEpoch[machineID]+1, maxGLP[machineID]
		if _, err := tx.Exec(`INSERT INTO shot_epochs (machine_id, epoch, id_offset) VALUES (?, ?, ?)`, machineID, epoch, offset); err != nil {
			return fmt.Errorf("shots: starting shot epoch %d of machine %d after a dropped one: %w", epoch, machineID, err)
		}
		log.Printf("shots: restore: machine %d continues in new epoch %d at %d, above every restored shot", machineID, epoch, offset)
	}
	return nil
}
