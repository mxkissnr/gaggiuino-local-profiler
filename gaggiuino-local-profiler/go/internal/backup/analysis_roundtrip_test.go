package backup

import (
	"reflect"
	"strings"
	"testing"
)

// TestStreamRoundTrip_Analysis: an analysis survives export and restore with
// its date, and one the write check would refuse costs nothing else.
func TestStreamRoundTrip_Analysis(t *testing.T) {
	for name, analysis := range map[string]any{
		"valid":    map[string]any{"text": "Ran fast.", "source": "Claude Opus 5.5", "savedAt": "2026-01-01T00:00:00Z"},
		"too long": map[string]any{"text": strings.Repeat("x", 9000), "source": "A"},
	} {
		t.Run(name, func(t *testing.T) {
			in := map[string]any{"coffee": "Bean A", "notes": "keep", "analysis": analysis}
			ann := restoreAnnotation(t, in)
			if ann["notes"] != "keep" || !reflect.DeepEqual(ann["analysis"], analysis) {
				t.Errorf("restored annotation = %.200v", ann)
			}
		})
	}
}
