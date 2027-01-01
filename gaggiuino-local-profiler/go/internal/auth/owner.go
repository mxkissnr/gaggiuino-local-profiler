package auth

import (
	"context"
	"net/http"
	"os"
)

// IsOwnerRequest reports whether r may read a stored credential or change what
// GLP controls in Home Assistant. The API token alone is not enough for that
// under the Supervisor: GET /api/token hands it to every client that can reach
// the port while expose_api_port is on, so only a request Home Assistant has
// authenticated (Ingress) qualifies. A standalone install has no Ingress and
// therefore no stronger channel than the token.
func IsOwnerRequest(r *http.Request) bool {
	return os.Getenv("SUPERVISOR_TOKEN") == "" || IsIngressRequest(r)
}

type kioskContextKey struct{}

// IsKioskRequest reports whether RequireToken let r through on the kiosk key
// rather than on the API token or Ingress.
func IsKioskRequest(r *http.Request) bool {
	kiosk, _ := r.Context().Value(kioskContextKey{}).(bool)
	return kiosk
}

func withKiosk(r *http.Request) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), kioskContextKey{}, true))
}
