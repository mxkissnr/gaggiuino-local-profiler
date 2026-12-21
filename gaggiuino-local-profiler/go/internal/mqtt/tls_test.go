package mqtt

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/netguard"
)

func TestConnect_TLSSettingSelectsScheme(t *testing.T) {
	for useTLS, want := range map[bool]string{false: "tcp", true: "ssl"} {
		c := NewClient()
		var got string
		c.newPahoClient = func(o *paho.ClientOptions) paho.Client {
			got = o.Servers[0].Scheme
			return &fakePahoClient{}
		}
		c.connect(Conn{Host: "192.168.1.5", TLS: useTLS})
		if got != want {
			t.Errorf("TLS %v: scheme = %q, want %q", useTLS, got, want)
		}
	}
}

func TestOpenGuardedMQTTConnection_VerifiesCertificate(t *testing.T) {
	srv := httptest.NewTLSServer(http.NotFoundHandler())
	defer srv.Close()
	orig := mqttDialer
	mqttDialer = netguard.NewGuardedDialer(func(context.Context, string) (net.IP, error) { return net.IPv4(127, 0, 0, 1), nil })
	defer func() { mqttDialer = orig }()

	uri, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	uri.Scheme = "ssl"
	opts := paho.ClientOptions{ConnectTimeout: 5 * time.Second}
	if conn, err := openGuardedMQTTConnection(uri, opts); err == nil {
		conn.Close()
		t.Fatal("an untrusted certificate was accepted")
	}
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	opts.TLSConfig = &tls.Config{RootCAs: pool}
	conn, err := openGuardedMQTTConnection(uri, opts)
	if err != nil {
		t.Fatalf("trusted certificate: %v", err)
	}
	conn.Close()
}

func TestMergeCredentials_TLSDowngradeDropsPassword(t *testing.T) {
	stored := Settings{Host: "broker", Port: 8883, Password: "pw", TLS: true}
	if got := MergeCredentials(stored, Settings{Host: "broker", Port: 8883}); got.Password != "" {
		t.Error("the stored password survived turning TLS off")
	}
	if got := MergeCredentials(stored, Settings{Host: "broker", Port: 8883, TLS: true}); got.Password != "pw" {
		t.Error("the stored password was lost on an unchanged broker")
	}
}

func TestApplyToMachine_NeedsIngressUnderSupervisor(t *testing.T) {
	t.Setenv("SUPERVISOR_TOKEN", "tok")
	rec := httptest.NewRecorder()
	(&Handlers{}).applyToMachine(rec, httptest.NewRequest(http.MethodPost, "/api/mqtt/apply-to-machine", nil))
	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", rec.Code)
	}
}
