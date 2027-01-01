package auth

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestIsOwnerRequest(t *testing.T) {
	for _, c := range []struct {
		name, supervisor, remote, path string
		want                           bool
	}{
		{"lan under the supervisor", "tok", "192.168.1.9:1", "", false},
		{"spoofed ingress header", "tok", "192.168.1.9:1", "/api/hassio_ingress/x", false},
		{"ingress", "tok", "172.30.32.2:1", "/api/hassio_ingress/x", true},
		{"standalone", "", "192.168.1.9:1", "", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("SUPERVISOR_TOKEN", c.supervisor)
			if got := IsOwnerRequest(newRequest(c.remote, c.path)); got != c.want {
				t.Errorf("IsOwnerRequest() = %v, want %v", got, c.want)
			}
		})
	}
}

func TestRequireToken_MarksKioskRequests(t *testing.T) {
	kiosk, err := LoadKioskKeyStore(filepath.Join(t.TempDir(), KioskKeyFileName))
	if err != nil {
		t.Fatal(err)
	}
	key, err := kiosk.Get()
	if err != nil {
		t.Fatal(err)
	}
	for credential, want := range map[string]bool{key: true, "full-token": false} {
		var got bool
		h := RequireToken("full-token", nil, kiosk)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = IsKioskRequest(r) }))
		r := httptest.NewRequest(http.MethodPost, "/api/orders", nil)
		r.Header.Set("X-GLP-Token", credential)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusOK || got != want {
			t.Errorf("status %d, IsKioskRequest = %v, want 200 and %v", rec.Code, got, want)
		}
	}
}
