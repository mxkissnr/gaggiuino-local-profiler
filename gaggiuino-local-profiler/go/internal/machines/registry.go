package machines

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/config"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/img"
)

// Registry is one row per configured espresso machine, backed by the
// `machines` table internal/db already creates (see internal/db/db.go).
type Registry struct {
	db *sql.DB
}

// NewRegistry wraps an already-open *sql.DB (see internal/db.Open).
func NewRegistry(db *sql.DB) *Registry {
	return &Registry{db: db}
}

// LogRegistrySnapshot logs the whole machine registry as one line, behind
// debug_logging (#977 follow-up) so it doesn't spam production logs.
// Called at startup and after every registry CRUD — see this function's
// callers in cmd/server/main.go and handlers_registry.go.
func (r *Registry) LogRegistrySnapshot() {
	if !config.IsDebugLoggingEnabled() {
		return
	}
	list, err := r.ListMachines()
	if err != nil {
		return
	}
	if len(list) == 0 {
		log.Printf("[debug] Machines: (none)")
		return
	}
	parts := make([]string, len(list))
	for i, m := range list {
		parts[i] = fmt.Sprintf("#%d %q host=%s default=%v enabled=%v", m.ID, m.Name, m.Host, m.IsDefault, m.Enabled)
	}
	log.Printf("[debug] Machines: %s", strings.Join(parts, " | "))
}

type machineRow struct {
	ID             int64
	Name           string
	Type           string
	Host           string
	SwitchEntity   sql.NullString
	Theme          sql.NullString
	HasWaterSensor bool
	IsDefault      bool
	Enabled        bool
	CreatedAt      int64
}

func (r machineRow) toMachine() Machine {
	m := Machine{
		ID: r.ID, Name: r.Name, Type: r.Type, Host: r.Host,
		HasWaterSensor: r.HasWaterSensor,
		IsDefault:      r.IsDefault, Enabled: r.Enabled, CreatedAt: r.CreatedAt,
	}
	if r.SwitchEntity.Valid {
		s := r.SwitchEntity.String
		m.SwitchEntity = &s
	}
	if r.Theme.Valid {
		m.Theme = parseTheme(&r.Theme.String)
	}
	return m
}

const selectMachineColumns = `id, name, type, host, switch_entity, theme, has_water_sensor, is_default, enabled, created_at`

func scanMachineRow(scanner interface{ Scan(...any) error }) (machineRow, error) {
	var r machineRow
	err := scanner.Scan(&r.ID, &r.Name, &r.Type, &r.Host, &r.SwitchEntity, &r.Theme, &r.HasWaterSensor, &r.IsDefault, &r.Enabled, &r.CreatedAt)
	return r, err
}

// EnsureDefaultMachine is idempotent: it seeds machine #1 if the registry
// is still empty, as an empty "not configured yet" machine (empty
// host/switchEntity, #718). options.json carries no machine options any
// more (#662), so there is nothing to seed from.
func (r *Registry) EnsureDefaultMachine() error {
	var count int
	if err := r.db.QueryRow(`SELECT COUNT(*) FROM machines`).Scan(&count); err != nil {
		return fmt.Errorf("machines: counting registry: %w", err)
	}
	if count > 0 {
		return nil
	}
	_, err := r.db.Exec(
		`INSERT INTO machines (id, name, type, host, switch_entity, is_default, enabled, created_at)
		 VALUES (1, 'Gaggiuino', 'gaggiuino', '', NULL, 1, 1, ?)`,
		time.Now().UnixMilli(),
	)
	if err != nil {
		return fmt.Errorf("machines: seeding default machine: %w", err)
	}
	return nil
}

// ListMachines returns machines ordered default-first, then by id.
func (r *Registry) ListMachines() ([]Machine, error) {
	rows, err := r.db.Query(`SELECT ` + selectMachineColumns + ` FROM machines ORDER BY is_default DESC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("machines: listing: %w", err)
	}
	defer rows.Close()
	out := []Machine{}
	for rows.Next() {
		row, err := scanMachineRow(rows)
		if err != nil {
			return nil, fmt.Errorf("machines: scanning row: %w", err)
		}
		out = append(out, row.toMachine())
	}
	return out, rows.Err()
}

// MachineForBaseURL returns the machine whose host normalizes to baseURL, the
// key of a live session, so a session event can name its machine (#2421).
// nil, nil when no machine matches. ListMachines is default-first, so a host
// shared by two machine rows resolves to the default one.
func (r *Registry) MachineForBaseURL(baseURL string) (*Machine, error) {
	list, err := r.ListMachines()
	if err != nil {
		return nil, err
	}
	for i := range list {
		if b, ok := normalizeBaseURL(list[i].Host); ok && b == baseURL {
			return &list[i], nil
		}
	}
	return nil, nil
}

// GetMachine returns nil, nil (not an error) when id is not found.
func (r *Registry) GetMachine(id int64) (*Machine, error) {
	row := r.db.QueryRow(`SELECT `+selectMachineColumns+` FROM machines WHERE id = ?`, id)
	mr, err := scanMachineRow(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("machines: getting #%d: %w", id, err)
	}
	m := mr.toMachine()
	return &m, nil
}

// GetDefaultMachine ensures the registry is seeded, then returns the
// is_default row, falling back to the first row by id if (unexpectedly)
// none is flagged default.
func (r *Registry) GetDefaultMachine() (*Machine, error) {
	if err := r.EnsureDefaultMachine(); err != nil {
		return nil, err
	}
	row := r.db.QueryRow(`SELECT ` + selectMachineColumns + ` FROM machines WHERE is_default = 1 LIMIT 1`)
	mr, err := scanMachineRow(row)
	if err == nil {
		m := mr.toMachine()
		return &m, nil
	}
	if err != sql.ErrNoRows {
		return nil, fmt.Errorf("machines: getting default: %w", err)
	}
	all, err := r.ListMachines()
	if err != nil {
		return nil, err
	}
	if len(all) == 0 {
		return nil, nil
	}
	return &all[0], nil
}

// CreateMachine assumes its input has already been validated by the caller
// (handlers.go) via MachineInput.validate(true) — Name/Type/Host are
// guaranteed non-nil there.
func (r *Registry) CreateMachine(in MachineInput) (*Machine, error) {
	themeStr, err := themeJSON(in.Theme)
	if err != nil {
		return nil, fmt.Errorf("machines: encoding theme: %w", err)
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	hasWaterSensor := false
	if in.HasWaterSensor != nil {
		hasWaterSensor = *in.HasWaterSensor
	}
	res, err := r.db.Exec(
		`INSERT INTO machines (name, type, host, switch_entity, theme, has_water_sensor, is_default, enabled, created_at)
		 VALUES (?,?,?,?,?,?,0,?,?)`,
		*in.Name, *in.Type, *in.Host, nullableString(in.SwitchEntity), nullableString(themeStr),
		boolToInt(hasWaterSensor), boolToInt(enabled), time.Now().UnixMilli(),
	)
	if err != nil {
		return nil, fmt.Errorf("machines: creating: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("machines: reading new id: %w", err)
	}
	return r.GetMachine(id)
}

// UpdateMachine is a partial update: omitted
// fields (nil pointers) keep their current value. Returns (nil, nil) if id
// doesn't exist. onHostChanged is invoked with the OLD host string whenever
// Host changes OR Type changes (even with Host unchanged) — the caller
// wires this to live-session eviction, kept as an injected callback here
// instead of a direct dependency so this package's data layer doesn't need
// to import its own WS-client file (avoids a needless internal coupling;
// ws.go's evictSession has the same signature). The Type-change trigger
// (#901 code review) matters even when Host stays the same: switching a
// machine from "gaggiuino" to "gaggimate" must tear down the old
// gaggiuinoLiveClient session for that host too, or its reconnect goroutine
// keeps retrying forever against a host nothing identifies as Gaggiuino
// anymore (GaggiMateAdapter never calls live.Disconnect on its own).
func (r *Registry) UpdateMachine(id int64, fields MachineInput, onHostChanged func(oldHost string)) (*Machine, error) {
	existing, err := r.GetMachine(id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, nil
	}

	name := existing.Name
	if fields.Name != nil {
		name = *fields.Name
	}
	typ := existing.Type
	if fields.Type != nil {
		typ = *fields.Type
	}
	host := existing.Host
	if fields.Host != nil {
		host = *fields.Host
	}
	switchEntity := existing.SwitchEntity
	if fields.SwitchEntity != nil {
		switchEntity = fields.SwitchEntity
	}
	theme := existing.Theme
	if fields.Theme != nil {
		theme = fields.Theme
	}
	hasWaterSensor := existing.HasWaterSensor
	if fields.HasWaterSensor != nil {
		hasWaterSensor = *fields.HasWaterSensor
	}
	enabled := existing.Enabled
	if fields.Enabled != nil {
		enabled = *fields.Enabled
	}

	themeStr, err := themeJSON(theme)
	if err != nil {
		return nil, fmt.Errorf("machines: encoding theme: %w", err)
	}
	_, err = r.db.Exec(
		`UPDATE machines SET name=?, type=?, host=?, switch_entity=?, theme=?, has_water_sensor=?, enabled=? WHERE id=?`,
		name, typ, host, nullableString(switchEntity), nullableString(themeStr), boolToInt(hasWaterSensor), boolToInt(enabled), id,
	)
	if err != nil {
		return nil, fmt.Errorf("machines: updating #%d: %w", id, err)
	}

	hostChanged := fields.Host != nil && *fields.Host != existing.Host
	typeChanged := fields.Type != nil && *fields.Type != existing.Type
	if (hostChanged || typeChanged) && onHostChanged != nil {
		onHostChanged(existing.Host)
	}
	return r.GetMachine(id)
}

// hasShots reports whether the machine has shots, trashed ones included.
func (r *Registry) hasShots(id int64) (bool, error) {
	var has bool
	if err := r.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM shots WHERE machine_id = ?)`, id).Scan(&has); err != nil {
		return false, fmt.Errorf("machines: checking shots of #%d: %w", id, err)
	}
	return has, nil
}

// SetDefaultMachine (#753) reassigns is_default transactionally.
// Returns (nil, nil) if id doesn't exist;
// returns the machine unchanged (no-op) if it's already the default.
func (r *Registry) SetDefaultMachine(id int64) (*Machine, error) {
	existing, err := r.GetMachine(id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, nil
	}
	if existing.IsDefault {
		return existing, nil
	}
	tx, err := r.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("machines: starting transaction: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op once committed
	if _, err := tx.Exec(`UPDATE machines SET is_default = (id = ?)`, id); err != nil {
		return nil, fmt.Errorf("machines: setting default #%d: %w", id, err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("machines: committing default change: %w", err)
	}
	return r.GetMachine(id)
}

// ErrCannotDeleteDefault / ErrCannotDeleteLastMachine are the two delete
// guards, as sentinel errors handlers.go maps to 400 responses.
var (
	ErrCannotDeleteDefault     = fmt.Errorf("cannot delete the default machine")
	ErrCannotDeleteLastMachine = fmt.Errorf("cannot delete the last remaining machine")
)

// DeleteMachine deletes a machine together with all of its data (#2316).
// Returns (false, nil) if id doesn't exist; onHostEvicted mirrors
// UpdateMachine's onHostChanged callback. The rows go in one transaction
// (deleteMachineData), so a failure leaves the machine and every row in
// place. Its shot photos are removed after the commit, best-effort: a
// leftover file is reclaimed by the start-up orphaned-image sweep.
func (r *Registry) DeleteMachine(id int64, onHostEvicted func(host string)) (bool, error) {
	existing, err := r.GetMachine(id)
	if err != nil {
		return false, err
	}
	if existing == nil {
		return false, nil
	}
	if err := r.checkDeletable(existing); err != nil {
		return false, err
	}
	photos, err := r.deleteMachineData(id)
	if err != nil {
		return false, err
	}
	for _, ph := range photos {
		img.Delete(img.DefaultImageDir, ph.id, ph.ext, "shot-")
	}
	if onHostEvicted != nil {
		onHostEvicted(existing.Host)
	}
	return true, nil
}

// checkDeletable applies the two delete guards to an existing machine; the
// delete and its preview share it, so the preview refuses exactly what the
// delete would refuse.
func (r *Registry) checkDeletable(m *Machine) error {
	if m.IsDefault {
		return ErrCannotDeleteDefault
	}
	var count int
	if err := r.db.QueryRow(`SELECT COUNT(*) FROM machines`).Scan(&count); err != nil {
		return fmt.Errorf("machines: counting registry: %w", err)
	}
	if count <= 1 {
		return ErrCannotDeleteLastMachine
	}
	return nil
}

// MachineDataCounts is what deleting a machine removes with it (#2316), as
// the delete confirmation names it. Shots include trashed ones; machine
// backups are kept, so they are not counted.
type MachineDataCounts struct {
	Shots          int `json:"shots"`
	MaintenanceLog int `json:"maintenanceLog"`
	Profiles       int `json:"profiles"`
	Orders         int `json:"orders"`
}

// DeletePreview counts the data DeleteMachine would remove with the machine,
// or returns the guard error DeleteMachine would return. (nil, nil) if id
// doesn't exist.
func (r *Registry) DeletePreview(id int64) (*MachineDataCounts, error) {
	existing, err := r.GetMachine(id)
	if err != nil || existing == nil {
		return nil, err
	}
	if err := r.checkDeletable(existing); err != nil {
		return nil, err
	}
	var c MachineDataCounts
	for _, part := range []struct {
		table string
		n     *int
	}{
		{"shots", &c.Shots},
		{"maintenance_log", &c.MaintenanceLog},
		{"machine_profiles", &c.Profiles},
		{"orders", &c.Orders},
	} {
		if err := r.db.QueryRow(`SELECT COUNT(*) FROM `+part.table+` WHERE machine_id = ?`, id).Scan(part.n); err != nil {
			return nil, fmt.Errorf("machines: counting %s of #%d: %w", part.table, id, err)
		}
	}
	return &c, nil
}

// machineDataTables are the tables with a machine_id column (#2316).
// deleteMachineData deletes the machine's rows from each of them and
// LogOrphanedMachineData counts rows whose machine no longer exists. shots
// is last: its children are deleted through it first (shotChildTables). A
// new table with a machine_id column belongs in this list. machine_backups
// is left out on purpose: a deleted machine's backups stay listed under
// "Backups of deleted machines" (with their kv schedule entry) for download
// or restore onto another machine.
var machineDataTables = []string{"maintenance", "maintenance_log", "orders", "machine_profiles", "machine_firmware", "shot_epochs", "energy_days", "ingest_tokens", "ingest_shots", "shots"}

// shotChildTables hold rows keyed by a shot id. annotations also cascade
// through their foreign key; trash and shot_score_cache have none.
var shotChildTables = []string{"annotations", "trash", "shot_score_cache"}

// shotPhoto is one stored shot photo: the shot id and its file extension.
type shotPhoto struct {
	id  int64
	ext string
}

// deleteMachineData deletes the machine row and every row keyed by its id
// (machine backups excepted, see machineDataTables) in one transaction and returns the photos of its shots (trashed ones
// included), read before the rows go, for the caller to remove.
func (r *Registry) deleteMachineData(id int64) ([]shotPhoto, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("machines: starting delete of #%d: %w", id, err)
	}
	photos, err := machineShotPhotos(tx, id)
	if err != nil {
		tx.Rollback()
		return nil, err
	}
	for _, table := range shotChildTables {
		if _, err := tx.Exec(`DELETE FROM `+table+` WHERE shot_id IN (SELECT id FROM shots WHERE machine_id = ?)`, id); err != nil {
			tx.Rollback()
			return nil, fmt.Errorf("machines: deleting %s of #%d: %w", table, id, err)
		}
	}
	for _, table := range machineDataTables {
		if _, err := tx.Exec(`DELETE FROM `+table+` WHERE machine_id = ?`, id); err != nil {
			tx.Rollback()
			return nil, fmt.Errorf("machines: deleting %s of #%d: %w", table, id, err)
		}
	}
	if _, err := tx.Exec(`DELETE FROM machines WHERE id = ?`, id); err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("machines: deleting #%d: %w", id, err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("machines: committing delete of #%d: %w", id, err)
	}
	return photos, nil
}

// machineShotPhotos lists the photos of the machine's shots. The rows are
// read and closed before the caller's deletes run on the same transaction.
func machineShotPhotos(tx *sql.Tx, id int64) ([]shotPhoto, error) {
	rows, err := tx.Query(`SELECT id, json_extract(data, '$.image') FROM shots WHERE machine_id = ?`, id)
	if err != nil {
		return nil, fmt.Errorf("machines: listing shot photos of #%d: %w", id, err)
	}
	defer rows.Close()
	var out []shotPhoto
	for rows.Next() {
		var (
			shotID int64
			ext    sql.NullString
		)
		if err := rows.Scan(&shotID, &ext); err != nil {
			return nil, fmt.Errorf("machines: scanning shot photo of #%d: %w", id, err)
		}
		if ext.Valid && ext.String != "" {
			out = append(out, shotPhoto{id: shotID, ext: ext.String})
		}
	}
	return out, rows.Err()
}

// LogOrphanedMachineData logs, once at start-up, how many rows each
// machine-keyed table holds for a machine id the registry no longer has:
// data a machine delete before #2316 left behind. It only reports, it never
// deletes. An empty registry is skipped: before EnsureDefaultMachine seeds
// machine 1, every row of an older database would look orphaned.
func (r *Registry) LogOrphanedMachineData() {
	var machines int
	if err := r.db.QueryRow(`SELECT COUNT(*) FROM machines`).Scan(&machines); err != nil || machines == 0 {
		return
	}
	var found []string
	for _, table := range machineDataTables {
		var n int
		if err := r.db.QueryRow(`SELECT COUNT(*) FROM ` + table + ` WHERE machine_id NOT IN (SELECT id FROM machines)`).Scan(&n); err != nil {
			log.Printf("machines: counting orphaned rows in %s: %v", table, err)
			continue
		}
		if n > 0 {
			found = append(found, fmt.Sprintf("%s=%d", table, n))
		}
	}
	if len(found) > 0 {
		log.Printf("machines: rows of deleted machines kept (not removed automatically): %s", strings.Join(found, " "))
	}
}

// validated is one restore-usable machine, decoded from a backup entry by
// restorableMachines.
type validated struct {
	id              int64
	name, typ, host string
	switchEntity    *string
	theme           *string
	hasWaterSensor  bool
	isDefault       bool
	enabled         bool
	createdAt       int64
}

// restorableMachines applies RestoreMachines' per-entry rules to a backup's
// `machines` array: an entry with a non-positive id, a field that fails
// MachineInput.validate (the same check a live POST/PUT uses), or an
// unencodable theme is skipped rather than restored.
func restorableMachines(in []Machine) []validated {
	valid := make([]validated, 0, len(in))
	for _, m := range in {
		if m.ID <= 0 {
			continue
		}
		name := m.Name
		typ := m.Type
		host := m.Host
		if m.SwitchEntity != nil && !validSwitchEntity(*m.SwitchEntity) {
			m.SwitchEntity = nil // drop the unusable switch, keep the machine
		}
		input := MachineInput{Name: &name, Type: &typ, Host: &host, SwitchEntity: m.SwitchEntity, Theme: m.Theme}
		if err := input.validate(true); err != nil {
			continue
		}
		themeStr, err := themeJSON(m.Theme)
		if err != nil {
			continue
		}
		createdAt := m.CreatedAt
		if createdAt == 0 {
			createdAt = time.Now().UnixMilli()
		}
		valid = append(valid, validated{
			id: m.ID, name: name, typ: typ, host: host, switchEntity: m.SwitchEntity,
			theme: themeStr, hasWaterSensor: m.HasWaterSensor, isDefault: m.IsDefault,
			enabled: m.Enabled, createdAt: createdAt,
		})
	}
	return valid
}

// CountRestorableMachines returns how many entries of a backup's `machines`
// array RestoreMachines would actually insert. The restore preview reports
// this so it can never promise machines the restore would skip.
func CountRestorableMachines(in []Machine) int {
	return len(restorableMachines(in))
}

// RestoreMachines (#901) wipes and re-inserts the whole `machines` table
// from a backup's `machines` array, validating each entry the same way
// MachineInput.validate does for a live POST/PUT, then enforcing exactly
// one is_default row (lowest id wins on a tie/absence). Returns the count
// of entries actually restored (out of len(in)) — an invalid entry (bad id,
// or a field that fails validation) is skipped, not fatal to the rest of
// the restore.
//
// It does not tear down live sessions for hosts that existed before the
// restore; they idle out or reconnect on their own.
func (r *Registry) RestoreMachines(in []Machine) (restored int, err error) {
	valid := restorableMachines(in)

	// #901 code review: a backup whose `machines` section is entirely
	// unusable (every entry fails validate()) must leave the existing
	// registry untouched rather than wiping it down to zero rows for a
	// restore that didn't actually restore anything — matching every other
	// section's "skip, don't destroy" handling of unusable restore data
	// (see e.g. buildRestorePlan's per-row sanitize-or-drop loops).
	if len(valid) == 0 {
		return 0, nil
	}

	tx, err := r.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("machines: starting restore tx: %w", err)
	}
	if _, err := tx.Exec(`DELETE FROM machines`); err != nil {
		tx.Rollback()
		return 0, fmt.Errorf("machines: clearing table: %w", err)
	}
	// The machine is the source of truth for its profiles, and a restored id
	// may now name a different physical machine, so drop the local cache/outbox
	// too — otherwise a leftover row (or one still pending a push) would be
	// synced to whatever machine now owns that id. The next profile sync
	// rebuilds the cache from each machine.
	if _, err := tx.Exec(`DELETE FROM machine_profiles`); err != nil {
		tx.Rollback()
		return 0, fmt.Errorf("machines: clearing profile cache: %w", err)
	}
	stmt, err := tx.Prepare(
		`INSERT INTO machines (id, name, type, host, switch_entity, theme, has_water_sensor, is_default, enabled, created_at) VALUES (?,?,?,?,?,?,?,?,?,?)`,
	)
	if err != nil {
		tx.Rollback()
		return 0, fmt.Errorf("machines: preparing restore: %w", err)
	}
	for _, v := range valid {
		if _, err := stmt.Exec(
			v.id, v.name, v.typ, v.host, nullableString(v.switchEntity), nullableString(v.theme),
			boolToInt(v.hasWaterSensor), boolToInt(v.isDefault), boolToInt(v.enabled), v.createdAt,
		); err != nil {
			stmt.Close()
			tx.Rollback()
			return 0, fmt.Errorf("machines: restoring #%d: %w", v.id, err)
		}
	}
	stmt.Close()

	// Enforce exactly one is_default row (lowest id wins on a tie/absence).
	rows, err := tx.Query(`SELECT id, is_default FROM machines ORDER BY id ASC`)
	if err != nil {
		tx.Rollback()
		return 0, fmt.Errorf("machines: reading restored rows: %w", err)
	}
	var winnerID int64
	haveWinner := false
	defaultCount := 0
	for rows.Next() {
		var id int64
		var isDefault bool
		if err := rows.Scan(&id, &isDefault); err != nil {
			rows.Close()
			tx.Rollback()
			return 0, fmt.Errorf("machines: scanning restored row: %w", err)
		}
		if !haveWinner {
			winnerID = id
			haveWinner = true
		}
		if isDefault {
			defaultCount++
			if defaultCount == 1 {
				winnerID = id
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		tx.Rollback()
		return 0, err
	}
	if defaultCount != 1 && haveWinner {
		if _, err := tx.Exec(`UPDATE machines SET is_default = (id = ?)`, winnerID); err != nil {
			tx.Rollback()
			return 0, fmt.Errorf("machines: correcting is_default: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("machines: committing restore: %w", err)
	}
	r.LogRegistrySnapshot()
	return len(valid), nil
}

// ErrUnknownMachine is returned by ResolveMachine when an explicit machineId
// names no registered machine -- distinct from "no machineId given", which
// still resolves to the default machine.
var ErrUnknownMachine = errors.New("machines: unknown machine")

// ResolveMachine (#679) returns an explicit machineId if it names a known
// machine, otherwise the default machine. rawId == nil means "no machineId
// given at all" (query/body param absent), matching every existing call
// site's convention; an explicit id that names no machine is not silently
// treated as "not given" -- it returns ErrUnknownMachine, so a mutating
// caller can reject it instead of acting on a different machine than the one
// asked for. Callers that want the old lenient fallback (GET routes) handle
// that sentinel themselves.
func (r *Registry) ResolveMachine(rawID *int64) (*Machine, error) {
	if err := r.EnsureDefaultMachine(); err != nil {
		return nil, err
	}
	if rawID != nil {
		m, err := r.GetMachine(*rawID)
		if err != nil {
			return nil, err
		}
		if m != nil {
			return m, nil
		}
		return nil, ErrUnknownMachine
	}
	return r.GetDefaultMachine()
}

// guardVar is a small atomic-swap wrapper around a function value — used
// for the machineHostGuard/machineHostGuardResolved test seams below.
// Plain package-level func vars read directly (no synchronization) by a
// background goroutine (live.go's reconnect loop, http.go's dial path)
// while a test reassigns them from its own goroutine is a genuine data
// race under -race, even though production code never reassigns them
// after init (#986/#987 code review, caught by CI's -race run on PR #990).
// get/set go through atomic.Pointer instead of a bare variable so a
// concurrent reassignment is safe.
type guardVar[F any] struct {
	p atomic.Pointer[F]
}

func newGuardVar[F any](initial F) *guardVar[F] {
	g := &guardVar[F]{}
	g.p.Store(&initial)
	return g
}

func (g *guardVar[F]) get() F {
	return *g.p.Load()
}

// machineHostGuard is assertMachineHost by default — a package-level var
// (same testing seam pattern as ssrf.go's lookupIPAddr) so tests exercising
// an adapter end-to-end against an httptest.Server (which only ever binds
// to 127.0.0.1, a loopback address assertMachineHost correctly blocks for
// any real machine host) can substitute a permissive stub instead of
// weakening the real SSRF guard itself.
var machineHostGuard = newGuardVar[func(context.Context, string) error](assertMachineHost)

// machineHostGuardResolved is assertMachineHostResolved by default — the
// same testing seam as machineHostGuard, but for guardedDialContext's
// (http.go) dial-time pinning check (#987): allowLoopbackMachineHost
// overrides both together so an httptest.Server-backed fake machine still
// gets dialed in tests.
var machineHostGuardResolved = newGuardVar[func(context.Context, string) (net.IP, error)](assertMachineHostResolved)

// BaseURLFor is the adapters' shared base-URL helper — consolidated to one
// place since both Go adapters need it and would otherwise duplicate it.
// Re-validates the host on every call (not just at machine-save time), for
// defense in depth.
//
// #901 code review asked whether a DNS-TTL cache belongs here to save the
// repeat resolution: deliberately NOT added. Caching a hostname's resolved
// address across calls is exactly the shape of a DNS-rebinding hole — a
// hostname could resolve to a public address at cache-fill time (passing
// machineHostGuard) and be re-pointed at a private/loopback/metadata
// address by the time a cached result is reused, skipping the guard
// entirely for every call after the first. Re-resolving on every call is
// the whole point of the defense-in-depth rationale above; a cache would
// undermine it for a marginal latency win on an already-infrequent path
// (once per outbound machine call, not a hot loop). Security over
// performance here.
func BaseURLFor(ctx context.Context, m *Machine) (string, error) {
	u, err := parseMachineHost(m.Host)
	if err != nil {
		return "", fmt.Errorf("invalid host: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("invalid URL scheme: %s:", u.Scheme)
	}
	if err := machineHostGuard.get()(ctx, u.Hostname()); err != nil {
		return "", err
	}
	return u.Scheme + "://" + u.Host, nil
}

// hostnameOf extracts a hostname for assertMachineHost to resolve: accepts
// a bare host or one already prefixed with a scheme, and returns just the
// hostname portion.
func hostnameOf(host string) (string, error) {
	u, err := parseMachineHost(host)
	if err != nil || u.Hostname() == "" {
		return "", fmt.Errorf("invalid host")
	}
	return u.Hostname(), nil
}

// NormalizeMachineHost normalizes a machine Host or a machine-traffic host key
// to a lowercase host:port and its bare hostname, accepting a bare host as
// well as one already carrying an http(s) scheme. It applies the same
// scheme-defaulting parse BaseURLFor and hostnameOf use, so callers outside
// this package — e.g. the MCP developer tools' traffic-to-machine resolution —
// can key machine traffic exactly the way the registry builds each machine's
// base URL. An empty or unparseable input yields ("", "").
func NormalizeMachineHost(raw string) (host, hostname string) {
	u, err := parseMachineHost(raw)
	if err != nil {
		return "", ""
	}
	return strings.ToLower(u.Host), strings.ToLower(u.Hostname())
}

// parseMachineHost applies this package's one host-normalization step to a
// machine Host or a machine-traffic host key: trim it, then default a
// scheme-less host to http:// before parsing. BaseURLFor, hostnameOf and
// NormalizeMachineHost all go through it, so a stored host and a counted host
// normalize identically.
func parseMachineHost(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(strings.ToLower(raw), "http://") && !strings.HasPrefix(strings.ToLower(raw), "https://") {
		raw = "http://" + raw
	}
	return url.Parse(raw)
}

func nullableString(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
