package webapp

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"path"
	"strconv"
	"sync"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/httputil"
)

// compressible lists the text formats worth compressing. Images, fonts and the
// large on-demand .wasm runtimes are served as they are.
var compressible = map[string]string{
	".html":        "text/html; charset=utf-8",
	".js":          "text/javascript; charset=utf-8",
	".mjs":         "text/javascript; charset=utf-8",
	".css":         "text/css; charset=utf-8",
	".json":        "application/json",
	".webmanifest": "application/manifest+json",
	".svg":         "image/svg+xml",
}

// gzipCache holds the compressed form of the embedded files, each compressed
// once on first use. The bundle is fixed at build time, so nothing expires.
// Only static files go through it: API responses can mix secrets with
// client-chosen text and are not compressed, except the shot list
// (httputil.WriteJSONBodyGzip).
type gzipCache struct {
	files sync.Map // name -> func() []byte
}

// get returns the gzip form of name, compressing load's bytes on first use, or
// nil when load fails or compression saves nothing.
func (c *gzipCache) get(name string, load func() ([]byte, error)) []byte {
	once, _ := c.files.LoadOrStore(name, sync.OnceValue(func() []byte {
		raw, err := load()
		if err != nil {
			return nil
		}
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		if _, err := zw.Write(raw); err != nil {
			return nil
		}
		if err := zw.Close(); err != nil || buf.Len() >= len(raw) {
			return nil
		}
		return buf.Bytes()
	}))
	return once.(func() []byte)()
}

// serveGzip answers with the compressed form of name and reports whether it
// did; false leaves the uncompressed response to the caller.
func (h *Handlers) serveGzip(w http.ResponseWriter, r *http.Request, name string, load func() ([]byte, error)) bool {
	contentType, ok := compressible[path.Ext(name)]
	if !ok {
		return false
	}
	w.Header().Add("Vary", "Accept-Encoding")
	if r.Header.Get("Range") != "" || !httputil.AcceptsGzip(r.Header.Get("Accept-Encoding")) {
		return false
	}
	body := h.gzip.get(name, load)
	if body == nil {
		return false
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Encoding", "gzip")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
	return true
}
