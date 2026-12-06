package shots

import (
	"fmt"
	"testing"
)

// TestTimestamps_ReadTheColumn (#1616) pins the light timestamp reads: every
// non-trashed shot's timestamp column, in FindAllExcludingTrash's order,
// scoped like FindAllExcludingTrashByMachine — including rows whose legacy
// data blob carries its own "timestamp" key, which hydration would read as
// 0 and the light reads deliberately do not.
func TestTimestamps_ReadTheColumn(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	for _, r := range []struct {
		id, ts, machine int64
		data            string
	}{
		{1, 3000, 1, `{}`},
		{2, 1000, 2, `{"timestamp":17}`},
		{3, 2000, 1, `{"timestamp":null,"annotation":{"dose":18}}`},
		{4, 2000, 2, `{"note":"timestamp"}`},
		{5, 500, 1, `{}`},
		{6, 4000, 1, `{}`}, // trashed below
	} {
		if _, err := sqlDB.Exec(`INSERT INTO shots (id, timestamp, duration, profile_name, data, machine_id) VALUES (?,?,280,'V60',?,?)`, r.id, r.ts, r.data, r.machine); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := sqlDB.Exec(`INSERT INTO trash (shot_id, deleted_at) VALUES (6, 1)`); err != nil {
		t.Fatal(err)
	}
	all, err := repo.TimestampsExcludingTrash()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := fmt.Sprint(all), "[500 1000 2000 2000 3000]"; got != want {
		t.Errorf("TimestampsExcludingTrash = %s, want %s", got, want)
	}
	for m, want := range map[int64]string{0: "[]", 1: "[500 2000 3000]", 2: "[1000 2000]", 3: "[]"} {
		got, err := repo.TimestampsExcludingTrashByMachine(m)
		if err != nil {
			t.Fatal(err)
		}
		if fmt.Sprint(got) != want {
			t.Errorf("TimestampsExcludingTrashByMachine(%d) = %v, want %s", m, got, want)
		}
	}
	// #2318: the counts follow the same non-trashed rule as the timestamps.
	if n, err := repo.CountExcludingTrash(); err != nil || n != 5 {
		t.Errorf("CountExcludingTrash = %d, %v; want 5 (trashed shot 6 left out)", n, err)
	}
	for m, want := range map[int64]int{0: 0, 1: 3, 2: 2, 3: 0} {
		n, err := repo.CountExcludingTrashByMachine(m)
		if err != nil {
			t.Fatal(err)
		}
		if n != want {
			t.Errorf("CountExcludingTrashByMachine(%d) = %d, want %d", m, n, want)
		}
	}
}
