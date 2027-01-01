package ha

import (
	"context"
	"net/http"
	"testing"
)

func TestCallHaService_OnlyOneEntityOfTheDomain(t *testing.T) {
	calls := 0
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) { calls++; _, _ = w.Write([]byte("[]")) })
	for _, entity := range []any{"all", "switch.a, switch.b", "lock.door", "", []string{"switch.a"}} {
		if err := c.CallHaService(context.Background(), "switch", "turn_on", map[string]any{"entity_id": entity}); err == nil {
			t.Errorf("entity_id %v was accepted", entity)
		}
	}
	if calls != 0 {
		t.Fatalf("%d refused calls reached Home Assistant", calls)
	}
	if err := c.CallHaService(context.Background(), "switch", "turn_on", map[string]any{"entity_id": "switch.coffee"}); err != nil || calls != 1 {
		t.Errorf("valid call: err = %v, calls = %d", err, calls)
	}
}
