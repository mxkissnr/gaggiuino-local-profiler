package httputil

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

type gzipTestBody struct {
	Items []string `json:"items"`
}

func plainGzipTestBody() gzipTestBody {
	return gzipTestBody{Items: []string{
		strings.Repeat("a", 300),
		strings.Repeat("b", 300),
		strings.Repeat("c", 300),
		strings.Repeat("d", 300),
	}}
}

func TestWriteJSONGzip(t *testing.T) {
	large := plainGzipTestBody()
	plainRec := httptest.NewRecorder()
	WriteJSON(plainRec, http.StatusOK, large)
	plainBody := plainRec.Body.Bytes()

	cases := []struct {
		name             string
		acceptEncoding   string
		body             gzipTestBody
		wantCompressed   bool
		wantStatus       int
		writeStatus      int
	}{
		{name: "large gzip accepted", acceptEncoding: "gzip", body: large, wantCompressed: true, wantStatus: http.StatusOK, writeStatus: http.StatusOK},
		{name: "large no header", acceptEncoding: "", body: large, wantCompressed: false, wantStatus: http.StatusOK, writeStatus: http.StatusOK},
		{name: "large gzip refused", acceptEncoding: "gzip;q=0", body: large, wantCompressed: false, wantStatus: http.StatusOK, writeStatus: http.StatusOK},
		{name: "small gzip accepted", acceptEncoding: "gzip", body: gzipTestBody{Items: []string{"a"}}, wantCompressed: false, wantStatus: http.StatusOK, writeStatus: http.StatusOK},
		{name: "status kept", acceptEncoding: "gzip", body: large, wantCompressed: true, wantStatus: http.StatusCreated, writeStatus: http.StatusCreated},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/x", nil)
			if tc.acceptEncoding != "" {
				r.Header.Set("Accept-Encoding", tc.acceptEncoding)
			}
			rec := httptest.NewRecorder()
			WriteJSONGzip(rec, r, tc.writeStatus, tc.body)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if got := rec.Header().Get("Vary"); got != "Accept-Encoding" {
				t.Errorf("Vary = %q, want Accept-Encoding", got)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", got)
			}

			plainRec := httptest.NewRecorder()
			WriteJSON(plainRec, tc.writeStatus, tc.body)

			if !tc.wantCompressed {
				if got := rec.Header().Get("Content-Encoding"); got != "" {
					t.Errorf("Content-Encoding = %q, want empty", got)
				}
				if !bytes.Equal(rec.Body.Bytes(), plainRec.Body.Bytes()) {
					t.Errorf("body = %s, want %s", rec.Body.String(), plainRec.Body.String())
				}
				return
			}

			if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
				t.Fatalf("Content-Encoding = %q, want gzip", got)
			}
			if got := rec.Header().Get("Content-Length"); got != strconv.Itoa(rec.Body.Len()) {
				t.Errorf("Content-Length = %q, want %d", got, rec.Body.Len())
			}
			if rec.Body.Len() >= len(plainBody) {
				t.Errorf("compressed length %d not smaller than plain %d", rec.Body.Len(), len(plainBody))
			}
			zr, err := gzip.NewReader(bytes.NewReader(rec.Body.Bytes()))
			if err != nil {
				t.Fatalf("gzip reader: %v", err)
			}
			defer zr.Close()
			got, err := io.ReadAll(zr)
			if err != nil {
				t.Fatalf("reading gzip body: %v", err)
			}
			if !bytes.Equal(got, plainBody) {
				t.Errorf("decompressed body differs from WriteJSON")
			}
			var wantJSON, gotJSON any
			if err := json.Unmarshal(plainBody, &wantJSON); err != nil {
				t.Fatalf("unmarshal plain: %v", err)
			}
			if err := json.Unmarshal(got, &gotJSON); err != nil {
				t.Fatalf("unmarshal decompressed: %v", err)
			}
		})
	}
}

func TestWriteJSONGzipMarshalError(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/x", nil)
	r.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	WriteJSONGzip(rec, r, http.StatusOK, make(chan int))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if got := rec.Header().Get("Content-Encoding"); got != "" {
		t.Errorf("Content-Encoding = %q, want empty", got)
	}
	plainRec := httptest.NewRecorder()
	WriteJSON(plainRec, http.StatusOK, make(chan int))
	if !bytes.Equal(rec.Body.Bytes(), plainRec.Body.Bytes()) {
		t.Errorf("body = %q, want %q", rec.Body.String(), plainRec.Body.String())
	}
}
