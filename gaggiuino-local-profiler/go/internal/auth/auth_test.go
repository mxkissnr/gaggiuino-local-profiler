package auth

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Not a secret -- a plain fixture string. IsTokenValid does a byte-for-byte
// compare with no hex-decoding requirement, so RequireToken's tests below
// need no particular length or charset, just a stand-in value distinct from
// TestIsTokenValid's own "real" fixture above.
const testToken = "test-fixture-token-not-a-real-secret"

func newAuthedHandler() http.Handler {
	return RequireToken(testToken, nil, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
}

func TestRequireToken_ValidHeaderPasses(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/shots", nil)
	req.RemoteAddr = "192.168.1.50:1234" // not Supervisor -> Ingress bypass doesn't apply
	req.Header.Set("X-GLP-Token", testToken)
	rec := httptest.NewRecorder()
	newAuthedHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestRequireToken_MissingTokenRejected(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/shots", nil)
	req.RemoteAddr = "192.168.1.50:1234"
	rec := httptest.NewRecorder()
	newAuthedHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected application/json content type, got %q", ct)
	}
	if body := rec.Body.String(); body != `{"error":"Unauthorized"}` {
		t.Errorf("unexpected body: %q", body)
	}
}

func TestRequireToken_SSEQueryTokenRejected(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/events?token="+testToken, nil)
	req.RemoteAddr = "192.168.1.50:1234" // LAN, no header, no Ingress
	rec := httptest.NewRecorder()
	newAuthedHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 (the long-lived token is never accepted in the query), got %d", rec.Code)
	}
}

func TestRequireToken_SSEHeaderPasses(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/events", nil)
	req.RemoteAddr = "192.168.1.50:1234"
	req.Header.Set("X-GLP-Token", testToken)
	rec := httptest.NewRecorder()
	newAuthedHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestRequireToken_SSEIngressBypass(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/events", nil)
	req.RemoteAddr = "172.30.32.2:1234"
	req.Header.Set("X-Ingress-Path", "/api/hassio_ingress/abc123")
	rec := httptest.NewRecorder()
	newAuthedHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected genuine Ingress request to bypass auth, got %d", rec.Code)
	}
}

func TestRequireToken_QueryTokenRejectedOutsideEvents(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/shots?token="+testToken, nil)
	req.RemoteAddr = "192.168.1.50:1234"
	rec := httptest.NewRecorder()
	newAuthedHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 (the query token is never accepted), got %d", rec.Code)
	}
}

func TestRequireToken_IngressBypass(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/shots", nil)
	req.RemoteAddr = "172.30.32.2:1234"
	req.Header.Set("X-Ingress-Path", "/api/hassio_ingress/abc123")
	rec := httptest.NewRecorder()
	newAuthedHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected genuine Ingress request to bypass auth, got %d", rec.Code)
	}
}

func TestRequireToken_OtherSupervisorNetworkHostRejected(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/shots", nil)
	req.RemoteAddr = "172.30.32.1:1234"
	req.Header.Set("X-Ingress-Path", "/api/hassio_ingress/abc123")
	rec := httptest.NewRecorder()
	newAuthedHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected a header from another Supervisor-network host to be rejected, got %d", rec.Code)
	}
}

func TestRequireToken_SpoofedIngressHeaderFromLANRejected(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/shots", nil)
	req.RemoteAddr = "192.168.1.50:1234"
	req.Header.Set("X-Ingress-Path", "/api/hassio_ingress/abc123")
	rec := httptest.NewRecorder()
	newAuthedHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected spoofed Ingress header from a LAN client to be rejected, got %d", rec.Code)
	}
}

func TestRequireToken_StatusAndTokenEndpointsBypassAuth(t *testing.T) {
	for _, path := range []string{"/api/status", "/api/token"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = "192.168.1.50:1234"
		rec := httptest.NewRecorder()
		newAuthedHandler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("%s: expected 200 without a token, got %d", path, rec.Code)
		}
	}
}

func TestRequireToken_NonAPIPathBypassesAuth(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/index.html", nil)
	req.RemoteAddr = "192.168.1.50:1234"
	rec := httptest.NewRecorder()
	newAuthedHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for a non-/api/ path without a token, got %d", rec.Code)
	}
}

// TestRequireToken_NonAPIWritePathRequiresAuth pins the #901 code-review
// fix: the non-/api/ bypass must not swallow write methods. Before the
// fix, any POST/PUT/DELETE to a path outside /api/ sailed through
// unauthenticated — a CSRF hole, since no token/custom header was needed.
// No such write route exists in the app today; the test pins the guard for
// future ones, using /shots/1/trash as an arbitrary non-/api/ path.
func TestRequireToken_NonAPIWritePathRequiresAuth(t *testing.T) {
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch} {
		req := httptest.NewRequest(method, "/shots/1/trash", nil)
		req.RemoteAddr = "192.168.1.50:1234"
		rec := httptest.NewRecorder()
		newAuthedHandler().ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s /shots/1/trash without a token: status = %d, want 401", method, rec.Code)
		}
	}
}

// TestRequireToken_NonAPIWritePathWithTokenPasses is the flip side: a
// write to a non-/api/ path DOES pass once a valid X-GLP-Token is
// attached, the same way the JSON API already works.
func TestRequireToken_NonAPIWritePathWithTokenPasses(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/shots/1/trash", nil)
	req.RemoteAddr = "192.168.1.50:1234"
	req.Header.Set("X-GLP-Token", testToken)
	rec := httptest.NewRecorder()
	newAuthedHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /shots/1/trash with a valid token: status = %d, want 200", rec.Code)
	}
}

// TestRequireToken_NonAPIWritePathIngressBypass confirms genuine Ingress
// requests still bypass auth for write methods too — IsIngressRequest is
// checked ahead of (and independently of) the GET/HEAD-scoped bypass, so
// the add-on's primary access path is unaffected by this fix.
func TestRequireToken_NonAPIWritePathIngressBypass(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/shots/1/trash", nil)
	req.RemoteAddr = "172.30.32.2:1234"
	req.Header.Set("X-Ingress-Path", "/api/hassio_ingress/abc123")
	rec := httptest.NewRecorder()
	newAuthedHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /shots/1/trash via genuine Ingress: status = %d, want 200", rec.Code)
	}
}

// TestRequireToken_HeadRequestBypassesAuth verifies HEAD gets the same
// bypass as GET — net/http.ServeMux itself routes HEAD to a "GET ..."
// registered pattern, so the two need identical auth treatment.
func TestRequireToken_HeadRequestBypassesAuth(t *testing.T) {
	req := httptest.NewRequest(http.MethodHead, "/shots", nil)
	req.RemoteAddr = "192.168.1.50:1234"
	rec := httptest.NewRecorder()
	newAuthedHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("HEAD /shots without a token: status = %d, want 200", rec.Code)
	}
}

func TestRequireToken_ShotsJSONRequiresAuth(t *testing.T) {
	// Explicit carve-out in RequireToken(): /shots.json is the one non-/api/
	// path that still requires a token.
	req := httptest.NewRequest(http.MethodGet, "/shots.json", nil)
	req.RemoteAddr = "192.168.1.50:1234"
	rec := httptest.NewRecorder()
	newAuthedHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for /shots.json without a token, got %d", rec.Code)
	}
}

func TestRequireToken_EmptyTokenFailsClosed(t *testing.T) {
	handler := RequireToken("", nil, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("next handler must not run when no token is configured")
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	req.RemoteAddr = "192.168.1.50:1234"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", rec.Code)
	}
}

func TestIsSupervisorIP(t *testing.T) {
	cases := []struct {
		name string
		ip   string
		want bool
	}{
		{"supervisor ingress proxy", "172.30.32.2", true},
		{"supervisor ingress proxy v4-mapped-v6", "::ffff:172.30.32.2", true},
		{"supervisor ingress proxy with whitespace", " 172.30.32.2 ", true},
		{"other host on supervisor net", "172.30.32.1", false},
		{"supervisor net start", "172.30.0.0", false},
		{"supervisor net middle", "172.30.55.12", false},
		{"supervisor net end", "172.30.255.255", false},
		{"supervisor net v4-mapped-v6", "::ffff:172.30.1.2", false},
		{"just outside supervisor net (next /16)", "172.31.0.1", false},
		{"loopback v4", "127.0.0.1", false},
		{"loopback v6", "::1", false},
		{"loopback v4-mapped-v6", "::ffff:127.0.0.1", false},
		{"unrelated private range", "10.0.0.1", false},
		{"unrelated public IP", "8.8.8.8", false},
		{"empty string", "", false},
		{"garbage", "not-an-ip", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := IsSupervisorIP(c.ip); got != c.want {
				t.Errorf("IsSupervisorIP(%q) = %v, want %v", c.ip, got, c.want)
			}
		})
	}
}

func newRequest(remoteAddr, ingressPath string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	r.RemoteAddr = remoteAddr
	if ingressPath != "" {
		r.Header.Set("X-Ingress-Path", ingressPath)
	}
	return r
}

func TestIsFromSupervisor(t *testing.T) {
	if !IsFromSupervisor(newRequest("172.30.32.2:54321", "")) {
		t.Error("expected the Supervisor ingress proxy RemoteAddr to be trusted")
	}
	if IsFromSupervisor(newRequest("192.168.1.50:54321", "")) {
		t.Error("expected LAN RemoteAddr to not be trusted")
	}
	// RemoteAddr without a port (some test harnesses / fabricated requests)
	// must still be parsed correctly.
	if !IsFromSupervisor(newRequest("172.30.32.2", "")) {
		t.Error("expected a bare Supervisor ingress proxy IP (no port) to be trusted")
	}
}

func TestIsIngressRequest(t *testing.T) {
	cases := []struct {
		name       string
		remoteAddr string
		ingress    string
		want       bool
	}{
		{"genuine ingress", "172.30.32.2:1234", "/api/hassio_ingress/abc123", true},
		{"supervisor IP, no ingress header", "172.30.32.2:1234", "", false},
		{"supervisor IP, wrong prefix", "172.30.32.2:1234", "/not/the/right/prefix", false},
		{"spoofed header from LAN client", "192.168.1.50:1234", "/api/hassio_ingress/abc123", false},
		{"spoofed header from arbitrary WAN IP", "8.8.8.8:1234", "/api/hassio_ingress/abc123", false},
		{"other host on supervisor net with valid header", "172.30.32.1:1234", "/api/hassio_ingress/abc123", false},
		{"prefix substring but not real prefix", "172.30.32.2:1234", "/api/hassio_ingress", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRequest(c.remoteAddr, c.ingress)
			if got := IsIngressRequest(r); got != c.want {
				t.Errorf("IsIngressRequest() = %v, want %v", got, c.want)
			}
		})
	}
}

// ingressHeaders builds a request with the given source address and only the
// listed ingress headers (an entry with an empty value is set as an empty
// header, which counts as absent).
func ingressHeaders(remoteAddr string, headers map[string]string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	r.RemoteAddr = remoteAddr
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	return r
}

// TestIngressPath pins the one reader of the ingress path (#2334): the first
// value with the ingress prefix wins, X-Forwarded-Prefix searched before
// X-Ingress-Path, and never a combination of both. A value without the prefix
// never hides a valid one.
func TestIngressPath(t *testing.T) {
	cases := []struct {
		name       string
		headers    map[string]string
		wantPath   string
		wantHeader string
	}{
		{"no header", nil, "", ""},
		{"X-Ingress-Path only", map[string]string{"X-Ingress-Path": "/api/hassio_ingress/old"}, "/api/hassio_ingress/old", "X-Ingress-Path"},
		{"X-Forwarded-Prefix only", map[string]string{"X-Forwarded-Prefix": "/api/hassio_ingress/new"}, "/api/hassio_ingress/new", "X-Forwarded-Prefix"},
		{"both, same value", map[string]string{"X-Forwarded-Prefix": "/api/hassio_ingress/tok", "X-Ingress-Path": "/api/hassio_ingress/tok"}, "/api/hassio_ingress/tok", "X-Forwarded-Prefix"},
		{"both, different values", map[string]string{"X-Forwarded-Prefix": "/api/hassio_ingress/new", "X-Ingress-Path": "/api/hassio_ingress/old"}, "/api/hassio_ingress/new", "X-Forwarded-Prefix"},
		{"wrong X-Forwarded-Prefix falls back to X-Ingress-Path", map[string]string{"X-Forwarded-Prefix": "/nope", "X-Ingress-Path": "/api/hassio_ingress/old"}, "/api/hassio_ingress/old", "X-Ingress-Path"},
		{"wrong X-Forwarded-Prefix alone is returned for diagnostics", map[string]string{"X-Forwarded-Prefix": "/nope"}, "/nope", "X-Forwarded-Prefix"},
		{"wrong X-Ingress-Path alone is returned for diagnostics", map[string]string{"X-Ingress-Path": "/nope"}, "/nope", "X-Ingress-Path"},
		{"empty X-Forwarded-Prefix counts as absent", map[string]string{"X-Forwarded-Prefix": "", "X-Ingress-Path": "/api/hassio_ingress/old"}, "/api/hassio_ingress/old", "X-Ingress-Path"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path, header := IngressPath(ingressHeaders("172.30.32.2:1234", c.headers))
			if path != c.wantPath || header != c.wantHeader {
				t.Errorf("IngressPath() = (%q, %q), want (%q, %q)", path, header, c.wantPath, c.wantHeader)
			}
		})
	}
}

// TestIngressPath_ProxyPrefixDoesNotHideIngressPath covers a reverse proxy in
// front of HA that sends its own X-Forwarded-Prefix next to HA's valid
// X-Ingress-Path (#2334).
func TestIngressPath_ProxyPrefixDoesNotHideIngressPath(t *testing.T) {
	r := ingressHeaders("172.30.32.2:1234", map[string]string{
		"X-Forwarded-Prefix": "/homeassistant",
		"X-Ingress-Path":     "/api/hassio_ingress/tok",
	})
	path, header := IngressPath(r)
	if path != "/api/hassio_ingress/tok" || header != "X-Ingress-Path" {
		t.Errorf("IngressPath() = (%q, %q), want (%q, %q)", path, header, "/api/hassio_ingress/tok", "X-Ingress-Path")
	}
}

// TestIngressPath_AppendedForwardedPrefix covers a proxy that appends instead
// of replacing: HA's value comes last, in the same line or in a second header
// line (#2334).
func TestIngressPath_AppendedForwardedPrefix(t *testing.T) {
	t.Run("comma-separated", func(t *testing.T) {
		r := ingressHeaders("172.30.32.2:1234", map[string]string{
			"X-Forwarded-Prefix": "/ha, /api/hassio_ingress/tok",
		})
		path, header := IngressPath(r)
		if path != "/api/hassio_ingress/tok" || header != "X-Forwarded-Prefix" {
			t.Errorf("IngressPath() = (%q, %q), want (%q, %q)", path, header, "/api/hassio_ingress/tok", "X-Forwarded-Prefix")
		}
	})
	t.Run("two header lines", func(t *testing.T) {
		r := ingressHeaders("172.30.32.2:1234", nil)
		r.Header.Add("X-Forwarded-Prefix", "/ha")
		r.Header.Add("X-Forwarded-Prefix", "/api/hassio_ingress/tok")
		path, header := IngressPath(r)
		if path != "/api/hassio_ingress/tok" || header != "X-Forwarded-Prefix" {
			t.Errorf("IngressPath() = (%q, %q), want (%q, %q)", path, header, "/api/hassio_ingress/tok", "X-Forwarded-Prefix")
		}
	})
}

// TestIsIngressRequest_ProxyPrefixFromLANRejected proves a clean prefix buried
// in X-Forwarded-Prefix does not help a LAN client: the Supervisor source
// check still rejects it (#2334).
func TestIsIngressRequest_ProxyPrefixFromLANRejected(t *testing.T) {
	r := ingressHeaders("192.168.1.50:1234", map[string]string{
		"X-Forwarded-Prefix": "/ha, /api/hassio_ingress/tok",
	})
	if IsIngressRequest(r) {
		t.Error("expected a LAN request with an appended prefix to be rejected")
	}
}

// TestIsIngressRequest_EachHeader proves the trust rule holds for each
// ingress header on its own (#2334): the expected prefix AND the Supervisor
// source address; a wrong prefix or any other source is rejected.
func TestIsIngressRequest_EachHeader(t *testing.T) {
	for _, header := range []string{"X-Forwarded-Prefix", "X-Ingress-Path"} {
		cases := []struct {
			name       string
			remoteAddr string
			value      string
			want       bool
		}{
			{"genuine ingress", "172.30.32.2:1234", "/api/hassio_ingress/abc123", true},
			{"IPv4-mapped supervisor address", "[::ffff:172.30.32.2]:1234", "/api/hassio_ingress/abc123", true},
			{"supervisor IP, wrong prefix", "172.30.32.2:1234", "/not/the/right/prefix", false},
			{"supervisor IP, prefix without slash", "172.30.32.2:1234", "/api/hassio_ingress", false},
			{"spoofed header from LAN client", "192.168.1.50:1234", "/api/hassio_ingress/abc123", false},
			{"spoofed header from arbitrary WAN IP", "8.8.8.8:1234", "/api/hassio_ingress/abc123", false},
			{"other host on supervisor net", "172.30.32.1:1234", "/api/hassio_ingress/abc123", false},
		}
		for _, c := range cases {
			t.Run(header+"/"+c.name, func(t *testing.T) {
				r := ingressHeaders(c.remoteAddr, map[string]string{header: c.value})
				if got := IsIngressRequest(r); got != c.want {
					t.Errorf("IsIngressRequest() = %v, want %v", got, c.want)
				}
			})
		}
	}
}

// TestIsIngressRequest_BothHeaders covers HA 2026.12+, which sends both
// headers: a prefix without the ingress path in X-Forwarded-Prefix does not
// hide the valid X-Ingress-Path, and the Supervisor source check still
// applies (#2334).
func TestIsIngressRequest_BothHeaders(t *testing.T) {
	cases := []struct {
		name            string
		remoteAddr      string
		forwardedPrefix string
		ingressPath     string
		want            bool
	}{
		{"both valid from supervisor", "172.30.32.2:1234", "/api/hassio_ingress/abc123", "/api/hassio_ingress/abc123", true},
		{"proxy prefix, valid X-Ingress-Path from supervisor", "172.30.32.2:1234", "/nope", "/api/hassio_ingress/abc123", true},
		{"both valid from LAN client", "192.168.1.50:1234", "/api/hassio_ingress/abc123", "/api/hassio_ingress/abc123", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := ingressHeaders(c.remoteAddr, map[string]string{"X-Forwarded-Prefix": c.forwardedPrefix, "X-Ingress-Path": c.ingressPath})
			if got := IsIngressRequest(r); got != c.want {
				t.Errorf("IsIngressRequest() = %v, want %v", got, c.want)
			}
		})
	}
}

func TestRequireToken_ForwardedPrefixIngressBypass(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/shots", nil)
	req.RemoteAddr = "172.30.32.2:1234"
	req.Header.Set("X-Forwarded-Prefix", "/api/hassio_ingress/abc123")
	rec := httptest.NewRecorder()
	newAuthedHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected an X-Forwarded-Prefix-only Ingress request to bypass auth, got %d", rec.Code)
	}
}

func TestRequireToken_SpoofedForwardedPrefixFromLANRejected(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/shots", nil)
	req.RemoteAddr = "192.168.1.50:1234"
	req.Header.Set("X-Forwarded-Prefix", "/api/hassio_ingress/abc123")
	rec := httptest.NewRecorder()
	newAuthedHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected a spoofed X-Forwarded-Prefix from a LAN client to be rejected, got %d", rec.Code)
	}
}

func TestIsTokenValid(t *testing.T) {
	const real = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcd"

	if !IsTokenValid(real, real) {
		t.Error("expected exact match to be valid")
	}
	if IsTokenValid(real, "") {
		t.Error("expected empty candidate to be invalid")
	}
	if IsTokenValid("", real) {
		t.Error("expected empty stored token to be invalid")
	}
	if IsTokenValid("", "") {
		t.Error("expected two empty strings to be invalid")
	}
	if IsTokenValid(real, real[:len(real)-1]) {
		t.Error("expected a shorter candidate to be invalid")
	}
	if IsTokenValid(real, real+"x") {
		t.Error("expected a longer candidate to be invalid")
	}

	// Functional constant-time check: several different wrong tokens (same
	// length as the real one, differing at different positions — start,
	// middle, end) must all be uniformly rejected. This can't assert
	// anything about actual timing from a unit test, but it does pin the
	// behavior a broken early-exit implementation (e.g. reintroducing
	// strings.Compare or a byte-by-byte loop that returns as soon as it
	// finds a mismatch) would still get right functionally, so it at least
	// guards against IsTokenValid stopping being constant *and* correct at
	// the same time going undetected.
	wrongTokens := []string{
		"x123456789abcdef0123456789abcdef0123456789abcdef0123456789abcd",
		"0123456789abcdef0123456789abcXef0123456789abcdef0123456789abcd",
		"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcX",
	}
	for _, wrong := range wrongTokens {
		if IsTokenValid(real, wrong) {
			t.Errorf("expected wrong token %q to be rejected", wrong)
		}
	}
}

func TestLoadOrCreateToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "api_token.txt")

	token1, err := LoadOrCreateToken(path)
	if err != nil {
		t.Fatalf("LoadOrCreateToken (create): %v", err)
	}
	if len(token1) != 64 { // 32 random bytes, hex-encoded
		t.Fatalf("expected a 64-char hex token, got %d chars: %q", len(token1), token1)
	}
	if _, err := hex.DecodeString(token1); err != nil {
		t.Fatalf("generated token is not valid hex: %v", err)
	}

	token2, err := LoadOrCreateToken(path)
	if err != nil {
		t.Fatalf("LoadOrCreateToken (reload): %v", err)
	}
	if token1 != token2 {
		t.Fatalf("expected reloaded token to match generated token: %q != %q", token1, token2)
	}

	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Errorf("expected the .tmp file to be renamed away, stat err = %v", err)
	}
}

// #1057: the generated token is a secret, so the file it lands in must be
// readable only by its owner. Skipped on Windows, where POSIX perm bits are
// not meaningful.
func TestLoadOrCreateToken_SecureFileMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX file modes are not meaningful on Windows")
	}
	path := filepath.Join(t.TempDir(), "api_token.txt")
	if _, err := LoadOrCreateToken(path); err != nil {
		t.Fatalf("LoadOrCreateToken: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat token file: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("token file mode = %o, want 600", perm)
	}
}

// A stale .tmp left behind by a crash, or one created under a permissive
// umask, keeps its old mode through os.WriteFile; the explicit Chmod must
// still narrow it to 0600 before the rename. The temp file is chmodded
// explicitly so the assertion cannot pass merely because of the umask.
func TestWriteTokenFile_NarrowsExistingTempMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX file modes are not meaningful on Windows")
	}
	path := filepath.Join(t.TempDir(), "api_token.txt")
	if err := os.WriteFile(path+".tmp", []byte("stale"), 0o644); err != nil {
		t.Fatalf("seeding temp file: %v", err)
	}
	if err := os.Chmod(path+".tmp", 0o644); err != nil {
		t.Fatalf("chmod temp file: %v", err)
	}
	if err := writeTokenFile(path, "token"); err != nil {
		t.Fatalf("writeTokenFile: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat token file: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("token file mode = %o, want 600", perm)
	}
}

func TestLoadOrCreateToken_TrimsWhitespace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "api_token.txt")
	if err := os.WriteFile(path, []byte("  some-token-value  \n"), 0o644); err != nil {
		t.Fatalf("seeding token file: %v", err)
	}
	token, err := LoadOrCreateToken(path)
	if err != nil {
		t.Fatalf("LoadOrCreateToken: %v", err)
	}
	if token != "some-token-value" {
		t.Fatalf("expected whitespace-trimmed token, got %q", token)
	}
}

func TestLoadOrCreateToken_UniqueAcrossFiles(t *testing.T) {
	dir := t.TempDir()
	t1, err := LoadOrCreateToken(filepath.Join(dir, "a.txt"))
	if err != nil {
		t.Fatalf("LoadOrCreateToken a: %v", err)
	}
	t2, err := LoadOrCreateToken(filepath.Join(dir, "b.txt"))
	if err != nil {
		t.Fatalf("LoadOrCreateToken b: %v", err)
	}
	if t1 == t2 {
		t.Fatal("expected independently generated tokens to differ")
	}
}

func TestSecurityHeaders(t *testing.T) {
	handler := SecurityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	want := map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "SAMEORIGIN",
		"Referrer-Policy":        "same-origin",
		"Permissions-Policy":     "camera=(self), microphone=(), geolocation=()",
		"Content-Security-Policy": "default-src 'self'; " +
			"script-src 'self' 'wasm-unsafe-eval'; " +
			"style-src 'self' 'unsafe-inline'; " +
			"font-src 'self' data:; " +
			"img-src 'self' data: blob:; " +
			"connect-src 'self'; " +
			"base-uri 'none'; " +
			"object-src 'none'; " +
			"form-action 'self'; " +
			"frame-ancestors 'self';",
	}
	for header, expected := range want {
		if got := rec.Header().Get(header); got != expected {
			t.Errorf("header %s = %q, want %q", header, got, expected)
		}
	}

	// The WebAssembly allowance must not widen into the general eval source:
	// check the token itself, not a substring ('wasm-unsafe-eval' contains
	// "unsafe-eval").
	csp := rec.Header().Get("Content-Security-Policy")
	for _, token := range strings.Fields(csp) {
		if strings.TrimSuffix(token, ";") == "'unsafe-eval'" {
			t.Errorf("Content-Security-Policy allows 'unsafe-eval' as a standalone source: %q", csp)
		}
	}
}

// sanity check that crypto/rand itself behaves as expected in this
// environment (guards against a sandboxed/broken entropy source silently
// making every generated token identical).
func TestCryptoRandSanity(t *testing.T) {
	a := make([]byte, 32)
	b := make([]byte, 32)
	if _, err := rand.Read(a); err != nil {
		t.Fatalf("rand.Read a: %v", err)
	}
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("rand.Read b: %v", err)
	}
	if hex.EncodeToString(a) == hex.EncodeToString(b) {
		t.Fatal("expected two independent random reads to differ")
	}
}

func TestHostAllowed(t *testing.T) {
	cases := []struct {
		name  string
		host  string
		extra []string
		want  bool
	}{
		{"ipv4 literal with port", "192.168.1.5:8099", nil, true},
		{"ipv6 literal with port", "[::1]:8099", nil, true},
		{"localhost", "localhost", nil, true},
		{"single-label supervisor hostname", "a0d7b954-gaggiuino-local-profiler", nil, true},
		{"mdns name", "glp.local", nil, true},
		{"mdns name upper-case trailing dot", "GLP.LOCAL.", nil, true},
		{"fritz.box name with port", "homeassistant.fritz.box:8099", nil, true},
		{"lan name", "ha.lan", nil, true},
		{"home.arpa name", "glp.home.arpa", nil, true},
		{"internal name", "x.internal", nil, true},
		{"localdomain name", "x.localdomain", nil, true},
		{"foreign domain", "evil.example.com", nil, false},
		{"fritz.box under a public domain", "fritz.box.example.com", nil, false},
		{"hyphenated lan lookalike", "evil-lan.com", nil, false},
		{"lan label under a public domain", "lan.example.com", nil, false},
		{"foreign domain in extra", "evil.example.com", []string{"evil.example.com"}, true},
		{"empty host", "", nil, false},
		{"domain with port in extra", "example.com:8099", []string{"example.com"}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := HostAllowed(c.host, c.extra); got != c.want {
				t.Errorf("HostAllowed(%q, %v) = %v, want %v", c.host, c.extra, got, c.want)
			}
		})
	}
}

func TestParseAllowedHosts(t *testing.T) {
	got := ParseAllowedHosts("a.example, b.example:443  c")
	want := []string{"a.example", "b.example", "c"}
	if len(got) != len(want) {
		t.Fatalf("ParseAllowedHosts() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ParseAllowedHosts() = %v, want %v", got, want)
		}
	}
}

func TestRequireKnownHost_ForeignHostRejected(t *testing.T) {
	nextCalled := false
	handler := RequireKnownHost(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/token", nil)
	req.Host = "evil.example.com"
	req.RemoteAddr = "192.168.1.50:1234"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMisdirectedRequest {
		t.Fatalf("expected 421 for a foreign host, got %d", rec.Code)
	}
	if nextCalled {
		t.Fatal("next handler must not run for a foreign host")
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected application/json content type, got %q", ct)
	}
}

func TestRequireKnownHost_IngressRequestPassesWithForeignHost(t *testing.T) {
	nextCalled := false
	handler := RequireKnownHost(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/token", nil)
	req.Host = "evil.example.com" // the HA host, which the app can't enumerate
	req.RemoteAddr = "172.30.32.2:1234"
	req.Header.Set("X-Ingress-Path", "/api/hassio_ingress/0123456789abcdef")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !nextCalled {
		t.Fatalf("expected a genuine ingress request to pass, got %d (nextCalled=%v)", rec.Code, nextCalled)
	}
}

func TestRequireKnownHost_AllowedHostPasses(t *testing.T) {
	nextCalled := false
	handler := RequireKnownHost(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/token", nil)
	req.Host = "192.168.1.5:8099"
	req.RemoteAddr = "192.168.1.50:1234"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !nextCalled {
		t.Fatalf("expected an allowed host to pass, got %d (nextCalled=%v)", rec.Code, nextCalled)
	}
}

func TestLoadOrCreateToken_EmptyFileGeneratesNewToken(t *testing.T) {
	for _, content := range []string{"", " \n\t\n  "} {
		path := filepath.Join(t.TempDir(), "api_token.txt")
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("seeding empty token file: %v", err)
		}
		token, err := LoadOrCreateToken(path)
		if err != nil {
			t.Fatalf("LoadOrCreateToken: %v", err)
		}
		if len(token) != 64 {
			t.Fatalf("token = %q (len %d), want a 64-char generated token", token, len(token))
		}
		if _, err := hex.DecodeString(token); err != nil {
			t.Fatalf("generated token is not valid hex: %v", err)
		}
		written, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("reading back token file: %v", err)
		}
		if got := strings.TrimSpace(string(written)); got != token {
			t.Errorf("token file = %q, want the generated token %q", got, token)
		}
	}
}

func TestLoadOrCreateToken_KeepsShortToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "api_token.txt")
	if err := os.WriteFile(path, []byte("short-10ch"), 0o644); err != nil {
		t.Fatalf("seeding short token file: %v", err)
	}
	token, err := LoadOrCreateToken(path)
	if err != nil {
		t.Fatalf("LoadOrCreateToken: %v", err)
	}
	if token != "short-10ch" {
		t.Fatalf("token = %q, want the 10-char file value kept unchanged", token)
	}
}
