package mqtt

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	paho "github.com/eclipse/paho.mqtt.golang"
	"github.com/eclipse/paho.mqtt.golang/packets"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/db"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines/proto"
)

func testRepo(t *testing.T) (*Repository, *machines.Registry) {
	t.Helper()
	sqlDB, err := db.Open(filepath.Join(t.TempDir(), "glp.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	return NewRepository(sqlDB), machines.NewRegistry(sqlDB)
}

// ── settings ───────────────────────────────────────────────────────────

func TestSettings_DefaultTransport(t *testing.T) {
	repo, _ := testRepo(t)
	if s := repo.GetSettings(); s.Transport != TransportWebSocket || s.Port != 1883 || s.Prefix != "gaggiuino" {
		t.Fatalf("defaults = %+v", s)
	}
}

func TestSettings_SaveRoundTrip(t *testing.T) {
	repo, _ := testRepo(t)
	saved, err := repo.SaveSettings(Settings{Transport: TransportMQTT, Host: "192.168.1.50", Port: 1883, Username: "u", Password: "p", Prefix: "gaggiuino"})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Transport != TransportMQTT || saved.Host != "192.168.1.50" {
		t.Fatalf("saved = %+v", saved)
	}
	if got := repo.GetSettings(); got.Host != "192.168.1.50" {
		t.Fatalf("reloaded = %+v", got)
	}
}

// TestConnect_RejectsSSRFBlockedBrokerHost is the #988 regression test:
// connect() must reject a broker host the shared machine-host SSRF guard
// blocks (loopback/link-local/cloud-metadata) before ever calling AddBroker
// or constructing a paho client for it — matching how machine-host
// validation is tested in machines/ssrf_test.go. 169.254.169.254 is a
// literal IP, so this needs no fake DNS resolver (AssertHost's literal-IP
// fast path).
func TestConnect_RejectsSSRFBlockedBrokerHost(t *testing.T) {
	c := NewClient()
	called := false
	c.newPahoClient = func(*paho.ClientOptions) paho.Client {
		called = true
		return nil
	}
	s := c.connect(Conn{Host: "169.254.169.254", Port: 1883, Prefix: "gaggiuino"})
	if called {
		t.Fatal("connect() constructed a paho client for a blocked broker host")
	}
	if s.client != nil {
		t.Fatal("session got a client despite the guard rejecting the host")
	}
}

// TestOpenGuardedMQTTConnection_BlocksSSRFHost is the #990 code-review
// regression test: paho's own SetAutoReconnect redials the broker through
// SetCustomOpenConnectionFn (openGuardedMQTTConnection), entirely
// independent of connect()'s one-time machines.AssertMachineHost check —
// this proves that path is guarded too, not just the initial connect.
func TestOpenGuardedMQTTConnection_BlocksSSRFHost(t *testing.T) {
	_, err := openGuardedMQTTConnection(&url.URL{Host: "169.254.169.254:1883"}, *paho.NewClientOptions())
	if err == nil {
		t.Fatal("expected the SSRF guard to reject a cloud-metadata broker address")
	}
}

// fakePahoClient is the newPahoClient seam's stand-in: the embedded nil
// paho.Client satisfies the rest of the interface as long as no other method
// runs, and Connect is recorded so a test can prove connect() did — or did not
// — start the client.
type fakePahoClient struct {
	paho.Client
	connectCalls int
}

func (f *fakePahoClient) Connect() paho.Token { f.connectCalls++; return nil }

func (f *fakePahoClient) Disconnect(_ uint) {}

// TestConnect_EnablesConnectRetry is the #1604 regression test: without
// SetConnectRetry(true) paho's first Connect() gives up for good when the
// broker is unreachable, leaving MQTT dead until an app restart.
func TestConnect_EnablesConnectRetry(t *testing.T) {
	c := NewClient()
	var opts *paho.ClientOptions
	c.newPahoClient = func(o *paho.ClientOptions) paho.Client {
		opts = o
		return &fakePahoClient{}
	}
	c.connect(Conn{Host: "192.168.1.50", Port: 1883, Prefix: "gaggiuino"})
	if opts == nil {
		t.Fatal("connect() built no paho options")
	}
	if !opts.ConnectRetry {
		t.Fatal("paho ConnectRetry is false; a broker down at startup would stay unreachable")
	}
}

// TestConnect_IPv6BrokerURL is the #1604 regression test: an IPv6 literal must
// be bracketed in the broker URL, or paho can't parse the address at all.
func TestConnect_IPv6BrokerURL(t *testing.T) {
	c := NewClient()
	var opts *paho.ClientOptions
	c.newPahoClient = func(o *paho.ClientOptions) paho.Client {
		opts = o
		return &fakePahoClient{}
	}
	c.connect(Conn{Host: "fd00::1", Port: 1883, Prefix: "gaggiuino"})
	if opts == nil {
		t.Fatal("connect() built no paho options")
	}
	if len(opts.Servers) != 1 || opts.Servers[0].String() != "tcp://[fd00::1]:1883" {
		t.Fatalf("broker URL = %v, want tcp://[fd00::1]:1883", opts.Servers)
	}
}

// TestConnect_DisconnectAllDuringConnect is the #1604 regression test:
// DisconnectAll running while connect() is between the SSRF guard and storing
// the client (the guard holds no session lock while it resolves DNS) must not
// leave a started client reconnecting to the old broker forever.
// statePahoClient is the newPahoClient seam's stand-in for the connection-state
// tests: it reports a controllable IsConnectionOpen and records no socket use.
type statePahoClient struct {
	paho.Client
	open bool
}

func (f *statePahoClient) Connect() paho.Token    { return nil }
func (f *statePahoClient) Disconnect(_ uint)      {}
func (f *statePahoClient) IsConnectionOpen() bool { return f.open }

func TestConnectionState(t *testing.T) {
	c := NewClient()
	var opts *paho.ClientOptions
	fake := &statePahoClient{}
	c.newPahoClient = func(o *paho.ClientOptions) paho.Client {
		opts = o
		return fake
	}
	conn := Conn{Host: "192.168.1.50", Port: 1883, Username: "broker-user", Password: "broker-pass", Prefix: "gaggiuino"}

	if got := c.ConnectionState(conn); got != "waiting" {
		t.Fatalf("ConnectionState without a session = %q, want waiting", got)
	}
	if len(c.sessions) != 0 {
		t.Fatal("ConnectionState opened a session")
	}

	c.connect(conn)
	if opts == nil || opts.OnConnectionNotification == nil {
		t.Fatal("connect() set no connection notification handler")
	}
	if opts.ProtocolVersion != 4 {
		t.Fatalf("ProtocolVersion = %d, want 4 (no MQTT 3.1 retry that hides a refused login)", opts.ProtocolVersion)
	}
	handler := opts.OnConnectionNotification

	var logs bytes.Buffer
	prevLog := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(prevLog) })

	refused := paho.ConnectionNotificationFailed{Reason: packets.ErrorRefusedBadUsernameOrPassword}
	handler(fake, refused)
	if got := c.ConnectionState(conn); got != "refused" {
		t.Fatalf("bad login state = %q, want refused", got)
	}
	handler(fake, paho.ConnectionNotificationFailed{Reason: packets.ErrorRefusedNotAuthorised})
	if got := c.ConnectionState(conn); got != "refused" {
		t.Fatalf("not authorised state = %q, want refused", got)
	}
	if lines := strings.Count(logs.String(), "refused the login"); lines != 1 {
		t.Fatalf("refused login logged %d times, want 1: %s", lines, logs.String())
	}
	if strings.Contains(logs.String(), "broker-user") || strings.Contains(logs.String(), "broker-pass") {
		t.Fatalf("refused log leaked credentials: %s", logs.String())
	}
	if !strings.Contains(logs.String(), "192.168.1.50") {
		t.Fatalf("refused log has no broker address: %s", logs.String())
	}

	handler(fake, paho.ConnectionNotificationFailed{Reason: errors.New("dial tcp: no route to host")})
	if got := c.ConnectionState(conn); got != "unreachable" {
		t.Fatalf("network error state = %q, want unreachable", got)
	}

	fake.open = true
	handler(fake, paho.ConnectionNotificationConnected{})
	if got := c.ConnectionState(conn); got != "connected" {
		t.Fatalf("connected state = %q, want connected", got)
	}

	fake.open = false
	handler(fake, paho.ConnectionNotificationLost{})
	if got := c.ConnectionState(conn); got != "connecting" {
		t.Fatalf("lost state = %q, want connecting", got)
	}

	// A late connected event while the client says the link is closed must not stick.
	handler(fake, paho.ConnectionNotificationConnected{})
	if got := c.ConnectionState(conn); got != "connecting" {
		t.Fatalf("stale connected event changed state to %q", got)
	}
}

func TestConnect_DisconnectAllDuringConnect(t *testing.T) {
	c := NewClient()
	entered := make(chan struct{})
	release := make(chan struct{})
	fake := &fakePahoClient{}
	c.newPahoClient = func(*paho.ClientOptions) paho.Client {
		close(entered)
		<-release
		return fake
	}

	done := make(chan *session, 1)
	go func() { done <- c.connect(Conn{Host: "192.168.1.50", Port: 1883, Prefix: "gaggiuino"}) }()
	<-entered
	c.DisconnectAll()
	close(release)
	s := <-done

	if fake.connectCalls != 0 {
		t.Fatalf("connect() started a client on an orphaned session (%d Connect calls)", fake.connectCalls)
	}
	s.mu.Lock()
	got := s.client
	s.mu.Unlock()
	if got != nil {
		t.Fatal("session kept a client after DisconnectAll")
	}
}

// ── validation ─────────────────────────────────────────────────────────

func TestParseSettings(t *testing.T) {
	if _, err := parseSettings(map[string]any{"transport": "mqtt", "host": "h"}); err != nil {
		t.Errorf("valid: %v", err)
	}
	if s, _ := parseSettings(map[string]any{"transport": "websocket"}); s.Port != 1883 || s.Prefix != "gaggiuino" {
		t.Errorf("defaults not applied: %+v", s)
	}
	for _, bad := range []map[string]any{
		{},
		{"transport": "carrier-pigeon"},
		{"transport": "mqtt", "port": float64(70000)},
		{"transport": "mqtt", "prefix": ""},
	} {
		if _, err := parseSettings(bad); err == nil {
			t.Errorf("expected error for %v", bad)
		}
	}
}

// TestParseSettings_RejectsWildcardPrefix is the #1604 regression test: a
// prefix carrying MQTT wildcards (or a NUL) makes every subscription a
// wildcard, and the message handler then drops every message.
func TestParseSettings_RejectsWildcardPrefix(t *testing.T) {
	for _, bad := range []string{"gaggiuino/#", "a/+/b", "gaggiuino\x00"} {
		if _, err := parseSettings(map[string]any{"transport": "mqtt", "prefix": bad}); err == nil {
			t.Errorf("expected error for prefix %q", bad)
		}
	}
	if s, err := parseSettings(map[string]any{"transport": "mqtt", "prefix": "gaggiuino"}); err != nil || s.Prefix != "gaggiuino" {
		t.Errorf("valid prefix rejected: %+v, %v", s, err)
	}
}

// ── payload mapping (the WS-field-name contract) ───────────────────────

func TestToSensorSnap(t *testing.T) {
	snap := toSensorSnap([]byte(`{"brewActive":true,"temperature":92.5,"pumpFlow":1.2,"boilerOn":true,"valveOpen":false,"hotWaterActive":false}`))
	if snap == nil || !snap.BrewActive || snap.Temperature != 92.5 || snap.PumpFlow != 1.2 {
		t.Fatalf("snap = %+v", snap)
	}
	if !snap.BoilerState || snap.ValveState || snap.HotWaterSwitchState {
		t.Errorf("MQTT->WS field mapping wrong: %+v", snap)
	}
	if toSensorSnap([]byte("not json")) != nil {
		t.Error("expected nil for malformed payload")
	}
}

func TestToSysState(t *testing.T) {
	state := toSysState([]byte(`{"operationMode":"STEAM","thermocoupleFaulted":true,"thermocoupleFaultReason":"Open circuit","coreVersion":"1.5.0"}`))
	if state == nil || state.OperationMode != proto.ModeSteam || !state.ThermocoupleFaulted || state.CoreVersion != "1.5.0" {
		t.Fatalf("state = %+v", state)
	}
	if state.ThermocoupleFaultReason != "Open circuit" {
		t.Errorf("fault reason = %q", state.ThermocoupleFaultReason)
	}
	// unknown operationMode must not drop the whole message
	s2 := toSysState([]byte(`{"operationMode":"WAT","coreVersion":"2.0"}`))
	if s2 == nil || s2.CoreVersion != "2.0" {
		t.Errorf("unknown opmode dropped the message: %+v", s2)
	}
}

// ── transport dispatch (ports live-transport.test.js) ─────────────────

func TestTransport_Eligibility(t *testing.T) {
	repo, _ := testRepo(t)
	c := NewClient()
	// The MQTT-active branch below would otherwise have SystemState drive the
	// real paho client to dial 192.168.1.50; the fake keeps the test offline.
	c.newPahoClient = func(*paho.ClientOptions) paho.Client { return &fakePahoClient{} }
	tr := NewTransport(c, repo)

	// websocket default -> not MQTT
	if _, ok := tr.SensorSnapshot(true); ok {
		t.Error("websocket transport should not be MQTT-active")
	}
	// mqtt + host, default machine -> MQTT active
	repo.SaveSettings(Settings{Transport: TransportMQTT, Host: "192.168.1.50", Port: 1883, Prefix: "gaggiuino"})
	if _, ok := tr.SystemState(true); !ok {
		t.Error("mqtt + host + default machine should be MQTT-active")
	}
	// non-default machine -> never MQTT
	if _, ok := tr.SensorSnapshot(false); ok {
		t.Error("non-default machine must stay on WS")
	}
	// mqtt selected but no host -> fall back to WS
	repo.SaveSettings(Settings{Transport: TransportMQTT, Host: "", Prefix: "gaggiuino"})
	if _, ok := tr.SensorSnapshot(true); ok {
		t.Error("mqtt with no host should fall back to WS")
	}
}

// ── discovery ─────────────────────────────────────────────────────────

type fakeSupervisor struct {
	body string
	err  error
}

func (f fakeSupervisor) SupervisorGet(_ context.Context, _ string, out any) error {
	if f.err != nil {
		return f.err
	}
	return json.Unmarshal([]byte(f.body), out)
}

func TestDiscovery(t *testing.T) {
	if b := DiscoverSupervisorMQTT(context.Background(), fakeSupervisor{err: errors.New("404")}); b != nil {
		t.Errorf("expected nil on error, got %+v", b)
	}
	if b := DiscoverSupervisorMQTT(context.Background(), fakeSupervisor{body: `{"data":{}}`}); b != nil {
		t.Errorf("expected nil with no host, got %+v", b)
	}
	b := DiscoverSupervisorMQTT(context.Background(), fakeSupervisor{body: `{"data":{"host":"core-mosquitto","port":1883,"username":"ha-mqtt","password":"secret"}}`})
	if b == nil || b.Host != "core-mosquitto" || b.Username != "ha-mqtt" {
		t.Fatalf("broker = %+v", b)
	}
}

// ── routes ────────────────────────────────────────────────────────────

func do(t *testing.T, m *http.ServeMux, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, target, nil)
	} else {
		r = httptest.NewRequest(method, target, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	m.ServeHTTP(rec, r)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decoding %q: %v", rec.Body.String(), err)
	}
	return out
}

// fakeAdapter implements just enough of machines.Adapter for apply-to-machine.
type fakeAdapter struct {
	machines.Adapter
	proxy   bool
	system  map[string]any
	getErr  error
	updated json.RawMessage
	updErr  error
}

func (f *fakeAdapter) Capabilities() machines.Capabilities {
	return machines.Capabilities{SettingsProxy: f.proxy}
}
func (f *fakeAdapter) GetSettings(_ context.Context, _ *machines.Machine, _ string) (json.RawMessage, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	b, _ := json.Marshal(f.system)
	return b, nil
}
func (f *fakeAdapter) UpdateSettings(_ context.Context, _ *machines.Machine, _ string, payload json.RawMessage) (json.RawMessage, error) {
	f.updated = payload
	if f.updErr != nil {
		return nil, f.updErr
	}
	return []byte(`{"success":true}`), nil
}

type fakeAdapters struct{ a *fakeAdapter }

func (f fakeAdapters) GetAdapter(*machines.Machine) (machines.Adapter, error) { return f.a, nil }

func newRoutes(t *testing.T, ad *fakeAdapter, sup SupervisorAPI) (*Handlers, *Repository, *http.ServeMux) {
	t.Helper()
	repo, registry := testRepo(t)
	tr := NewTransport(NewClient(), repo)
	h := NewHandlers(repo, tr, registry, fakeAdapters{a: ad}, sup)
	m := http.NewServeMux()
	h.RegisterRoutes(m)
	return h, repo, m
}

func TestRoute_DiscoveryUnavailable(t *testing.T) {
	_, _, m := newRoutes(t, &fakeAdapter{}, fakeSupervisor{err: errors.New("no service")})
	rec := do(t, m, http.MethodGet, "/api/mqtt/discovery", "")
	if rec.Code != 200 || decode(t, rec)["available"] != false {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
	}
}

// TestRoute_Discovery_NeverReturnsPassword is the #1431 regression test: the
// discovery response must report whether the broker has a password
// (hasPassword) instead of echoing the password itself.
func TestRoute_Discovery_NeverReturnsPassword(t *testing.T) {
	_, _, m := newRoutes(t, &fakeAdapter{}, fakeSupervisor{body: `{"data":{"host":"core-mosquitto","port":1883,"username":"ha-mqtt","password":"broker-secret"}}`})
	rec := do(t, m, http.MethodGet, "/api/mqtt/discovery", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	body := decode(t, rec)
	if _, present := body["password"]; present {
		t.Fatalf("discovery response leaked a password field: %v", body)
	}
	if body["hasPassword"] != true {
		t.Fatalf("hasPassword = %v, want true", body["hasPassword"])
	}
	if body["host"] != "core-mosquitto" {
		t.Fatalf("host = %v, want core-mosquitto", body["host"])
	}
}

func TestRoute_SettingsGetPost(t *testing.T) {
	_, repo, m := newRoutes(t, &fakeAdapter{}, fakeSupervisor{err: errors.New("x")})
	if decode(t, do(t, m, http.MethodGet, "/api/mqtt/settings", ""))["transport"] != "websocket" {
		t.Fatal("default transport not websocket")
	}
	rec := do(t, m, http.MethodPost, "/api/mqtt/settings", `{"transport":"mqtt","host":"192.168.1.50","port":1883,"username":"u","password":"p","prefix":"gaggiuino"}`)
	if rec.Code != 200 || decode(t, rec)["host"] != "192.168.1.50" {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
	}
	if repo.GetSettings().Host != "192.168.1.50" {
		t.Error("not persisted")
	}
	if do(t, m, http.MethodPost, "/api/mqtt/settings", `{"transport":"carrier-pigeon"}`).Code != 400 {
		t.Error("invalid transport should 400")
	}
}

// TestRoute_SettingsGet_NeverReturnsPassword is the #1050 regression test:
// the stored broker password must never be serialized back to the client,
// and the redacted view must instead say whether one is set.
func TestRoute_SettingsGet_NeverReturnsPassword(t *testing.T) {
	_, repo, m := newRoutes(t, &fakeAdapter{}, fakeSupervisor{err: errors.New("x")})
	if _, err := repo.SaveSettings(Settings{
		Transport: TransportMQTT, Host: "192.168.1.50", Port: 1883,
		Username: "u", Password: "super-secret", Prefix: "gaggiuino",
	}); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}

	body := decode(t, do(t, m, http.MethodGet, "/api/mqtt/settings", ""))
	if _, present := body["password"]; present {
		t.Fatalf("GET /api/mqtt/settings leaked a password field: %v", body)
	}
	if body["hasPassword"] != true {
		t.Fatalf("hasPassword = %v, want true", body["hasPassword"])
	}
	if raw, _ := json.Marshal(body); strings.Contains(string(raw), "super-secret") {
		t.Fatalf("GET /api/mqtt/settings leaked the stored password: %s", raw)
	}
}

// TestRoute_SettingsPost_AbsentPasswordKeepsStored is the #1050 regression
// test's write-path counterpart: since GET never echoes the real password
// (above), the Settings UI's re-submitted form omits it entirely when
// unchanged — POST must then keep the previously stored password instead
// of overwriting it with an empty string.
// TestSettingsViewConnection proves GET /api/mqtt/settings reports the
// connection state: off for WebSocket, the client's state for MQTT.
func TestSettingsViewConnection(t *testing.T) {
	h, repo, m := newRoutes(t, &fakeAdapter{}, fakeSupervisor{err: errors.New("x")})
	body := decode(t, do(t, m, http.MethodGet, "/api/mqtt/settings", ""))
	if body["connection"] != "off" {
		t.Fatalf("websocket connection = %v, want off", body["connection"])
	}

	settings := Settings{
		Transport: TransportMQTT, Host: "192.168.1.50", Port: 1883,
		Username: "u", Password: "super-secret", Prefix: "gaggiuino",
	}
	if _, err := repo.SaveSettings(settings); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}

	c := NewClient()
	var opts *paho.ClientOptions
	fake := &statePahoClient{open: true}
	c.newPahoClient = func(o *paho.ClientOptions) paho.Client {
		opts = o
		return fake
	}
	c.connect(Conn{Host: settings.Host, Port: settings.Port, Username: settings.Username, Password: settings.Password, Prefix: settings.Prefix})
	opts.OnConnectionNotification(fake, paho.ConnectionNotificationConnected{})
	h.transport = NewTransport(c, repo)

	body = decode(t, do(t, m, http.MethodGet, "/api/mqtt/settings", ""))
	if body["connection"] != "connected" {
		t.Fatalf("mqtt connection = %v, want connected", body["connection"])
	}
	if _, present := body["password"]; present {
		t.Fatalf("GET /api/mqtt/settings leaked a password field: %v", body)
	}
	if raw, _ := json.Marshal(body); strings.Contains(string(raw), "super-secret") {
		t.Fatalf("GET /api/mqtt/settings leaked the stored password: %s", raw)
	}
}

func TestRoute_SettingsPost_AbsentPasswordKeepsStored(t *testing.T) {
	_, repo, m := newRoutes(t, &fakeAdapter{}, fakeSupervisor{err: errors.New("x")})
	if _, err := repo.SaveSettings(Settings{
		Transport: TransportMQTT, Host: "192.168.1.50", Port: 1883,
		Username: "u", Password: "super-secret", Prefix: "gaggiuino",
	}); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}

	rec := do(t, m, http.MethodPost, "/api/mqtt/settings",
		`{"transport":"mqtt","host":"192.168.1.50","port":1883,"username":"u","prefix":"gaggiuino"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if repo.GetSettings().Password != "super-secret" {
		t.Fatalf("POST without a password field wiped the stored password: %+v", repo.GetSettings())
	}

	// A POST that DOES include a new password still overwrites it.
	rec = do(t, m, http.MethodPost, "/api/mqtt/settings",
		`{"transport":"mqtt","host":"192.168.1.50","port":1883,"username":"u","password":"new-secret","prefix":"gaggiuino"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if repo.GetSettings().Password != "new-secret" {
		t.Fatalf("POST with a new password did not persist it: %+v", repo.GetSettings())
	}
}

// TestRoute_SettingsPost_ClearPassword is the #1062 regression test: an
// explicit clearPassword:true must wipe a stored password even though the
// omitted-password path above would otherwise keep it, and even if a
// password value is also present in the same request (clearPassword wins).
func TestRoute_SettingsPost_ClearPassword(t *testing.T) {
	_, repo, m := newRoutes(t, &fakeAdapter{}, fakeSupervisor{err: errors.New("x")})
	if _, err := repo.SaveSettings(Settings{
		Transport: TransportMQTT, Host: "192.168.1.50", Port: 1883,
		Username: "u", Password: "super-secret", Prefix: "gaggiuino",
	}); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}

	rec := do(t, m, http.MethodPost, "/api/mqtt/settings",
		`{"transport":"mqtt","host":"192.168.1.50","port":1883,"username":"u","prefix":"gaggiuino","clearPassword":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if repo.GetSettings().Password != "" {
		t.Fatalf("clearPassword:true did not wipe the stored password: %+v", repo.GetSettings())
	}
	if decode(t, rec)["hasPassword"] != false {
		t.Fatalf("response hasPassword = %v, want false", decode(t, rec)["hasPassword"])
	}

	// clearPassword:true wins even when a password value is also sent.
	if _, err := repo.SaveSettings(Settings{
		Transport: TransportMQTT, Host: "192.168.1.50", Port: 1883,
		Username: "u", Password: "super-secret", Prefix: "gaggiuino",
	}); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	rec = do(t, m, http.MethodPost, "/api/mqtt/settings",
		`{"transport":"mqtt","host":"192.168.1.50","port":1883,"username":"u","password":"ignored","prefix":"gaggiuino","clearPassword":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if repo.GetSettings().Password != "" {
		t.Fatalf("clearPassword:true with a password field present should still wipe it: %+v", repo.GetSettings())
	}
}

// TestRoute_SettingsPost_UseDiscoveredPassword is the #1431 counterpart for
// the discovered-broker password: with no explicit password,
// useDiscoveredPassword:true stores the Supervisor-discovered broker's
// password when the request names that same broker, and a non-empty password
// in the same request still wins. A literal private host is used because the
// request's host must both match the discovered one and pass the SSRF guard.
func TestRoute_SettingsPost_UseDiscoveredPassword(t *testing.T) {
	disc := fakeSupervisor{body: `{"data":{"host":"192.168.1.50","port":1883,"username":"u","password":"discovered-secret"}}`}

	// No explicit password -> the discovered one is stored.
	_, repo, m := newRoutes(t, &fakeAdapter{}, disc)
	rec := do(t, m, http.MethodPost, "/api/mqtt/settings",
		`{"transport":"mqtt","host":"192.168.1.50","port":1883,"username":"u","prefix":"gaggiuino","useDiscoveredPassword":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if repo.GetSettings().Password != "discovered-secret" {
		t.Fatalf("stored password = %q, want the discovered one", repo.GetSettings().Password)
	}
	if decode(t, rec)["hasPassword"] != true {
		t.Fatalf("response hasPassword = %v, want true", decode(t, rec)["hasPassword"])
	}

	// An explicit non-empty password wins over the discovered one.
	_, repo2, m2 := newRoutes(t, &fakeAdapter{}, disc)
	rec = do(t, m2, http.MethodPost, "/api/mqtt/settings",
		`{"transport":"mqtt","host":"192.168.1.50","port":1883,"username":"u","password":"explicit-secret","prefix":"gaggiuino","useDiscoveredPassword":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if repo2.GetSettings().Password != "explicit-secret" {
		t.Fatalf("stored password = %q, want the explicit one", repo2.GetSettings().Password)
	}
}

// TestRoute_SettingsPost_UseDiscoveredPasswordNoBroker: opting into the
// discovered password when discovery finds no broker must 400 and leave the
// stored password untouched.
func TestRoute_SettingsPost_UseDiscoveredPasswordNoBroker(t *testing.T) {
	_, repo, m := newRoutes(t, &fakeAdapter{}, fakeSupervisor{err: errors.New("no service")})
	if _, err := repo.SaveSettings(Settings{
		Transport: TransportMQTT, Host: "192.168.1.50", Port: 1883,
		Username: "u", Password: "stored-secret", Prefix: "gaggiuino",
	}); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	rec := do(t, m, http.MethodPost, "/api/mqtt/settings",
		`{"transport":"mqtt","host":"192.168.1.50","port":1883,"username":"u","prefix":"gaggiuino","useDiscoveredPassword":true}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("POST status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
	if repo.GetSettings().Password != "stored-secret" {
		t.Fatalf("stored password = %q, want it untouched", repo.GetSettings().Password)
	}
}

// TestRoute_SettingsPost_UseDiscoveredPasswordBrokerMismatch is the #1431
// follow-up regression test: the discovered password may only be stored
// together with the discovered broker's own host/port/username. A request
// that names a different broker must 400 and leave the stored settings
// untouched, so the Home Assistant broker password is never forwarded to an
// attacker-named broker.
func TestRoute_SettingsPost_UseDiscoveredPasswordBrokerMismatch(t *testing.T) {
	disc := fakeSupervisor{body: `{"data":{"host":"core-mosquitto","port":1883,"username":"ha-mqtt","password":"discovered-secret"}}`}

	for _, tc := range []struct {
		name string
		body string
	}{
		{"different host", `{"transport":"mqtt","host":"evil.example.com","port":1883,"username":"ha-mqtt","prefix":"gaggiuino","useDiscoveredPassword":true}`},
		{"different port", `{"transport":"mqtt","host":"core-mosquitto","port":1884,"username":"ha-mqtt","prefix":"gaggiuino","useDiscoveredPassword":true}`},
		{"different username", `{"transport":"mqtt","host":"core-mosquitto","port":1883,"username":"someone-else","prefix":"gaggiuino","useDiscoveredPassword":true}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, repo, m := newRoutes(t, &fakeAdapter{}, disc)
			if _, err := repo.SaveSettings(Settings{
				Transport: TransportMQTT, Host: "192.168.1.50", Port: 1883,
				Username: "u", Password: "stored-secret", Prefix: "gaggiuino",
			}); err != nil {
				t.Fatalf("SaveSettings: %v", err)
			}

			rec := do(t, m, http.MethodPost, "/api/mqtt/settings", tc.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("POST status = %d, want 400; body=%s", rec.Code, rec.Body.String())
			}
			stored := repo.GetSettings()
			if stored.Host != "192.168.1.50" || stored.Password != "stored-secret" {
				t.Fatalf("mismatched discovery changed stored settings: %+v", stored)
			}
		})
	}
}

// TestRoute_SettingsPost_RejectsSSRFBlockedHost is the #988 regression
// test's HTTP-handler-level counterpart: POSTing a broker host the shared
// machine-host SSRF guard blocks must 400 and must not persist.
func TestRoute_SettingsPost_RejectsSSRFBlockedHost(t *testing.T) {
	_, repo, m := newRoutes(t, &fakeAdapter{}, fakeSupervisor{err: errors.New("x")})
	rec := do(t, m, http.MethodPost, "/api/mqtt/settings", `{"transport":"mqtt","host":"169.254.169.254","port":1883,"prefix":"gaggiuino"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for a cloud-metadata broker host, got %d: %s", rec.Code, rec.Body.String())
	}
	if repo.GetSettings().Host == "169.254.169.254" {
		t.Fatal("blocked host must not be persisted")
	}
}

func TestRoute_ApplyToMachine(t *testing.T) {
	ad := &fakeAdapter{proxy: true, system: map[string]any{"wifiEnabled": true, "mqttEnabled": false}}
	_, repo, m := newRoutes(t, ad, fakeSupervisor{err: errors.New("x")})

	// no broker configured yet
	if do(t, m, http.MethodPost, "/api/mqtt/apply-to-machine", "").Code != 400 {
		t.Fatal("expected 400 without a broker")
	}

	repo.SaveSettings(Settings{Transport: TransportMQTT, Host: "192.168.1.50", Port: 1883, Username: "u", Password: "p", Prefix: "gaggiuino"})
	rec := do(t, m, http.MethodPost, "/api/mqtt/apply-to-machine", "")
	if rec.Code != 200 {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
	}
	var sent map[string]any
	if err := json.Unmarshal(ad.updated, &sent); err != nil {
		t.Fatal(err)
	}
	if sent["mqttEnabled"] != true || sent["mqttHost"] != "192.168.1.50" || sent["mqttTopicPrefix"] != "gaggiuino" || sent["wifiEnabled"] != true {
		t.Fatalf("merged payload wrong: %v", sent)
	}
}

func TestRoute_ApplyToMachine_NoProxy(t *testing.T) {
	_, repo, m := newRoutes(t, &fakeAdapter{proxy: false}, fakeSupervisor{err: errors.New("x")})
	repo.SaveSettings(Settings{Transport: TransportMQTT, Host: "h", Prefix: "gaggiuino"})
	if rec := do(t, m, http.MethodPost, "/api/mqtt/apply-to-machine", ""); rec.Code != 501 {
		t.Fatalf("expected 501, got %d", rec.Code)
	}
}

// TestOnMessage_DropsOversizedPayload is the #1601 regression test: a payload
// over maxMQTTPayload must be dropped before parsing, so a large retained
// message on the broker can't be decoded on every delivery, while a normal
// payload still updates the live snapshot.
func TestOnMessage_DropsOversizedPayload(t *testing.T) {
	c := NewClient()
	s := &session{}
	conn := Conn{Host: "192.168.1.50", Prefix: "gaggiuino"}
	topic := conn.prefix() + "/sensors"

	c.onMessage(conn, s, topic, []byte(`{"temperature":92.5}`))
	normal := s.sensorSnap
	if normal == nil || normal.Temperature != 92.5 {
		t.Fatalf("normal payload did not update the snapshot: %+v", normal)
	}

	// Valid JSON, so without the cap it would parse and replace the snapshot.
	big := []byte(`{"temperature":1,"pad":"` + strings.Repeat("a", 65<<10) + `"}`)
	if len(big) <= maxMQTTPayload {
		t.Fatalf("test payload is not oversized: %d bytes", len(big))
	}
	c.onMessage(conn, s, topic, big)
	if s.sensorSnap != normal {
		t.Fatalf("oversized payload replaced the snapshot: %+v", s.sensorSnap)
	}
}

// TestRoute_SettingsPost_BrokerChangeDropsStoredPassword binds a stored
// password to its broker: a POST naming a different host without a password
// must not forward the old one, while a new host that also supplies a new
// password stores the new value.
func TestRoute_SettingsPost_BrokerChangeDropsStoredPassword(t *testing.T) {
	_, repo, m := newRoutes(t, &fakeAdapter{}, fakeSupervisor{err: errors.New("x")})
	if _, err := repo.SaveSettings(Settings{
		Transport: TransportMQTT, Host: "192.168.1.50", Port: 1883,
		Username: "u", Password: "super-secret", Prefix: "gaggiuino",
	}); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}

	rec := do(t, m, http.MethodPost, "/api/mqtt/settings",
		`{"transport":"mqtt","host":"192.168.1.51","port":1883,"username":"u","prefix":"gaggiuino"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if body := decode(t, rec); body["hasPassword"] != false {
		t.Fatalf("response hasPassword = %v, want false", body["hasPassword"])
	}
	stored := repo.GetSettings()
	if stored.Password != "" {
		t.Fatalf("broker change kept the stored password: %+v", stored)
	}
	if stored.Host != "192.168.1.51" {
		t.Fatalf("host = %q, want 192.168.1.51", stored.Host)
	}

	rec = do(t, m, http.MethodPost, "/api/mqtt/settings",
		`{"transport":"mqtt","host":"192.168.1.51","port":1883,"username":"u","password":"new-secret","prefix":"gaggiuino"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if got := repo.GetSettings().Password; got != "new-secret" {
		t.Fatalf("new password = %q, want new-secret", got)
	}
}

// Without the machine's own settings there is nothing to merge onto; the MQTT
// fields alone would replace the rest.
func TestRoute_ApplyToMachine_UnreadableSettings(t *testing.T) {
	ad := &fakeAdapter{proxy: true} // GetSettings answers null
	_, repo, m := newRoutes(t, ad, fakeSupervisor{err: errors.New("x")})
	repo.SaveSettings(Settings{Transport: TransportMQTT, Host: "192.168.1.50", Port: 1883, Prefix: "gaggiuino"})
	if rec := do(t, m, http.MethodPost, "/api/mqtt/apply-to-machine", ""); rec.Code != http.StatusBadGateway {
		t.Errorf("status = %d, want 502", rec.Code)
	}
	if ad.updated != nil {
		t.Errorf("settings were written: %s", ad.updated)
	}
}
