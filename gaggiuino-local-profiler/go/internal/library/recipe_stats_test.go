package library

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// recipeShotTime is a real shot date: undated shots are not counted (#2547).
const recipeShotTime = 1760000000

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
		if _, err := sqlDB.Exec(`INSERT INTO shots (id, timestamp, duration, profile_name, data, machine_id) VALUES (?, ?, 300, 'P', ?, ?)`, id, recipeShotTime+id, data, machineID); err != nil {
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
	seed(6, 1, scorableShotData(), ann, false)  // aborted (#2547): skipped
	seed(7, 1, scorableShotData(), ann, false)  // no real date (#2547): skipped
	if _, err := sqlDB.Exec(`UPDATE shots SET duration = 50 WHERE id = 6`); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.Exec(`UPDATE shots SET timestamp = 16 WHERE id = 7`); err != nil {
		t.Fatal(err)
	}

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
	if _, err := sqlDB.Exec(`INSERT INTO shots (id, timestamp, duration, profile_name, data, machine_id) VALUES (1, 1760000001, 300, 'P', '{}', 1)`); err != nil {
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
	if _, err := sqlDB.Exec(`INSERT INTO shots (id, timestamp, duration, profile_name, data, machine_id) VALUES (1, 1760000001, 300, 'P', ?, 1)`, scorableShotData()); err != nil {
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

// getLibraryRecipes is GET /api/library's recipes keyed by recipe id.
func getLibraryRecipes(t *testing.T, h *Handlers) map[int64]map[string]any {
	t.Helper()
	rec := doJSON(t, newMux(h), http.MethodGet, "/api/library", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	list, _ := decodeBody(t, rec.Body.Bytes())["recipes"].([]any)
	out := map[int64]map[string]any{}
	for _, raw := range list {
		r := raw.(map[string]any)
		out[int64(r["id"].(float64))] = r
	}
	return out
}

// #2480: which shots count for a recipe: a numeric recipeId above 0, from
// the annotations row or a legacy annotation inside the shot blob, with and
// without a grinder in the library.
func TestGetLibrary_RecipeStatsLinkRule(t *testing.T) {
	h, repo, sqlDB := newTestHandlers(t)
	if err := repo.SaveLibrary(Library{Recipes: []Entity{{"id": 7, "name": "Linked"}, {"id": 8, "name": "Never linked"}}}); err != nil {
		t.Fatal(err)
	}
	var legacy map[string]any
	if err := json.Unmarshal([]byte(scorableShotData()), &legacy); err != nil {
		t.Fatal(err)
	}
	legacy["annotation"] = map[string]any{"recipeId": 7}
	legacyData, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	for i, s := range []struct{ data, ann string }{
		{scorableShotData(), `{"recipeId": 7}`},    // counts, scored 100
		{string(legacyData), ``},                   // counts: legacy blob annotation, scored 100
		{string(legacyData), `{"recipeId": null}`}, // the row wins over the blob
		{scorableShotData(), `{"recipeId": "7"}`},  // a string is no id
		{scorableShotData(), `{"recipeId": 0}`},
		{scorableShotData(), `{"recipeId": -7}`},
		{scorableShotData(), `{"recipeId": 99}`}, // a recipe the library lost
		{scorableShotData(), ``},
	} {
		if _, err := sqlDB.Exec(`INSERT INTO shots (id, timestamp, duration, profile_name, data, machine_id) VALUES (?, ?, 300, 'P', ?, 1)`, i+1, recipeShotTime+i, s.data); err != nil {
			t.Fatal(err)
		}
		if s.ann != "" {
			if _, err := sqlDB.Exec(`INSERT INTO annotations (shot_id, data) VALUES (?, ?)`, i+1, s.ann); err != nil {
				t.Fatal(err)
			}
		}
	}
	check := func(name string) {
		t.Helper()
		got := getLibraryRecipes(t, h)
		if got[7]["shotCount"] != float64(2) || got[7]["avgScore"] != float64(100) {
			t.Errorf("%s: linked recipe = %v / %v, want 2 / 100", name, got[7]["shotCount"], got[7]["avgScore"])
		}
		if v, ok := got[8]["avgScore"]; got[8]["shotCount"] != float64(0) || !ok || v != nil {
			t.Errorf("%s: unlinked recipe = %v / %v (present %v), want 0 / null", name, got[8]["shotCount"], v, ok)
		}
	}
	check("no grinder")
	if _, err := CreateGrinder(repo, Entity{"name": "Niche Zero"}); err != nil {
		t.Fatal(err)
	}
	check("with grinder")
}

// statementLog opens connections of the wrapped driver that record every
// SQL statement. Only Prepare is visible on the returned connection, so
// database/sql sends every query through it.
type statementLog struct {
	drv  driver.Driver
	dsn  string
	seen []string
}

func (l *statementLog) Driver() driver.Driver { return l.drv }

func (l *statementLog) Connect(context.Context) (driver.Conn, error) {
	c, err := l.drv.Open(l.dsn)
	return loggedConn{c, l}, err
}

type loggedConn struct {
	driver.Conn
	log *statementLog
}

func (c loggedConn) Prepare(query string) (driver.Stmt, error) {
	c.log.seen = append(c.log.seen, query)
	return c.Conn.Prepare(query)
}

// #2480: the grinder wear and the recipe counts share one read of every
// shot's annotation. A second read of the whole history made GET
// /api/library 64 % slower than v3.10.0.
func TestGetLibrary_ReadsEveryAnnotationOnce(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	if err := repo.SaveLibrary(Library{
		Grinders: []Entity{{"id": 1, "name": "Niche Zero"}},
		Recipes:  []Entity{{"id": 7, "name": "Linked"}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.Exec(`INSERT INTO shots (id, timestamp, duration, profile_name, data, machine_id) VALUES (1, 1760000001, 300, 'P', ?, 1)`, scorableShotData()); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.Exec(`INSERT INTO annotations (shot_id, data) VALUES (1, '{"recipeId": 7}')`); err != nil {
		t.Fatal(err)
	}
	var path string
	if err := sqlDB.QueryRow(`SELECT file FROM pragma_database_list WHERE name = 'main'`).Scan(&path); err != nil {
		t.Fatal(err)
	}
	stmts := &statementLog{drv: sqlDB.Driver(), dsn: path}
	logged := sql.OpenDB(stmts)
	defer logged.Close()

	got := getLibraryRecipes(t, NewHandlers(NewRepository(logged), shots.NewRepository(logged)))
	if got[7]["shotCount"] != float64(1) || got[7]["avgScore"] != float64(100) {
		t.Fatalf("recipe stats = %v / %v, want 1 / 100", got[7]["shotCount"], got[7]["avgScore"])
	}
	passes := 0
	for _, q := range stmts.seen {
		if strings.Contains(q, `instr(s.data, '"annotation"')`) {
			passes++
		}
	}
	if passes != 1 {
		t.Errorf("GET /api/library read every shot's annotation %d times, want 1", passes)
	}
}
