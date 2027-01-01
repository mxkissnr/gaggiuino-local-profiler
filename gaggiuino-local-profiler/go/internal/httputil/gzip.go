package httputil

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"strconv"
	"strings"
)

// gzipMinSize is the smallest body worth compressing; below it the gzip
// header and trailer make the answer larger than the plain JSON.
const gzipMinSize = 1024

// AcceptsGzip reports whether the header names gzip without refusing it (q=0).
func AcceptsGzip(header string) bool {
	for _, part := range strings.Split(header, ",") {
		coding, params, _ := strings.Cut(part, ";")
		if !strings.EqualFold(strings.TrimSpace(coding), "gzip") {
			continue
		}
		q := strings.ReplaceAll(strings.ToLower(params), " ", "")
		return q != "q=0" && strings.TrimRight(q, "0") != "q=0."
	}
	return false
}

// WriteJSONBodyGzip writes an already-marshalled JSON body for answers that
// can never contain a token, a password or another secret (#2657). Only such
// a route may opt in: an answer that mixes a secret with client-chosen text
// can leak the secret through its compressed size, which is why every other
// API route stays uncompressed. It takes a finished body so each package can
// marshal with its own encoder (the shots package uses goccy/go-json, #951).
//
// It always adds Vary: Accept-Encoding. A client that does not accept gzip,
// or a body smaller than 1024 bytes, gets the plain JSON body. Otherwise the
// body is sent with Content-Encoding gzip at the best speed.
func WriteJSONBodyGzip(w http.ResponseWriter, r *http.Request, status int, b []byte) {
	w.Header().Add("Vary", "Accept-Encoding")
	if !AcceptsGzip(r.Header.Get("Accept-Encoding")) || len(b) < gzipMinSize {
		writeJSONBytes(w, status, b)
		return
	}
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	_, _ = zw.Write(b)
	_ = zw.Close()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Encoding", "gzip")
	w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}
