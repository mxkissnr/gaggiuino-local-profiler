package shots

import (
	"database/sql"
	"encoding/json"
	"testing"
)

// #2328: the annotation's grinderId, derived from the grinder name on every
// save, backfilled for annotations saved before it, and the stored name
// following a library rename.

// refGrinders is a library with two grinders.
func refGrinders() []map[string]any {
	return []map[string]any{
		{"id": float64(5), "name": "Niche Zero"},
		{"id": float64(6), "name": "Lagom"},
	}
}

// withGrinders installs grinders as the grinder source for one test.
func withGrinders(t *testing.T, grinders []map[string]any) {
	t.Helper()
	SetGrindersSource(func() ([]map[string]any, error) { return grinders, nil })
	t.Cleanup(func() { SetGrindersSource(nil) })
}

// storedAnnotation reads shot id's annotation row as stored.
func storedAnnotation(t *testing.T, sqlDB *sql.DB, id int64) map[string]any {
	t.Helper()
	var raw string
	if err := sqlDB.QueryRow(`SELECT data FROM annotations WHERE shot_id = ?`, id).Scan(&raw); err != nil {
		t.Fatalf("reading annotation %d: %v", id, err)
	}
	var ann map[string]any
	if err := json.Unmarshal([]byte(raw), &ann); err != nil {
		t.Fatalf("decoding annotation %d: %v", id, err)
	}
	return ann
}

func TestPatchAnnotation_StoresGrinderIDByName(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 1000, nil, "", nil, nil)
	withGrinders(t, refGrinders())
	if _, err := NewService(repo).PatchAnnotation(1, map[string]any{"grinder": " niche zero"}); err != nil {
		t.Fatalf("PatchAnnotation: %v", err)
	}
	if got := storedAnnotation(t, sqlDB, 1)["grinderId"]; got != float64(5) {
		t.Fatalf("grinderId = %v, want 5", got)
	}
}

func TestPatchAnnotation_ClientCannotSetGrinderID(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 1000, nil, "", nil, nil)
	withGrinders(t, refGrinders())
	if _, err := NewService(repo).PatchAnnotation(1, map[string]any{"grinder": "Lagom", "grinderId": float64(5)}); err != nil {
		t.Fatalf("PatchAnnotation: %v", err)
	}
	if got := storedAnnotation(t, sqlDB, 1)["grinderId"]; got != float64(6) {
		t.Fatalf("grinderId = %v, want 6 (from the name, not the client)", got)
	}
}

func TestPatchAnnotation_KeepsGrinderIDWhileNameUnchanged(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 1000, nil, "", nil, map[string]any{"grinder": "Niche", "grinderId": float64(5)})
	insertShot(t, sqlDB, 2, 2000, nil, "", nil, map[string]any{"grinder": "Gone", "grinderId": float64(9)})
	withGrinders(t, refGrinders())
	svc := NewService(repo)
	if _, err := svc.PatchAnnotation(1, map[string]any{"rating": float64(4), "grinder": "niche"}); err != nil {
		t.Fatalf("PatchAnnotation 1: %v", err)
	}
	if _, err := svc.PatchAnnotation(2, map[string]any{"rating": float64(3)}); err != nil {
		t.Fatalf("PatchAnnotation 2: %v", err)
	}
	if got := storedAnnotation(t, sqlDB, 1)["grinderId"]; got != float64(5) {
		t.Fatalf("shot 1 grinderId = %v, want the stored 5", got)
	}
	if got := storedAnnotation(t, sqlDB, 2)["grinderId"]; got != float64(9) {
		t.Fatalf("shot 2 grinderId = %v, want the stored 9 of a deleted grinder", got)
	}
}

func TestPatchAnnotation_ChangedGrinderNameFollowsTheName(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 1000, nil, "", nil, map[string]any{"grinder": "Niche Zero", "grinderId": float64(5)})
	withGrinders(t, refGrinders())
	svc := NewService(repo)
	if _, err := svc.PatchAnnotation(1, map[string]any{"grinder": "Lagom"}); err != nil {
		t.Fatalf("PatchAnnotation: %v", err)
	}
	if got := storedAnnotation(t, sqlDB, 1)["grinderId"]; got != float64(6) {
		t.Fatalf("grinderId = %v, want 6", got)
	}
	if _, err := svc.PatchAnnotation(1, map[string]any{"grinder": "My hand grinder"}); err != nil {
		t.Fatalf("PatchAnnotation: %v", err)
	}
	if got, ok := storedAnnotation(t, sqlDB, 1)["grinderId"]; ok {
		t.Fatalf("grinderId = %v, want none for a free-text grinder", got)
	}
	if _, err := svc.PatchAnnotation(1, map[string]any{"grinder": "Lagom"}); err != nil {
		t.Fatalf("PatchAnnotation: %v", err)
	}
	if _, err := svc.PatchAnnotation(1, map[string]any{"grinder": ""}); err != nil {
		t.Fatalf("PatchAnnotation: %v", err)
	}
	ann := storedAnnotation(t, sqlDB, 1)
	if _, ok := ann["grinderId"]; ok {
		t.Fatalf("annotation %v keeps a grinderId after the grinder was cleared", ann)
	}
}

func TestPatchAnnotation_NoGrindersSourceLeavesGrinderIDAlone(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 1000, nil, "", nil, map[string]any{"grinder": "Niche", "grinderId": float64(5)})
	SetGrindersSource(nil)
	if _, err := NewService(repo).PatchAnnotation(1, map[string]any{"grinder": "Lagom"}); err != nil {
		t.Fatalf("PatchAnnotation: %v", err)
	}
	if got := storedAnnotation(t, sqlDB, 1)["grinderId"]; got != float64(5) {
		t.Fatalf("grinderId = %v, want the stored 5 without a source", got)
	}
}

func TestBackfillGrinderIDs_NameOnlyAnnotations(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 1000, nil, "", nil, map[string]any{"grinder": "niche zero ", "rating": float64(4)})
	insertShot(t, sqlDB, 2, 2000, nil, "", nil, map[string]any{"grinder": "Unknown grinder"})
	insertShot(t, sqlDB, 3, 3000, nil, "", nil, map[string]any{"coffee": "A"})
	insertShot(t, sqlDB, 4, 4000, nil, "", nil, map[string]any{"grinder": "Lagom", "grinderId": float64(5)})
	insertShot(t, sqlDB, 5, 5000, nil, "", nil, map[string]any{"grinder": "Lagom", "grinderId": nil})

	changed, err := repo.BackfillGrinderIDs(refGrinders())
	if err != nil {
		t.Fatalf("BackfillGrinderIDs: %v", err)
	}
	if changed != 2 {
		t.Fatalf("changed = %d, want 2", changed)
	}
	if ann := storedAnnotation(t, sqlDB, 1); ann["grinderId"] != float64(5) || ann["grinder"] != "niche zero " || ann["rating"] != float64(4) {
		t.Fatalf("shot 1 = %v, want grinderId 5 and the other keys as stored", ann)
	}
	if ann := storedAnnotation(t, sqlDB, 2); len(ann) != 1 {
		t.Fatalf("shot 2 = %v, want a name that matches no grinder left without an id", ann)
	}
	if ann := storedAnnotation(t, sqlDB, 3); len(ann) != 1 {
		t.Fatalf("shot 3 = %v, want a shot without a grinder untouched", ann)
	}
	if got := storedAnnotation(t, sqlDB, 4)["grinderId"]; got != float64(5) {
		t.Fatalf("shot 4 grinderId = %v, want the stored 5 kept", got)
	}
	if got := storedAnnotation(t, sqlDB, 5)["grinderId"]; got != float64(6) {
		t.Fatalf("shot 5 grinderId = %v, want 6 for a null id", got)
	}
	again, err := repo.BackfillGrinderIDs(refGrinders())
	if err != nil || again != 0 {
		t.Fatalf("second pass changed %d (err %v), want 0", again, err)
	}
}

func TestRenameAnnotationGrinder_RewritesTheNameOfThatID(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 1000, nil, "", nil, map[string]any{"grinder": "Niche", "grinderId": float64(5), "notes": "x"})
	insertShot(t, sqlDB, 2, 2000, nil, "", nil, map[string]any{"grinder": "Niche"})
	insertShot(t, sqlDB, 3, 3000, nil, "", nil, map[string]any{"grinder": "Lagom", "grinderId": float64(6)})

	changed, err := repo.RenameAnnotationGrinder(5, " Niche Zero ")
	if err != nil {
		t.Fatalf("RenameAnnotationGrinder: %v", err)
	}
	if changed != 1 {
		t.Fatalf("changed = %d, want 1", changed)
	}
	if ann := storedAnnotation(t, sqlDB, 1); ann["grinder"] != "Niche Zero" || ann["grinderId"] != float64(5) || ann["notes"] != "x" {
		t.Fatalf("shot 1 = %v, want the new name and the other keys as stored", ann)
	}
	if got := storedAnnotation(t, sqlDB, 2)["grinder"]; got != "Niche" {
		t.Fatalf("shot 2 grinder = %v, want a shot without an id untouched", got)
	}
	if got := storedAnnotation(t, sqlDB, 3)["grinder"]; got != "Lagom" {
		t.Fatalf("shot 3 grinder = %v, want another grinder's shot untouched", got)
	}
}

func TestValidateAnnotation_GrinderIDMustBeAnInteger(t *testing.T) {
	if issues := ValidateAnnotation(map[string]any{"grinderId": "5"}); len(issues) != 1 || issues[0].Path != "grinderId" {
		t.Fatalf("issues = %v, want one grinderId issue", issues)
	}
	for _, v := range []any{float64(5), nil} {
		if issues := ValidateAnnotation(map[string]any{"grinderId": v}); len(issues) != 0 {
			t.Fatalf("grinderId %v: issues = %v, want none", v, issues)
		}
	}
}
