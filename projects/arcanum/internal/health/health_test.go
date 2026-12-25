package health

import (
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
)

func boolPtr(v bool) *bool { return &v }

// TestOK covers the discrimination this package exists for: only arcanum's own
// health payload counts as "arcanum is answering here".
func TestOK(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		badHost bool
		want    bool
	}{
		{name: "arcanum answers", status: http.StatusOK, body: `{"status":"ok"}`, want: true},
		{name: "another service returns 200", status: http.StatusOK, body: `<html>nginx</html>`},
		{name: "another service returns other json", status: http.StatusOK, body: `{"status":"nope"}`},
		{name: "error status", status: http.StatusServiceUnavailable, body: `{"status":"ok"}`},
		{name: "nothing listening", badHost: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			url := "http://127.0.0.1:1" + Path
			if !tc.badHost {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(tc.status)
					_, _ = w.Write([]byte(tc.body))
				}))
				t.Cleanup(srv.Close)
				url = srv.URL + Path
			}

			if got := OK(&http.Client{Timeout: RequestTimeout}, url); got != tc.want {
				t.Errorf("OK() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestProbe(t *testing.T) {
	tests := []struct {
		name         string
		healthyAfter int
		want         bool
		wantAttempts int
	}{
		{name: "healthy immediately", want: true, wantAttempts: 1},
		{name: "healthy after a slow start", healthyAfter: 3, want: true, wantAttempts: 4},
		// The budget allows 6s / 250ms retries before giving up.
		{name: "never healthy", healthyAfter: 1000, wantAttempts: 26},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var attempts int
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				attempts++
				if attempts <= tc.healthyAfter {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				_, _ = w.Write([]byte(`{"status":"ok"}`))
			}))
			t.Cleanup(srv.Close)

			// Drive the retry loop off a virtual clock so the test never sleeps.
			savedNow, savedSleep := nowFn, sleepFn
			t.Cleanup(func() { nowFn, sleepFn = savedNow, savedSleep })
			now := time.Now()
			nowFn = func() time.Time { return now }
			sleepFn = func(d time.Duration) { now = now.Add(d) }

			if got := Probe(&config.Config{}, srv.URL); got != tc.want {
				t.Errorf("Probe() = %v, want %v", got, tc.want)
			}
			if attempts != tc.wantAttempts {
				t.Errorf("attempts = %d, want %d", attempts, tc.wantAttempts)
			}
		})
	}
}

func TestHostAndLocalBaseURL(t *testing.T) {
	tests := []struct {
		name        string
		listenAddr  string
		tlsEnabled  *bool
		wantHost    string
		wantBaseURL string
	}{
		{
			name: "unset address is loopback", tlsEnabled: boolPtr(false),
			wantHost: "localhost", wantBaseURL: "http://localhost:8420",
		},
		{
			name: "ipv4 wildcard is loopback", listenAddr: "0.0.0.0", tlsEnabled: boolPtr(true),
			wantHost: "localhost", wantBaseURL: "https://localhost:8420",
		},
		{
			name: "ipv6 wildcard is loopback", listenAddr: "::", tlsEnabled: boolPtr(false),
			wantHost: "localhost", wantBaseURL: "http://localhost:8420",
		},
		{
			name: "bracketed ipv6 wildcard is loopback", listenAddr: "[::]", tlsEnabled: boolPtr(false),
			wantHost: "localhost", wantBaseURL: "http://localhost:8420",
		},
		{
			name: "specific address is used verbatim", listenAddr: " 192.168.1.10 ", tlsEnabled: boolPtr(false),
			wantHost: "192.168.1.10", wantBaseURL: "http://192.168.1.10:8420",
		},
		{
			name: "bare ipv6 literal gains brackets", listenAddr: "fd00::1", tlsEnabled: boolPtr(false),
			wantHost: "[fd00::1]", wantBaseURL: "http://[fd00::1]:8420",
		},
		{
			name: "already bracketed ipv6 literal is left alone", listenAddr: "[fd00::1]", tlsEnabled: boolPtr(false),
			wantHost: "[fd00::1]", wantBaseURL: "http://[fd00::1]:8420",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.Config{
				ServerPort:    8420,
				ListenAddress: tc.listenAddr,
				TLS:           config.TLSConfig{Enabled: tc.tlsEnabled},
			}

			if got := Host(cfg); got != tc.wantHost {
				t.Errorf("Host() = %q, want %q", got, tc.wantHost)
			}
			if got := LocalBaseURL(cfg); got != tc.wantBaseURL {
				t.Errorf("LocalBaseURL() = %q, want %q", got, tc.wantBaseURL)
			}
		})
	}
}

func TestScheme(t *testing.T) {
	tests := []struct {
		name       string
		tlsEnabled *bool
		want       string
	}{
		{name: "tls enabled", tlsEnabled: boolPtr(true), want: "https"},
		{name: "tls disabled", tlsEnabled: boolPtr(false), want: "http"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.Config{TLS: config.TLSConfig{Enabled: tc.tlsEnabled}}
			if got := Scheme(cfg); got != tc.want {
				t.Errorf("Scheme() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestServesLoopback(t *testing.T) {
	tests := []struct {
		name string
		addr string
		want bool
	}{
		{name: "unset", want: true},
		{name: "whitespace only", addr: "   ", want: true},
		{name: "ipv4 loopback", addr: "127.0.0.1", want: true},
		{name: "localhost", addr: "localhost", want: true},
		{name: "ipv6 loopback", addr: "::1", want: true},
		{name: "bracketed ipv6 loopback", addr: "[::1]", want: true},
		{name: "ipv4 wildcard", addr: "0.0.0.0", want: true},
		{name: "ipv6 wildcard", addr: "::", want: true},
		{name: "bracketed ipv6 wildcard", addr: "[::]", want: true},
		{name: "specific lan address", addr: "192.168.1.10"},
		{name: "specific ipv6 address", addr: "fd00::1"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ServesLoopback(tc.addr); got != tc.want {
				t.Errorf("ServesLoopback(%q) = %v, want %v", tc.addr, got, tc.want)
			}
		})
	}
}

// TestClientTrustsTheLocalArcanumCA is the point of the custom client: the
// arcanum CA is not necessarily in the system trust store, and a daemon whose
// certificate cannot be verified would otherwise look dead.
func TestClientTrustsTheLocalArcanumCA(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	t.Cleanup(srv.Close)

	caPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "CERTIFICATE",
		Bytes: srv.Certificate().Raw,
	})

	tests := []struct {
		name    string
		trusted bool
		want    bool
	}{
		{name: "certificate authority available", trusted: true, want: true},
		{name: "certificate authority missing", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			saved := readFileFn
			t.Cleanup(func() { readFileFn = saved })
			readFileFn = func(path string) ([]byte, error) {
				if tc.trusted && strings.HasSuffix(path, "ca.pem") {
					return caPEM, nil
				}
				return nil, os.ErrNotExist
			}

			if got := OK(Client(&config.Config{}), srv.URL+Path); got != tc.want {
				t.Errorf("OK() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestClientTrustsTheConfiguredCertificate covers a self-signed certificate
// supplied through config, which is its own root.
func TestClientTrustsTheConfiguredCertificate(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	t.Cleanup(srv.Close)

	certPath := filepath.Join(t.TempDir(), "server.pem")
	certPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "CERTIFICATE",
		Bytes: srv.Certificate().Raw,
	})
	if err := os.WriteFile(certPath, certPEM, 0o600); err != nil {
		t.Fatalf("writing certificate: %v", err)
	}

	cfg := &config.Config{TLS: config.TLSConfig{CertFile: certPath}}
	if !OK(Client(cfg), srv.URL+Path) {
		t.Error("OK() = false for a daemon serving the configured certificate, want true")
	}
}
