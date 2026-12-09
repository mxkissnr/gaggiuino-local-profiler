package library

import (
	"net/http"
	"testing"
)

// #2379: remembered grind settings and the shot defaults' default grinder
// link their library grinder by id.

func knownOf(t *testing.T, repo *Repository, beanID int64) []map[string]any {
	t.Helper()
	lib, err := repo.GetLibrary()
	if err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	for _, b := range lib.Beans {
		if id, _ := idOf(b, "id"); id == beanID {
			raw, _ := b["knownGrindSettings"].([]any)
			out := make([]map[string]any, 0, len(raw))
			for _, e := range raw {
				m, _ := e.(map[string]any)
				out = append(out, m)
			}
			return out
		}
	}
	t.Fatalf("bean %d not found", beanID)
	return nil
}

func seedGrinderLinks(t *testing.T, repo *Repository, known []any, grinders ...Entity) {
	t.Helper()
	lib := Library{Grinders: grinders, Beans: []Entity{{"id": int64(1), "name": "Alpha", "knownGrindSettings": known}}}
	if err := repo.SaveLibrary(lib); err != nil {
		t.Fatal(err)
	}
}

// A name-only entry gets its library grinder's id, an unknown name stays
// name-only, a stored id is kept, and a second run changes nothing.
func TestLinkGrinderNames_BackfillsKnownGrindIDs(t *testing.T) {
	h, repo, _ := newTestHandlers(t)
	seedGrinderLinks(t, repo, []any{
		map[string]any{"grinder": "niche zero", "grindSetting": "12"},
		map[string]any{"grinder": "Hand grinder", "grindSetting": "3"},
		map[string]any{"grinder": "Lagom", "grinderId": 6.0, "grindSetting": "9"},
	}, Entity{"id": int64(5), "name": "Niche Zero"}, Entity{"id": int64(6), "name": "Lagom"})

	for run := 1; run <= 2; run++ {
		if err := LinkGrinderNames(repo, h.shotsRepo); err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
		known := knownOf(t, repo, 1)
		if len(known) != 3 {
			t.Fatalf("run %d: %v", run, known)
		}
		if known[0]["grinderId"] != 5.0 || known[0]["grinder"] != "niche zero" || known[0]["grindSetting"] != "12" {
			t.Fatalf("run %d: matched entry = %v, want grinderId 5 and the stored name", run, known[0])
		}
		if _, has := known[1]["grinderId"]; has {
			t.Fatalf("run %d: a name no grinder carries got an id: %v", run, known[1])
		}
		if known[2]["grinderId"] != 6.0 {
			t.Fatalf("run %d: stored id changed: %v", run, known[2])
		}
	}
}

// The pre-#1954 shot-defaults grinder name becomes the default-grinder flag
// of the grinder it names; the saved name is cleared, the dose kept.
func TestLinkGrinderNames_AdoptsTheLegacyDefaultGrinder(t *testing.T) {
	h, repo, _ := newTestHandlers(t)
	seedGrinderLinks(t, repo, nil, Entity{"id": int64(5), "name": "Niche Zero"}, Entity{"id": int64(6), "name": "Lagom"})
	if err := h.shotsRepo.SaveShotDefaults(map[string]any{"grinder": "  NICHE zero ", "dose": 18.5}); err != nil {
		t.Fatal(err)
	}

	for run := 1; run <= 2; run++ {
		if err := LinkGrinderNames(repo, h.shotsRepo); err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
		lib, _ := repo.GetLibrary()
		if lib.Grinders[0]["isDefault"] != true {
			t.Fatalf("run %d: grinder 5 = %v, want the default flag", run, lib.Grinders[0])
		}
		if _, has := lib.Grinders[1]["isDefault"]; has {
			t.Fatalf("run %d: grinder 6 flagged too: %v", run, lib.Grinders[1])
		}
		defaults, _ := h.shotsRepo.GetShotDefaults()
		if defaults["grinder"] != "" || defaults["dose"] != 18.5 {
			t.Fatalf("run %d: defaults = %v, want the name cleared and the dose kept", run, defaults)
		}
	}
}

// An unmatched name, an already flagged other grinder, or no grinders at
// all leave the saved name alone and flag nothing.
func TestLinkGrinderNames_KeepsAnUnmatchedOrOverruledLegacyName(t *testing.T) {
	for _, c := range []struct {
		name     string
		legacy   string
		grinders []Entity
	}{
		{"no grinder carries the name", "K6", []Entity{{"id": int64(5), "name": "Niche Zero"}}},
		{"another grinder is the default", "Niche Zero", []Entity{{"id": int64(5), "name": "Niche Zero"}, {"id": int64(6), "name": "Lagom", "isDefault": true}}},
		{"the library has no grinders", "Niche Zero", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, repo, _ := newTestHandlers(t)
			seedGrinderLinks(t, repo, nil, c.grinders...)
			if err := h.shotsRepo.SaveShotDefaults(map[string]any{"grinder": c.legacy}); err != nil {
				t.Fatal(err)
			}
			if err := LinkGrinderNames(repo, h.shotsRepo); err != nil {
				t.Fatal(err)
			}
			if defaults, _ := h.shotsRepo.GetShotDefaults(); defaults["grinder"] != c.legacy {
				t.Fatalf("defaults = %v, want the saved name kept", defaults)
			}
			lib, _ := repo.GetLibrary()
			for _, g := range lib.Grinders {
				if id, _ := idOf(g, "id"); id == 5 && g["isDefault"] != nil {
					t.Fatalf("grinder 5 = %v, want no flag", g)
				}
			}
		})
	}
}

// A save on a library grinder stores its id and replaces the entry held for
// the same grinder under an old name; a free-text grinder stores no id.
func TestUpsertKnownGrindSetting_StoresTheGrinderID(t *testing.T) {
	lib := &Library{
		Grinders: []Entity{{"id": int64(5), "name": "Niche Zero"}},
		Beans: []Entity{{"id": int64(1), "name": "Alpha", "knownGrindSettings": []any{
			map[string]any{"grinder": "Old name", "grinderId": 5.0, "grindSetting": "10"},
			map[string]any{"grinder": "Hand", "grindSetting": "3"},
		}}},
	}
	bean, ok := UpsertKnownGrindSetting(lib, 1, "niche zero", "12")
	if !ok {
		t.Fatal("bean not found")
	}
	known, _ := bean["knownGrindSettings"].([]any)
	if len(known) != 2 {
		t.Fatalf("known = %v, want the grinder's entry replaced by id", known)
	}
	first, _ := known[0].(Entity)
	if first["grinderId"] != 5.0 || first["grinder"] != "niche zero" || first["grindSetting"] != "12" {
		t.Fatalf("first = %v", first)
	}
	bean, _ = UpsertKnownGrindSetting(lib, 1, "K6", "2")
	known, _ = bean["knownGrindSettings"].([]any)
	first, _ = known[0].(Entity)
	if _, has := first["grinderId"]; has || len(known) != 3 {
		t.Fatalf("free-text grinder = %v (all %v), want no id and nothing replaced", first, known)
	}
}

// A rename rewrites the remembered setting's stored name on the same id, the
// prefill and start grind follow it, and the next save does not duplicate it.
func TestRenameGrinder_KeepsKnownSettingAndDefaultGrinder(t *testing.T) {
	h, repo, _ := newTestHandlers(t)
	seedGrinderLinks(t, repo, []any{map[string]any{"grinder": "Niche Zero", "grindSetting": "12"}},
		Entity{"id": int64(5), "name": "Niche Zero"}, Entity{"id": int64(6), "name": "Lagom"})
	if err := h.shotsRepo.SaveShotDefaults(map[string]any{"grinder": "Niche Zero"}); err != nil {
		t.Fatal(err)
	}
	if err := LinkGrinderNames(repo, h.shotsRepo); err != nil {
		t.Fatal(err)
	}
	mux := newMux(h)
	if rec := doJSON(t, mux, http.MethodPut, "/api/library/grinder/5", mustMarshal(t, map[string]any{"name": "Niche Duo"})); rec.Code != http.StatusOK {
		t.Fatalf("rename: %d %s", rec.Code, rec.Body.String())
	}
	known := knownOf(t, repo, 1)
	if len(known) != 1 || known[0]["grinder"] != "Niche Duo" || known[0]["grinderId"] != 5.0 {
		t.Fatalf("after the rename known = %v, want the new name on the same id", known)
	}

	lib, _ := repo.GetLibrary()
	got, err := ComputeGrindSuggestion(lib, h.shotsRepo, 1, "Alpha", "Niche Duo")
	if err != nil {
		t.Fatal(err)
	}
	if got.Prefill.Grinder != "Niche Duo" || got.Prefill.GrindSetting != "12" {
		t.Fatalf("prefill = %+v, want the renamed default grinder and its remembered setting", got.Prefill)
	}
	if got.StartGrind == nil || *got.StartGrind != "12" {
		t.Fatalf("start grind = %v, want 12", got.StartGrind)
	}

	if rec := doJSON(t, mux, http.MethodPost, "/api/library/bean/1/known-grind", mustMarshal(t, map[string]any{"grinder": "Niche Duo", "grindSetting": "14"})); rec.Code != http.StatusOK {
		t.Fatalf("known-grind: %d %s", rec.Code, rec.Body.String())
	}
	if known := knownOf(t, repo, 1); len(known) != 1 || known[0]["grindSetting"] != "14" || known[0]["grinderId"] != 5.0 {
		t.Fatalf("after a new save known = %v, want one entry, no duplicate", known)
	}
}
