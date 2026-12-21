package shots

import (
	"bytes"
	"database/sql"
	stdjson "encoding/json"
	"fmt"

	json "github.com/goccy/go-json"
)

// MaxShotID is the highest value a real shot id (native or multi-machine
// synthetic) can ever take.
const MaxShotID = 99_999_999

// Demo-mode shots (POST /api/demo/seed) are seeded with ids in a high,
// deliberately out-of-band range starting at demoIDBase — chosen to sit far
// above MaxShotID so they never collide with a real machine's native or
// multi-machine-synthetic ids (see internal/system/demo.go's demoIDBase,
// and internal/achievements which redefines the same constant per-package).
// parseID has to let this band through: without it GET /api/shots/{id}
// (and annotate / trash / card / image) 200-nulls every demo shot, which is
// what left demo mode's shot detail (curve, P·Q, average pressure) empty
// once #957 moved curve data to a per-shot fetch instead of shipping it in
// the bulk list payload.
// Accept the whole demoIDBase..2*demoIDBase namespace, matching
// internal/achievements' own copy of this range — the demo bean/profile
// offset scheme (+101/+201/+301, and room to grow) lives in that space too,
// so a tighter band here would only invite the exact divergence #1034 was.
// Still a bounded, well-below-int64 window far above any real id.
const (
	demoIDBase = 900_000_000
	demoIDMax  = demoIDBase * 2
)

// MachineIDOffset is the stride between one machine's native shot ids and the
// globally-unique synthetic ids stored internally (machine 1 keeps its native
// ids; any other machine's shots live at machineID*MachineIDOffset+nativeID).
// Exported because internal/system/sync.go uses it too, to scope a machine's
// blocklist range to that machine's own ids (#1147).
const MachineIDOffset = 10_000_000

// toNativeShotID converts a globally-unique synthetic id back to GLP's
// per-machine shot number (the API's nativeId). After a counter reset
// (#2315) that is the machine's native id plus its epoch offset; the
// machine's own number is the stored shots.native_id.
func toNativeShotID(machineID, globalID int64) int64 {
	if machineID == 1 {
		return globalID
	}
	return globalID - machineID*MachineIDOffset
}

// glpShotNumberSQL is toNativeShotID as an SQL expression over a shots row
// (#2315): the shot's GLP number, the API's nativeId. SQL that needs the
// rule uses this, so it follows MachineIDOffset. The start-up migration in
// the db package keeps a frozen copy: a migration keeps meaning what it
// meant when it shipped, and db cannot import shots (shots tests import db).
var glpShotNumberSQL = fmt.Sprintf("(CASE WHEN machine_id = 1 THEN id ELSE id - machine_id * %d END)", MachineIDOffset)

// ToGlobalShotID is the inverse of toNativeShotID. Machine 1's native ids are
// used unchanged; every other machine's shots get a synthetic id prefixed by
// its own offset, so two machines' ids can never collide.
func ToGlobalShotID(machineID, nativeID int64) int64 {
	if machineID == 1 {
		return nativeID
	}
	return machineID*MachineIDOffset + nativeID
}

// NativeShotIDIfOwned converts a global shot id to machineID's native id in
// the counter epoch whose offset is given, reporting ok only when the id is
// in that machine's range (0 < GLP number < MachineIDOffset) AND above the
// epoch's offset (#2315). A blocklist entry is a *global* id, so the sync
// cursor may advance on it only when it belongs to the machine and epoch
// being synced (#1147, #1148); an entry of an earlier epoch lies at or below
// the offset and no longer counts. For machine 1 and offset 0 this is
// exactly the old 0 < n < 10_000_000 check.
func NativeShotIDIfOwned(machineID, offset, globalID int64) (int64, bool) {
	seq := toNativeShotID(machineID, globalID)
	if seq <= 0 || seq >= MachineIDOffset || seq <= offset {
		return 0, false
	}
	return seq - offset, true
}

// Shot is a hydrated shot record: the fixed shots-table columns plus the
// arbitrary JSON payload the Gaggiuino machine (or GaggiMate adapter)
// reported, merged into one map with the payload's own keys spread over the
// fixed fields — see hydrateRow below. A map, not a struct, deliberately: the
// shot payload shape is a cross-repo contract this package must reproduce
// byte-for-byte without knowing every field the machine adapters might ever
// add, so no fixed shot type is declared.
type Shot map[string]any

// clone returns a shallow copy of s — used whenever a handler needs to add
// response-only fields (score, usedBeanTarget, ...) without mutating a
// value a caller might still hold (e.g. the previous-shot lookup result).
func (s Shot) clone() Shot {
	out := make(Shot, len(s)+2)
	for k, v := range s {
		out[k] = v
	}
	return out
}

// profileName returns shot["profileName"] as a string, or "" if absent/not a
// string/null.
func (s Shot) profileName() string {
	v, _ := s["profileName"].(string)
	return v
}

// id returns shot["id"] as an int64. Always present and always an int64 for
// any Shot produced by hydrateRow.
func (s Shot) id() int64 {
	v, _ := s["id"].(int64)
	return v
}

// machineID returns shot["machineId"], defaulting to 1.
func (s Shot) machineID() int64 {
	if v, ok := s["machineId"].(int64); ok {
		return v
	}
	return 1
}

// plausibleShotSince is 2020-01-01 00:00 UTC in Unix seconds (#2278). A
// shot stamped earlier comes from a machine whose clock was not set (the
// beta test imported one at timestamp 16, "January 1970"): GLP keeps the
// raw timestamp, marks the shot "date unknown" and leaves it out of every
// date-based count.
const plausibleShotSince int64 = 1577836800

// DateUnknown reports whether the shot's own timestamp (Unix seconds) lies
// before 2020, or is missing, so the shot carries no real date (#2278). The
// one rule for it: the GET /api/shots row flag and the achievements ask
// here. The maintenance and grinder counters need no rule of their own: a
// pre-2020 shot never lies after a service date.
func (s Shot) DateUnknown() bool {
	ts, _ := toFloat(s["timestamp"])
	return !DatedTimestamp(int64(ts))
}

// DatedTimestamp reports whether ts (Unix seconds) is a real date and not
// the value of a machine clock that was never set: 0, or the seconds since
// the machine was switched on (#2484). DateUnknown is the same rule for a
// whole shot.
func DatedTimestamp(ts int64) bool { return ts >= plausibleShotSince }

// CountsInStatistics reports whether the shot counts in the statistics
// (#2320): an aborted shot (#2272) and a shot without a real date (#2278)
// stay in the shot list but count in no figure.
func (s Shot) CountsInStatistics() bool {
	return !isAbortedShot(s) && !s.DateUnknown()
}

// imageExt returns shot["image"] as a string, or "" if absent/not a
// string/null.
func (s Shot) imageExt() string {
	v, _ := s["image"].(string)
	return v
}

// rowScanner is implemented by both *sql.Row and *sql.Rows, letting
// hydrateRow serve both a single-row lookup and a multi-row Query loop.
type rowScanner interface {
	Scan(dest ...any) error
}

// selectBase is the shots<->annotations left join every repository read here
// builds on.
const selectBase = `
	SELECT s.id, s.timestamp, s.duration, s.profile_name, s.data, s.machine_id, a.data AS ann_data, s.native_id, s.epoch
	FROM shots s LEFT JOIN annotations a ON a.shot_id = s.id
`

// hydrateRow scans one joined shots+annotations row and merges the JSON `data`
// blob's own keys over the fixed columns, then re-applies
// machineId/nativeId/annotation on top.
func hydrateRow(sc rowScanner) (Shot, error) {
	var id, timestamp, machineID int64
	var duration sql.NullInt64
	var profileName sql.NullString
	var data string
	var annData sql.NullString
	var nativeID sql.NullInt64
	var epoch int64

	if err := sc.Scan(&id, &timestamp, &duration, &profileName, &data, &machineID, &annData, &nativeID, &epoch); err != nil {
		return nil, err
	}
	return hydrateFields(id, timestamp, machineID, duration, profileName, data, annData, nativeID, epoch)
}

// hydrateFields is hydrateRow's body after the Scan — split out so the
// keyset-page query (paging.go), which scans the same seven shot columns
// plus a few score-cache columns in one row, can reuse the exact hydration
// logic without a second Scan signature drifting from this one.
func hydrateFields(id, timestamp, machineID int64, duration sql.NullInt64, profileName sql.NullString, data string, annData sql.NullString, nativeID sql.NullInt64, epoch int64) (Shot, error) {
	var rest map[string]any
	if data != "" {
		var raw map[string]stdjson.RawMessage
		if err := json.Unmarshal([]byte(data), &raw); err != nil {
			return nil, fmt.Errorf("shots: decoding shot %d data: %w", id, err)
		}
		rest = make(map[string]any, len(raw))
		for k, v := range raw {
			if k == "datapoints" {
				// Keep the datapoints series as raw JSON bytes instead of
				// boxing every sample into an []any: /shots.json hydrates
				// and re-serialises all 213 shots on every request and the
				// scorer only needs a handful of typed series
				// (scoreSeriesFromRaw), so the boxing + reflect-marshal of
				// these arrays was ~all of the endpoint's cost (#951). A
				// hand-built Shot (tests, demo data) still holds a
				// map[string]any here — DatapointsMap and extractScoreSeries
				// both accept either shape.
				cp := make(stdjson.RawMessage, len(v))
				copy(cp, v)
				rest[k] = cp
				continue
			}
			var val any
			if err := json.Unmarshal(v, &val); err != nil {
				return nil, fmt.Errorf("shots: decoding shot %d field %q: %w", id, k, err)
			}
			rest[k] = val
		}
	}
	if rest == nil {
		rest = map[string]any{}
	}

	shot := Shot{
		"id":        id,
		"timestamp": timestamp,
	}
	if duration.Valid {
		shot["duration"] = duration.Int64
	} else {
		shot["duration"] = nil
	}
	var pn any
	if profileName.Valid {
		pn = profileName.String
	}
	shot["profile_name"] = pn
	shot["profileName"] = pn

	for k, v := range rest {
		shot[k] = v
	}

	shot["machineId"] = machineID
	shot["nativeId"] = toNativeShotID(machineID, id)

	// #2315: after a shot counter reset the machine numbers its shots from 1
	// again, so its own number differs from nativeId (GLP's per-machine
	// number). Only then are the machine's number and the counter epoch
	// served; every shot of the first counter keeps its old shape.
	if epoch > 0 && nativeID.Valid {
		shot["machineShotId"] = nativeID.Int64
		shot["shotEpoch"] = epoch
	}

	if annData.Valid {
		var ann map[string]any
		if err := json.Unmarshal([]byte(annData.String), &ann); err != nil {
			return nil, fmt.Errorf("shots: decoding annotation for shot %d: %w", id, err)
		}
		shot["annotation"] = ann
	} else if v, ok := rest["annotation"]; ok {
		shot["annotation"] = v
	} else {
		shot["annotation"] = map[string]any{}
	}

	return shot, nil
}

// DatapointsMap returns a shot's "datapoints" as a decoded map[string]any.
// hydrateRow keeps that value as an encoding/json.RawMessage to keep
// /shots.json fast (see there); the callers that genuinely need the decoded
// series — the shot-detail view, the share-card renderer, the achievements
// engine — go through this. A Shot built by hand (tests, demo seed data)
// that still holds a map[string]any is returned as-is; anything missing or
// null yields an empty map, never nil.
func DatapointsMap(shot Shot) map[string]any {
	if shot == nil {
		return map[string]any{}
	}
	switch t := shot["datapoints"].(type) {
	case map[string]any:
		return t
	case stdjson.RawMessage:
		return decodeDatapoints(t)
	case []byte:
		return decodeDatapoints(t)
	default:
		return map[string]any{}
	}
}

func decodeDatapoints(raw []byte) map[string]any {
	if trimmed := bytes.TrimSpace(raw); len(trimmed) == 0 || string(trimmed) == "null" {
		return map[string]any{}
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		return map[string]any{}
	}
	return m
}

// decodeJSONValue decodes one JSON value SQLite's -> operator returned
// (SQL NULL for a missing key), the same decoder hydrateFields uses, so the
// value has the exact Go shape a hydrated shot would hold.
func decodeJSONValue(v sql.NullString) any {
	if !v.Valid {
		return nil
	}
	var out any
	if err := json.Unmarshal([]byte(v.String), &out); err != nil {
		return nil
	}
	return out
}
