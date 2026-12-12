package library

import "testing"

func TestNormalizeRoastDates_RewritesLegacyDatesOnce(t *testing.T) {
	_, repo, _ := newTestHandlers(t)
	bean := Entity{"id": int64(1), "name": "Alpha", "roastDate": "12.06.2026"}
	bean["bags"] = []any{
		Entity{"id": int64(2), "roastDate": "12.06.2026"},
		Entity{"id": int64(3), "roastDate": "2026-12-01"},
		Entity{"id": int64(4), "roastDate": "soon"},
	}
	if err := repo.SaveLibrary(Library{Beans: []Entity{bean}}); err != nil {
		t.Fatalf("SaveLibrary: %v", err)
	}

	n, err := NormalizeRoastDates(repo)
	if err != nil {
		t.Fatalf("NormalizeRoastDates: %v", err)
	}
	if n != 2 {
		t.Fatalf("rewrote %d dates, want 2", n)
	}

	lib, err := repo.GetLibrary()
	if err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	if len(lib.Beans) != 1 {
		t.Fatalf("got %d beans, want 1", len(lib.Beans))
	}
	bean = lib.Beans[0]
	if got, _ := bean["roastDate"].(string); got != "2026-06-12" {
		t.Errorf("bean roastDate = %q, want 2026-06-12", got)
	}
	bags, _ := bean["bags"].([]any)
	if len(bags) != 3 {
		t.Fatalf("got %d bags, want 3", len(bags))
	}
	want := []string{"2026-06-12", "2026-12-01", "soon"}
	for i, w := range want {
		bag, ok := bags[i].(Entity)
		if !ok {
			t.Fatalf("bag %d is %T, want Entity", i, bags[i])
		}
		if got, _ := bag["roastDate"].(string); got != w {
			t.Errorf("bag %d roastDate = %q, want %q", i, got, w)
		}
	}

	n, err = NormalizeRoastDates(repo)
	if err != nil {
		t.Fatalf("second NormalizeRoastDates: %v", err)
	}
	if n != 0 {
		t.Errorf("second run rewrote %d dates, want 0", n)
	}
}

func TestIsoRoastDate(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		wantISO string
		want    bool
	}{
		{"two-digit year", "1.2.26", "2026-02-01", true},
		{"day-month-year", "12.06.2026", "2026-06-12", true},
		{"already ISO", "2026-02-01", "2026-02-01", false},
		{"empty", "", "", false},
		{"unreadable", "Dec 2026", "Dec 2026", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			iso, changed := isoRoastDate(tc.raw)
			if iso != tc.wantISO || changed != tc.want {
				t.Errorf("isoRoastDate(%q) = (%q, %v), want (%q, %v)", tc.raw, iso, changed, tc.wantISO, tc.want)
			}
		})
	}
}
