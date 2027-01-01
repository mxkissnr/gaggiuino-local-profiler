package mcp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
)

func appDataServer(t *testing.T, routes map[string]string) (string, *[]string) {
	t.Helper()
	asked := &[]string{}
	api := http.NewServeMux()
	for path, body := range routes {
		api.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			*asked = append(*asked, r.URL.String())
			_, _ = w.Write([]byte(body))
		})
	}
	api.HandleFunc("GET /api/orders", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "dial tcp 192.168.1.5:80: token=abc", http.StatusNotFound)
	})
	mux := http.NewServeMux()
	mux.Handle(Path, NewHandler(Deps{API: api, Settings: settingsSource(true, false, false)}))
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts.URL + Path, asked
}

func TestReadAppData(t *testing.T) {
	var big []string
	for i := range 300 {
		big = append(big, fmt.Sprintf(`{"id":%d,"note":"%s"}`, 1783448234350+i, strings.Repeat("x", 300)))
	}
	endpoint, asked := appDataServer(t, map[string]string{
		"/api/library":              `{"beans":[` + strings.Join(big, ",") + `],"milks":[]}`,
		"/api/machine/profile/{id}": `{"name":"Lever"}`,
		"/api/mqtt/settings": `{"host":"broker.lan","username":"max","password":"geheim","hasPassword":true,
			"nested":[{"apiToken":"abc"}],"lastError":"Get \"http://192.168.1.5/x\": refused",
			"link":"https://example.com/bean","port":1883}`,
		"/api/token":           `{"token":"abc"}`,
		"/api/maintenance/log": `[{"machine":"gaggia.local","machineId":1,"task":"backflush"}]`,
		"/api/orders/settings": `{"broadcastRecipients":["notify.phone_a"],"baristaNotifyService":"notify.phone_b"}`,
		"/api/orders/stats":    `[{"id":"ord_1","customer":"Guest","haUserId":"u1d2","notifyService":"notify.phone_c"}]`,
	})
	session := connect(t, endpoint)
	read := func(args map[string]any) (map[string]any, string) {
		t.Helper()
		res := call(t, session, "read_app_data", args)
		if res.IsError {
			return nil, errorText(t, res)
		}
		b, _ := json.Marshal(res.StructuredContent)
		var out map[string]any
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatal(err)
		}
		return out, ""
	}

	out, _ := read(map[string]any{"path": "/api/machine/profile/3?machineId=2"})
	if data, _ := out["data"].(map[string]any); data["name"] != "Lever" || (*asked)[0] != "/api/machine/profile/3?machineId=2" {
		t.Errorf("profile = %v, asked %v", out, *asked)
	}

	// Secrets and local addresses are masked, everything else stays.
	out, _ = read(map[string]any{"path": "/api/mqtt/settings"})
	text := fmt.Sprint(out["data"])
	for _, leak := range []string{"broker.lan", "username:max", "geheim", "abc", "192.168"} {
		if strings.Contains(text, leak) {
			t.Errorf("%q leaks in %s", leak, text)
		}
	}
	for _, want := range []string{"hasPassword:true", "https://example.com/bean", "port:1883"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is missing in %s", want, text)
		}
	}

	// The maintenance log stores the machine's host name.
	out, _ = read(map[string]any{"path": "/api/maintenance/log"})
	if text := fmt.Sprint(out["data"]); strings.Contains(text, "gaggia") || !strings.Contains(text, "machineId:1") {
		t.Errorf("maintenance log = %s, want the host hidden", text)
	}

	// Orders keep the name, but not whose account and phone it is.
	for _, path := range []string{"/api/orders/settings", "/api/orders/stats"} {
		out, _ = read(map[string]any{"path": path})
		if text := fmt.Sprint(out["data"]); strings.Contains(text, "phone") || strings.Contains(text, "u1d2") || !strings.Contains(text, "[hidden]") {
			t.Errorf("%s = %s, want user id and devices hidden", path, text)
		}
	}
	if text := fmt.Sprint(out["data"]); !strings.Contains(text, "Guest") {
		t.Errorf("the order lost its name: %s", text)
	}

	// A large answer names its fields, a long list comes in parts.
	if _, msg := read(map[string]any{"path": "/api/library"}); !strings.Contains(msg, "beans (") {
		t.Errorf("large answer = %q, want the field names", msg)
	}
	seen, offset := 0, 0.0
	for range 10 {
		out, msg := read(map[string]any{"path": "/api/library", "field": "beans", "offset": offset})
		if msg != "" {
			t.Fatal(msg)
		}
		seen += len(out["data"].([]any))
		next, more := out["next_offset"].(float64)
		if !more {
			break
		}
		offset = next
	}
	if seen != 300 {
		t.Errorf("read %d beans in parts, want 300", seen)
	}
	out, _ = read(map[string]any{"path": "/api/library", "field": "beans", "id": "1783448234351"})
	if data, _ := out["data"].(map[string]any); data["id"] != 1783448234351.0 {
		t.Errorf("bean by id = %v", out)
	}

	// Closed, unknown and foreign paths never reach the API.
	before := len(*asked)
	for _, path := range []string{"/api/token", "/api/backup", "/api/nope", "http://example.com/api/library", "//example.com/api/library",
		"/api/machine/profile/../../token", "/api/machine/profile/..%2f..%2ftoken", "/api/machine/profile/", ""} {
		if _, msg := read(map[string]any{"path": path}); msg == "" {
			t.Errorf("%q was answered", path)
		}
	}
	if len(*asked) != before {
		t.Errorf("refused paths reached the API: %v", (*asked)[before:])
	}
	if _, msg := read(map[string]any{"path": "/api/orders"}); !strings.Contains(msg, "404") || strings.Contains(msg, "192.168") || strings.Contains(msg, "abc") {
		t.Errorf("error = %q, want the status without address and token", msg)
	}
}

// #2707: portions of a bag that is not in use yet count, and every bag with
// coffee is listed.
func TestListBeans_FrozenInNextBag(t *testing.T) {
	ts, libRepo, _, _ := newReadServer(t, fakePoller{})
	if err := libRepo.SaveLibrary(library.Library{Beans: []library.Entity{{
		"id": 1.0, "name": "Sertao", "enabled": true, "bags": []any{
			map[string]any{"id": 10.0, "stock_g": 0.0, "roastDate": "2026-10-01", "sortOrder": 1.0},
			map[string]any{"id": 11.0, "stock_g": 100.0, "roastDate": "2026-10-20", "sortOrder": 2.0},
			map[string]any{"id": 12.0, "stock_g": 250.0, "roastDate": "2026-11-26", "sortOrder": 3.0, "frozenPortions": []any{
				map[string]any{"id": 5.0, "portionWeight_g": 18.0, "portionCount": 13.0, "remainingCount": 13.0, "frozenAt": 1798282800000.0},
			}},
		},
	}}}); err != nil {
		t.Fatal(err)
	}
	var out listBeansOutput
	b, _ := json.Marshal(call(t, connect(t, ts.URL+Path), "list_beans", map[string]any{}).StructuredContent)
	if err := json.Unmarshal(b, &out); err != nil || len(out.Beans) != 1 {
		t.Fatalf("list_beans = %s, %v", b, err)
	}
	bean := out.Beans[0]
	if bean.FrozenPortionsG == nil || *bean.FrozenPortionsG != 234 || *bean.FrozenPortionsCount != 13 {
		t.Errorf("frozen = %v, want 234 g in 13 portions: %s", bean.FrozenPortionsG, b)
	}
	if bean.LooseG == nil || *bean.LooseG != 116 || bean.Freshness == "" {
		t.Errorf("loose = %v, freshness %q; want 116 g and a band: %s", bean.LooseG, bean.Freshness, b)
	}
	if len(bean.Bags) != 2 || !bean.Bags[0].InUse || bean.Bags[0].ID != 11 || bean.Bags[1].InUse || *bean.Bags[1].RemainingG != 250 {
		t.Fatalf("bags = %s, want 11 in use and 12 full", b)
	}
	if p := bean.Bags[1].FrozenPortions; len(p) != 1 || p[0].Count != 13 || p[0].AgeDays == nil || p[0].Freshness == "" {
		t.Errorf("portions = %+v", p)
	}
}
