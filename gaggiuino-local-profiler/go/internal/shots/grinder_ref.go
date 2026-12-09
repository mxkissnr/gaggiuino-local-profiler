package shots

import (
	"fmt"
	"log"
	"math"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/grindscale"
)

// #2328: a shot annotation names its grinder by the library grinder's id
// (grinderId) next to the name. The name stays the display fallback for a
// shot whose grinder left the library, and lookups fall back to it only for a
// shot stored without an id. The id is server-owned: PatchAnnotation derives
// it from the merged grinder name, BackfillGrinderIDs gives it to annotations
// saved before #2328 (at every start and after a restore), and a library
// rename rewrites the stored name of every shot carrying the id
// (RenameAnnotationGrinder), so the stored name never goes stale.

// grindersSource loads the library's grinders. cmd/server installs it (this
// package cannot import internal/library); without one PatchAnnotation leaves
// the stored grinderId alone.
var grindersSource atomic.Pointer[func() ([]map[string]any, error)]

// grindersSourceErrOnce logs a failing source only once.
var grindersSourceErrOnce sync.Once

// SetGrindersSource installs the process-wide grinder list source; nil
// restores the no-source behaviour.
func SetGrindersSource(fn func() ([]map[string]any, error)) {
	if fn == nil {
		grindersSource.Store(nil)
		return
	}
	grindersSource.Store(&fn)
}

// loadGrinders returns the library's grinders; false without a source or on a
// read error (logged once), and then no grinderId is derived.
func loadGrinders() ([]map[string]any, bool) {
	src := grindersSource.Load()
	if src == nil {
		return nil, false
	}
	grinders, err := (*src)()
	if err != nil {
		grindersSourceErrOnce.Do(func() {
			log.Printf("shots: grinder source unavailable, keeping the stored grinder id: %v", err)
		})
		return nil, false
	}
	return grinders, true
}

// AnnotationGrinderID is the library grinder id an annotation stores, 0 when
// it stores none.
func AnnotationGrinderID(ann map[string]any) int64 {
	f, ok := toFloat(ann["grinderId"])
	if !ok || f <= 0 || f != math.Trunc(f) {
		return 0
	}
	return int64(f)
}

// applyGrinderID sets the merged annotation's grinderId. prevName and prevID
// are the stored grinder name and id before the merge. Without a grinder name
// there is no id; while the name is unchanged (ignoring case and spaces) the
// stored id stays, even when that grinder left the library; a changed name
// takes the id of the library grinder of that name, and a name no library
// grinder carries (a free-text grinder) has no id.
func applyGrinderID(ann map[string]any, prevName string, prevID int64, grinders []map[string]any) {
	name := strings.TrimSpace(annotationStr(ann, "grinder"))
	delete(ann, "grinderId")
	if name == "" {
		return
	}
	if prevID > 0 && strings.EqualFold(strings.TrimSpace(prevName), name) {
		ann["grinderId"] = float64(prevID)
		return
	}
	if id, ok := grindscale.GrinderID(grindscale.FindGrinder(grinders, 0, name)); ok {
		ann["grinderId"] = float64(id)
	}
}

// BackfillGrinderIDs gives every stored annotation that names a grinder but
// stores no grinderId the id of the library grinder of that name (#2328),
// the same name match the lookups fall back to. A name no grinder carries
// stays without an id, so a later start can still attach it once such a
// grinder exists. Only the grinderId key is written, in place. Returns how
// many rows changed. The pass holds annotationMu; the caller loads the
// library before calling (lock order: annotationMu, then the library's).
func (r *Repository) BackfillGrinderIDs(grinders []map[string]any) (int, error) {
	if len(grinders) == 0 {
		return 0, nil
	}
	annotationMu.Lock()
	defer annotationMu.Unlock()

	rows, err := r.db.Query(`SELECT shot_id, json_extract(data, '$.grinder') FROM annotations
		WHERE json_valid(data) AND json_type(data, '$.grinder') = 'text'
		  AND coalesce(json_type(data, '$.grinderId'), 'null') = 'null'`)
	if err != nil {
		return 0, fmt.Errorf("shots: backfilling grinder ids: %w", err)
	}
	type update struct{ shotID, grinderID int64 }
	var pending []update
	for rows.Next() {
		var shotID int64
		var name string
		if err := rows.Scan(&shotID, &name); err != nil {
			_ = rows.Close()
			return 0, fmt.Errorf("shots: backfilling grinder ids: %w", err)
		}
		if id, ok := grindscale.GrinderID(grindscale.FindGrinder(grinders, 0, name)); ok {
			pending = append(pending, update{shotID, id})
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, fmt.Errorf("shots: backfilling grinder ids: %w", err)
	}
	if err := rows.Close(); err != nil {
		return 0, fmt.Errorf("shots: backfilling grinder ids: %w", err)
	}
	if len(pending) == 0 {
		return 0, nil
	}
	tx, err := r.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("shots: backfilling grinder ids: %w", err)
	}
	for _, u := range pending {
		if _, err := tx.Exec(`UPDATE annotations SET data = json_set(data, '$.grinderId', ?) WHERE shot_id = ?`, u.grinderID, u.shotID); err != nil {
			_ = tx.Rollback()
			return 0, fmt.Errorf("shots: backfilling grinder ids: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("shots: backfilling grinder ids: %w", err)
	}
	return len(pending), nil
}

// RenameAnnotationGrinder writes name as the grinder name of every annotation
// that stores grinderID (#2328), so the shot list, exports and the annotation
// panel show a renamed library grinder under its new name. Returns how many
// rows changed.
func (r *Repository) RenameAnnotationGrinder(grinderID int64, name string) (int, error) {
	name = strings.TrimSpace(name)
	if grinderID <= 0 || name == "" {
		return 0, nil
	}
	annotationMu.Lock()
	defer annotationMu.Unlock()
	res, err := r.db.Exec(`UPDATE annotations SET data = json_set(data, '$.grinder', ?)
		WHERE json_valid(data) AND json_extract(data, '$.grinderId') = ?
		  AND coalesce(json_extract(data, '$.grinder'), '') <> ?`, name, grinderID, name)
	if err != nil {
		return 0, fmt.Errorf("shots: renaming grinder %d on its shots: %w", grinderID, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("shots: renaming grinder %d on its shots: %w", grinderID, err)
	}
	if n < 0 || n > math.MaxInt32 {
		return 0, fmt.Errorf("shots: renaming grinder %d on its shots: unexpected row count %d", grinderID, n)
	}
	return int(n), nil
}
