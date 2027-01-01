package mcp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// #2705: what the server tells a client about itself matches its settings.
func TestServerDescribesItself(t *testing.T) {
	for _, write := range []bool{false, true} {
		h := NewHandler(Deps{Settings: settingsSource(true, write, false)})
		call := func(method string) map[string]any {
			t.Helper()
			req := httptest.NewRequest(http.MethodPost, Path, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"`+method+`","params":{"_meta":{
				"io.modelcontextprotocol/protocolVersion":"2026-07-28",
				"io.modelcontextprotocol/clientCapabilities":{}}}}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json, text/event-stream")
			req.Header.Set("MCP-Protocol-Version", "2026-07-28")
			req.Header.Set("Mcp-Method", method)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			var body struct{ Result map[string]any }
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Result == nil {
				t.Fatalf("%s = %d %s", method, rec.Code, rec.Body)
			}
			if got := body.Result["cacheScope"]; got != "private" {
				t.Errorf("write=%v: %s cacheScope = %v, want private", write, method, got)
			}
			return body.Result
		}
		call("tools/list")
		discover := call("server/discover")
		instructions, _ := discover["instructions"].(string)
		if got := strings.HasPrefix(instructions, "Read-only"); got == write {
			t.Errorf("write=%v: instructions start with %.30q", write, instructions)
		}
		capabilities, _ := discover["capabilities"].(map[string]any)
		if _, logging := capabilities["logging"]; logging || capabilities["tools"] == nil || capabilities["prompts"] == nil {
			t.Errorf("write=%v: capabilities = %v, want tools and prompts without logging", write, capabilities)
		}
	}
}
