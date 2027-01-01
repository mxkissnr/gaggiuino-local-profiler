package orders

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
)

// This file holds the orders DB access — the `orders` table plus the three
// kv-table keys (menu/orders_settings/notify_mapping) this domain owns.

// ordersHistoryTTL is 7 days: FindActive's cutoff for how long a
// done/declined order stays in the "live queue" view before FindActive
// stops returning it (FindAll still returns it — see that method's doc
// comment).
const ordersHistoryTTL = 7 * 24 * time.Hour

// Order is one order record: a map, not a struct, for the same reason
// shots.Shot and library.Entity are maps — it has no fixed schema, so
// whatever JSON object is stored in the `orders` table's blob is what
// callers read and write.
type Order = map[string]any

// Repository wraps an already-open *sql.DB (see internal/db.Open).
type Repository struct {
	db *sql.DB
}

// NewRepository wraps db.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func decodeOrder(data string) (Order, error) {
	var o Order
	if err := json.Unmarshal([]byte(data), &o); err != nil {
		return nil, fmt.Errorf("orders: decoding order: %w", err)
	}
	return o, nil
}

// FindActive returns pending/accepted
// orders, plus done/declined orders completed within the last
// ordersHistoryTTL — the "live queue" view every route except stats/
// history-delete reads from.
func (r *Repository) FindActive() ([]Order, error) {
	all, err := r.FindAll()
	if err != nil {
		return nil, err
	}
	out := make([]Order, 0, len(all))
	for _, o := range all {
		if isActiveOrder(o) {
			out = append(out, o)
		}
	}
	return out, nil
}

// orderHistoryRows is how many finished orders the app's order history shows.
const orderHistoryRows = 20

// FindWithHistory is FindActive plus the newest finished orders however old
// they are, so the app's history is not empty after a week without orders.
func (r *Repository) FindWithHistory() ([]Order, error) {
	all, err := r.FindAll()
	if err != nil {
		return nil, err
	}
	out := make([]Order, 0, len(all))
	finished := 0
	for i := len(all) - 1; i >= 0; i-- { // FindAll is oldest first
		active := isActiveOrder(all[i])
		if status, _ := all[i]["status"].(string); status == "done" || status == "declined" {
			finished++
			active = active || finished <= orderHistoryRows
		}
		if active {
			out = append(out, all[i])
		}
	}
	slices.Reverse(out)
	return out, nil
}

// isActiveOrder is FindActive's per-order inclusion test, factored out so
// FindActiveByID can apply the identical rule to a single row without
// loading/decoding every order in the table.
func isActiveOrder(o Order) bool {
	status, _ := o["status"].(string)
	if status == "pending" || status == "accepted" {
		return true
	}
	completedAt, ok := jsNumber(o["completedAt"])
	if !ok {
		return false
	}
	cutoff := time.Now().Add(-ordersHistoryTTL).UnixMilli()
	return completedAt > float64(cutoff)
}

// FindActiveByID performs the "locate one order within the same
// active-queue view FindActive returns" lookup AcceptOrder/CompleteOrder/
// DeclineOrder each need (#901 code review): a single indexed SELECT by id
// followed by isActiveOrder's check, instead of loading and decoding the
// whole active set just to find one row by id. An id that exists in the
// table but has aged out of the active window (done/declined beyond
// ordersHistoryTTL) still reports as "not found" here, matching the
// active-queue view's own lookup exactly — this is a narrower, indexed
// version of that same check, not a behavior change.
func (r *Repository) FindActiveByID(id string) (Order, error) {
	o, err := r.FindByID(id)
	if err != nil || o == nil {
		return nil, err
	}
	if !isActiveOrder(o) {
		return nil, nil
	}
	return o, nil
}

// ClaimTransition atomically moves one order from any status in from to
// to, stamping atField with atMs, in a single UPDATE ... WHERE. Two
// concurrent callers can therefore never both win the same check-then-write
// (the #1199 double-completion race): SQLite serialises the writes, so the
// second caller's WHERE re-evaluates the already-updated status and matches
// nothing. Reports true only for the caller whose UPDATE changed the row.
//
// json_set/json_extract are SQLite's built-in JSON functions, always
// available in modernc.org/sqlite (this repo already relies on json_extract
// in internal/shots). atField is an internal constant ("completedAt"/
// "acceptedAt"), never request input, and is bound as a parameter rather
// than concatenated into the statement.
func (r *Repository) ClaimTransition(id string, from []string, to string, atMs int64, atField string) (bool, error) {
	placeholders := make([]string, len(from))
	args := make([]any, 0, len(from)+4)
	args = append(args, to, atField, atMs, id)
	for i, s := range from {
		placeholders[i] = "?"
		args = append(args, s)
	}
	query := `UPDATE orders SET data = json_set(data, '$.status', ?, '$.'||?, ?) WHERE id = ? AND json_extract(data, '$.status') IN (` + strings.Join(placeholders, ",") + `)`
	res, err := r.db.Exec(query, args...)
	if err != nil {
		return false, fmt.Errorf("orders: claiming %s: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("orders: claiming %s: %w", id, err)
	}
	return n == 1, nil
}

// UpdateFields atomically sets the given JSON fields on one order without
// touching its status. It is the follow-up write AcceptOrder/DeclineOrder
// makes after a successful ClaimTransition (eta, declineReason); using
// Save's whole-row overwrite instead would replay the pre-claim snapshot
// and could resurrect a status a concurrent transition had just claimed.
// Values are json.Marshal'd and bound through json(?) so a text value like
// "123" is stored as a string, not mis-typed as a JSON number by json_set.
func (r *Repository) UpdateFields(id string, fields map[string]any) error {
	if len(fields) == 0 {
		return nil
	}
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	set := "json_set(data"
	args := make([]any, 0, 2*len(keys)+1)
	for _, k := range keys {
		encoded, err := json.Marshal(fields[k])
		if err != nil {
			return fmt.Errorf("orders: encoding %s: %w", k, err)
		}
		set += ", '$.'||?, json(?)"
		args = append(args, k, string(encoded))
	}
	set += ")"
	args = append(args, id)
	if _, err := r.db.Exec("UPDATE orders SET data = "+set+" WHERE id = ?", args...); err != nil {
		return fmt.Errorf("orders: updating %s: %w", id, err)
	}
	return nil
}

func jsNumber(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case int64:
		return float64(t), true
	}
	return 0, false
}

// FindAll returns every order, unfiltered by
// age — used by /api/orders/stats (#321, true lifetime totals) and
// /api/orders/history's delete (which must reach done/declined orders
// older than the 7-day TTL window FindActive applies).
func (r *Repository) FindAll() ([]Order, error) {
	rows, err := r.db.Query(`SELECT data FROM orders ORDER BY json_extract(data, '$.createdAt'), id`)
	if err != nil {
		return nil, fmt.Errorf("orders: listing: %w", err)
	}
	defer rows.Close()
	out := []Order{}
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, fmt.Errorf("orders: scanning row: %w", err)
		}
		o, err := decodeOrder(data)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// FindByID returns the order with the given id, or nil when none exists.
func (r *Repository) FindByID(id string) (Order, error) {
	var data string
	err := r.db.QueryRow(`SELECT data FROM orders WHERE id = ?`, id).Scan(&data)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("orders: getting %s: %w", id, err)
	}
	return decodeOrder(data)
}

func orderMachineID(o Order) int64 {
	if v, ok := jsNumber(o["machineId"]); ok {
		return int64(v)
	}
	return 1
}

// Insert adds one new order. Unlike the former INSERT OR REPLACE upsert, a
// duplicate id is an error: placing an order must never overwrite a row a
// concurrent lifecycle transition may have just changed.
func (r *Repository) Insert(o Order) error {
	data, err := json.Marshal(o)
	if err != nil {
		return fmt.Errorf("orders: encoding order: %w", err)
	}
	id, _ := o["id"].(string)
	if _, err := r.db.Exec(`INSERT INTO orders (id, data, machine_id) VALUES (?,?,?)`, id, string(data), orderMachineID(o)); err != nil {
		return fmt.Errorf("orders: inserting %s: %w", id, err)
	}
	return nil
}

// DeleteFinished removes every done/declined order in a single statement, so a
// failure partway cannot leave history only partially deleted the way the
// previous per-row delete loop could.
func (r *Repository) DeleteFinished() (int64, error) {
	res, err := r.db.Exec(`DELETE FROM orders WHERE json_extract(data, '$.status') IN ('done','declined')`)
	if err != nil {
		return 0, fmt.Errorf("orders: deleting finished orders: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("orders: deleting finished orders: %w", err)
	}
	return n, nil
}

// Delete removes the order with the given id.
func (r *Repository) Delete(id string) error {
	if _, err := r.db.Exec(`DELETE FROM orders WHERE id = ?`, id); err != nil {
		return fmt.Errorf("orders: deleting %s: %w", id, err)
	}
	return nil
}

// ReplaceAll is restore-only — wipes the whole table and re-inserts,
// rather than upserting row by row, so an order that existed locally
// but isn't in the restored set is actually removed. Used by the backup
// domain (see go/internal/backup/doc.go); not called by this package's own
// handlers.
func (r *Repository) ReplaceAll(orders []Order) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("orders: starting replace tx: %w", err)
	}
	if _, err := tx.Exec(`DELETE FROM orders`); err != nil {
		tx.Rollback()
		return fmt.Errorf("orders: clearing table: %w", err)
	}
	stmt, err := tx.Prepare(`INSERT OR REPLACE INTO orders (id, data, machine_id) VALUES (?,?,?)`)
	if err != nil {
		tx.Rollback()
		return fmt.Errorf("orders: preparing replace: %w", err)
	}
	defer stmt.Close()
	for _, o := range orders {
		data, err := json.Marshal(o)
		if err != nil {
			tx.Rollback()
			return fmt.Errorf("orders: encoding order: %w", err)
		}
		id, _ := o["id"].(string)
		if _, err := stmt.Exec(id, string(data), orderMachineID(o)); err != nil {
			tx.Rollback()
			return fmt.Errorf("orders: replacing %s: %w", id, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("orders: committing replace: %w", err)
	}
	return nil
}

// defaultMenu is the seed menu a
// fresh install (no `menu` kv row yet) returns.
func defaultMenu() []MenuItem {
	return []MenuItem{
		{"id": "espresso", "name": "Espresso", "emoji": "☕"},
		{"id": "ristretto", "name": "Ristretto", "emoji": "☕"},
		{"id": "lungo", "name": "Lungo", "emoji": "☕"},
		{"id": "cappuccino", "name": "Cappuccino", "emoji": "🥛"},
		{"id": "latte", "name": "Latte Macchiato", "emoji": "🥛"},
		{"id": "flat_white", "name": "Flat White", "emoji": "🥛"},
	}
}

// MenuItem mirrors MenuItem in openapi.yaml — a map for the same reason
// Order is.
type MenuItem = map[string]any

func (r *Repository) getKV(key string, out any) (bool, error) {
	var value string
	err := r.db.QueryRow(`SELECT value FROM kv WHERE key = ?`, key).Scan(&value)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("orders: reading kv %s: %w", key, err)
	}
	if err := json.Unmarshal([]byte(value), out); err != nil {
		return false, fmt.Errorf("orders: decoding kv %s: %w", key, err)
	}
	return true, nil
}

func (r *Repository) saveKV(key string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("orders: encoding kv %s: %w", key, err)
	}
	if _, err := r.db.Exec(`INSERT OR REPLACE INTO kv (key, value) VALUES (?, ?)`, key, string(data)); err != nil {
		return fmt.Errorf("orders: saving kv %s: %w", key, err)
	}
	return nil
}

// GetMenu returns the default menu when no
// `menu` kv row exists yet.
func (r *Repository) GetMenu() ([]MenuItem, error) {
	var menu []MenuItem
	found, err := r.getKV("menu", &menu)
	if err != nil {
		return nil, err
	}
	if !found {
		return defaultMenu(), nil
	}
	return menu, nil
}

// SaveMenu persists the menu.
func (r *Repository) SaveMenu(menu []MenuItem) error {
	return r.saveKV("menu", menu)
}

// Settings mirrors OrdersSettings in openapi.yaml — a map for the same
// reason Order is (arbitrary notify_* toggle keys, see NOTIFY_TOGGLE_KEYS
// in service.go).
type Settings = map[string]any

func defaultSettings() Settings {
	return Settings{"enabled": true, "broadcastRecipients": []any{}}
}

// GetSettings returns the stored settings, defaulting when no row exists yet.
func (r *Repository) GetSettings() (Settings, error) {
	var s Settings
	found, err := r.getKV("orders_settings", &s)
	if err != nil {
		return nil, err
	}
	if !found {
		return defaultSettings(), nil
	}
	return s, nil
}

// SaveSettings persists the settings.
func (r *Repository) SaveSettings(s Settings) error {
	return r.saveKV("orders_settings", s)
}

// NotifyMapping mirrors NotifyMapping in openapi.yaml: haUserId -> notify
// service name.
type NotifyMapping = map[string]string

// GetNotifyMapping returns the stored mapping, empty when none exists yet.
func (r *Repository) GetNotifyMapping() (NotifyMapping, error) {
	var m NotifyMapping
	found, err := r.getKV("notify_mapping", &m)
	if err != nil {
		return nil, err
	}
	if !found {
		return NotifyMapping{}, nil
	}
	return m, nil
}

// SaveNotifyMapping persists the mapping.
func (r *Repository) SaveNotifyMapping(m NotifyMapping) error {
	return r.saveKV("notify_mapping", m)
}
