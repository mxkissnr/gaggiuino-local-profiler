package machines

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

type recordingProfileAdapter struct {
	fakePanicAdapter
	saved *string
}

func (recordingProfileAdapter) Capabilities() Capabilities { return Capabilities{ProfileEdit: true} }

func (a recordingProfileAdapter) CreateProfile(_ context.Context, _ *Machine, in ProfileInput) (ProfileSummary, error) {
	*a.saved = string(in.RawBody)
	return ProfileSummary{ID: "p1", Name: "A"}, nil
}

func (a recordingProfileAdapter) UpdateProfile(ctx context.Context, m *Machine, in ProfileInput) (ProfileSummary, error) {
	return a.CreateProfile(ctx, m, in)
}

// A GaggiMate stores every key of a saved profile, so GLP's own machineId
// must not be among them.
func TestGaggiMateProfileSaveOmitsMachineID(t *testing.T) {
	h, registry, _ := newTestHandlers(t)
	var saved string
	h.gaggimate = recordingProfileAdapter{saved: &saved}
	mux := newMux(h)
	id := createUnconfiguredMachine(t, registry, "GM", "gaggimate")
	body := `{"label":"A","phases":[{"type":"PRESSURE"}],"machineId":` + strconv.FormatInt(id, 10) + `}`
	for _, req := range []*http.Request{
		httptest.NewRequest(http.MethodPost, "/api/machine/profile", strings.NewReader(body)),
		httptest.NewRequest(http.MethodPut, "/api/machine/profile/p1", strings.NewReader(body)),
	} {
		saved = ""
		rec := doRequest(mux, req)
		if rec.Code != http.StatusOK || saved == "" || strings.Contains(saved, "machineId") {
			t.Errorf("%s: status %d, sent to the machine: %s", req.Method, rec.Code, saved)
		}
	}
}

func TestTakeMachineID(t *testing.T) {
	for _, tc := range []struct {
		in, out string
		id      int64 // 0: none
	}{
		{`{"machineId":3,"label":"A","big":12345678901234567890}`, `{"big":12345678901234567890,"label":"A"}`, 3},
		{`{"label":"A"}`, `{"label":"A"}`, 0},
		{`{"machineId":null,"a":1}`, `{"a":1}`, 0},
		{`{"machineId":"x","a":1}`, `{"a":1}`, 0},
		{`[1]`, `[1]`, 0},
		{`{broken`, `{broken`, 0},
	} {
		id, out := takeMachineID([]byte(tc.in))
		var got int64
		if id != nil {
			got = *id
		}
		if string(out) != tc.out || got != tc.id {
			t.Errorf("takeMachineID(%s) = %d, %s; want %d, %s", tc.in, got, out, tc.id, tc.out)
		}
	}
}
