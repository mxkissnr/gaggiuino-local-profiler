package machines

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// connTestServer starts a stand-in for whatever answers at a machine's address.
func connTestServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return srv
}

// closedServerURL is an address whose port nothing listens on any more.
func closedServerURL(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	return srv.URL
}

// TestHandlers_TestMachineNamesTheReason runs the whole endpoint: the code sits
// next to the unchanged error text.
func TestHandlers_TestMachineNamesTheReason(t *testing.T) {
	allowLoopbackMachineHost(t)
	h, registry, _ := newTestHandlers(t)
	mux := newMux(h)

	htmlPage := connTestServer(t, func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "<!doctype html><title>Router</title>")
	})
	notFound := connTestServer(t, http.NotFound)

	cases := []struct{ name, host, code, errText string }{
		{"refused", closedServerURL(t), "refused", "connection refused"},
		{"http status", notFound.URL, "bad_response", "machine responded 404"},
		{"html instead of json", htmlPage.URL, "bad_response", "decoding machine status"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, err := registry.CreateMachine(MachineInput{Name: strPtr(tc.name), Type: strPtr("gaggiuino"), Host: strPtr(tc.host)})
			if err != nil {
				t.Fatalf("CreateMachine: %v", err)
			}
			rec := doRequest(mux, httptest.NewRequest(http.MethodPost, "/api/machines/"+strconv.FormatInt(m.ID, 10)+"/test", nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200, body = %s", rec.Code, rec.Body)
			}
			body := decodeBody(t, rec.Body.Bytes())
			text, _ := body["error"].(string)
			if body["reachable"] != false || body["code"] != tc.code || !strings.Contains(text, tc.errText) {
				t.Fatalf("body = %+v, want reachable false, code %q, error with %q", body, tc.code, tc.errText)
			}
		})
	}
}

// TestHandlers_TestMachineBlockedHostHasNoCode: a host the SSRF guard blocks
// gets the same answer as before, without a code.
func TestHandlers_TestMachineBlockedHostHasNoCode(t *testing.T) {
	h, registry, _ := newTestHandlers(t)
	mux := newMux(h)
	id := createUnconfiguredMachine(t, registry, "Blocked", "gaggiuino")
	if _, err := registry.db.Exec(`UPDATE machines SET host = '127.0.0.1' WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}

	rec := doRequest(mux, httptest.NewRequest(http.MethodPost, "/api/machines/"+strconv.FormatInt(id, 10)+"/test", nil))
	body := decodeBody(t, rec.Body.Bytes())
	if _, hasCode := body["code"]; hasCode || body["reachable"] != false || body["error"] != "blocked address: 127.0.0.1" {
		t.Fatalf("body = %+v, want reachable false with the guard's error and no code", body)
	}
}

// TestConnectionErrorCode_GaggiMate: the WebSocket path of a GaggiMate gets the
// same codes from its real errors.
func TestConnectionErrorCode_GaggiMate(t *testing.T) {
	allowLoopbackMachineHost(t)

	noWebSocket := connTestServer(t, http.NotFound)
	otherFrames := connTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		_ = conn.Write(r.Context(), websocket.MessageBinary, []byte{0x0a, 0x01})
		_, _, _ = conn.Read(r.Context())
	})
	release := make(chan struct{})
	silent := connTestServer(t, func(http.ResponseWriter, *http.Request) { <-release })
	t.Cleanup(func() { close(release) })

	cases := []struct{ name, baseURL, code string }{
		{"refused", closedServerURL(t), "refused"},
		{"no websocket at the address", noWebSocket.URL, "bad_response"},
		{"websocket without a GaggiMate status", otherFrames.URL, "bad_response"},
		{"handshake never answered", silent.URL, "no_answer"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := gaggimateWaitForStatus(context.Background(), tc.baseURL, 300*time.Millisecond)
			if err == nil {
				t.Fatal("expected an error")
			}
			if got := connectionErrorCode(err); got != tc.code {
				t.Fatalf("code = %q, want %q for %v", got, tc.code, err)
			}
		})
	}
}

// TestConnectionErrorCode_HostName: a name that does not resolve is "dns" for
// both machine types, also when the lookup itself timed out.
func TestConnectionErrorCode_HostName(t *testing.T) {
	for _, dnsErr := range []*net.DNSError{
		{Err: "no such host", Name: "gaggiuino.local", IsNotFound: true},
		{Err: "i/o timeout", Name: "gaggiuino.local", IsTimeout: true},
	} {
		orig := lookupIPAddr
		lookupIPAddr = func(context.Context, string) ([]net.IPAddr, error) { return nil, dnsErr }
		t.Cleanup(func() { lookupIPAddr = orig })

		m := &Machine{ID: 1, Host: "gaggiuino.local"}
		_, gaggiuinoErr := NewGaggiuinoAdapter(nil).GetStatus(context.Background(), m)
		_, gaggimateErr := NewGaggiMateAdapter(nil).GetStatus(context.Background(), m)
		for _, err := range []error{gaggiuinoErr, gaggimateErr} {
			if got := connectionErrorCode(err); got != "dns" {
				t.Fatalf("code = %q, want dns for %v", got, err)
			}
		}
	}
}

// TestConnectionErrorCode_Network covers what a test machine cannot produce on
// demand (no route) plus a real timeout and the errors that get no code.
func TestConnectionErrorCode_Network(t *testing.T) {
	allowLoopbackMachineHost(t)
	release := make(chan struct{})
	silent := connTestServer(t, func(http.ResponseWriter, *http.Request) { <-release })
	t.Cleanup(func() { close(release) })
	_, timeoutErr := httpGetBytes(context.Background(), silent.URL+"/api/system/status", 100*time.Millisecond)

	dialError := func(errno syscall.Errno) error {
		return &url.Error{Op: "Get", URL: "http://192.0.2.10/", Err: &net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connect", errno)}}
	}
	cases := []struct {
		name string
		err  error
		code string
	}{
		{"machine never answers", timeoutErr, "no_answer"},
		{"connect timeout", dialError(syscall.ETIMEDOUT), "no_answer"},
		{"no route to host", dialError(syscall.EHOSTUNREACH), "no_answer"},
		{"network unreachable", dialError(syscall.ENETUNREACH), "no_answer"},
		{"connection reset", dialError(syscall.ECONNRESET), ""},
		{"anything else", errors.New("boom"), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.err == nil {
				t.Fatal("expected an error")
			}
			if got := connectionErrorCode(tc.err); got != tc.code {
				t.Fatalf("code = %q, want %q for %v", got, tc.code, tc.err)
			}
		})
	}
}
