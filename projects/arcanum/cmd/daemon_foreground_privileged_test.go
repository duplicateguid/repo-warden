package cmd

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/hostsetup"
)

// freeTCPPort returns a high port that is free at the moment of the call.
func freeTCPPort(t *testing.T) int {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserving a port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if err := ln.Close(); err != nil {
		t.Fatalf("releasing reserved port: %v", err)
	}
	return port
}

func TestSetupForegroundHostname(t *testing.T) {
	tests := []struct {
		name      string
		result    hostsetup.Result
		wantReady bool
		wantLog   []string
	}{
		{
			name:      "ready prints nothing",
			result:    hostsetup.Result{HostsEntryPresent: true, CanBindPrivileged: true, PrivilegedPort: 443},
			wantReady: true,
		},
		{
			name: "not ready prints the manual steps",
			result: hostsetup.Result{
				PrivilegedPort: 443,
				ManualSteps:    []string{"sudo do-this", "sudo do-that"},
			},
			wantLog: []string{"incomplete", "sudo do-this", "sudo do-that"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			saved := hostCheckFn
			t.Cleanup(func() { hostCheckFn = saved })
			hostCheckFn = func(bool) hostsetup.Result { return tc.result }

			var logWriter strings.Builder
			got := setupForegroundHostname(true, &logWriter)

			if got.Ready() != tc.wantReady {
				t.Errorf("Ready() = %v, want %v", got.Ready(), tc.wantReady)
			}
			if tc.wantReady && logWriter.Len() != 0 {
				t.Errorf("log = %q, want empty", logWriter.String())
			}
			for _, want := range tc.wantLog {
				if !strings.Contains(logWriter.String(), want) {
					t.Errorf("log = %q, want it to contain %q", logWriter.String(), want)
				}
			}
		})
	}
}

func TestBindPrivilegedListener(t *testing.T) {
	tests := []struct {
		name        string
		ready       bool
		preBindPort bool
		samePort    bool
		listenAddr  string
		tlsEnabled  bool
		wantBound   bool
		wantURL     string
		wantLog     string
	}{
		{name: "hosts entry missing keeps the configured port", tlsEnabled: true, wantURL: "https://127.0.0.1:8420"},
		{name: "bind succeeds advertises the bare url", ready: true, tlsEnabled: true, wantBound: true, wantURL: "https://arcanum"},
		{name: "bind succeeds without tls", ready: true, wantBound: true, wantURL: "http://arcanum"},
		{
			name: "occupied port falls back to the configured port", ready: true, preBindPort: true,
			tlsEnabled: true, wantURL: "https://127.0.0.1:8420", wantLog: "could not bind",
		},
		{
			// The main server already binds this port, so pre-binding it here
			// would make it fail with "address already in use".
			name: "configured port is already the privileged port", ready: true, samePort: true,
			tlsEnabled: true, wantURL: "https://arcanum",
		},
		{
			// arcanum resolves to 127.0.0.1, so a daemon listening only on a
			// LAN address is not reachable there however well the bind goes.
			name: "listen address does not cover loopback", ready: true, listenAddr: "192.168.1.10",
			tlsEnabled: true, wantURL: "https://192.168.1.10:8420", wantLog: "unavailable",
		},
		{
			name:  "listen address does not cover loopback on the privileged port",
			ready: true, listenAddr: "192.168.1.10", samePort: true, tlsEnabled: true,
			wantLog: "unavailable",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			port := freeTCPPort(t)
			if tc.preBindPort {
				blocker, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
				if err != nil {
					t.Fatalf("pre-binding port: %v", err)
				}
				t.Cleanup(func() { _ = blocker.Close() })
			}

			host := hostsetup.Result{
				HostsEntryPresent: tc.ready,
				CanBindPrivileged: tc.ready,
				PrivilegedPort:    port,
			}
			var logWriter strings.Builder

			configuredPort := 8420
			if tc.samePort {
				configuredPort = port
			}
			listenAddr := "127.0.0.1"
			if tc.listenAddr != "" {
				listenAddr = tc.listenAddr
			}

			ln, got := bindPrivilegedListener(listenAddr, configuredPort, host, &logWriter)
			if ln != nil {
				t.Cleanup(func() { _ = ln.Close() })
			}

			if (ln != nil) != tc.wantBound {
				t.Fatalf("listener bound = %v, want %v", ln != nil, tc.wantBound)
			}
			url := foregroundDashboardURL(foregroundScheme(tc.tlsEnabled), listenAddr, configuredPort, got)
			if tc.wantURL != "" && url != tc.wantURL {
				t.Errorf("dashboard URL = %q, want %q", url, tc.wantURL)
			}
			if tc.wantLog != "" && !strings.Contains(logWriter.String(), tc.wantLog) {
				t.Errorf("log = %q, want it to contain %q", logWriter.String(), tc.wantLog)
			}
			if tc.wantLog == "" && logWriter.Len() != 0 {
				t.Errorf("log = %q, want empty", logWriter.String())
			}
		})
	}
}

// TestBindPrivilegedListenerUsesSeam proves the bind is attempted through the
// injectable seam, so no test ever touches a real privileged port.
func TestBindPrivilegedListenerUsesSeam(t *testing.T) {
	saved := listenFn
	t.Cleanup(func() { listenFn = saved })

	var gotAddr string
	listenFn = func(network, address string) (net.Listener, error) {
		gotAddr = address
		return nil, fmt.Errorf("permission denied")
	}

	var logWriter strings.Builder
	host := hostsetup.Result{HostsEntryPresent: true, CanBindPrivileged: true, PrivilegedPort: 443}
	ln, got := bindPrivilegedListener("127.0.0.1", 8420, host, &logWriter)

	if ln != nil {
		t.Fatalf("listener = %v, want nil on bind failure", ln)
	}
	if gotAddr != "127.0.0.1:443" {
		t.Errorf("listen address = %q, want %q", gotAddr, "127.0.0.1:443")
	}
	if got.Ready() {
		t.Error("Ready() = true, want false after a failed bind")
	}
	if !strings.Contains(logWriter.String(), "could not bind :443") {
		t.Errorf("log = %q, want it to warn about the failed bind", logWriter.String())
	}
}

func TestServePrivilegedListener(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		bind       bool
		tlsEnabled bool
		wantServed bool
	}{
		{name: "nil listener serves nothing"},
		{name: "bound listener is served", bind: true, wantServed: true},
		{name: "tls listener rejects plain http", bind: true, tlsEnabled: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			port := freeTCPPort(t)

			var ln net.Listener
			if tc.bind {
				var err error
				ln, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
				if err != nil {
					t.Fatalf("binding test listener: %v", err)
				}
			}

			httpServer := &http.Server{
				Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(http.StatusTeapot)
				}),
				ReadHeaderTimeout: time.Second,
			}
			t.Cleanup(func() { _ = httpServer.Close() })

			go servePrivilegedListener(httpServer, ln, foregroundTLSConfig{
				enabled:  tc.tlsEnabled,
				certFile: filepath.Join(t.TempDir(), "missing.crt"),
				keyFile:  filepath.Join(t.TempDir(), "missing.key"),
			}, io.Discard)

			assertPrivilegedListener(t, port, tc.wantServed)
		})
	}
}
func assertPrivilegedListener(t *testing.T, port int, wantServed bool) {
	t.Helper()

	url := fmt.Sprintf("http://127.0.0.1:%d/", port)
	client := &http.Client{Timeout: 2 * time.Second}

	if !wantServed {
		assertNotServed(t, client, url)
		return
	}

	resp, err := client.Get(url)
	if err != nil {
		t.Fatalf("GET %s failed: %v", url, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusTeapot {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusTeapot)
	}
}

// assertNotServed waits briefly for the port to stop answering plain HTTP,
// since a listener handed to a failing ServeTLS closes asynchronously.
func assertNotServed(t *testing.T, client *http.Client, url string) {
	t.Helper()

	deadline := time.Now().Add(2 * time.Second)
	for {
		resp, err := client.Get(url)
		if err != nil {
			return
		}
		_ = resp.Body.Close()
		if time.Now().After(deadline) {
			t.Fatalf("GET %s succeeded, want no plain HTTP service on that port", url)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
