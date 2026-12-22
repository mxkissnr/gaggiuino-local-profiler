package importer

import "testing"

func TestJoinListParts(t *testing.T) {
	for in, want := range map[string]string{"handpicked, , , washed": "handpicked, washed", "washed": "washed", " , ": "", "": ""} {
		if got := joinListParts(in); got != want {
			t.Errorf("joinListParts(%q) = %q, want %q", in, got, want)
		}
	}
}
