package webapp

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestStaticGzip(t *testing.T) {
	js := strings.Repeat("console.log('hello');\n", 200)
	h := newHandlers(fstest.MapFS{
		"index.html":     {Data: []byte("<html><head></head>" + strings.Repeat("<p>x</p>", 200) + "</html>")},
		"assets/a-1.js":  {Data: []byte(js)},
		"assets/f.woff2": {Data: []byte(strings.Repeat("a", 2000))},
	})
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)
	get := func(path, accept, rng string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Accept-Encoding", accept)
		if rng != "" {
			req.Header.Set("Range", rng)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	for range 2 { // the second answer comes from the cache
		rec := get("/assets/a-1.js", "br, gzip;q=0.8", "")
		if rec.Header().Get("Content-Encoding") != "gzip" || rec.Body.Len() >= len(js) {
			t.Fatalf("script not compressed: %v, %d bytes", rec.Header(), rec.Body.Len())
		}
		if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/javascript") || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") || rec.Header().Get("Vary") != "Accept-Encoding" {
			t.Fatalf("headers = %v", rec.Header())
		}
		zr, err := gzip.NewReader(rec.Body)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := io.ReadAll(zr); string(got) != js {
			t.Fatal("decompressed script differs from the source")
		}
	}

	for name, rec := range map[string]*httptest.ResponseRecorder{
		"no gzip":      get("/assets/a-1.js", "", ""),
		"gzip refused": get("/assets/a-1.js", "gzip;q=0.0", ""),
		"range":        get("/assets/a-1.js", "gzip", "bytes=0-9"),
		"font":         get("/assets/f.woff2", "gzip", ""),
	} {
		if enc := rec.Header().Get("Content-Encoding"); enc != "" || rec.Code >= 300 {
			t.Errorf("%s: encoding %q, status %d", name, enc, rec.Code)
		}
	}

	// The page differs between direct access (manifest link) and Ingress, so
	// the two compressed forms must not be mixed up.
	page := func(ingress bool) string {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		if ingress {
			req.RemoteAddr = "172.30.32.2:1234"
			req.Header.Set("X-Ingress-Path", "/api/hassio_ingress/x")
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		zr, err := gzip.NewReader(rec.Body)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(zr)
		return string(b)
	}
	for range 2 {
		if !strings.Contains(page(false), "manifest.json") {
			t.Fatal("direct page lost its manifest link")
		}
		if strings.Contains(page(true), "manifest.json") {
			t.Fatal("Ingress page carries the manifest link")
		}
	}
}
