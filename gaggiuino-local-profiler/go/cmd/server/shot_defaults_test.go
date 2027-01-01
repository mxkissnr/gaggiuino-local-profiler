package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
)

// The app serves the shot defaults with the library's current bean name.
func TestShotDefaultsFollowTheLibrary(t *testing.T) {
	handler, sqlDB, dir := newTestApp(t, appConfig{port: "0", rateLimitWindow: time.Minute, rateLimitMax: 1_000_000})
	if err := library.NewRepository(sqlDB).SaveLibrary(library.Library{Beans: []library.Entity{{"id": int64(7), "name": "New name"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.Exec(`INSERT OR REPLACE INTO kv (key, value) VALUES ('shot_defaults', '{"beanId":7,"coffee":"Old name"}')`); err != nil {
		t.Fatal(err)
	}
	token, err := os.ReadFile(filepath.Join(dir, "api_token.txt"))
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/shots/defaults", nil)
	req.Host = "localhost"
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set("X-GLP-Token", strings.TrimSpace(string(token)))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"coffee":"New name"`) {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body.String())
	}
}
