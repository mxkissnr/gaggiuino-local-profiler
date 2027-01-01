package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/redact"
)

// Route is one GET route of the app's API as the read_app_data tool offers it.
type Route struct {
	Path  string // as in openapi.yaml, e.g. /api/machine/profile/{id}
	Query string // the query parameters worth naming to an assistant
	About string
}

// ReadableRoutes are the routes read_app_data answers (#2707). Every GET route
// of openapi.yaml is either here or in ClosedRoutes; cmd/server's route test
// enforces it, so a new page of the app cannot stay invisible by accident.
var ReadableRoutes = []Route{
	{"/api/shots", "limit, cursor, machine, trash=1", "shot list, also the trash"},
	{"/api/shots/last", "", "newest shot"},
	{"/api/shots/defaults", "", "values a new shot starts with"},
	{"/api/shots/{id}", "", "one shot with everything stored about it"},
	{"/api/shots/{id}/advice", "lang", "grind advice for a shot"},
	{"/api/library", "", "beans with bags, grinders, baskets, puck screens, recipes, milks"},
	{"/api/library/beans-info", "", "short bean list"},
	{"/api/library/freshness", "bean, level, days", "freshness windows and how an age is judged"},
	{"/api/library/grind-suggestion", "beanId, grinder", "grind suggestions for a bean"},
	{"/api/library/bean/{id}/profile-draft", "lang", "machine profile drafted from a bean"},
	{"/api/library/baskets", "", "baskets"},
	{"/api/library/puckscreens", "", "puck screens"},
	{"/api/library/milks", "", "milks"},
	{"/api/maintenance", "machineId", "maintenance tasks with thresholds"},
	{"/api/maintenance/log", "machineId", "completed maintenance"},
	{"/api/orders", "status, machine, history=1", "orders"},
	{"/api/orders/active-beans", "", "beans that can be ordered"},
	{"/api/orders/active-milks", "", "milks that can be ordered"},
	{"/api/orders/milk-stock", "", "milk stock and demand"},
	{"/api/orders/queue-eta", "machine", "waiting time of the order queue"},
	{"/api/orders/stats", "machine", "order statistics"},
	{"/api/orders/menu", "", "order menu"},
	{"/api/orders/settings", "", "order settings"},
	{"/api/menu", "", "drink types"},
	{"/api/status", "machineId", "app and machine status"},
	{"/api/switch", "machineId", "power switch state"},
	{"/api/machine/status", "", "last live status of the default machine"},
	{"/api/machine/live", "machineId", "last live sensor values"},
	{"/api/live/data", "machineId", "running brew"},
	{"/api/preheat", "machineId", "preheat progress"},
	{"/api/machine/profiles", "machineId", "profiles on the machine"},
	{"/api/machine/profile/{id}", "machineId", "one profile with all phases"},
	{"/api/machine/settings", "machineId, category", "the machine's own settings"},
	{"/api/machine/firmware/version", "machineId", "installed and latest firmware; lastKnown while the machine is off"},
	{"/api/machine/firmware/progress", "machineId", "running firmware update"},
	{"/api/machine/control/settings", "", "whether GLP may control the machine"},
	{"/api/machine/backups", "machineId", "stored machine backups"},
	{"/api/machine/backups/settings", "machineId (required)", "backup schedule"},
	{"/api/machine/backups/{id}", "", "one machine backup"},
	{"/api/machines", "", "configured machines"},
	{"/api/machines/{id}/delete-preview", "", "how much data belongs to a machine"},
	{"/api/machines/{id}/ingest-token", "", "when the machine's token was created"},
	{"/api/profile-time-targets", "machineId (required)", "target time per profile"},
	{"/api/analytics", "days, q, machine", "statistics page"},
	{"/api/analytics/dialin", "bean, n, machine", "dial-in page for a bean"},
	{"/api/analytics/bean-compare", "a, b, machine", "two beans (ids) compared"},
	{"/api/analytics/bean-rating", "bean, machine", "a bean's star rating"},
	{"/api/achievements", "lang", "achievements and progress"},
	{"/api/mqtt/settings", "", "live data connection"},
	{"/api/notify/settings", "", "notification settings"},
	{"/api/import/settings", "", "bean import settings"},
	{"/api/mcp/settings", "", "which MCP tools are on"},
	{"/api/ui-prefs", "", "display preferences"},
	{"/api/version", "", "app version and available update"},
}

// ClosedRoutes are the GET routes read_app_data refuses, with the reason.
var ClosedRoutes = map[string]string{
	"/api/token":                         "hands out the API token",
	"/api/orders/kiosk-key":              "hands out (and creates) the kiosk key",
	"/api/machine/backups/{id}/download": "contains the machine's secrets",
	"/api/debug/export-db":               "the whole database, secrets included",
	"/api/backup":                        "a file for a restore",
	"/api/shot-donation":                 "a file for a donation",
	"/api/debug/machine":                 "development only; /api/machine/status covers it",
	"/api/mqtt/discovery":                "Home Assistant's broker account",
	"/api/orders/mine":                   "needs a Home Assistant user id; /api/orders covers it",
	"/api/orders/notify-services":        "the devices of everybody in the household",
	"/api/orders/notify-mapping":         "the devices of everybody in the household",
	"/api/events":                        "an endless stream",
	"/api/openapi.json":                  "describes the API, holds no data",
	"/api/import/url":                    "makes the app open an address",
	"/api/library/scan/{barcode}":        "makes the app query an outside service",
	"/api/shots/{id}/card":               "an image",
	"/api/shots/{id}/chart.png":          "an image",
	"/api/shots/{id}/image":              "an image",
	"/api/library/bean/{id}/image":       "an image",
	"/api/library/grinder/{id}/image":    "an image",
	"/api/library/basket/{id}/image":     "an image",
	"/api/library/puckscreen/{id}/image": "an image",
}

// maxAppDataBytes bounds one answer: about what an assistant can take in at
// once. A longer list comes in parts.
const maxAppDataBytes = 48 << 10

type readAppDataInput struct {
	Path   string `json:"path" jsonschema:"one of the paths in the tool description, {id} filled in, query parameters appended, e.g. /api/analytics?days=30"`
	Field  string `json:"field,omitempty" jsonschema:"return only this top-level field of the answer, e.g. beans of /api/library"`
	ID     string `json:"id,omitempty" jsonschema:"when the answer (or field) is a list: return only the entry with this id"`
	Offset int    `json:"offset,omitempty" jsonschema:"when the answer (or field) is a list: start at this entry; pass next_offset of the previous answer"`
}

type readAppDataOutput struct {
	Data       any  `json:"data" jsonschema:"what the app's API answers; passwords, tokens, addresses, user ids and notification devices read [hidden]"`
	Total      *int `json:"total,omitempty" jsonschema:"number of entries when data is a list"`
	NextOffset *int `json:"next_offset,omitempty" jsonschema:"set when the list goes on: pass it as offset"`
}

func registerAppDataTool(srv *mcpsdk.Server, deps Deps) {
	if deps.API == nil {
		return
	}
	var about strings.Builder
	about.WriteString("Read anything the app shows that the other tools do not cover, as the app's own API returns it. " +
		"Prefer a specific tool where one fits. Use field, id and offset to keep large answers small. Read-only. Paths:")
	for _, route := range ReadableRoutes {
		about.WriteString("\n" + route.Path)
		if route.Query != "" {
			about.WriteString("?" + route.Query)
		}
		about.WriteString(" - " + route.About)
	}
	mcpsdk.AddTool(srv, &mcpsdk.Tool{
		Name:        "read_app_data",
		Title:       "Read app data",
		Description: about.String(),
		Annotations: readOnlyAnnotations("Read app data"),
		InputSchema: mustSchema[readAppDataInput](),
	}, func(ctx context.Context, _ *mcpsdk.CallToolRequest, in readAppDataInput) (*mcpsdk.CallToolResult, readAppDataOutput, error) {
		out, err := readAppData(ctx, deps.API, in)
		return nil, out, err
	})
}

func readAppData(ctx context.Context, api http.Handler, in readAppDataInput) (readAppDataOutput, error) {
	target, err := readableURL(in.Path)
	if err != nil {
		return readAppDataOutput{}, err
	}
	// A GET straight to the routes: this request already passed the API's own
	// token check.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return readAppDataOutput{}, errors.New("invalid path")
	}
	rec := &memoryResponse{header: http.Header{}, status: http.StatusOK}
	api.ServeHTTP(rec, req)
	if rec.status != http.StatusOK {
		return readAppDataOutput{}, fmt.Errorf("the app answered %d: %s", rec.status, redact.Redact(truncate(rec.body.String(), 300)))
	}
	dec := json.NewDecoder(&rec.body)
	dec.UseNumber() // ids stay exact
	var data any
	if err := dec.Decode(&data); err != nil {
		return readAppDataOutput{}, errors.New("the app's answer is not JSON")
	}
	return selectData(hideSecrets("", data), in)
}

// readableURL accepts a path of ReadableRoutes with its parameters filled in.
func readableURL(path string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(path))
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil {
		return nil, errors.New("path must be one of the listed paths, without a host")
	}
	for _, route := range ReadableRoutes {
		if matchesRoute(route.Path, u.Path) {
			return &url.URL{Path: u.Path, RawQuery: u.RawQuery}, nil
		}
	}
	return nil, fmt.Errorf("%q cannot be read; use one of the paths in the tool description", truncate(u.Path, 100))
}

func matchesRoute(pattern, path string) bool {
	want, got := strings.Split(pattern, "/"), strings.Split(path, "/")
	return slices.EqualFunc(want, got, func(w, g string) bool {
		if strings.HasPrefix(w, "{") {
			return g != "" && g != "." && g != ".."
		}
		return w == g
	})
}

// `machine` is the address in the maintenance log; machineId names the machine.
var secretKey = regexp.MustCompile(`(?i)(password|passwd|secret|token|apikey|api_key|username|ssid|host|hostname|baseurl|machineurl|userid|notifyservice|recipients)$|^machine$`)

// hideSecrets masks credentials, local addresses and the Home Assistant ids and
// devices of the household (on orders) anywhere in an answer. The
// API already leaves out passwords; this also covers a field added later.
// Public https links (a bean's product page) stay.
func hideSecrets(key string, v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, x := range t {
			t[k] = hideSecrets(k, x)
		}
	case []any:
		for i, x := range t {
			t[i] = hideSecrets(key, x)
		}
	case string:
		switch {
		case t == "":
		case secretKey.MatchString(key):
			return "[hidden]"
		case !strings.HasPrefix(t, "https://") || strings.ContainsAny(t, " \n"):
			return redact.Redact(t)
		}
	}
	return v
}

// selectData narrows an answer to what was asked for and to maxAppDataBytes.
func selectData(data any, in readAppDataInput) (readAppDataOutput, error) {
	if in.Field != "" {
		object, _ := data.(map[string]any)
		value, ok := object[in.Field]
		if !ok {
			return readAppDataOutput{}, fmt.Errorf("no field %q; the answer has: %s", in.Field, fieldSizes(data))
		}
		data = value
	}
	list, isList := data.([]any)
	if in.ID != "" {
		i := slices.IndexFunc(list, func(x any) bool {
			entry, _ := x.(map[string]any)
			return entry["id"] != nil && fmt.Sprint(entry["id"]) == in.ID
		})
		if i < 0 {
			return readAppDataOutput{}, fmt.Errorf("no entry with id %q in a list; the answer has: %s", in.ID, fieldSizes(data))
		}
		data, isList = list[i], false
	}
	if !isList {
		if size := jsonSize(data); size > maxAppDataBytes {
			return readAppDataOutput{}, fmt.Errorf("the answer is too large (%d bytes); ask for one field: %s", size, fieldSizes(data))
		}
		return readAppDataOutput{Data: data}, nil
	}

	total := len(list)
	start := min(max(in.Offset, 0), total)
	end, size := start, 0
	for end < total {
		size += jsonSize(list[end]) + 1
		if size > maxAppDataBytes {
			break
		}
		end++
	}
	if end == start && start < total {
		return readAppDataOutput{}, fmt.Errorf("entry %d alone is too large (%d bytes)", start, size)
	}
	out := readAppDataOutput{Data: list[start:end], Total: &total}
	if end < total {
		out.NextOffset = &end
	}
	return out, nil
}

func jsonSize(v any) int {
	b, _ := json.Marshal(v)
	return len(b)
}

func fieldSizes(data any) string {
	object, ok := data.(map[string]any)
	if !ok {
		if list, ok := data.([]any); ok {
			return fmt.Sprintf("a list of %d entries", len(list))
		}
		return "a single value"
	}
	parts := make([]string, 0, len(object))
	for k, v := range object {
		parts = append(parts, fmt.Sprintf("%s (%d bytes)", k, jsonSize(v)))
	}
	slices.Sort(parts)
	return strings.Join(parts, ", ")
}

// memoryResponse collects a handler's answer.
type memoryResponse struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (m *memoryResponse) Header() http.Header         { return m.header }
func (m *memoryResponse) WriteHeader(status int)      { m.status = status }
func (m *memoryResponse) Write(b []byte) (int, error) { return m.body.Write(b) }
