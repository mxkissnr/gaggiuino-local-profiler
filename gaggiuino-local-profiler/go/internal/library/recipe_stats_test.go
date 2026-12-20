package library

import (
	"net/http"
	"strconv"
	"testing"
)

func TestGetLibrary_RecipeStats(t *testing.T) {
	h, repo, sqlDB := newTestHandlers(t)
	recipe, err := CreateRecipe(repo, Entity{"name": "V60 Recipe"})
	if err != nil {
		t.Fatal(err)
	}
	recipeID, ok := beanRefID(recipe["id"])
	if !ok {
		t.Fatalf("recipe id: %+v", recipe["id"])
	}
	ann := `{"recipeId": ` + strconv.FormatInt(recipeID, 10) + `}`
	seed := func(id, machineID int64, data, annotation string, trashed bool) {
		if _, err := sqlDB.Exec(`INSERT INTO shots (id, timestamp, duration, profile_name, data, machine_id) VALUES (?, ?, 300, 'P', ?, ?)`, id, 1000+id, data, machineID); err != nil {
			t.Fatal(err)
		}
		if annotation != "" {
			if _, err := sqlDB.Exec(`INSERT INTO annotations (shot_id, data) VALUES (?, ?)`, id, annotation); err != nil {
				t.Fatal(err)
			}
		}
		if trashed {
			if _, err := sqlDB.Exec(`INSERT INTO trash (shot_id, deleted_at) VALUES (?, 1)`, id); err != nil {
				t.Fatal(err)
			}
		}
	}
	seed(1, 1, scorableShotData(), ann, false)  // scored 100, machine 1
	seed(2, 2, scorableShotData(), ann, false)  // scored 100, machine 2
	seed(3, 1, `{}`, ann, false)                // unscored, still counted
	seed(4, 1, scorableShotData(), ann, true)   // trashed: skipped
	seed(5, 1, scorableShotData(), `{}`, false) // no recipeId: skipped

	rec := doJSON(t, newMux(h), http.MethodGet, "/api/library", nil)
	body := decodeBody(t, rec.Body.Bytes())
	recipes, _ := body["recipes"].([]any)
	if len(recipes) != 1 {
		t.Fatalf("want one recipe, got %+v", body["recipes"])
	}
	got := recipes[0].(map[string]any)
	if got["shotCount"] != float64(3) {
		t.Fatalf("shotCount: %+v", got["shotCount"])
	}
	if got["avgScore"] != float64(100) {
		t.Fatalf("avgScore: %+v", got["avgScore"])
	}
}

func TestGetLibrary_RecipeStatsNoScoredShot(t *testing.T) {
	h, repo, sqlDB := newTestHandlers(t)
	withShot, err := CreateRecipe(repo, Entity{"name": "V60 Recipe"})
	if err != nil {
		t.Fatal(err)
	}
	withoutShot, err := CreateRecipe(repo, Entity{"name": "Empty Recipe"})
	if err != nil {
		t.Fatal(err)
	}
	recipeID, _ := beanRefID(withShot["id"])
	if _, err := sqlDB.Exec(`INSERT INTO shots (id, timestamp, duration, profile_name, data, machine_id) VALUES (1, 1001, 300, 'P', '{}', 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.Exec(`INSERT INTO annotations (shot_id, data) VALUES (1, ?)`, `{"recipeId": `+strconv.FormatInt(recipeID, 10)+`}`); err != nil {
		t.Fatal(err)
	}

	rec := doJSON(t, newMux(h), http.MethodGet, "/api/library", nil)
	body := decodeBody(t, rec.Body.Bytes())
	recipes, _ := body["recipes"].([]any)
	byID := map[float64]map[string]any{}
	for _, r := range recipes {
		m := r.(map[string]any)
		byID[m["id"].(float64)] = m
	}

	got := byID[float64(recipeID)]
	if got["shotCount"] != float64(1) {
		t.Fatalf("shotCount: %+v", got["shotCount"])
	}
	if v, ok := got["avgScore"]; !ok || v != nil {
		t.Fatalf("avgScore must be present and nil: %+v (present=%v)", v, ok)
	}

	emptyID, _ := beanRefID(withoutShot["id"])
	empty := byID[float64(emptyID)]
	if empty["shotCount"] != float64(0) {
		t.Fatalf("empty shotCount: %+v", empty["shotCount"])
	}
	if v, ok := empty["avgScore"]; !ok || v != nil {
		t.Fatalf("empty avgScore must be present and nil: %+v (present=%v)", v, ok)
	}
}

func TestRecipeStatsNotStored(t *testing.T) {
	h, repo, sqlDB := newTestHandlers(t)
	recipe, err := CreateRecipe(repo, Entity{"name": "V60 Recipe"})
	if err != nil {
		t.Fatal(err)
	}
	recipeID, _ := beanRefID(recipe["id"])
	if _, err := sqlDB.Exec(`INSERT INTO shots (id, timestamp, duration, profile_name, data, machine_id) VALUES (1, 1001, 300, 'P', ?, 1)`, scorableShotData()); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.Exec(`INSERT INTO annotations (shot_id, data) VALUES (1, ?)`, `{"recipeId": `+strconv.FormatInt(recipeID, 10)+`}`); err != nil {
		t.Fatal(err)
	}

	doJSON(t, newMux(h), http.MethodGet, "/api/library", nil)

	lib, err := repo.GetLibrary()
	if err != nil {
		t.Fatal(err)
	}
	if len(lib.Recipes) != 1 {
		t.Fatalf("want one stored recipe, got %d", len(lib.Recipes))
	}
	if _, ok := lib.Recipes[0]["shotCount"]; ok {
		t.Fatal("shotCount must not be stored")
	}
	if _, ok := lib.Recipes[0]["avgScore"]; ok {
		t.Fatal("avgScore must not be stored")
	}
}
