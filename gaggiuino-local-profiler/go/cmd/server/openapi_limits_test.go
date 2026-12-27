package main

// TestOpenAPIRequestLimits holds the server to the limits openapi.yaml
// documents for request bodies: a value on a limit is accepted, a value beyond
// it is rejected (4xx) or at least not stored. The limits are read from the
// spec, so a new field or route is covered, or reported, on its own.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/config"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
)

// Texts are made of "ä": two bytes, one character, so a limit counted in bytes
// is found too.

// limitBodies holds, per documented route, a valid request body. Nested limits
// are probed where the body has that object or list item.
var limitBodies = map[string]string{
	"POST /api/shots/{id}/annotate":           `{"analysis":{"text":"a","source":"b"},"beanMix":[{"coffee":"A","grams":9},{"coffee":"B","grams":9}]}`,
	"POST /api/dialin/next-grind":             `{"rounds":[{"shotId":1,"grindSetting":8}]}`,
	"POST /api/library/bean":                  `{"name":"BETA","stock_g":250,"origins":[{"code":"BR","percent":100}],"imageCrop":{"x":0,"y":0,"w":1,"h":1},"bags":[{"stock_g":250}],"knownGrindSettings":[{"grinder":"G","grindSetting":"8"}],"pinnedProfiles":[{"machineId":1,"name":"P"}]}`,
	"PUT /api/library/bean/{id}":              `{"name":"BETA","stock_g":250,"origins":[{"code":"BR","percent":100}],"imageCrop":{"x":0,"y":0,"w":1,"h":1},"bags":[{"stock_g":250}],"knownGrindSettings":[{"grinder":"G","grindSetting":"8"}],"pinnedProfiles":[{"machineId":1,"name":"P"}]}`,
	"POST /api/library/bean/{id}/new-bag":     `{"stock_g":250}`,
	"PUT /api/library/bean/{id}/bag/{bagId}":  `{"stock_g":250}`,
	"POST /api/library/bean/{id}/known-grind": `{"grinder":"G","grindSetting":"8"}`,
	"PUT /api/library/freshness":              `{"level":null,"degasUntil":7,"peakFrom":14,"peakUntil":30,"fadingUntil":60}`,
	"POST /api/library/grinder":               `{"name":"BETA"}`,
	"PUT /api/library/grinder/{id}":           `{"name":"BETA"}`,
	"POST /api/library/basket":                `{"name":"BETA"}`,
	"PUT /api/library/basket/{id}":            `{"name":"BETA"}`,
	"POST /api/library/puckscreen":            `{"name":"BETA"}`,
	"PUT /api/library/puckscreen/{id}":        `{"name":"BETA"}`,
	"POST /api/library/milk":                  `{"name":"BETA"}`,
	"PUT /api/library/milk/{id}":              `{"name":"BETA"}`,
	"POST /api/library/milk/{id}/deduct":      `{"ml":10}`,
	"POST /api/library/milk/{id}/restock":     `{"ml":10}`,
	"POST /api/library/recipe":                `{"name":"BETA","steps":[{"text":"a"}]}`,
	"PUT /api/library/recipe/{id}":            `{"name":"BETA","steps":[{"text":"a"}]}`,
	"POST /api/maintenance/{task}/threshold":  `{}`,
	"POST /api/maintenance/custom":            `{"label":"BETA","threshold_shots":10}`,
	"POST /api/maintenance/log":               `{"task":"descaling"}`,
	"POST /api/orders":                        `{"item":"Espresso","customer":"BETA"}`,
	"POST /api/orders/{id}/accept":            `{}`,
	"POST /api/orders/{id}/decline":           `{}`,
	"POST /api/orders/menu":                   `{"name":"BETA","variants":["a"]}`,
	"PUT /api/orders/menu/{id}":               `{"name":"BETA","variants":["a"]}`,
	"PUT /api/profile-time-targets":           `{"machineId":1,"profileName":"P","minS":5,"maxS":300}`,
	"POST /api/machines":                      `{"name":"BETA","type":"gaggiuino","host":"192.0.2.1"}`,
	"PUT /api/machines/{id}":                  `{"name":"BETA","type":"gaggiuino","host":"192.0.2.1"}`,
	"POST /api/import/settings":               `{"customShopifyDomains":["shop.example.com"]}`,
}

// limitsNotProbed lists routes with limits the test does not send, value = the reason.
var limitsNotProbed = map[string]string{
	"POST /api/dialin/profile-next":                     "needs a stored shot and a machine profile; covered in internal/shots",
	"POST /api/library/bean/{id}/adjust-frozen-portion": "needs a frozen portion; covered in internal/library",
	"POST /api/machine/opmode":                          "needs a reachable machine",
	"PUT /api/machine/firmware/channel":                 "needs a reachable GaggiMate; covered in internal/machines",
	"POST /api/machine/service-test":                    "needs a reachable machine",
	"POST /api/mqtt/settings":                           "needs a reachable machine",
	"POST /api/machine/backups":                         "needs a reachable machine",
	"POST /api/machine/backups/{id}/restore":            "needs a reachable machine",
	"POST /api/machine/backups/upload":                  "needs a backup document",
	"PUT /api/machine/backups/settings":                 "needs a machine",
	"POST /api/backup":                                  "answers with a zip",
	"POST /api/restore":                                 "replaces the data the other probes use",
	"POST /api/ingest/v0/shots":                         "needs a machine token; covered in internal/ingest",
	"POST /api/import/paste":                            "one 1 MiB text",
}

// limitFieldsSkipped lists fields ("METHOD /path .field", with everything below
// them), value = the reason.
var limitFieldsSkipped = map[string]string{
	"POST /api/library/bean .bags":                   "not read here: has its own route or is set once",
	"POST /api/library/bean .knownGrindSettings":     "not read here: has its own route or is set once",
	"POST /api/library/bean .pinnedProfiles":         "not read here: has its own route or is set once",
	"PUT /api/library/bean/{id} .bags":               "not read here: has its own route or is set once",
	"PUT /api/library/bean/{id} .knownGrindSettings": "not read here: has its own route or is set once",
	"PUT /api/library/bean/{id} .source":             "not read here: has its own route or is set once",
	"PUT /api/library/bean/{id} .importedAt":         "not read here: has its own route or is set once",
	"POST /api/library/bean .freshness":              "computed by the server, ignored in a request",
	"PUT /api/library/bean/{id} .freshness":          "computed by the server, ignored in a request",
	"POST /api/library/grinder .scale":               "its fields depend on each other; covered in internal/grindscale",
	"PUT /api/library/grinder/{id} .scale":           "its fields depend on each other; covered in internal/grindscale",
}

// limitsOnlyRejected lists routes whose number fields must be in order, so a
// limit value alone is not a valid body; only values beyond it are sent.
var limitsOnlyRejected = map[string]bool{
	"PUT /api/library/freshness":    true,
	"PUT /api/profile-time-targets": true,
}

// formattedText holds a valid value for text fields with a format of their own.
var formattedText = map[string]string{"roastDate": "2026-01-02", "importedAt": "2026-01-02", "brewRatio": "1:2.5", "origin": "BR", "code": "BR"}

type fieldLimit struct {
	path   []string // "[]" is the first item of a list
	schema map[string]any
}

type limitSpec struct{ root map[string]any }

func (s limitSpec) resolve(node any) map[string]any {
	m, _ := node.(map[string]any)
	for m != nil {
		ref, ok := m["$ref"].(string)
		if !ok {
			return m
		}
		var next any = s.root
		for _, part := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
			next = next.(map[string]any)[part]
		}
		m, _ = next.(map[string]any)
	}
	return nil
}

func (s limitSpec) limits(node any, path []string) []fieldLimit {
	m := s.resolve(node)
	if m == nil || len(path) > 8 {
		return nil
	}
	var out []fieldLimit
	for _, key := range []string{"minimum", "maximum", "maxLength", "minLength", "maxItems", "enum"} {
		if _, ok := m[key]; ok {
			out = append(out, fieldLimit{path, m})
			break
		}
	}
	for _, key := range []string{"allOf", "oneOf", "anyOf"} {
		parts, _ := m[key].([]any)
		for _, part := range parts {
			out = append(out, s.limits(part, path)...)
		}
	}
	props, _ := m["properties"].(map[string]any)
	for name, prop := range props {
		out = append(out, s.limits(prop, append(append([]string{}, path...), name))...)
	}
	if items, ok := m["items"]; ok {
		out = append(out, s.limits(items, append(append([]string{}, path...), "[]"))...)
	}
	return out
}

// lookup returns the value at path, and whether its parent exists.
func lookup(body any, path []string) (value any, parent bool) {
	for i, key := range path {
		last := i == len(path)-1
		if key == "[]" {
			list, _ := body.([]any)
			if len(list) == 0 {
				return nil, false
			}
			body = list[0]
			continue
		}
		m, ok := body.(map[string]any)
		if !ok {
			return nil, false
		}
		if body, ok = m[key]; !ok {
			return nil, last
		}
	}
	return body, true
}

func setAt(body any, path []string, value any) {
	parent, _ := lookup(body, path[:len(path)-1])
	switch p := parent.(type) {
	case map[string]any:
		p[path[len(path)-1]] = value
	case []any:
		p[0] = value
	}
}

type limitProbe struct {
	name   string
	value  any
	accept bool
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}

func probesFor(f fieldLimit, current any) []limitProbe {
	var out []limitProbe
	step := 0.5
	if f.schema["type"] == "integer" {
		step = 1
	}
	if v, ok := number(f.schema["minimum"]); ok {
		out = append(out, limitProbe{"minimum", v, f.schema["exclusiveMinimum"] != true}, limitProbe{"below minimum", v - step, false})
	}
	if v, ok := number(f.schema["maximum"]); ok {
		out = append(out, limitProbe{"maximum", v, true}, limitProbe{"above maximum", v + step, false})
	}
	if v, ok := number(f.schema["maxLength"]); ok {
		longest := strings.Repeat("ä", int(v))
		if formatted, ok := formattedText[f.path[len(f.path)-1]]; ok {
			longest = formatted
		}
		out = append(out, limitProbe{"maxLength", longest, true},
			limitProbe{"above maxLength", strings.Repeat("ä", int(v)+1), false})
	}
	if v, ok := number(f.schema["minLength"]); ok && v == 1 {
		out = append(out, limitProbe{"empty", "", false})
	}
	if v, ok := number(f.schema["maxItems"]); ok {
		if list, _ := current.([]any); len(list) > 0 {
			long := make([]any, int(v)+1)
			for i := range long {
				long[i] = list[0]
			}
			out = append(out, limitProbe{"above maxItems", long, false})
		}
	}
	if values, ok := f.schema["enum"].([]any); ok {
		for _, v := range values {
			out = append(out, limitProbe{fmt.Sprintf("enum %v", v), v, true})
		}
		if f.schema["type"] == "string" {
			out = append(out, limitProbe{"outside enum", "no-such-value", false})
		} else {
			out = append(out, limitProbe{"outside enum", 9999, false})
		}
	}
	return out
}

func (f fieldLimit) allows(v any) bool {
	if n, ok := number(v); ok {
		lo, hasLo := number(f.schema["minimum"])
		hi, hasHi := number(f.schema["maximum"])
		if (hasLo && (n < lo || (n == lo && f.schema["exclusiveMinimum"] == true))) || (hasHi && n > hi) {
			return false
		}
	}
	if s, ok := v.(string); ok {
		if hi, has := number(f.schema["maxLength"]); has && utf8.RuneCountInString(s) > int(hi) {
			return false
		}
		if lo, has := number(f.schema["minLength"]); has && utf8.RuneCountInString(s) < int(lo) {
			return false
		}
	}
	if list, ok := v.([]any); ok {
		if hi, has := number(f.schema["maxItems"]); has && len(list) > int(hi) {
			return false
		}
	}
	if values, ok := f.schema["enum"].([]any); ok && v != nil && v != "" {
		for _, allowed := range values {
			if reflect.DeepEqual(allowed, v) {
				return true
			}
			a, okA := number(allowed)
			n, okN := number(v)
			if okA && okN && a == n {
				return true
			}
		}
		return false
	}
	return true
}

func skippedField(name string) string {
	for skip := range limitFieldsSkipped {
		if name == skip || strings.HasPrefix(name, skip+".") {
			return skip
		}
	}
	return ""
}

type limitSender func(method, path string, body any) (int, any)

var limitTargets int

// limitTarget fills the parameters of a documented path with a new object of
// that kind, so no probe depends on what an earlier one left behind.
func limitTarget(t *testing.T, send limitSender, path string) string {
	t.Helper()
	if !strings.Contains(path, "{") {
		return path
	}
	if strings.Contains(path, "{task}") {
		// Only a custom task has a label; the first call creates it.
		send(http.MethodPost, "/api/maintenance/custom", map[string]any{"label": "limits"})
		return strings.ReplaceAll(path, "{task}", "custom_limits")
	}
	if strings.HasPrefix(path, "/api/shots/") {
		return strings.ReplaceAll(path, "{id}", "1")
	}
	head, _, ok := strings.Cut(path, "/{id}")
	if !ok {
		return path
	}
	// A new name each time: a drink on the menu must be unique (#2632).
	limitTargets++
	raw := strings.ReplaceAll(limitBodies["POST "+head], "BETA", fmt.Sprintf("BETA target %d", limitTargets))
	code, answer := send(http.MethodPost, head, json.RawMessage(raw))
	object, _ := answer.(map[string]any)
	id := object["id"]
	if code >= 300 || id == nil {
		t.Fatalf("creating an object at %s: HTTP %d %v", head, code, answer)
	}
	idText, isText := id.(string)
	if !isText {
		idText = fmt.Sprintf("%.0f", id)
	}
	path = strings.ReplaceAll(path, "{id}", idText)
	if bag, ok := lookup(answer, []string{"bags", "[]", "id"}); ok {
		path = strings.ReplaceAll(path, "{bagId}", fmt.Sprintf("%.0f", bag))
	}
	return path
}

// notStored reports whether an accepted answer shows that a value beyond the
// limit was cut, clamped or dropped.
func notStored(f fieldLimit, answer, stored, sent any) bool {
	if stored != nil {
		return f.allows(stored)
	}
	object, _ := answer.(map[string]any)
	if len(object) == 0 || (len(object) == 1 && object["ok"] == true) { // shows nothing
		return false
	}
	text, isText := sent.(string)
	return !isText || text == "" || !shows(answer, text)
}

func shows(answer any, text string) bool {
	raw, _ := json.Marshal(answer)
	return strings.Contains(string(raw), text)
}

func TestOpenAPIRequestLimits(t *testing.T) {
	specYAML, err := os.ReadFile("../../internal/system/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := yaml.Unmarshal(specYAML, &root); err != nil {
		t.Fatal(err)
	}
	spec := limitSpec{root}
	// Its own options file: options are cached per path across the package's tests.
	optionsFile := config.OptionsFile
	config.OptionsFile = filepath.Join(t.TempDir(), "options.json")
	t.Cleanup(func() { config.OptionsFile = optionsFile })
	if err := os.WriteFile(config.OptionsFile, []byte(`{"enable_orders": true}`), 0o600); err != nil {
		t.Fatal(err)
	}

	handler, sqlDB, dir := newTestApp(t, appConfig{port: "0", rateLimitWindow: time.Minute, rateLimitMax: 1_000_000})
	library.GeocodeHook = nil // a probe must not ask the geocoding service
	if _, err := sqlDB.Exec(`INSERT INTO shots (id, timestamp, duration, data) VALUES (1, 1760000000, 280, '{}')`); err != nil {
		t.Fatal(err)
	}
	token, err := os.ReadFile(filepath.Join(dir, "api_token.txt"))
	if err != nil {
		t.Fatal(err)
	}
	sent := 0
	var send limitSender = func(method, path string, body any) (int, any) {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Host = "localhost"
		// One client per request: some routes have their own rate limit per address.
		sent++
		req.RemoteAddr = fmt.Sprintf("10.0.%d.%d:1000", sent/250, sent%250+1)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-GLP-Token", strings.TrimSpace(string(token)))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		var out any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	var failures []string
	probed, used := 0, map[string]bool{}
	for path, item := range root["paths"].(map[string]any) {
		for method, op := range item.(map[string]any) {
			if method != "post" && method != "put" {
				continue
			}
			content, _ := spec.resolve(op.(map[string]any)["requestBody"])["content"].(map[string]any)
			media, _ := content["application/json"].(map[string]any)
			fields := spec.limits(media["schema"], nil)
			if len(fields) == 0 {
				continue
			}
			key := strings.ToUpper(method) + " " + path
			if _, ok := limitsNotProbed[key]; ok {
				used[key] = true
				continue
			}
			raw, ok := limitBodies[key]
			if !ok {
				failures = append(failures, key+"  has limits but no body in limitBodies")
				continue
			}
			used[key] = true
			for _, f := range fields {
				name := key + " ." + strings.Join(f.path, ".")
				if skip := skippedField(name); skip != "" {
					used[skip] = true
					continue
				}
				var base any
				if err := json.Unmarshal([]byte(raw), &base); err != nil {
					t.Fatalf("%s: %v", key, err)
				}
				current, reachable := lookup(base, f.path)
				if !reachable {
					failures = append(failures, name+"  is not reachable from the body in limitBodies")
					continue
				}
				for _, p := range probesFor(f, current) {
					if p.accept && limitsOnlyRejected[key] {
						continue
					}
					var body any
					// A new name each time: a custom maintenance task must be unique.
					_ = json.Unmarshal([]byte(strings.ReplaceAll(raw, "BETA", fmt.Sprintf("BETA %d", probed))), &body)
					setAt(body, f.path, p.value)
					target := limitTarget(t, send, path)
					code, answer := send(strings.ToUpper(method), target, body)
					probed++
					// The same full-length name is sent by POST and PUT.
					if m, ok := answer.(map[string]any); ok && strings.HasPrefix(path, "/api/orders/menu") && m["id"] != nil {
						send(http.MethodDelete, fmt.Sprintf("/api/orders/menu/%v", m["id"]), nil)
					}
					// Two routes answer with more than the object they changed.
					if m, ok := answer.(map[string]any); ok {
						for _, part := range []string{"annotation", "custom_limits"} {
							if m[part] != nil && strings.Contains(path, "{") {
								answer = m[part]
							}
						}
					}
					stored, _ := lookup(answer, f.path)
					switch {
					case code >= 500:
						failures = append(failures, fmt.Sprintf("%s: %s: HTTP %d %v", name, p.name, code, answer))
					case code == http.StatusNotFound:
						failures = append(failures, fmt.Sprintf("%s: %s: %s not found", name, p.name, target))
					case p.accept && code >= 300:
						failures = append(failures, fmt.Sprintf("%s: %s is documented as valid but got HTTP %d %v", name, p.name, code, answer))
					case p.name == "maxLength" && !shows(answer, p.value.(string)):
						failures = append(failures, fmt.Sprintf("%s: a text of the full length was not stored whole", name))
					case !p.accept && code < 300 && !notStored(f, answer, stored, p.value):
						failures = append(failures, fmt.Sprintf("%s: %s was accepted (stored: %.60v)", name, p.name, stored))
					}
				}
			}
		}
	}
	for _, table := range []map[string]string{limitBodies, limitsNotProbed, limitFieldsSkipped} {
		for key := range table {
			if !used[key] {
				failures = append(failures, key+"  is listed here but has no limits in openapi.yaml")
			}
		}
	}
	if probed < 100 {
		t.Errorf("only %d values probed; the spec parse likely broke", probed)
	}
	sort.Strings(failures)
	if len(failures) > 0 {
		t.Errorf("%d probes, openapi.yaml and the server disagree:\n  %s", probed, strings.Join(failures, "\n  "))
	}
}
