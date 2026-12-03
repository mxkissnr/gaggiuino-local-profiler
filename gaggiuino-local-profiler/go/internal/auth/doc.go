// Package auth implements the app's ingress-trust and token-auth model:
//
//   - IsFromSupervisor/IsIngressRequest trust only the HA Supervisor's
//     ingress proxy address (172.30.32.2), and require both that source IP
//     and an ingress path with the HAIngressPrefix prefix before a request
//     counts as genuine Ingress. IngressPath is the one reader of that
//     path: X-Forwarded-Prefix first, X-Ingress-Path (deprecated, removed
//     in HA 2027.12) only when X-Forwarded-Prefix is absent, never both.
//   - IsTokenValid is a constant-time X-GLP-Token comparison
//     (crypto/subtle.ConstantTimeCompare), including the same-length-
//     required early exit.
//   - LoadOrCreateToken reads or generates-and-persists the token against
//     /data/api_token.txt (DefaultTokenFile), using a tmp-file-then-rename
//     atomic write.
//   - SecurityHeaders is the security-header net/http middleware.
//   - RequireToken is the API-token-auth middleware: the X-GLP-Token header
//     and ?ticket= query-param (for /api/events only) checks, the Ingress/
//     status/token/non-API bypasses, and the JSON 401/503 error shapes, in
//     that order. The long-lived token is never accepted in the query.
//   - KioskKeyStore is the guest kiosk's second, orders-only credential
//     (#1731), kept next to the API token file and accepted by RequireToken
//     only on the exact method+path pairs in kioskRoutes.
//
// See go/README.md for the security guarantees this model must preserve.
//
// The per-socket-address rate-limit bucket logic is NOT part of this
// package — it lives in the sibling internal/ratelimit package, which
// reuses this package's RemoteIP for its bucket key.
package auth
