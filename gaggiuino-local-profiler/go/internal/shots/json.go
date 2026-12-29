package shots

import (
	"net/http"

	json "github.com/goccy/go-json"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/httputil"
)

// goccy/go-json replaces reflect-based encoding/json for this package's own
// (un)marshalling. /shots.json hydrates and then re-serialises every shot's
// full datapoints payload on every request (213 shots, ~2 MB of nested
// number arrays); goccy marshals and unmarshals that materially faster
// (#951). It is API-compatible with encoding/json for everything this
// package relies on — struct tags, HTML escaping, and verbatim passthrough
// of encoding/json.RawMessage (hydrateRow's datapoints projection and
// DatapointsMap both depend on the last one).
//
// The datapoints value stays an encoding/json.RawMessage (not goccy's own
// RawMessage type) so the packages that marshal a hydrated shot through
// plain encoding/json — internal/backup's export —
// keep emitting it as raw JSON rather than a base64 []byte.

// writeJSON is the package-local counterpart of httputil.WriteJSON: same
// contract (Content-Type, generic 500 body on a marshal failure), goccy
// encoder. Every internal/shots handler writes its response through this,
// except the shot list which uses writeJSONGzip.
func writeJSON(w http.ResponseWriter, status int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		writeJSONMarshalError(w)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

// writeJSONGzip is writeJSON with gzip compression for the shot list (#2657),
// the only handler that uses it: its answer can never contain a secret, so
// httputil.WriteJSONBodyGzip may compress it.
func writeJSONGzip(w http.ResponseWriter, r *http.Request, status int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		writeJSONMarshalError(w)
		return
	}
	httputil.WriteJSONBodyGzip(w, r, status, b)
}

// writeJSONMarshalError writes the hardcoded 500 answer shared by writeJSON
// and writeJSONGzip when marshalling fails.
func writeJSONMarshalError(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusInternalServerError)
	_, _ = w.Write([]byte(`{"error":"Internal server error"}`))
}

// writeError writes {"error": message} at status — httputil.WriteError's
// package-local counterpart.
func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
