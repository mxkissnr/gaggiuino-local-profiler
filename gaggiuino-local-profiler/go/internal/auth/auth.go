package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strings"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/datadir"
)

// DefaultTokenFile is the on-disk location of the generated X-GLP-Token, under
// datadir.Root (the real data directory in production, a per-test directory
// under `go test`). A var, not a const, so it is resolved through the data-dir
// seam.
var DefaultTokenFile = datadir.Path("api_token.txt")

// HAIngressPrefix is the fixed prefix of the ingress path HA Core sends
// when proxying a request through Ingress (see IngressPath). It is a
// PREFIX, not the app's own path: HA Core sets the path to
// `/api/hassio_ingress/<per-session random token>`
// (homeassistant/components/hassio/ingress.py), never the app slug, and
// the token differs per install and even per dev-app install — there is
// no fixed suffix to pin. The Supervisor-IP check alongside every use of
// this prefix (see IsIngressRequest) is what makes the header trustworthy:
// any LAN client that can reach the app's port can otherwise send an
// arbitrary ingress path header.
const HAIngressPrefix = "/api/hassio_ingress/"

// The two headers HA Core carries the ingress path in. Since HA 2026.12
// every ingress request has both, with the same value; X-Ingress-Path is
// deprecated and HA 2027.12 removes it (home-assistant/core#193747).
const (
	forwardedPrefixHeader = "X-Forwarded-Prefix"
	ingressPathHeader     = "X-Ingress-Path"
)

// SupervisorIngressIP is the HA Supervisor's fixed ingress proxy address.
// It is a package variable only so tests can point it at loopback; it is
// never set from configuration or the environment.
var SupervisorIngressIP = "172.30.32.2"

// IsSupervisorIP has exact (non-obvious) string semantics: it trusts only
// the literal Supervisor ingress proxy address, compared as a string after
// trimming whitespace and stripping a leading "::ffff:" (IPv4-mapped IPv6).
// It is deliberately not net.IP-based (no ParseIP or IPNet.Contains), so
// non-canonical forms (e.g. an octal address, garbage) are untrusted.
//
// #801/#1747: Home Assistant's developer docs require that only connections
// from 172.30.32.2 be allowed. That is the sole address Ingress requests
// arrive from, so the rest of the 172.30.0.0/16 add-on network — other
// containers, or a local process — is not trusted.
func IsSupervisorIP(ip string) bool {
	plain := strings.TrimPrefix(strings.TrimSpace(ip), "::ffff:")
	return plain == SupervisorIngressIP
}

// RemoteIP extracts the connecting IP from an *http.Request's RemoteAddr
// (normally "host:port"; tests/fabricated requests may set a bare IP, which
// is passed through unchanged if it has no port to split off).
func RemoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// IsFromSupervisor is true only for requests whose connection originates
// from the HA Supervisor's ingress proxy address. External LAN clients
// arrive with their own IP and must not receive the same trust level.
func IsFromSupervisor(r *http.Request) bool {
	return IsSupervisorIP(RemoteIP(r))
}

// IngressPath returns the ingress path HA Core sent with r and the name of
// the header it came from. A value counts only when it starts with
// HAIngressPrefix. X-Forwarded-Prefix is searched first: every header line
// and every comma-separated element, from the last to the first, because a
// reverse proxy in front of HA may append its own prefix and HA's value then
// comes last. X-Ingress-Path (HA before 2026.12, removed in 2027.12) is the
// fallback. Values without the prefix (a proxy's own `/homeassistant`) never
// hide a valid one. Exactly one value is returned, never a combination.
//
// If no value has the prefix, the raw X-Forwarded-Prefix (else
// X-Ingress-Path) is returned for diagnostics; IsIngressRequest rejects it.
// The value alone proves nothing: any LAN client can send these headers.
// Only IsIngressRequest, which adds the Supervisor source check, may be
// used to trust a request.
func IngressPath(r *http.Request) (path, header string) {
	lines := r.Header.Values(forwardedPrefixHeader)
	for i := len(lines) - 1; i >= 0; i-- {
		parts := strings.Split(lines[i], ",")
		for j := len(parts) - 1; j >= 0; j-- {
			if p := strings.TrimSpace(parts[j]); strings.HasPrefix(p, HAIngressPrefix) {
				return p, forwardedPrefixHeader
			}
		}
	}
	if v := strings.TrimSpace(r.Header.Get(ingressPathHeader)); strings.HasPrefix(v, HAIngressPrefix) {
		return v, ingressPathHeader
	}
	if v := r.Header.Get(forwardedPrefixHeader); v != "" {
		return v, forwardedPrefixHeader
	}
	if v := r.Header.Get(ingressPathHeader); v != "" {
		return v, ingressPathHeader
	}
	return "", ""
}

// IsIngressRequest is true only for requests that genuinely arrive through
// HA Ingress — an ingress path (IngressPath) with the expected prefix AND
// the Supervisor ingress-proxy source IP (the same trust check
// IsFromSupervisor uses). The Supervisor-IP check is what stops a LAN
// client on the app's exposed port from simply sending its own ingress
// path header to pass this.
func IsIngressRequest(r *http.Request) bool {
	ingressPath, _ := IngressPath(r)
	return strings.HasPrefix(ingressPath, HAIngressPrefix) && IsFromSupervisor(r)
}

// IsTokenValid is a constant-time comparison of a candidate X-GLP-Token
// against the app's real token using crypto/subtle.ConstantTimeCompare.
// stored/candidate empty, or of different lengths, return false immediately
// without comparing (ConstantTimeCompare itself returns 0 for unequal
// lengths; the explicit length check is kept to decide the outcome
// directly).
func IsTokenValid(stored, candidate string) bool {
	if stored == "" || candidate == "" {
		return false
	}
	a := []byte(candidate)
	b := []byte(stored)
	if len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare(a, b) == 1
}

// tokenMinLen is the length below which a hand-set token is logged as a
// warning. A generated token is 64 hex chars; a shorter one is likely a value
// the user set themselves, which is kept rather than replaced — replacing it
// would lock out the HA integration and the cards that already hold it.
const tokenMinLen = 32

// LoadOrCreateToken reads the token at path if present (trimmed), or
// generates a new 32-byte random token (hex-encoded) and persists it via an
// atomic write (writeTokenFile below) if none exists yet. A file that exists
// but is empty or whitespace-only is treated exactly like a missing one — a
// blank token would otherwise leave RequireToken failing closed and answering
// 503 to every request. A non-empty token shorter than tokenMinLen is kept
// as-is, only logged as a warning.
func LoadOrCreateToken(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err == nil {
		token := strings.TrimSpace(string(data))
		if token == "" {
			log.Printf("auth: token file was empty — generated a new token")
			return writeNewToken(path)
		}
		if len(token) < tokenMinLen {
			log.Printf("auth: token in %s is only %d characters; keeping it", path, len(token))
		}
		return token, nil
	}
	if !os.IsNotExist(err) {
		return "", err
	}
	return writeNewToken(path)
}

// writeNewToken generates a fresh 32-byte random token (hex-encoded) and
// persists it through writeTokenFile's atomic rename.
func writeNewToken(path string) (string, error) {
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return "", err
	}
	token := hex.EncodeToString(tokenBytes)
	if err := writeTokenFile(path, token); err != nil {
		return "", err
	}
	return token, nil
}

// writeTokenFile writes to a .tmp file then renames it, so a reader can
// never observe a partially-written token file.
// The token is a secret, so the file is 0600 (owner read/write only). The
// explicit Chmod is load-bearing: os.WriteFile's mode is masked by the
// process umask, and it leaves an already-existing .tmp at whatever mode it
// had, so neither path alone guarantees 0600 before the rename.
func writeTokenFile(path, content string) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), 0o600); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// SecurityHeaders wraps next with the security-header middleware, with one
// deliberate choice: X-Frame-Options is SAMEORIGIN, not DENY.
//
// DENY blocks framing unconditionally, including same-origin — which broke
// the HA sidebar panel embed live in production (2026-08-21): HA's Ingress
// proxy serves this app under the *same origin* as the Home Assistant
// frontend itself (https://<ha-host>/api/hassio_ingress/<token>/..., same
// scheme+host+port as https://<ha-host>/), so the panel_icon/panel_title
// sidebar iframe this app's config.yaml opts into is a same-origin embed,
// not cross-origin — exactly what SAMEORIGIN exists to allow while still
// blocking the cross-origin clickjacking DENY/SAMEORIGIN both guard against.
//
// Chart.js, ECharts, topojson-client, QRCode and both fonts (Figtree,
// Fraunces) are bundled into the app, hence no third-party host needed in
// the CSP. frame-ancestors 'self' is added as defense-in-depth alongside the
// header fix above — belt-and-braces, not required, since X-Frame-Options
// already governs when frame-ancestors is absent.
//
// script-src also carries 'wasm-unsafe-eval': the on-device photo cut-out
// compiles onnxruntime-web as WebAssembly, which that source permits on its
// own while still forbidding the general 'unsafe-eval' the bundle does not
// need.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "SAMEORIGIN")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(self), microphone=(), geolocation=()")
		h.Set("Content-Security-Policy",
			"default-src 'self'; "+
				"script-src 'self' 'wasm-unsafe-eval'; "+
				"style-src 'self' 'unsafe-inline'; "+
				"font-src 'self' data:; "+
				"img-src 'self' data: blob:; "+
				"connect-src 'self'; "+
				"base-uri 'none'; "+
				"object-src 'none'; "+
				"form-action 'self'; "+
				"frame-ancestors 'self';")
		next.ServeHTTP(w, r)
	})
}

// RequireToken returns the API-token-auth middleware: same checks and same
// order on every request, with one deliberate choice — the non-/api/ bypass
// below is scoped to GET/HEAD, whereas it could have no method check at all.
// No write route is registered outside /api/ today (static files/index.html
// are the only non-/api/ surface), but scoping the bypass to GET/HEAD keeps
// it from silently exposing any write route someone registers outside /api/
// later (a CSRF hole, as once happened with the since-removed server-rendered
// pages), without having to special-case each route individually.
// It must run behind SecurityHeaders and ahead of any route — see
// cmd/server's middleware chain, whose ordering is security headers, then
// the rate limiter, then this. tickets backs GET /api/events' ?ticket=
// (#1626); nil accepts no ticket. kiosk backs the guest kiosk's orders-only
// key (#1731) on exactly the routes in kioskRoutes; nil accepts none.
func RequireToken(token string, tickets *TicketStore, kiosk *KioskKeyStore) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Fail closed, not open: if no token is available, deny
			// everything instead of letting every request through
			// unauthenticated. In practice cmd/server never installs this
			// middleware at all if LoadOrCreateToken failed at startup, so
			// token is never empty here; this guard stays anyway as a
			// belt-and-suspenders check.
			if token == "" {
				writeJSONError(w, http.StatusServiceUnavailable, "API token unavailable")
				return
			}

			authenticated := IsTokenValid(token, r.Header.Get("X-GLP-Token"))
			// #1731: the kiosk key is a second, orders-only credential. It rides
			// in the same X-GLP-Token header (so a kiosk client has one code path)
			// but authenticates only on kioskRoutes' exact method+path pairs.
			// Anywhere else it is exactly as wrong as a random string: the request
			// falls through to the 401 below.
			if !authenticated && kioskRouteAllowed(r) && kiosk.Valid(r.Header.Get("X-GLP-Token")) {
				authenticated = true
				r = withKiosk(r)
			}
			// #735: EventSource can't send custom headers, so /api/events —
			// and only that route — also accepts a credential in the query.
			// #1626: the header, a ?ticket=, or HA Ingress authenticates the
			// stream; the ticket is short-lived and single-use, issued by
			// POST /api/events/ticket (ticket.go). The long-lived token is
			// never accepted in the query, where it would end up in proxy
			// logs and browser tooling.
			// See internal/sse/doc.go for why this lives here and not in
			// that package.
			if !authenticated && r.URL.Path == "/api/events" {
				authenticated = tickets.Consume(r.URL.Query().Get("ticket"))
			}

			// Ingress bypass: only trust the ingress path header when the request
			// genuinely originates from the HA Supervisor (see
			// IsIngressRequest) — prevents header spoofing from external
			// LAN clients who can also reach the exposed port.
			if IsIngressRequest(r) {
				next.ServeHTTP(w, r)
				return
			}
			if r.URL.Path == "/api/status" {
				next.ServeHTTP(w, r)
				return
			}
			// #2602: the ingest handler checks the machine's own write-only token
			// itself; that token is worth nothing on any other route.
			if r.Method == http.MethodPost && r.URL.Path == IngestShotsPath {
				next.ServeHTTP(w, r)
				return
			}
			if r.URL.Path == "/api/token" { // endpoint enforces expose_api_port itself
				next.ServeHTTP(w, r)
				return
			}
			// #901 code review: this bypass must stay scoped to read-only
			// requests. It was originally "any non-/api/ path", which would
			// also let through any write route registered outside /api/,
			// removing the token/CSRF protection it needs. No such route
			// exists today (the SPA routes in internal/webapp are all
			// GET/HEAD), so this is a guard for future routes. GET and HEAD
			// carry no writable HTTP semantics (net/http.ServeMux itself
			// routes HEAD to a registered GET handler, so both must bypass
			// identically), so scoping the bypass to those two methods keeps
			// today's unauthenticated static/page reads working while
			// automatically gating any future write route registered
			// outside /api/, without needing a per-route opt-in.
			if (r.Method == http.MethodGet || r.Method == http.MethodHead) &&
				!strings.HasPrefix(r.URL.Path, "/api/") && r.URL.Path != "/shots.json" {
				next.ServeHTTP(w, r)
				return
			}
			if authenticated {
				next.ServeHTTP(w, r)
				return
			}
			writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		})
	}
}

// allowedHostSuffixes are the private-LAN domain suffixes the app answers for.
// Each is matched with its leading dot, so a host must end in exactly that
// suffix: "homeassistant.fritz.box" matches, "fritz.box.example.com" does not.
// None of these can be controlled by an attacker in public DNS, so allowing
// them does not reintroduce the DNS-rebinding hole this package guards against.
var allowedHostSuffixes = []string{
	".local",
	".lan",
	".home",
	".home.arpa",
	".internal",
	".localdomain",
	".fritz.box",
}

// HostAllowed reports whether host — a request Host header value, which may
// carry a port and IPv6 brackets — names a host the app should answer for.
// It strips the port, lower-cases, trims a trailing dot and any IPv6
// brackets, then accepts an IP literal, "localhost", a single label with no
// dot (the Supervisor-internal app hostname an add-on is reached by), a name
// ending in one of the allowedHostSuffixes private-LAN suffixes, or an exact
// (case-insensitive) match against extra. An empty host is not allowed.
func HostAllowed(host string, extra []string) bool {
	name := host
	if h, _, err := net.SplitHostPort(host); err == nil {
		name = h
	}
	name = strings.ToLower(name)
	name = strings.TrimSuffix(name, ".")
	name = strings.Trim(name, "[]")
	if name == "" {
		return false
	}
	if net.ParseIP(name) != nil || name == "localhost" {
		return true
	}
	if !strings.Contains(name, ".") {
		return true
	}
	for _, suffix := range allowedHostSuffixes {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	for _, e := range extra {
		if strings.EqualFold(name, e) {
			return true
		}
	}
	return false
}

// ParseAllowedHosts splits a comma- or whitespace-separated list of host
// names (the allowed_hosts add-on option or GLP_ALLOWED_HOSTS) into cleaned
// entries: trimmed, lower-cased, port-stripped, with empties dropped.
func ParseAllowedHosts(s string) []string {
	fields := strings.Fields(strings.ReplaceAll(s, ",", " "))
	var out []string
	for _, f := range fields {
		name := f
		if h, _, err := net.SplitHostPort(f); err == nil {
			name = h
		}
		name = strings.ToLower(name)
		name = strings.TrimSuffix(name, ".")
		name = strings.Trim(name, "[]")
		if name != "" {
			out = append(out, name)
		}
	}
	return out
}

// RequireKnownHost returns the DNS-rebinding-protection middleware: when the
// request Host header is not a known host name (HostAllowed — an IP literal,
// "localhost", a local network name such as ".local", ".lan" or ".fritz.box",
// or an entry in extra) the request is refused with 421 before any handler
// runs, so a name the app does not expect cannot reach even the public
// GET /api/token. Home Assistant Ingress requests (IsIngressRequest) always
// pass — their Host is the HA host, which the app has no way to enumerate.
// There is deliberately no Origin check: the bearer token is never attached
// by the browser on its own, and the Order Card's direct-URL mode posts
// cross-origin legitimately. It runs behind SecurityHeaders and ahead of the
// rate limiter — see cmd/server's middleware chain.
func RequireKnownHost(extra []string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if IsIngressRequest(r) {
				next.ServeHTTP(w, r)
				return
			}
			if !HostAllowed(r.Host, extra) {
				writeJSONError(w, http.StatusMisdirectedRequest, "host not allowed; add it to the allowed_hosts setting")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// writeJSONError writes the `{ error: ... }` JSON body both auth failure
// paths respond with.
func writeJSONError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	fmt.Fprintf(w, `{"error":%q}`, message)
}
