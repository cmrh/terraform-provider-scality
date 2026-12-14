package client

import (
	"crypto/tls"
	"crypto/x509"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

var pqGroups = []tls.CurveID{
	tls.X25519MLKEM768,
	tls.SecP256r1MLKEM768,
	tls.SecP384r1MLKEM1024,
}

func clientHTTPClients(insecure bool) map[string]*http.Client {
	return map[string]*http.Client{
		"iam":     NewIAMClient("https://example.test", "ak", "sk", insecure).HTTPClient,
		"s3":      NewS3Client("https://example.test", insecure).HTTPClient,
		"sts":     NewSTSClient("https://example.test", insecure).HTTPClient,
		"console": NewConsoleClient("https://example.test", "u", "p", insecure).HTTPClient,
	}
}

// effectiveTLSConfig returns a copy of the TLS config the client would use.
func effectiveTLSConfig(t *testing.T, c *http.Client) *tls.Config {
	t.Helper()
	rt := c.Transport
	if rt == nil {
		rt = http.DefaultTransport
	}
	tr, ok := rt.(*http.Transport)
	if !ok {
		t.Fatalf("transport is %T, want *http.Transport", rt)
	}
	if tr.TLSClientConfig == nil {
		return &tls.Config{}
	}
	return tr.TLSClientConfig.Clone()
}

func TestClients_PostQuantumKeyExchange(t *testing.T) {
	for _, insecure := range []bool{false, true} {
		for name, hc := range clientHTTPClients(insecure) {
			cfg := effectiveTLSConfig(t, hc)
			if len(cfg.CurvePreferences) != 0 {
				t.Errorf("%s (insecure=%v): CurvePreferences = %v, want unset (Go defaults include ML-KEM)", name, insecure, cfg.CurvePreferences)
				continue
			}
			for _, group := range pqGroups {
				if got := handshakeGroup(t, cfg, group); got != group {
					t.Errorf("%s (insecure=%v): negotiated %v, want %v", name, insecure, got, group)
				}
			}
		}
	}
}

// handshakeGroup connects to a TLS server that only accepts group and returns the negotiated group.
func handshakeGroup(t *testing.T, cfg *tls.Config, group tls.CurveID) tls.CurveID {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	srv.TLS = &tls.Config{MinVersion: tls.VersionTLS13, CurvePreferences: []tls.CurveID{group}}
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	srv.StartTLS()
	defer srv.Close()

	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	cfg = cfg.Clone()
	cfg.RootCAs = pool

	resp, err := (&http.Client{Transport: &http.Transport{TLSClientConfig: cfg}}).Get(srv.URL)
	if err != nil {
		t.Errorf("handshake with %v: %v", group, err)
		return 0
	}
	_ = resp.Body.Close()
	return resp.TLS.CurveID
}

func TestBuild_PostQuantumGodebugNotDisabled(t *testing.T) {
	for _, path := range []string{"../../go.mod", "../../main.go"} {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		for _, setting := range []string{"tlsmlkem=0", "tlssecpmlkem=0"} {
			if strings.Contains(string(b), setting) {
				t.Errorf("%s sets %s, disabling post-quantum TLS key exchange", path, setting)
			}
		}
	}
}
