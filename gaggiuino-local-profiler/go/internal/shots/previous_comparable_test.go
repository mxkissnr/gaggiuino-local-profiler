package shots

import (
	"net/http"
	"strings"
	"testing"
)

// The earlier shot a shot is compared with (#2327). The first four tests are
// the TypeScript tests of findPreviousComparableShot (#2152), ported.

// withFakeLibrary installs a bean source with two library beans, Guji (id 1)
// and Santos (id 2), resolved beanId first, then by coffee name, like
// library.ResolveBeanForShot.
func withFakeLibrary(t *testing.T) {
	t.Helper()
	ids := map[string]int64{"guji": 1, "santos": 2}
	withFakeBeanSource(t, func() (func(Shot) *Bean, error) {
		return func(s Shot) *Bean {
			ann, _ := s["annotation"].(map[string]any)
			if id, ok := ann["beanId"].(float64); ok && (id == 1 || id == 2) {
				return &Bean{ID: int64(id)}
			}
			name, _ := ann["coffee"].(string)
			if id, ok := ids[strings.ToLower(name)]; ok {
				return &Bean{ID: id}
			}
			return nil
		}, nil
	})
}

func guji() map[string]any   { return map[string]any{"beanId": 1, "coffee": "Guji"} }
func santos() map[string]any { return map[string]any{"beanId": 2, "coffee": "Santos"} }

// previousOf loads shot id and returns the id of its comparable shot (0 for
// none) and whether it shares the bean.
func previousOf(t *testing.T, h *Handlers, id int64) (int64, bool) {
	t.Helper()
	shot, err := h.service.GetByID(id)
	if err != nil || shot == nil {
		t.Fatalf("GetByID(%d) = %v, %v", id, shot, err)
	}
	prev, sameBean, err := h.service.GetPreviousComparable(shot)
	if err != nil {
		t.Fatalf("GetPreviousComparable(%d): %v", id, err)
	}
	if prev == nil {
		return 0, sameBean
	}
	return prev.id(), sameBean
}

func TestPreviousComparable_SameProfileMachineAndBean(t *testing.T) {
	withFakeLibrary(t)
	h, _, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 100, nil, "Adaptive", nil, guji())
	insertShot(t, sqlDB, 2, 200, nil, "Adaptive", nil, santos())
	insertShot(t, sqlDB, 3, 250, nil, "Blooming", nil, guji())
	insertShot(t, sqlDB, 4, 150, nil, "Adaptive", nil, guji())
	insertShot(t, sqlDB, 5, 300, nil, "Adaptive", nil, guji())
	if _, err := sqlDB.Exec(`UPDATE shots SET machine_id = 2 WHERE id = 4`); err != nil {
		t.Fatal(err)
	}
	if id, same := previousOf(t, h, 5); id != 1 || !same {
		t.Errorf("previous of 5 = %d (sameBean %v), want 1 (true)", id, same)
	}
}

func TestPreviousComparable_FirstShotOfBeanOnProfile(t *testing.T) {
	withFakeLibrary(t)
	h, _, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 100, nil, "Adaptive", nil, santos())
	insertShot(t, sqlDB, 2, 200, nil, "Adaptive", nil, guji())
	if id, _ := previousOf(t, h, 2); id != 0 {
		t.Errorf("previous of 2 = %d, want none", id)
	}
}

func TestPreviousComparable_NoBeanFallsBackToProfile(t *testing.T) {
	withFakeLibrary(t)
	h, _, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 100, nil, "Adaptive", nil, guji())
	insertShot(t, sqlDB, 2, 200, nil, "Adaptive", nil, map[string]any{})
	if id, same := previousOf(t, h, 2); id != 1 || same {
		t.Errorf("previous of 2 = %d (sameBean %v), want 1 (false)", id, same)
	}
}

func TestPreviousComparable_MixedShotFallsBackToProfile(t *testing.T) {
	withFakeLibrary(t)
	h, _, sqlDB := newTestHandlers(t)
	mix := map[string]any{"beanId": 1, "coffee": "Guji", "beanMix": []any{
		map[string]any{"beanId": 1, "coffee": "Guji", "grams": 9},
		map[string]any{"beanId": 2, "coffee": "Santos", "grams": 9},
	}}
	insertShot(t, sqlDB, 1, 100, nil, "Adaptive", nil, santos())
	insertShot(t, sqlDB, 2, 200, nil, "Adaptive", nil, mix)
	if id, same := previousOf(t, h, 2); id != 1 || same {
		t.Errorf("previous of 2 = %d (sameBean %v), want 1 (false)", id, same)
	}
}

// A renamed bean keeps its history: the beanId wins over the stored name.
func TestPreviousComparable_RenamedBeanMatchesByID(t *testing.T) {
	withFakeLibrary(t)
	h, _, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 100, nil, "Adaptive", nil, map[string]any{"beanId": 1, "coffee": "Guji old"})
	insertShot(t, sqlDB, 2, 200, nil, "Adaptive", nil, guji())
	if id, same := previousOf(t, h, 2); id != 1 || !same {
		t.Errorf("previous of 2 = %d (sameBean %v), want 1 (true)", id, same)
	}
}

// Without a library bean, the coffee names decide (trimmed, any case); a
// mixed earlier shot never counts as the same bean.
func TestPreviousComparable_UnresolvedBeansCompareNames(t *testing.T) {
	h, _, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 100, nil, "Adaptive", nil, map[string]any{"coffee": " Guji "})
	insertShot(t, sqlDB, 2, 200, nil, "Adaptive", nil, map[string]any{"coffee": "Guji", "beanMix": []any{
		map[string]any{"coffee": "Guji", "grams": 9},
		map[string]any{"coffee": "Santos", "grams": 9},
	}})
	insertShot(t, sqlDB, 3, 300, nil, "Adaptive", nil, map[string]any{"coffee": "guji"})
	insertShot(t, sqlDB, 4, 400, nil, "Adaptive", nil, map[string]any{"coffee": "Santos"})
	if id, same := previousOf(t, h, 3); id != 1 || !same {
		t.Errorf("previous of 3 = %d (sameBean %v), want 1 (true)", id, same)
	}
	if id, _ := previousOf(t, h, 4); id != 0 {
		t.Errorf("previous of 4 = %d, want none", id)
	}
}

// Two shots in the same second keep FindPreviousByProfile's (timestamp, id)
// order (#1625), and a trashed shot never counts.
func TestPreviousComparable_SameSecondAndTrash(t *testing.T) {
	withFakeLibrary(t)
	h, _, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 100, nil, "Adaptive", nil, guji())
	insertShot(t, sqlDB, 2, 200, nil, "Adaptive", nil, guji())
	insertShot(t, sqlDB, 3, 200, nil, "Adaptive", nil, guji())
	if id, same := previousOf(t, h, 3); id != 2 || !same {
		t.Errorf("previous of 3 = %d (sameBean %v), want 2 (true)", id, same)
	}
	insertTrashEntry(t, sqlDB, 2, 500)
	if id, _ := previousOf(t, h, 3); id != 1 {
		t.Errorf("previous of 3 with 2 trashed = %d, want 1", id)
	}
}

// GET /api/shots/{id} serves the comparable shot as previousShot, so the
// shot page's ghost curve is primed with the right one.
func TestGetShot_PreviousShotFollowsBean(t *testing.T) {
	withFakeLibrary(t)
	h, _, sqlDB := newTestHandlers(t)
	mux := newMux(h)
	insertShot(t, sqlDB, 1, 100, nil, "Adaptive", nil, guji())
	insertShot(t, sqlDB, 2, 200, nil, "Adaptive", nil, santos())
	insertShot(t, sqlDB, 3, 300, nil, "Adaptive", nil, guji())

	body := decodeBody(t, doJSON(t, mux, http.MethodGet, "/api/shots/3", nil).Body.Bytes())
	if v, _ := body["previousShotId"].(float64); v != 1 {
		t.Errorf("previousShotId = %v, want 1 (same bean, not the newer Santos shot)", body["previousShotId"])
	}
	prev, _ := body["previousShot"].(map[string]any)
	if v, _ := prev["id"].(float64); v != 1 {
		t.Errorf("previousShot.id = %v, want 1", prev["id"])
	}
}

// TestGetShot_LoadsBeanSourceOnce checks #2480: GET /api/shots/{id} reads the
// library once for the comparable shot and both scores, and still serves the
// same-bean shot.
func TestGetShot_LoadsBeanSourceOnce(t *testing.T) {
	loads := 0
	withFakeBeanSource(t, func() (func(Shot) *Bean, error) {
		loads++
		return func(Shot) *Bean { return nil }, nil
	})
	h, _, sqlDB := newTestHandlers(t)
	mux := newMux(h)
	insertShot(t, sqlDB, 1, 100, nil, "Adaptive", nil, guji())
	insertShot(t, sqlDB, 2, 200, nil, "Adaptive", nil, santos())
	insertShot(t, sqlDB, 3, 300, nil, "Adaptive", nil, guji())
	loads = 0
	rec := doJSON(t, mux, http.MethodGet, "/api/shots/3", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if loads != 1 {
		t.Errorf("bean source loaded %d times, want 1", loads)
	}
	if !strings.Contains(rec.Body.String(), `"previousShotId":1`) {
		t.Errorf("previousShotId is not 1: %s", rec.Body.String())
	}
}
