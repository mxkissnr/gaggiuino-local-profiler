package achievements

import (
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// #2574: a shot older than every recorded bag counted as the first use of the
// newest bag, so that bag's real first shot was ignored.
func TestBagFirstUseAges_ShotBeforeEveryBag(t *testing.T) {
	const day = int64(86400)
	base := int64(1_767_225_600) // 2026-01-01T00:00:00Z
	bean := library.Entity{"id": int64(1), "name": "B", "bags": []any{
		library.Entity{"id": int64(11), "openedAt": (base + 20*day) * 1000, "roastDate": "2026-01-11"},
		library.Entity{"id": int64(12), "openedAt": (base + 50*day) * 1000, "roastDate": "2026-02-10"},
	}}
	shot := func(id, ts int64) shots.Shot {
		return shots.Shot{"id": id, "timestamp": ts, "annotation": map[string]any{"beanId": int64(1), "coffee": "B"}}
	}
	noon := day / 2
	got := bagFirstUseAgesDays([]shots.Shot{shot(1, base+noon), shot(2, base+55*day+noon)}, []library.Entity{bean})
	if len(got) != 1 || got[0] != 15 {
		t.Errorf("ages = %v, want [15]: the newest bag's own first shot, 15 days after its roast", got)
	}
}
