package shots

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"unicode"
	"unicode/utf8"
)

// ErrIngestIDReused reports a firmware shot id that already names a shot with
// other content (#2602), as after a reset of the machine's own counter.
var ErrIngestIDReused = errors.New("shots: shot id already used for another shot")

// StoreIngested stores a shot a machine sent itself (#2602) and returns its
// GLP id. externalID is the firmware's id for it, contentHash identifies its
// content. A shot sent again changes nothing and returns the id it got the
// first time with stored false, also when it was deleted since.
//
// GLP numbers these shots itself, after every number the machine's range ever
// used (stored, sent or blocklisted). All of it is one transaction that starts
// with a write, so two requests at once can neither get the same number nor
// store one shot twice.
func (r *Repository) StoreIngested(machineID int64, externalID, contentHash string, shot Shot) (id int64, stored bool, err error) {
	tx, err := r.db.Begin()
	if err != nil {
		return 0, false, fmt.Errorf("shots: starting ingest: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op once committed

	res, err := tx.Exec(`INSERT INTO ingest_shots (machine_id, external_id, content_hash, shot_id) VALUES (?, ?, ?, 0)
		ON CONFLICT (machine_id, external_id) DO NOTHING`, machineID, externalID, contentHash)
	if err != nil {
		return 0, false, fmt.Errorf("shots: claiming ingest id: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return 0, false, fmt.Errorf("shots: claiming ingest id: %w", err)
	} else if n == 0 {
		var known string
		if err := tx.QueryRow(`SELECT shot_id, content_hash FROM ingest_shots WHERE machine_id = ? AND external_id = ?`,
			machineID, externalID).Scan(&id, &known); err != nil {
			return 0, false, fmt.Errorf("shots: reading ingest id: %w", err)
		}
		if known != contentHash {
			return id, false, ErrIngestIDReused
		}
		return id, false, nil
	}

	first := ToGlobalShotID(machineID, 0)
	var last int64
	if err := tx.QueryRow(`SELECT MAX(IFNULL((SELECT MAX(id) FROM shots WHERE id > ?1 AND id < ?2), ?1),
		IFNULL((SELECT MAX(shot_id) FROM ingest_shots WHERE shot_id > ?1 AND shot_id < ?2), ?1),
		IFNULL((SELECT MAX(CAST(value AS INTEGER)) FROM blocklist WHERE CAST(value AS INTEGER) > ?1 AND CAST(value AS INTEGER) < ?2), ?1))`,
		first, first+MachineIDOffset).Scan(&last); err != nil {
		return 0, false, fmt.Errorf("shots: finding the next shot number of machine %d: %w", machineID, err)
	}
	id = last + 1
	if id >= first+MachineIDOffset {
		return 0, false, fmt.Errorf("shots: machine %d has no shot number left", machineID)
	}
	var epoch, offset int64
	err = tx.QueryRow(`SELECT epoch, id_offset FROM shot_epochs WHERE machine_id = ? ORDER BY epoch DESC LIMIT 1`, machineID).Scan(&epoch, &offset)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, false, fmt.Errorf("shots: reading shot epoch of machine %d: %w", machineID, err)
	}

	shot["id"], shot["machineId"] = id, machineID
	shot["machineShotId"], shot["shotEpoch"] = id-first-offset, epoch
	row, err := shotInsertArgs(shot)
	if err != nil {
		return 0, false, err
	}
	if _, err := tx.Exec(`INSERT INTO shots (id, timestamp, duration, profile_name, data, machine_id, native_id, epoch) VALUES (?,?,?,?,?,?,?,?)`,
		row.id, row.timestamp, row.duration, row.profileName, row.data, row.machineID, row.nativeID, row.epoch); err != nil {
		return 0, false, fmt.Errorf("shots: storing ingested shot %d: %w", id, err)
	}
	if _, err := tx.Exec(`UPDATE ingest_shots SET shot_id = ? WHERE machine_id = ? AND external_id = ?`, id, machineID, externalID); err != nil {
		return 0, false, fmt.Errorf("shots: storing ingest id: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, false, fmt.Errorf("shots: committing ingested shot: %w", err)
	}
	return id, true, nil
}

// IngestIDs returns every row of the open interface's shot table, ordered by
// machine and external id. With no rows the result is an empty, non-nil slice.
func (r *Repository) IngestIDs() ([]IngestID, error) {
	rows, err := r.db.Query(`SELECT machine_id, external_id, content_hash, shot_id FROM ingest_shots ORDER BY machine_id, external_id`)
	if err != nil {
		return nil, fmt.Errorf("shots: reading ingest ids: %w", err)
	}
	defer rows.Close()

	out := []IngestID{}
	for rows.Next() {
		var id IngestID
		if err := rows.Scan(&id.MachineID, &id.ExternalID, &id.ContentHash, &id.ShotID); err != nil {
			return nil, fmt.Errorf("shots: scanning ingest id: %w", err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("shots: reading ingest ids: %w", err)
	}
	return out, nil
}

// IngestID is one row of the open interface's shot table (ingest_shots): the
// machine's own id of a shot it sent, the hash of its content and the GLP
// shot id it got. A row deliberately outlives its shot: a deleted shot sent
// again must not come back.
type IngestID struct {
	MachineID   int64  `json:"machineId"`
	ExternalID  string `json:"externalId"`
	ContentHash string `json:"contentHash"`
	ShotID      int64  `json:"shotId"`
}

// Valid reports whether id can be stored: the machine id is usable without
// overflowing the global shot id arithmetic, the external id follows the
// ingest parser's rule (1 to 64 characters, no control characters), the
// content hash is 64 lowercase hex characters and the shot id lies inside the
// machine's own range.
func (id IngestID) Valid() bool {
	if id.MachineID <= 0 || id.MachineID > math.MaxInt64/MachineIDOffset-1 {
		return false
	}
	if !validIngestExternalID(id.ExternalID) {
		return false
	}
	if len(id.ContentHash) != 64 {
		return false
	}
	for i := 0; i < len(id.ContentHash); i++ {
		c := id.ContentHash[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	first := ToGlobalShotID(id.MachineID, 0)
	return id.ShotID > first && id.ShotID < first+MachineIDOffset
}

// validIngestExternalID mirrors the ingest parser's shotId rule: 1 to 64
// characters without control characters.
func validIngestExternalID(s string) bool {
	n := utf8.RuneCountInString(s)
	if n < 1 || n > 64 {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
