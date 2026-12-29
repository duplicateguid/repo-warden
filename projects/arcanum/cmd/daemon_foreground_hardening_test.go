package cmd

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/daemon"
	"udit.ca/arcanum/internal/hostsetup"
)

// isolateUserDirs points every per-user directory at a temporary one.
func isolateUserDirs(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, name := range []string{"XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(name, filepath.Join(home, name))
	}
}

func setWSL(t *testing.T, wsl bool) {
	t.Helper()
	saved := isWSLFn
	t.Cleanup(func() { isWSLFn = saved })
	isWSLFn = func() bool { return wsl }
}

// Runs the real startup path on an address that cannot be bound (TEST-NET-1),
// so that it returns after printing everything it prints.
func TestRunDaemonForeground_Announcements(t *testing.T) {
	const unbindable = "192.0.2.1"
	isolateUserDirs(t)
	setWSL(t, false)
	// Marks the run as the service: no daemon is stopped, no browser opened.
	t.Setenv("INVOCATION_ID", "test")
	saved := hostCheckFn
	t.Cleanup(func() { hostCheckFn = saved })
	hostCheckFn = func(bool) hostsetup.Result { return hostsetup.Result{HostsEntryPresent: true} }

	off := false
	if err := config.Save(&config.Config{
		ListenAddress: unbindable, ServerPort: 8499, AutoUpdate: &off,
		TLS: config.TLSConfig{Enabled: &off}, ZellijReapIntervalMinutes: -1,
	}); err != nil {
		t.Fatal(err)
	}

	if err := runDaemonForeground(t.Context(), 0); err == nil {
		t.Fatal("expected the listen on a foreign address to fail")
	}

	log, err := os.ReadFile(daemon.LogPath())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"tls.enabled: false", "WARNING", unbindable, "unencrypted"} {
		if !strings.Contains(string(log), want) {
			t.Errorf("startup log does not mention %q:\n%s", want, log)
		}
	}
}

// healthStatus polls until the server answers a request addressed to host.
func healthStatus(t *testing.T, address, host string) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, "http://"+address+"/api/health", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = host
	client := &http.Client{Timeout: time.Second}
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if resp, err := client.Do(req); err == nil {
			_ = resp.Body.Close()
			return resp.StatusCode
		}
	}
	t.Fatal("server did not answer")
	return 0
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	return ln.Addr().(*net.TCPAddr).Port
}

// Runs the real daemon over plain HTTP and asks it for the bare hostname, which
// it may answer only when this machine's hosts file pins the name for the
// browser.
func TestRunDaemonForeground_BareHostOverHTTP(t *testing.T) {
	tests := []struct {
		name       string
		entry, wsl bool
		// unsupported is a platform without a bare URL.
		unsupported bool
		want        int
	}{
		{name: "hosts entry present", entry: true, want: http.StatusOK},
		{name: "no hosts entry", want: http.StatusMisdirectedRequest},
		{name: "WSL", entry: true, wsl: true, want: http.StatusMisdirectedRequest},
		{name: "unsupported platform", unsupported: true, want: http.StatusMisdirectedRequest},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			isolateUserDirs(t)
			setWSL(t, tc.wsl)
			t.Setenv("INVOCATION_ID", "test")
			saved := hostCheckFn
			t.Cleanup(func() { hostCheckFn = saved })
			hostCheckFn = func(bool) hostsetup.Result {
				return hostsetup.Result{HostsEntryPresent: tc.entry, Unsupported: tc.unsupported}
			}

			off := false
			port := freePort(t)
			if err := config.Save(&config.Config{
				ServerPort: port, AutoUpdate: &off,
				TLS: config.TLSConfig{Enabled: &off}, ZellijReapIntervalMinutes: -1,
			}); err != nil {
				t.Fatal(err)
			}

			done := make(chan error, 1)
			go func() { done <- runDaemonForeground(t.Context(), 0) }()
			got := healthStatus(t, fmt.Sprintf("127.0.0.1:%d", port), "arcanum")
			// The daemon is listening, so it has its signal handler in place.
			if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Errorf("runDaemonForeground() = %v", err)
			}
			if got != tc.want {
				t.Errorf("status = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestNewForegroundServer_AllowedOrigins(t *testing.T) {
	isolateUserDirs(t)
	var log strings.Builder
	cfg := &config.Config{AllowedOrigins: []string{"https://dash.example.com"}}
	srv := newForegroundServer(cfg, "token-1234", &log)
	t.Cleanup(srv.Close)

	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	req.Host = "dash.example.com"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
}

func TestBareNameServed(t *testing.T) {
	listed := []string{"http://arcanum"}
	tests := []struct {
		name     string
		tls, wsl bool
		origins  []string
		want     bool
	}{
		{"TLS", true, false, nil, true},
		{"TLS under WSL", true, true, nil, true},
		{"plain HTTP", false, false, nil, true},
		{"plain HTTP under WSL", false, true, nil, false},
		{"plain HTTP under WSL, listed", false, true, listed, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			setWSL(t, tc.wsl)
			if got := bareNameServed(&config.Config{AllowedOrigins: tc.origins}, tc.tls); got != tc.want {
				t.Errorf("bareNameServed() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestTLSDisabledReason(t *testing.T) {
	off := false
	if got := tlsDisabledReason(&config.Config{TLS: config.TLSConfig{Enabled: &off}}); !strings.Contains(got, "tls.enabled: false") {
		t.Errorf("reason = %q", got)
	}
	if got := tlsDisabledReason(&config.Config{}); !strings.Contains(got, "WSL") {
		t.Errorf("reason = %q", got)
	}
}

func TestWarnIfNetworkExposed_Cleartext(t *testing.T) {
	for _, tlsEnabled := range []bool{true, false} {
		var log strings.Builder
		warnIfNetworkExposed(&log, "0.0.0.0", tlsEnabled)
		if got := strings.Contains(log.String(), "unencrypted"); got == tlsEnabled {
			t.Errorf("tls=%v: output %q", tlsEnabled, log.String())
		}
	}
}

func TestRepoPathsSource(t *testing.T) {
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: "/from/config"}}}
	live := func() []string { return []string{"/from/server"} }
	if got := repoPathsSource(cfg, []func() []string{live})(); got[0] != "/from/server" {
		t.Errorf("paths = %v, want the server's", got)
	}
	if got := repoPathsSource(cfg, nil)(); got[0] != "/from/config" {
		t.Errorf("paths = %v, want the config's", got)
	}
}
