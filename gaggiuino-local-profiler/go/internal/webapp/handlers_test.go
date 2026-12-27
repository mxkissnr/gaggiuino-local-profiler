package webapp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

const fakeIndex = "<!DOCTYPE html><html><head><title>GLP</title></head><body><div id=\"glp-app-root\"></div></body></html>"

func testHandlers(t *testing.T) *Handlers {
	t.Helper()
	return newHandlers(fstest.MapFS{
		"index.html":          {Data: []byte(fakeIndex)},
		"manifest.json":       {Data: []byte(`{"name":"GLP"}`)},
		"sw.js":               {Data: []byte("/* service worker */")},
		"assets/app-abc.js":   {Data: []byte("console.log(1)")},
		"assets/x-abc.js":     {Data: []byte("console.log(2)")},
		"countries-110m.json": {Data: []byte(`{"type":"Topology"}`)},
	})
}

// ingressRequest builds a request that auth.IsIngressRequest accepts: the
// X-Ingress-Path prefix plus a Supervisor-network source IP.
func ingressRequest(method, target string) *http.Request {
	r := httptest.NewRequest(method, target, nil)
	r.Header.Set("X-Ingress-Path", "/api/hassio_ingress/tok3n")
	r.RemoteAddr = "172.30.32.2:9000"
	return r
}

func TestIndex_ManifestInjectedWhenNotIngress(t *testing.T) {
	h := testHandlers(t)
	rec := httptest.NewRecorder()
	h.index(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `<link rel="manifest" href="manifest.json">`) {
		t.Errorf("non-Ingress GET / is missing the injected manifest link:\n%s", body)
	}
	if strings.Count(body, "</head>") != 1 {
		t.Errorf("</head> count = %d, want 1 (injection must not duplicate it)", strings.Count(body, "</head>"))
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("Content-Type = %q", ct)
	}
}

func TestIndex_NoManifestUnderIngress(t *testing.T) {
	h := testHandlers(t)
	rec := httptest.NewRecorder()
	h.index(rec, ingressRequest(http.MethodGet, "/"))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "manifest") {
		t.Errorf("Ingress GET / must not carry a manifest link:\n%s", rec.Body.String())
	}
}

func TestIndex_NoCacheHeaders(t *testing.T) {
	h := testHandlers(t)
	rec := httptest.NewRecorder()
	h.index(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	for k, want := range map[string]string{
		"Cache-Control": "no-cache, no-store, must-revalidate",
		"Pragma":        "no-cache",
		"Expires":       "0",
	} {
		if got := rec.Header().Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
}

func TestRoutes_IndexAndIndexHTML(t *testing.T) {
	mux := http.NewServeMux()
	testHandlers(t).RegisterRoutes(mux)

	for _, path := range []string{"/", "/index.html"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: status = %d", path, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), `id="glp-app-root"`) {
			t.Errorf("GET %s did not return the SPA shell:\n%s", path, rec.Body.String())
		}
	}
}

// TestRoutes_KioskRedirects covers #1267: the old /ui/kiosk address answers a
// 302 whose Location is relative (no leading slash) so it survives the Ingress
// prefix, and the original query string is carried onto the new kiosk page.
func TestRoutes_KioskRedirects(t *testing.T) {
	mux := http.NewServeMux()
	testHandlers(t).RegisterRoutes(mux)

	for _, tc := range []struct {
		target string
		want   string
	}{
		{"/ui/kiosk", "../kiosk.html"},
		{"/ui/kiosk?eink=1", "../kiosk.html?eink=1"},
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.target, nil))

		if rec.Code != http.StatusFound {
			t.Fatalf("GET %s: status = %d, want 302", tc.target, rec.Code)
		}
		loc := rec.Header().Get("Location")
		if strings.HasPrefix(loc, "/") {
			t.Errorf("GET %s: Location = %q, want a relative target (no leading slash)", tc.target, loc)
		}
		if loc != tc.want {
			t.Errorf("GET %s: Location = %q, want %q", tc.target, loc, tc.want)
		}
	}
}

func TestStatic_AssetsServed(t *testing.T) {
	mux := http.NewServeMux()
	testHandlers(t).RegisterRoutes(mux)

	cases := []struct {
		path        string
		wantStatus  int
		wantCTHas   string
		wantBodyHas string
	}{
		{"/manifest.json", 200, "json", `"name":"GLP"`},
		{"/sw.js", 200, "javascript", "service worker"},
		{"/assets/app-abc.js", 200, "javascript", "console.log"},
		{"/countries-110m.json", 200, "json", "Topology"},
		{"/does-not-exist.js", 404, "", ""},
		{"/assets/", 404, "", ""},
		{"/api/no-such-route", 404, "application/json", `"error"`},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != tc.wantStatus {
			t.Errorf("GET %s: status = %d, want %d", tc.path, rec.Code, tc.wantStatus)
			continue
		}
		if tc.wantCTHas != "" && !strings.Contains(rec.Header().Get("Content-Type"), tc.wantCTHas) {
			t.Errorf("GET %s: Content-Type = %q, want to contain %q", tc.path, rec.Header().Get("Content-Type"), tc.wantCTHas)
		}
		if tc.wantBodyHas != "" && !strings.Contains(rec.Body.String(), tc.wantBodyHas) {
			t.Errorf("GET %s: body = %q, want to contain %q", tc.path, rec.Body.String(), tc.wantBodyHas)
		}
	}
}

func TestStatic_RejectsTraversal(t *testing.T) {
	h := testHandlers(t)
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/x", nil)
	r.URL.Path = "/assets/../../etc/passwd" // bypass ServeMux path cleaning
	h.static(rec, r)
	if rec.Code != http.StatusNotFound {
		t.Errorf("traversal path: status = %d, want 404", rec.Code)
	}
}

func TestStatic_HTMLFileGetsNoCache(t *testing.T) {
	h := newHandlers(fstest.MapFS{
		"index.html":   {Data: []byte(fakeIndex)},
		"offline.html": {Data: []byte("<!DOCTYPE html><title>x</title>")},
	})
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/offline.html", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if rec.Header().Get("Cache-Control") != "no-cache, no-store, must-revalidate" {
		t.Errorf("a served .html file must carry no-cache headers, got %q", rec.Header().Get("Cache-Control"))
	}
}

// TestStatic_ImmutableHashedAssets covers #1404: content-hashed files under
// assets/ get a year-long immutable Cache-Control, while the un-hashed public
// files stay uncached and index.html keeps its existing no-cache headers.
func TestStatic_ImmutableHashedAssets(t *testing.T) {
	mux := http.NewServeMux()
	testHandlers(t).RegisterRoutes(mux)

	const immutable = "public, max-age=31536000, immutable"
	for _, tc := range []struct {
		path string
		want string
	}{
		{"/assets/x-abc.js", immutable},
		{"/assets/app-abc.js", immutable},
		{"/manifest.json", ""},
		{"/sw.js", ""},
		{"/index.html", "no-cache, no-store, must-revalidate"},
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s: status = %d, want 200", tc.path, rec.Code)
			continue
		}
		if got := rec.Header().Get("Cache-Control"); got != tc.want {
			t.Errorf("GET %s: Cache-Control = %q, want %q", tc.path, got, tc.want)
		}
	}
}

// TestEmbeddedBundle proves the real //go:embed all:dist resolves (against
// the committed placeholder in CI, or the real frontend build locally) and that
// GET / returns whatever index.html it holds.
func TestEmbeddedBundle(t *testing.T) {
	rec := httptest.NewRecorder()
	mux := http.NewServeMux()
	NewHandlers().RegisterRoutes(mux)
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /: status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "<title>GLP</title>") {
		t.Errorf("embedded index.html missing expected <title>:\n%s", rec.Body.String())
	}
}
