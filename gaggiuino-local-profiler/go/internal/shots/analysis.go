package shots

import (
	"strings"
	"time"
)

// A shot's analysis: what an AI assistant made of the shot, stored
// as the optional annotation key "analysis" next to the user's own notes and
// never mixed with them. One per shot, a new one replaces the old. It is
// {text, source, savedAt}: the client sends text and source (the assistant's
// own name for itself, which nothing can verify), the server sets savedAt
// (RFC 3339, UTC). It feeds neither the score nor any advice.
const (
	MaxAnalysisText   = 4000
	MaxAnalysisSource = 100

	analysisKey = "analysis"
)

// Analysis is a stored analysis.
type Analysis struct {
	Text    string
	Source  string
	SavedAt string
}

// AnalysisOf returns ann's analysis. ok is false when there is none, or a
// value without a text (a hand-edited backup).
func AnalysisOf(ann map[string]any) (Analysis, bool) {
	m, _ := ann[analysisKey].(map[string]any)
	a := Analysis{Text: annotationStr(m, "text"), Source: annotationStr(m, "source"), SavedAt: annotationStr(m, "savedAt")}
	return a, a.Text != ""
}

// applyAnalysis validates the analysis a patch sets and writes its stored
// form to ann: trimmed, only the known keys, savedAt from the server. Sending
// the stored text and source again keeps savedAt, so a repeated write changes
// nothing. Like checkTasteTag it is deliberately not part of
// ValidateAnnotation: a restore drops every annotation failing that check, and
// one odd analysis must not cost the user's notes and rating.
func applyAnalysis(ann, applied map[string]any, prev Analysis, now time.Time) []ValidationIssue {
	v, present := applied[analysisKey]
	if !present {
		return nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return []ValidationIssue{{analysisKey, "expected object"}}
	}
	var issues []ValidationIssue
	field := func(key string, maxLen int, clean func(string) string) string {
		path := analysisKey + "." + key
		s, isStr := m[key].(string)
		if !isStr {
			issues = append(issues, ValidationIssue{path, "expected string"})
			return ""
		}
		s = clean(s)
		if s == "" {
			issues = append(issues, ValidationIssue{path, "Required"})
		}
		checkString(&issues, map[string]any{path: s}, path, maxLen, false)
		return s
	}
	text := field("text", MaxAnalysisText, strings.TrimSpace)
	// The source is a one-line label.
	source := field("source", MaxAnalysisSource, func(s string) string { return strings.Join(strings.Fields(s), " ") })
	if len(issues) > 0 {
		return issues
	}
	savedAt := now.UTC().Format(time.RFC3339)
	if prev.Text == text && prev.Source == source && prev.SavedAt != "" {
		savedAt = prev.SavedAt
	}
	ann[analysisKey] = map[string]any{"text": text, "source": source, "savedAt": savedAt}
	return nil
}
