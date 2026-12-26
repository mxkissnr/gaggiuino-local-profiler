package ingest

import (
	"database/sql"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/auth"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/db"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

const apiToken = "test-fixture-token-not-a-real-secret"

type env struct {
	t        *testing.T
	db       *sql.DB
	registry *machines.Registry
	repo     *shots.Repository
	h        http.Handler
	stored   int
}

// newEnv serves the routes behind the real auth middleware.
func newEnv(t *testing.T) *env {
	t.Helper()
	sqlDB, err := db.Open(filepath.Join(t.TempDir(), "glp.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	e := &env{t: t, db: sqlDB, registry: machines.NewRegistry(sqlDB), repo: shots.NewRepository(sqlDB)}
	if err := e.registry.EnsureDefaultMachine(); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	NewHandlers(sqlDB, e.registry, e.repo, func() { e.stored++ }).RegisterRoutes(mux)
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	e.h = auth.RequireToken(apiToken, nil, nil)(mux)
	return e
}

func (e *env) machine(name, typ string) *machines.Machine {
	e.t.Helper()
	host := "192.0.2.1"
	m, err := machines.CreateMachineChecked(e.t.Context(), e.registry, machines.MachineInput{Name: &name, Type: &typ, Host: &host})
	if err != nil {
		e.t.Fatal(err)
	}
	return m
}

func (e *env) do(method, path, body string, header ...string) (int, map[string]any) {
	e.t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	for i := 0; i < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, r)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func (e *env) token(m *machines.Machine) string {
	e.t.Helper()
	code, out := e.do("POST", "/api/machines/"+itoa(m.ID)+"/ingest-token", "", "X-GLP-Token", apiToken)
	token, _ := out["token"].(string)
	if code != 200 || token == "" {
		e.t.Fatalf("creating a token: %d %v", code, out)
	}
	return token
}

func (e *env) send(token, body string) (int, map[string]any) {
	e.t.Helper()
	return e.do("POST", auth.IngestShotsPath, body, "Authorization", "Bearer "+token)
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

func shotBody(id string, pressure float64) string {
	b, _ := json.Marshal(map[string]any{"shotId": id, "durationS": 25, "startedAt": "2026-01-02T08:00:00+01:00", "profileName": "P", "energyWh": 7.25,
		"firmware": map[string]any{"name": "fw", "version": "1.0"},
		"samples":  map[string]any{"timeS": []float64{0, 12.5, 25}, "pressureBar": []any{0, nil, pressure}}})
	return string(b)
}

func TestIngestStoresShotLikeAnyOther(t *testing.T) {
	e := newEnv(t)
	m := e.machine("Mine", machines.TypeOther)
	if m.Host != "" {
		t.Errorf("host = %q, want none for a machine GLP never connects to", m.Host)
	}
	token := e.token(m)
	code, out := e.send(token, shotBody("a", 9.04))
	if code != 201 || out["status"] != "stored" {
		t.Fatalf("got %d %v", code, out)
	}
	id := int64(out["id"].(float64))
	if want := shots.ToGlobalShotID(m.ID, 1); id != want {
		t.Errorf("id = %d, want %d", id, want)
	}
	shot, err := e.repo.FindByID(id)
	if err != nil || shot == nil {
		t.Fatalf("stored shot: %v %v", shot, err)
	}
	if got := shots.TimestampOf(shot); got != time.Date(2026, 1, 2, 7, 0, 0, 0, time.UTC).Unix() {
		t.Errorf("timestamp = %d", got)
	}
	if shot["profileName"] != "P" || shot["machineId"] != m.ID || shot["glpFirmwareVersion"] != "1.0" {
		t.Errorf("shot = %v", shot)
	}
	series := shots.SplitSeries(shot["datapoints"].(json.RawMessage))
	if string(series["timeInShot"]) != "[0,125,250]" || string(series["pressure"]) != "[0,null,90]" {
		t.Errorf("datapoints = %s", shot["datapoints"])
	}
	if _, ok := series["temperature"]; ok {
		t.Error("a series the machine did not send must stay out")
	}
	metrics := shots.ComputeShotMetrics(shot)
	if !metrics.HasEnergy || metrics.EnergyWh != 7.25 || metrics.DurationSecs != 25 {
		t.Errorf("metrics = %+v", metrics)
	}
	if e.stored != 1 {
		t.Errorf("onStored ran %d times, want 1", e.stored)
	}
}

func TestIngestResendDeleteAndReusedID(t *testing.T) {
	e := newEnv(t)
	token := e.token(e.machine("Mine", machines.TypeOther))
	_, first := e.send(token, shotBody("a", 9))
	if code, out := e.send(token, shotBody("a", 9)); code != 200 || out["status"] != "duplicate" || out["id"] != first["id"] {
		t.Errorf("sent again: %d %v", code, out)
	}
	if code, out := e.send(token, shotBody("a", 6)); code != 409 || out["code"] != "shot_id_reused" {
		t.Errorf("other shot under the same id: %d %v", code, out)
	}
	if _, err := e.db.Exec(`DELETE FROM shots`); err != nil {
		t.Fatal(err)
	}
	if code, out := e.send(token, shotBody("a", 9)); code != 200 || out["status"] != "duplicate" {
		t.Errorf("deleted shot sent again: %d %v", code, out)
	}
	if n, _ := e.repo.Count(); n != 0 {
		t.Errorf("%d shots, want the deleted one to stay away", n)
	}
	if _, out := e.send(token, shotBody("b", 9)); out["id"] == first["id"] {
		t.Error("a new shot got a deleted shot's id")
	}
	if e.stored != 2 {
		t.Errorf("onStored ran %d times, want 2", e.stored)
	}
}

func TestIngestSkipsBlocklistedNumbers(t *testing.T) {
	e := newEnv(t)
	m := e.machine("Mine", machines.TypeOther)
	if err := e.repo.AppendToBlocklist(itoa(shots.ToGlobalShotID(m.ID, 7))); err != nil {
		t.Fatal(err)
	}
	_, out := e.send(e.token(m), shotBody("a", 9))
	if want := float64(shots.ToGlobalShotID(m.ID, 8)); out["id"] != want {
		t.Errorf("id = %v, want %v", out["id"], want)
	}
}

func TestIngestConcurrentRequests(t *testing.T) {
	e := newEnv(t)
	token := e.token(e.machine("Mine", machines.TypeOther))
	ids := make([]any, 20)
	var wg sync.WaitGroup
	e2 := *e // onStored counts without a lock; the count is not read here
	mux := http.NewServeMux()
	NewHandlers(e.db, e.registry, e.repo, nil).RegisterRoutes(mux)
	e2.h = mux
	for i := range ids {
		wg.Go(func() {
			_, out := e2.send(token, shotBody(itoa(int64(i/2)), 9))
			ids[i] = out["id"]
		})
	}
	wg.Wait()
	for i := 0; i < len(ids); i += 2 {
		if ids[i] == nil || ids[i] != ids[i+1] {
			t.Errorf("one shot sent twice got ids %v and %v", ids[i], ids[i+1])
		}
	}
	if n, _ := e.repo.Count(); n != 10 {
		t.Errorf("%d shots stored, want 10", n)
	}
}

func TestMachineTokenReachesOnlyIngest(t *testing.T) {
	e := newEnv(t)
	m := e.machine("Mine", machines.TypeOther)
	token := e.token(m)
	for _, route := range []string{"GET /api/shots", "GET /api/machines", "POST /api/machines/" + itoa(m.ID) + "/ingest-token",
		"GET " + auth.IngestShotsPath, "POST " + auth.IngestShotsPath + "/", "POST /api/backup"} {
		method, path, _ := strings.Cut(route, " ")
		for _, header := range [][]string{{"Authorization", "Bearer " + token}, {"X-GLP-Token", token}} {
			if code, _ := e.do(method, path, shotBody("a", 9), header...); code != 401 {
				t.Errorf("%s with %s: %d, want 401", route, header[0], code)
			}
		}
	}
	for _, header := range [][]string{{}, {"X-GLP-Token", apiToken}, {"Authorization", "Bearer " + apiToken}, {"Authorization", "Bearer glpm_"}, {"Authorization", token}} {
		if code, _ := e.do("POST", auth.IngestShotsPath, shotBody("a", 9), header...); code != 401 {
			t.Errorf("ingest with %v: %d, want 401", header, code)
		}
	}
}

func TestMachineTokenEnds(t *testing.T) {
	e := newEnv(t)
	m := e.machine("Mine", machines.TypeOther)
	old := e.token(m)
	token := e.token(m)
	if code, _ := e.send(old, shotBody("a", 9)); code != 401 {
		t.Errorf("replaced token: %d, want 401", code)
	}
	var plain int
	if err := e.db.QueryRow(`SELECT COUNT(*) FROM ingest_tokens WHERE token_hash LIKE '%' || ? || '%'`, strings.TrimPrefix(token, tokenPrefix)).Scan(&plain); err != nil || plain != 0 {
		t.Errorf("the token itself is stored (%d, %v)", plain, err)
	}
	off := false
	if _, _, err := machines.UpdateMachineChecked(t.Context(), e.registry, m.ID, machines.MachineInput{Enabled: &off}, nil); err != nil {
		t.Fatal(err)
	}
	if code, _ := e.send(token, shotBody("a", 9)); code != 403 {
		t.Errorf("disabled machine: %d, want 403", code)
	}

	// A backup of another install may give the id to another machine.
	other := *m
	other.CreatedAt++
	other.Enabled = true
	if _, err := e.registry.RestoreMachines([]machines.Machine{other}); err != nil {
		t.Fatal(err)
	}
	if code, _ := e.send(token, shotBody("a", 9)); code != 401 {
		t.Errorf("token after its machine was replaced: %d, want 401", code)
	}
	if _, out := e.do("GET", "/api/machines/"+itoa(m.ID)+"/ingest-token", "", "X-GLP-Token", apiToken); out["createdAt"] != nil {
		t.Errorf("replaced machine shows a token: %v", out)
	}
}

func TestTokenOnlyForOtherMachines(t *testing.T) {
	e := newEnv(t)
	if code, _ := e.do("POST", "/api/machines/1/ingest-token", "", "X-GLP-Token", apiToken); code != 400 {
		t.Errorf("Gaggiuino: %d, want 400", code)
	}
	if code, _ := e.do("POST", "/api/machines/99/ingest-token", "", "X-GLP-Token", apiToken); code != 404 {
		t.Errorf("unknown machine: %d, want 404", code)
	}
}

func TestTypeChangeNeedsAMachineWithoutShots(t *testing.T) {
	e := newEnv(t)
	other, pulled := machines.TypeOther, "gaggiuino"
	change := func(id int64, typ string) error {
		host := "192.0.2.1"
		_, _, err := machines.UpdateMachineChecked(t.Context(), e.registry, id, machines.MachineInput{Type: &typ, Host: &host}, nil)
		return err
	}
	if err := change(1, other); err != nil {
		t.Fatalf("empty default machine to other: %v", err)
	}
	m, _ := e.registry.GetMachine(1)
	if m.Host != "" {
		t.Errorf("host = %q after the change, want none", m.Host)
	}
	if code, out := e.send(e.token(m), shotBody("a", 9)); code != 201 || out["id"] != 1.0 {
		t.Fatalf("shot of the default machine: %d %v", code, out)
	}
	if err := change(1, pulled); err == nil {
		t.Error("a machine with shots changed its type")
	}
}

func TestDryRunNamesEveryProblem(t *testing.T) {
	e := newEnv(t)
	token := e.token(e.machine("Mine", machines.TypeOther))
	dry := func(body string) (int, map[string]any) {
		return e.do("POST", auth.IngestShotsPath+"?dryRun=1", body, "Authorization", "Bearer "+token)
	}
	code, out := dry(`{"shotId":12,"startedAt":"yesterday","durationS":9999,"profileName":["x"],"energyWh":"7","pressure":[1],
		"firmware":"x","samples":{"timeS":[0,2,1],"pressureBar":[0,99,1],"flowMlS":[1],"weightG":"x","presure":[1]}}`)
	if code != 400 {
		t.Fatalf("got %d %v", code, out)
	}
	got := map[string]bool{}
	for _, p := range out["problems"].([]any) {
		got[p.(map[string]any)["field"].(string)] = true
	}
	for _, f := range []string{"shotId", "startedAt", "durationS", "profileName", "energyWh", "firmware", "samples.timeS[2]", "samples.pressureBar[1]", "samples.flowMlS", "samples.weightG"} {
		if !got[f] {
			t.Errorf("no problem named for %s in %v", f, got)
		}
	}
	if ignored, _ := json.Marshal(out["ignored"]); string(ignored) != `["pressure","samples.presure"]` {
		t.Errorf("ignored = %s", ignored)
	}
	if code, out := dry(shotBody("a", 9)); code != 200 || out["status"] != "valid" {
		t.Errorf("valid shot: %d %v", code, out)
	}
	if n, _ := e.repo.Count(); n != 0 || e.stored != 0 {
		t.Error("a dry run stored something")
	}
}

func TestParseRefuses(t *testing.T) {
	long := strings.Repeat("1,", maxSamples) + "1"
	for name, body := range map[string]string{
		"empty": ``, "null": `null`, "list": `[]`,
		"no id":           `{"durationS":5,"samples":{"timeS":[0,1],"weightG":[0,1]}}`,
		"empty id":        `{"shotId":"","durationS":5,"samples":{"timeS":[0,1],"weightG":[0,1]}}`,
		"long id":         `{"shotId":"` + strings.Repeat("a", maxShotIDLen+1) + `","durationS":5,"samples":{"timeS":[0,1],"weightG":[0,1]}}`,
		"control":         `{"shotId":"a\u0000","durationS":5,"samples":{"timeS":[0,1],"weightG":[0,1]}}`,
		"no duration":     `{"shotId":"a","samples":{"timeS":[0,1],"weightG":[0,1]}}`,
		"zero duration":   `{"shotId":"a","durationS":0,"samples":{"timeS":[0,1],"weightG":[0,1]}}`,
		"no samples":      `{"shotId":"a","durationS":5}`,
		"only times":      `{"shotId":"a","durationS":5,"samples":{"timeS":[0,1]}}`,
		"null series":     `{"shotId":"a","durationS":5,"samples":{"timeS":[0,1],"weightG":null}}`,
		"null time":       `{"shotId":"a","durationS":5,"samples":{"timeS":[0,null],"weightG":[0,1]}}`,
		"one sample":      `{"shotId":"a","durationS":5,"samples":{"timeS":[0],"weightG":[0]}}`,
		"too many":        `{"shotId":"a","durationS":5,"samples":{"timeS":[` + long + `],"weightG":[` + long + `]}}`,
		"clock not set":   `{"shotId":"a","startedAt":"1970-01-01T00:00:16Z","durationS":5,"samples":{"timeS":[0,1],"weightG":[0,1]}}`,
		"no time zone":    `{"shotId":"a","startedAt":"2026-01-01T00:00:16","durationS":5,"samples":{"timeS":[0,1],"weightG":[0,1]}}`,
		"far too precise": `{"shotId":"a","durationS":1e400,"samples":{"timeS":[0,1],"weightG":[0,1]}}`,
	} {
		if got, problems, _ := parse(json.RawMessage(body), time.Now()); got != nil || len(problems) == 0 {
			t.Errorf("%s was accepted", name)
		}
	}
}

// Every example shot, the ones other projects contributed included, must stay
// valid: a change of the format that breaks one breaks that machine.
func TestExampleShots(t *testing.T) {
	files, _ := filepath.Glob("testdata/shots/*.json")
	if len(files) < 2 {
		t.Fatalf("found %d example shots", len(files))
	}
	for _, f := range files {
		body, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		got, problems, ignored := parse(body, time.Now())
		if got == nil || len(ignored) > 0 {
			t.Errorf("%s: problems %v, ignored %v", f, problems, ignored)
		}
	}
}

// The published schema names exactly the fields and limits the server checks.
func TestSchemaMatchesParser(t *testing.T) {
	raw, err := os.ReadFile("../../../../docs/open-interface/shot.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties struct {
			ShotID  struct{ MaxLength int }
			Samples struct {
				Properties map[string]struct {
					MaxItems int
					Items    struct{ Minimum, Maximum float64 }
				}
			}
			DurationS struct{ Maximum float64 }
		}
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	p := schema.Properties
	if p.ShotID.MaxLength != maxShotIDLen || p.DurationS.Maximum != maxDurationS {
		t.Errorf("limits differ: %+v", p)
	}
	if len(p.Samples.Properties) != len(series)+1 {
		t.Errorf("schema has %d series, the server %d", len(p.Samples.Properties), len(series)+1)
	}
	for _, s := range series {
		got := p.Samples.Properties[s.field]
		if got.MaxItems != maxSamples || math.Abs(got.Items.Minimum-s.min) > 0 || math.Abs(got.Items.Maximum-s.max) > 0 {
			t.Errorf("%s: schema %+v, server %v to %v", s.field, got, s.min, s.max)
		}
	}
}
