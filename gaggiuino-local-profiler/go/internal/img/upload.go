package img

import (
	"io"
	"net/http"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/httputil"
)

// ReadUpload reads the raw photo body every image route takes and answers a
// bad one itself: 413 for a body over MaxBytes, 400 "no image data" for an
// empty one or an unknown Content-Type.
func ReadUpload(w http.ResponseWriter, r *http.Request) (data []byte, contentType string, ok bool) {
	contentType = r.Header.Get("Content-Type")
	_, known := ContentTypeKnown(contentType)
	r.Body = http.MaxBytesReader(w, r.Body, MaxBytes)
	data, err := io.ReadAll(r.Body)
	if err != nil {
		httputil.WriteError(w, http.StatusRequestEntityTooLarge, "request entity too large")
		return nil, "", false
	}
	if !known || len(data) == 0 {
		httputil.WriteError(w, http.StatusBadRequest, "no image data")
		return nil, "", false
	}
	return data, contentType, true
}

// ParseCropParam parses a `crop=x,y,w,h` query value, reporting false for both
// a malformed and an out-of-range rectangle.
func ParseCropParam(raw string) (Crop, bool) {
	c, err := ParseCrop(raw)
	if err != nil || !c.Valid() {
		return Crop{}, false
	}
	return c, true
}
