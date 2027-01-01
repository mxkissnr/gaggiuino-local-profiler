package shots

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"strings"
	"sync"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/img"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/jsnum"
)

// Repository is the SQL DB access for shots, annotations and the related
// trash/blocklist tables. It grew with the domains that needed it: the
// machineId-scoped variants, FindAll, GetAnnotatedDoses, GetAnnotation,
// GetLatestID, MaxNativeShotID and Upsert serve the orders/maintenance/backup
// domains and internal/system's shot-history sync, and Count (#901) serves
// GET /api/status's shotCount.
type Repository struct {
	db *sql.DB
}

// NewRepository wraps an already-open *sql.DB (see internal/db.Open).
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// FindByID returns the hydrated shot, or (nil, nil) — not an error — when no
// such shot exists.
func (r *Repository) FindByID(id int64) (Shot, error) {
	row := r.db.QueryRow(selectBase+` WHERE s.id = ?`, id)
	shot, err := hydrateRow(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("shots: finding shot %d: %w", id, err)
	}
	return shot, nil
}

// FindAllExcludingTrash returns every non-trashed shot (no machineId filter —
// see the type doc comment), ordered by timestamp ASC.
func (r *Repository) FindAllExcludingTrash() ([]Shot, error) {
	rows, err := r.db.Query(selectBase + ` WHERE s.id NOT IN (SELECT shot_id FROM trash) ORDER BY s.timestamp ASC`)
	if err != nil {
		return nil, fmt.Errorf("shots: listing shots: %w", err)
	}
	defer rows.Close()

	var out []Shot
	for rows.Next() {
		shot, err := hydrateRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, shot)
	}
	return out, rows.Err()
}

// FindLastExcludingTrash returns the single newest non-trashed shot. The
// list-based equivalent (findAllExcludingTrash, ORDER BY timestamp ASC) would
// keep the list's last element: greatest timestamp and, on a tie, the row
// SQLite returned last for that ASC scan (greatest id) — so the single-row
// query is ORDER BY s.timestamp DESC, s.id DESC LIMIT 1, the same ordering
// GetLatestID uses. Hydrates one row instead of the whole history (#951).
// Returns (nil, nil) when there are no shots.
func (r *Repository) FindLastExcludingTrash() (Shot, error) {
	row := r.db.QueryRow(selectBase + ` WHERE s.id NOT IN (SELECT shot_id FROM trash) ORDER BY s.timestamp DESC, s.id DESC LIMIT 1`)
	shot, err := hydrateRow(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("shots: finding last shot: %w", err)
	}
	return shot, nil
}

// CountExcludingTrashBetween counts the non-trashed shots (every machine)
// whose timestamp column lies in [fromSec, toSec) — the shotsToday count
// GET /shots.json reports (#1616). One indexed range COUNT.
func (r *Repository) CountExcludingTrashBetween(fromSec, toSec int64) (int, error) {
	var n int
	if err := r.db.QueryRow(
		`SELECT COUNT(*) FROM shots WHERE timestamp >= ? AND timestamp < ? AND id NOT IN (SELECT shot_id FROM trash)`,
		fromSec, toSec,
	).Scan(&n); err != nil {
		return 0, fmt.Errorf("shots: counting shots in range: %w", err)
	}
	return n, nil
}

// FindAllExcludingTrashByMachine returns every non-trashed shot for one
// machine. Only tests use it, as the full-history reference for the cached
// grind advice.
func (r *Repository) FindAllExcludingTrashByMachine(machineID int64) ([]Shot, error) {
	rows, err := r.db.Query(
		selectBase+` WHERE s.machine_id = ? AND s.id NOT IN (SELECT shot_id FROM trash) ORDER BY s.timestamp ASC`,
		machineID,
	)
	if err != nil {
		return nil, fmt.Errorf("shots: listing shots for machine %d: %w", machineID, err)
	}
	defer rows.Close()

	var out []Shot
	for rows.Next() {
		shot, err := hydrateRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, shot)
	}
	return out, rows.Err()
}

// FindAll returns every shot including trashed ones (no machineId filter),
// ordered by timestamp ASC. Used by the backup domain's export, which needs
// the trashed shots' full payloads too — see internal/backup/doc.go.
func (r *Repository) FindAll() ([]Shot, error) {
	rows, err := r.db.Query(selectBase + ` ORDER BY s.timestamp ASC`)
	if err != nil {
		return nil, fmt.Errorf("shots: listing all shots: %w", err)
	}
	defer rows.Close()

	var out []Shot
	for rows.Next() {
		shot, err := hydrateRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, shot)
	}
	return out, rows.Err()
}

// AnnotatedDose is one lightweight (coffee, beanId, dose, timestamp) tuple for
// bean-consumption math, avoiding hydrating full shot payloads just to sum
// annotated doses.
type AnnotatedDose struct {
	Coffee    string
	BeanID    *int64
	Dose      *float64
	Timestamp int64
	// FrozenPortionID is the frozen portion the dose came from, 0 for none; a
	// mixed shot has none.
	FrozenPortionID int64
}

// GetAnnotatedDoses returns the annotated-dose tuples used by the
// library/orders domains' bean-stock math (computeBeanRemaining,
// getActiveBeans).
//
// A mixed shot (#1837) yields one tuple per bean-mix part, each carrying its
// own grams as the dose, and its top-level dose is NOT also emitted — the parts
// already account for the whole shot, so adding the total would count it twice.
// Every other annotated shot yields exactly the single tuple it always did.
func (r *Repository) GetAnnotatedDoses() ([]AnnotatedDose, error) {
	rows, err := r.db.Query(`
		SELECT json_extract(a.data, '$.coffee')   AS coffee,
		       json_extract(a.data, '$.beanId')   AS beanId,
		       json_extract(a.data, '$.dose')     AS dose,
		       json_extract(a.data, '$.beanMix')  AS beanMix,
		       json_extract(a.data, '$.frozenPortionId') AS frozenPortionId,
		       s.timestamp                        AS timestamp
		FROM annotations a JOIN shots s ON s.id = a.shot_id
		WHERE (json_extract(a.data, '$.coffee') IS NOT NULL
		    OR json_extract(a.data, '$.beanMix') IS NOT NULL)
		  AND s.id NOT IN (SELECT shot_id FROM trash)
	`)
	if err != nil {
		return nil, fmt.Errorf("shots: listing annotated doses: %w", err)
	}
	defer rows.Close()

	var out []AnnotatedDose
	for rows.Next() {
		var (
			coffee    sql.NullString
			beanID    sql.NullInt64
			dose      any
			beanMix   sql.NullString
			portion   any
			timestamp int64
		)
		if err := rows.Scan(&coffee, &beanID, &dose, &beanMix, &portion, &timestamp); err != nil {
			return nil, fmt.Errorf("shots: scanning annotated dose: %w", err)
		}
		if beanMix.Valid {
			if parts := rawBeanMixParts(beanMix.String); len(parts) >= minBeanMixParts {
				for _, part := range parts {
					grams := part.Grams
					out = append(out, AnnotatedDose{Coffee: part.Coffee, BeanID: part.BeanID, Dose: &grams, Timestamp: timestamp})
				}
				continue
			}
		}
		d := AnnotatedDose{Coffee: coffee.String, Timestamp: timestamp}
		if n, ok := portion.(int64); ok {
			portion = float64(n)
		}
		d.FrozenPortionID = annotationID(portion)
		if beanID.Valid {
			v := beanID.Int64
			d.BeanID = &v
		}
		// A dose that is no number counts as none: one bad value must not fail
		// every page that needs the bean stock.
		if raw, ok := dose.([]byte); ok {
			dose = string(raw)
		}
		if n, ok := dose.(int64); ok {
			dose = float64(n)
		}
		if v, ok := jsnum.ParseFloat(dose); ok && v > 0 {
			d.Dose = &v
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// rawBeanMixParts decodes a json_extract'd `beanMix` value into its usable
// parts; anything unparseable yields nil so the caller falls back to the
// single-bean tuple.
func rawBeanMixParts(raw string) []BeanMixPart {
	var decoded any
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		return nil
	}
	return beanMixParts(decoded)
}

// Light reads (#1616) select a shot's timestamp and annotation straight
// from SQL instead of hydrating it. The timestamp is always the column: a
// legacy data blob carrying its own top-level "timestamp" key no longer
// hides the shot from these reads (on a hydrated shot that key replaces the
// int64 column with a decoded JSON value, so an int64 read used to yield 0
// — a bug, not behaviour to keep). The annotation keeps hydration's source:
// the annotations row, else the blob's own "annotation" key (a legacy shot
// with no annotations row); the instr() pre-check keeps the JSON parse off
// blobs that cannot hold that key.
const hydratedAnnotationSQL = `CASE WHEN a.shot_id IS NOT NULL THEN a.data
	WHEN instr(s.data, '"annotation"') > 0 THEN s.data -> '$.annotation' END`

// TimestampsExcludingTrash returns every non-trashed shot's timestamp
// column, in FindAllExcludingTrash's order — the light read for
// the maintenance stats, which only count shots newer than a task's last
// date (#1616).
func (r *Repository) TimestampsExcludingTrash() ([]int64, error) {
	return r.timestamps(``)
}

// TimestampsExcludingTrashByMachine is TimestampsExcludingTrash scoped to
// one machine, matching FindAllExcludingTrashByMachine's filter.
func (r *Repository) TimestampsExcludingTrashByMachine(machineID int64) ([]int64, error) {
	return r.timestamps(` AND s.machine_id = ?`, machineID)
}

func (r *Repository) timestamps(filter string, args ...any) ([]int64, error) {
	rows, err := r.db.Query(`SELECT s.timestamp FROM shots s WHERE s.id NOT IN (SELECT shot_id FROM trash)`+
		filter+` ORDER BY s.timestamp ASC`, args...)
	if err != nil {
		return nil, fmt.Errorf("shots: listing shot timestamps: %w", err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var ts int64
		if err := rows.Scan(&ts); err != nil {
			return nil, fmt.Errorf("shots: scanning shot timestamp: %w", err)
		}
		out = append(out, ts)
	}
	return out, rows.Err()
}

// CountExcludingTrash counts the non-trashed shots pulled up to untilSec (Unix
// seconds) on one machine, or on every machine when machineID is 0.
func (r *Repository) CountExcludingTrash(machineID, untilSec int64) (int, error) {
	var n int
	if err := r.db.QueryRow(`SELECT COUNT(*) FROM shots WHERE id NOT IN (SELECT shot_id FROM trash)
		AND timestamp <= ? AND (? = 0 OR machine_id = ?)`, untilSec, machineID, machineID).Scan(&n); err != nil {
		return 0, fmt.Errorf("shots: counting non-trashed shots: %w", err)
	}
	return n, nil
}

// GrinderUse is one non-trashed shot's grinder-wear input, read without
// hydrating the shot (#1616): the values the library's burr-wear computation
// reads, plus the shot's recipe link, so GET /api/library needs one read of
// the history for both (#2480).
type GrinderUse struct {
	// ShotID is the shot's id column.
	ShotID int64
	// Timestamp is the shot's timestamp column.
	Timestamp int64
	// Grinder is the annotation's "grinder" when that is a JSON string,
	// else "".
	Grinder string
	// GrinderID is the annotation's stored library grinder id (#2328), 0
	// when it stores none.
	GrinderID int64
	// Dose is the annotation's "dose" as decoded JSON (nil when absent).
	Dose any
	// RecipeID is the annotation's "recipeId" as decoded JSON (nil when
	// absent); the library decides which values are an id.
	RecipeID any
}

// GrinderUses returns every non-trashed shot's GrinderUse — the
// SQL-aggregate replacement for hydrating the whole history just to fold
// each grinder's wear (GET /api/library, the MCP get_library tool). Rows
// come in FindAllExcludingTrash's order: the wear sums doses as float64,
// and a different summation order can change the rounded gram total.
func (r *Repository) GrinderUses() ([]GrinderUse, error) {
	rows, err := r.db.Query(`
		SELECT s.id, s.timestamp,
		       json_extract(` + hydratedAnnotationSQL + `, '$.grinder', '$.dose', '$.grinderId', '$.recipeId')
		FROM shots s LEFT JOIN annotations a ON a.shot_id = s.id
		WHERE s.id NOT IN (SELECT shot_id FROM trash)
		ORDER BY s.timestamp ASC`)
	if err != nil {
		return nil, fmt.Errorf("shots: listing grinder uses: %w", err)
	}
	defer rows.Close()

	var out []GrinderUse
	for rows.Next() {
		var u GrinderUse
		var values sql.NullString
		if err := rows.Scan(&u.ShotID, &u.Timestamp, &values); err != nil {
			return nil, fmt.Errorf("shots: scanning grinder use: %w", err)
		}
		if v, _ := decodeJSONValue(values).([]any); len(v) == 4 {
			u.Grinder, _ = v[0].(string)
			u.Dose = v[1]
			u.GrinderID = annotationID(v[2])
			u.RecipeID = v[3]
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// GetAnnotation returns the raw stored annotation object, or {} if none
// exists — the read half of UpdateAnnotationWithStock's locked read-modify-write (see
// its doc comment), which merges onto whatever annotation already exists
// rather than overwriting it wholesale.
func (r *Repository) GetAnnotation(shotID int64) (map[string]any, error) {
	var raw string
	err := r.db.QueryRow(`SELECT data FROM annotations WHERE shot_id = ?`, shotID).Scan(&raw)
	if err == sql.ErrNoRows {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("shots: reading annotation for shot %d: %w", shotID, err)
	}
	var ann map[string]any
	if err := json.Unmarshal([]byte(raw), &ann); err != nil {
		return nil, fmt.Errorf("shots: decoding annotation for shot %d: %w", shotID, err)
	}
	if ann == nil {
		ann = map[string]any{}
	}
	return ann, nil
}

// GetLatestUnorderedID returns the newest shot id that no order has claimed yet
// (no orderedBy.orderId in its annotation), so two orders never share one shot
// and the second does not overwrite the first one's customer. It is extended with a sinceSec lower bound
// (#1197). machineID == 0 means global latest, across every machine; a
// positive machineID scopes to that one machine. When sinceSec > 0 only shots
// whose Unix-seconds timestamp is at or after it are considered — order
// fulfillment uses this so a completed order is not matched to an unrelated
// older shot. sinceSec == 0 means no time filter. ok is false when there is no
// matching shot.
func (r *Repository) GetLatestUnorderedID(machineID, sinceSec int64) (id int64, ok bool, err error) {
	// Only literal SQL fragments (never caller input) are concatenated; the
	// machineID/sinceSec values ride along as bound args.
	var conds []string
	var args []any
	if machineID != 0 {
		conds = append(conds, "machine_id = ?")
		args = append(args, machineID)
	}
	if sinceSec > 0 {
		conds = append(conds, "timestamp >= ?")
		args = append(args, sinceSec)
	}
	conds = append(conds, "id NOT IN (SELECT shot_id FROM trash)",
		"id NOT IN (SELECT shot_id FROM annotations WHERE json_valid(data) AND json_extract(data, '$.orderedBy.orderId') IS NOT NULL)")
	query := "SELECT id FROM shots WHERE " + strings.Join(conds, " AND ") +
		" ORDER BY timestamp DESC, id DESC LIMIT 1"
	row := r.db.QueryRow(query, args...)
	if err := row.Scan(&id); err == sql.ErrNoRows {
		return 0, false, nil
	} else if err != nil {
		return 0, false, fmt.Errorf("shots: getting latest id: %w", err)
	}
	return id, true, nil
}

// MaxNativeShotID returns the highest native id stored for the machine in
// its current counter epoch (#2315: the highest epoch in shot_epochs, 0 when
// the counter was never reset) — the number the sync loop catches up from.
// #341: scoped to one machine so another machine's ids can't inflate it.
// #719: also excludes any id outside that machine's own window even if it's
// (wrongly) filed under this machine — a corrupt/pre-existing row must never
// poison the max the sync loop catches up from.
//
// Trashed rows are deliberately INCLUDED here (#1150). A trashed id already
// exists locally, so it must never count as "missing" and be re-fetched on
// every sync; excluding trashed rows would leave the starting point one too low
// whenever the newest shot was in the trash. Returns 0 when the machine has no
// qualifying shots yet.
func (r *Repository) MaxNativeShotID(machineID int64) (int64, error) {
	var maxID sql.NullInt64
	err := r.db.QueryRow(`
		SELECT MAX(native_id) FROM shots
		 WHERE machine_id = ? AND native_id > 0 AND native_id < ?
		   AND epoch = (SELECT IFNULL(MAX(epoch), 0) FROM shot_epochs WHERE machine_id = ?)`,
		machineID, MachineIDOffset, machineID,
	).Scan(&maxID)
	if err != nil {
		return 0, fmt.Errorf("shots: getting max native id: %w", err)
	}
	if !maxID.Valid {
		return 0, nil
	}
	return maxID.Int64, nil
}

// ShotEpoch is one stretch of a machine's shot counter (#2315). Epoch 0 is
// the machine's first counter (offset 0, no shot_epochs row); each detected
// counter reset starts the next epoch, whose shots get the global id
// ToGlobalShotID(machineID, nativeID+Offset).
type ShotEpoch struct {
	Epoch  int64
	Offset int64
}

// CurrentShotEpoch returns the machine's newest counter epoch.
func (r *Repository) CurrentShotEpoch(machineID int64) (ShotEpoch, error) {
	var e ShotEpoch
	err := r.db.QueryRow(`SELECT epoch, id_offset FROM shot_epochs WHERE machine_id = ? ORDER BY epoch DESC LIMIT 1`, machineID).Scan(&e.Epoch, &e.Offset)
	if err == sql.ErrNoRows {
		return ShotEpoch{}, nil
	}
	if err != nil {
		return ShotEpoch{}, fmt.Errorf("shots: reading shot epoch of machine %d: %w", machineID, err)
	}
	return e, nil
}

// StartShotEpoch records a counter reset: the machine's next epoch, whose
// native ids continue after offset.
func (r *Repository) StartShotEpoch(machineID, offset int64) (ShotEpoch, error) {
	cur, err := r.CurrentShotEpoch(machineID)
	if err != nil {
		return ShotEpoch{}, err
	}
	next := ShotEpoch{Epoch: cur.Epoch + 1, Offset: offset}
	if _, err := r.db.Exec(`INSERT INTO shot_epochs (machine_id, epoch, id_offset) VALUES (?, ?, ?)`, machineID, next.Epoch, next.Offset); err != nil {
		return ShotEpoch{}, fmt.Errorf("shots: starting shot epoch %d of machine %d: %w", next.Epoch, machineID, err)
	}
	return next, nil
}

// StoredShotAtOrBelow returns the native id and timestamp of the machine's
// stored shot with the highest native id <= native in the given epoch
// (trashed shots included). ok is false when there is none. The sync
// compares it with the machine's shot of that native id to tell a counter
// reset from deleted newest shots (#2315).
func (r *Repository) StoredShotAtOrBelow(machineID, epoch, native int64) (nativeID, timestamp int64, ok bool, err error) {
	err = r.db.QueryRow(`
		SELECT native_id, timestamp FROM shots
		 WHERE machine_id = ? AND epoch = ? AND native_id > 0 AND native_id <= ?
		 ORDER BY native_id DESC LIMIT 1`, machineID, epoch, native).Scan(&nativeID, &timestamp)
	if err == sql.ErrNoRows {
		return 0, 0, false, nil
	}
	if err != nil {
		return 0, 0, false, fmt.Errorf("shots: reading stored shot of machine %d at or below %d: %w", machineID, native, err)
	}
	return nativeID, timestamp, true, nil
}

// NewestStoredTimestamp returns the highest timestamp of the machine's
// stored shots in the given epoch (trashed shots included), 0 when there is
// none. The sync's counter-reset time rule compares the machine's shots with
// it, not with the shot at the highest number, whose clock may be wrong
// (#2315).
func (r *Repository) NewestStoredTimestamp(machineID, epoch int64) (int64, error) {
	var ts sql.NullInt64
	err := r.db.QueryRow(`
		SELECT MAX(timestamp) FROM shots
		 WHERE machine_id = ? AND epoch = ? AND native_id > 0`, machineID, epoch).Scan(&ts)
	if err != nil {
		return 0, fmt.Errorf("shots: reading newest stored timestamp of machine %d: %w", machineID, err)
	}
	return ts.Int64, nil
}

// Count is a plain `SELECT COUNT(*) FROM shots`, deliberately including
// trashed rows (no `NOT IN (SELECT shot_id FROM trash)` filter, unlike
// FindAllExcludingTrash). GET /api/status's shotCount field (#901), the
// maintenance log's shared-equipment shot count and the demo-mode
// emptiness check use it.
func (r *Repository) Count() (int, error) {
	var n int
	if err := r.db.QueryRow(`SELECT COUNT(*) FROM shots`).Scan(&n); err != nil {
		return 0, fmt.Errorf("shots: counting: %w", err)
	}
	return n, nil
}

// Upsert writes the shots row (and, if the shot object carries an `annotation`
// key, the annotations row too) straight from a sync-pulled or
// restored/imported shot object. Its statement must never go back to INSERT OR
// REPLACE (#1150) — see the inline comment on the Exec below.
// ownerMachineID gives a shot with no explicit machineId machine 1 by default.
// The ownerOfShotId inference (#719) isn't implemented (it needs
// internal/machines' MACHINE_ID_OFFSET arithmetic, out of scope here); that
// fallback is not expected to be reached in practice, because every backup the
// restore path handles was itself exported by an app version that always wrote
// machineId.
func (r *Repository) Upsert(shot Shot) error {
	row, err := shotInsertArgs(shot)
	if err != nil {
		return err
	}
	// ON CONFLICT DO UPDATE, never INSERT OR REPLACE (#1150): a REPLACE
	// deletes the conflicting row first, and with foreign_keys=ON that
	// fires annotations' ON DELETE CASCADE, silently wiping the shot's
	// annotation even when the incoming payload carries none. The sync
	// loops re-upsert shots that may already be annotated, so REPLACE here
	// was real, repeating data loss.
	if _, err := r.db.Exec(
		`INSERT INTO shots (id, timestamp, duration, profile_name, data, machine_id, native_id, epoch) VALUES (?,?,?,?,?,?,?,?)`+
			` ON CONFLICT(id) DO UPDATE SET timestamp=excluded.timestamp, duration=excluded.duration,`+
			` profile_name=excluded.profile_name, data=excluded.data, machine_id=excluded.machine_id,`+
			` native_id=excluded.native_id, epoch=excluded.epoch`,
		row.id, row.timestamp, row.duration, row.profileName, row.data, row.machineID, row.nativeID, row.epoch,
	); err != nil {
		return fmt.Errorf("shots: upserting shot %d: %w", row.id, err)
	}
	// A re-synced shot can keep the same data length and timestamp while its
	// values (or duration) change — the SQL fingerprint the page query
	// recomputes would then still match, so drop the cached score outright
	// rather than let it serve the old one (#1609). Same reason saveAnnotation
	// invalidates on an annotation write.
	r.InvalidateScoreCache(row.id)
	if ann, ok := shot["annotation"]; ok {
		annMap, _ := ann.(map[string]any)
		if annMap == nil {
			annMap = map[string]any{}
		}
		if err := r.SaveAnnotation(row.id, annMap); err != nil {
			return err
		}
	}
	return nil
}

// shotInsertRow is the fixed-column shape shotInsertArgs extracts from a
// restored/imported Shot object for the shots-table INSERT.
type shotInsertRow struct {
	id          int64
	timestamp   int64
	duration    any
	profileName any
	data        string
	machineID   int64
	nativeID    int64
	epoch       int64
}

// TimestampOf reads a shot's timestamp the one way GLP stores it: a JSON
// number (float64 from encoding/json) or an int64 (a shot built in-process).
// Anything else, a numeric string included, is 0. The sync's counter-reset
// probe reads the machine's shot with it too, so the machine's and the
// stored timestamp always come from the same parser (#2315).
func TimestampOf(shot Shot) int64 {
	switch t := shot["timestamp"].(type) {
	case int64:
		return t
	case float64:
		return int64(t)
	}
	return 0
}

// shotInsertArgs is Upsert's field-extraction logic, factored out so both
// Upsert and RestoreShots build the shots-row column values the same way.
// jsonInt tolerates BOTH shapes a caller can hand it: an int64 (a Shot
// built in-process, e.g. by hydrateRow) or a float64 (a Shot decoded
// straight from JSON by encoding/json, which never produces int64 for a
// bare `any` destination — the shape every restore/import caller has).
func shotInsertArgs(shot Shot) (shotInsertRow, error) {
	jsonInt := func(v any) (int64, bool) {
		switch t := v.(type) {
		case int64:
			return t, true
		case float64:
			return int64(t), true
		}
		return 0, false
	}
	var row shotInsertRow
	row.id, _ = jsonInt(shot["id"])
	row.timestamp = TimestampOf(shot)
	if d, ok := jsonInt(shot["duration"]); ok {
		row.duration = d
	}
	if pn, ok := shot["profileName"].(string); ok && pn != "" {
		row.profileName = pn
	} else if pn, ok := shot["profile_name"].(string); ok && pn != "" {
		row.profileName = pn
	} else if profile, ok := shot["profile"].(map[string]any); ok {
		// A Gaggiuino history shot (GET /api/shots/{id}, stored as-is by the
		// sync) names its profile only in profile.name (#1989).
		if pn, ok := profile["name"].(string); ok && pn != "" {
			row.profileName = pn
		}
	}
	row.machineID = int64(1)
	if v, ok := jsonInt(shot["machineId"]); ok {
		row.machineID = v
	}

	// #2315: the machine's own shot number and counter epoch. The sync sets
	// both; a shot without them (an older backup, any other caller) is from
	// the machine's first counter, whose native id is the derived one. A
	// value that does not fit the global id is ignored the same way, so a
	// hand-edited backup cannot move a shot into another stretch.
	row.nativeID, row.epoch = toNativeShotID(row.machineID, row.id), 0
	if n, ok := jsonInt(shot["machineShotId"]); ok {
		if e, ok := jsonInt(shot["shotEpoch"]); ok && e > 0 && n > 0 && n < row.nativeID {
			row.nativeID, row.epoch = n, e
		}
	}

	rest := make(map[string]any, len(shot))
	for k, v := range shot {
		switch k {
		case "id", "timestamp", "duration", "profile_name", "profileName", "annotation", "machineId", "nativeId", "machineShotId", "shotEpoch":
			continue
		case "image":
			// The photo extension is used to build file names later (delete,
			// move), so only a whitelisted value is kept.
			if ext, ok := v.(string); ok && img.KnownExt(ext) {
				rest[k] = v
			}
		case "imageCrop":
			// Deliberately deferred to the check below: a crop is only meaningful
			// next to a kept photo.
		default:
			rest[k] = v
		}
	}
	// imageCrop is an invariant, not free-form data: it says "an original file
	// exists for this photo", so a restored shot keeps it only when it names a
	// complete, valid rectangle AND its photo extension survived the filter
	// above. Otherwise it is dropped rather than left orphaned in the blob.
	if _, ok := shot["imageCrop"]; ok {
		if _, hasImage := rest["image"]; hasImage {
			if c, ok := shotCrop(shot); ok {
				rest["imageCrop"] = cropShot(c)
			}
		}
	}
	data, err := json.Marshal(rest)
	if err != nil {
		return shotInsertRow{}, fmt.Errorf("shots: encoding restored shot %d: %w", row.id, err)
	}
	row.data = string(data)
	return row, nil
}

// FindTrashed returns the trashed shots as one joined query instead of a
// TrashIDs()-then-FindByID(id)-per-id round trip: the naive version issued 1+N
// queries (one to list trash ids, one more per id, each re-running
// selectBase's shots<->annotations join), which scales linearly with trash
// size. Driving the join FROM trash instead of shots keeps the same "only rows
// with a live shots record" semantics a per-id lookup had (an INNER JOIN
// silently drops a trash entry whose shot row is somehow already gone), and
// ordering by t.shot_id makes the result deterministic (trash's shot_id is its
// INTEGER PRIMARY KEY, so this matches the rowid-order SQLite returned for the
// old unordered `SELECT shot_id FROM trash` in practice).
func (r *Repository) FindTrashed() ([]Shot, error) {
	rows, err := r.db.Query(`
		SELECT s.id, s.timestamp, s.duration, s.profile_name, s.data, s.machine_id, a.data AS ann_data, s.native_id, s.epoch
		FROM trash t
		JOIN shots s ON s.id = t.shot_id
		LEFT JOIN annotations a ON a.shot_id = s.id
		ORDER BY t.shot_id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("shots: listing trash: %w", err)
	}
	defer rows.Close()

	var out []Shot
	for rows.Next() {
		shot, err := hydrateRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, shot)
	}
	return out, rows.Err()
}

// FindPreviousByProfile returns the most recent earlier shot before shotID
// with the same profileName on the same machine, excluding trashed shots
// (#402). "Earlier" orders by (timestamp, id): a shot is previous when its
// timestamp is older, or when it shares the reference shot's timestamp but has
// a lower id, so two shots taken in the same second are still ordered
// deterministically.
func (r *Repository) FindPreviousByProfile(shotID int64, profileName string, machineID int64) (Shot, error) {
	var refTimestamp int64
	if err := r.db.QueryRow(`SELECT timestamp FROM shots WHERE id = ?`, shotID).Scan(&refTimestamp); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("shots: reading timestamp of shot %d: %w", shotID, err)
	}
	row := r.db.QueryRow(selectBase+`
		WHERE s.machine_id = ?
		  AND s.profile_name = ?
		  AND (s.timestamp < ? OR (s.timestamp = ? AND s.id < ?))
		  AND s.id NOT IN (SELECT shot_id FROM trash)
		ORDER BY s.timestamp DESC, s.id DESC
		LIMIT 1
	`, machineID, profileName, refTimestamp, refTimestamp, shotID)
	shot, err := hydrateRow(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("shots: finding previous shot for profile %q: %w", profileName, err)
	}
	return shot, nil
}

// SetImage merges the `image` key into the shot's JSON blob without
// disturbing the rest of the payload, and drops `imageCrop`: a new photo
// replaces the picture the old crop rectangle described. Returns (nil, nil)
// if the shot doesn't exist.
func (r *Repository) SetImage(id int64, ext string) (Shot, error) {
	return r.setImageKeys(id, ext, nil)
}

// SetImageCrop records a re-cropped photo in one write: `image` becomes ext
// and `imageCrop` becomes c, in the same UPDATE so no reader ever sees a crop
// that disagrees with the extension. Returns (nil, nil) if the shot doesn't
// exist.
func (r *Repository) SetImageCrop(id int64, ext string, c img.Crop) (Shot, error) {
	return r.setImageKeys(id, ext, cropShot(c))
}

// SetCrop records only the crop of a shot whose main image already exists —
// the `?original=1&crop=` path, where the stored photo is untouched. Returns
// (nil, nil) if the shot doesn't exist.
func (r *Repository) SetCrop(id int64, c img.Crop) (Shot, error) {
	data, err := r.rawData(id)
	if err != nil {
		return nil, err
	}
	if data == nil {
		return nil, nil
	}
	data["imageCrop"] = cropShot(c)
	if err := r.writeData(id, data); err != nil {
		return nil, err
	}
	return r.FindByID(id)
}

// setImageKeys sets `image` to ext and `imageCrop` to crop, or removes
// `imageCrop` when crop is nil, in a single write.
func (r *Repository) setImageKeys(id int64, ext string, crop map[string]any) (Shot, error) {
	data, err := r.rawData(id)
	if err != nil {
		return nil, err
	}
	if data == nil {
		return nil, nil
	}
	data["image"] = ext
	if crop == nil {
		delete(data, "imageCrop")
	} else {
		data["imageCrop"] = crop
	}
	if err := r.writeData(id, data); err != nil {
		return nil, err
	}
	return r.FindByID(id)
}

// ClearImage removes the `image` and `imageCrop` keys from the shot's JSON
// blob: without a photo neither has anything left to describe.
func (r *Repository) ClearImage(id int64) (Shot, error) {
	data, err := r.rawData(id)
	if err != nil {
		return nil, err
	}
	if data == nil {
		return nil, nil
	}
	delete(data, "image")
	delete(data, "imageCrop")
	if err := r.writeData(id, data); err != nil {
		return nil, err
	}
	return r.FindByID(id)
}

// ImageExtFor returns id's stored photo extension (data["image"]), or "" when
// the shot has no photo or does not exist. #1162's sync reads the moved row's
// extension back through this so it can carry the photo files over to the new
// id with MoveShotImageFiles.
func (r *Repository) ImageExtFor(id int64) (string, error) {
	shot, err := r.FindByID(id)
	if err != nil || shot == nil {
		return "", err
	}
	return shot.imageExt(), nil
}

func (r *Repository) rawData(id int64) (map[string]any, error) {
	var raw string
	err := r.db.QueryRow(`SELECT data FROM shots WHERE id = ?`, id).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("shots: reading data for shot %d: %w", id, err)
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		return nil, fmt.Errorf("shots: decoding data for shot %d: %w", id, err)
	}
	if data == nil {
		data = map[string]any{}
	}
	return data, nil
}

func (r *Repository) writeData(id int64, data map[string]any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("shots: encoding data for shot %d: %w", id, err)
	}
	if _, err := r.db.Exec(`UPDATE shots SET data = ? WHERE id = ?`, string(b), id); err != nil {
		return fmt.Errorf("shots: writing data for shot %d: %w", id, err)
	}
	return nil
}

// annotationMu serialises every annotation write: SaveAnnotation and
// UpdateAnnotationWithStock both take it, so a restore/sync full replace cannot
// interleave with a patch's read-modify-write. Like the library blob's
// package-level writeMu (internal/library/repository.go's Update — the
// pattern this copies), it is package-level rather than a Repository field
// because callers in other packages (orders, mcp) hold their own
// *Repository over the same *sql.DB; a per-value mutex would not cover
// them. GetAnnotation stays unlocked so read-only callers never block.
// internal/library/repository.go is the pattern donor here and needs no
// change of its own.
var annotationMu sync.Mutex

// UpdateAnnotationWithStock applies fn to the shot's current annotation under
// annotationMu and, only when fn returns nil, writes the result back and
// returns it (#1273). The milk and frozen-portion change fn makes is booked
// through the same hook as PatchAnnotation. The annotation starts as an empty
// map when none is stored, so fn always sees a writable map. fn must be pure:
// it runs while the lock is held and the lock is not re-entrant, so it must
// not call back into an annotation writer.
func (r *Repository) UpdateAnnotationWithStock(shotID int64, fn func(ann map[string]any) error) (map[string]any, error) {
	return r.updateAnnotation(shotID, fn, stockHook())
}

// updateAnnotation is the locked read-modify-write behind UpdateAnnotationWithStock
// and PatchAnnotation. When after is non-nil it runs once the merged
// annotation is saved, still under annotationMu, so the annotation and
// after's side effects land together or not at all (#1411). Keys after adds to
// next are saved as well. An unknown shot is ErrShotNotFound. Lock order is
// annotationMu first, then internal/library's writeMu; nothing may take them
// in the reverse order.
func (r *Repository) updateAnnotation(shotID int64, fn func(ann map[string]any) error, after func(prev, next map[string]any) error) (map[string]any, error) {
	annotationMu.Lock()
	defer annotationMu.Unlock()

	var exists bool
	if err := r.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM shots WHERE id = ?)`, shotID).Scan(&exists); err != nil {
		return nil, fmt.Errorf("shots: looking up shot %d: %w", shotID, err)
	}
	if !exists {
		return nil, ErrShotNotFound
	}
	ann, err := r.GetAnnotation(shotID)
	if err != nil {
		return nil, err
	}
	prev := maps.Clone(ann)
	if err := fn(ann); err != nil {
		return nil, err
	}
	if err := r.saveAnnotation(shotID, ann); err != nil {
		return nil, err
	}
	if after != nil {
		saved := maps.Clone(ann)
		if err := after(prev, ann); err != nil {
			if rerr := r.saveAnnotation(shotID, prev); rerr != nil {
				return nil, fmt.Errorf("%w (restoring annotation for shot %d: %v)", err, shotID, rerr)
			}
			return nil, fmt.Errorf("%w", err)
		}
		if !reflect.DeepEqual(saved, ann) {
			if err := r.saveAnnotation(shotID, ann); err != nil {
				return nil, err
			}
		}
	}
	return ann, nil
}

// SaveAnnotation is a full-replace upsert with no existence check against
// `shots` in the query itself. It stays the whole-object write for
// Repository.Upsert (restore/sync/import), where the shot object carries the
// complete annotation; callers that merge a patch use UpdateAnnotationWithStock. In
// practice this still fails for a shot id that was never synced:
// annotations.shot_id REFERENCES shots(id) with foreign_keys=ON (see
// InitSchema), so the INSERT hits a foreign-key constraint violation,
// surfaced as a generic error (500) by the caller — see handlers.go's
// annotate doc comment.
func (r *Repository) SaveAnnotation(shotID int64, annotation map[string]any) error {
	annotationMu.Lock()
	defer annotationMu.Unlock()
	return r.saveAnnotation(shotID, annotation)
}

// saveAnnotation is the shared full-replace write behind SaveAnnotation and
// UpdateAnnotationWithStock; the caller must hold annotationMu.
func (r *Repository) saveAnnotation(shotID int64, annotation map[string]any) error {
	b, err := json.Marshal(annotation)
	if err != nil {
		return fmt.Errorf("shots: encoding annotation for shot %d: %w", shotID, err)
	}
	if _, err := r.db.Exec(`INSERT OR REPLACE INTO annotations (shot_id, data) VALUES (?, ?)`, shotID, string(b)); err != nil {
		return fmt.Errorf("shots: saving annotation for shot %d: %w", shotID, err)
	}
	// #957: dose/tds feed CalcShotScoreDetail, and a same-length edit
	// (18.0 -> 19.0) leaves shot_score_cache's fingerprint unchanged, so
	// drop the row outright rather than trusting the fingerprint here.
	r.InvalidateScoreCache(shotID)
	return nil
}
