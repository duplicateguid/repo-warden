package config

import (
	"os"
	"path/filepath"
	"testing"
)

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func boolPtr(b bool) *bool { return &b }

func sliceEqual(a, b []string) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// Security config tests (Tier 3)
// ---------------------------------------------------------------------------

func TestLoadFrom_ListenAddressDefault(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	data := "repos:\n  - /a\n"
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if cfg.ListenAddress != "127.0.0.1" {
		t.Errorf("ListenAddress = %q, want 127.0.0.1", cfg.ListenAddress)
	}
}

func TestLoadFrom_ListenAddressCustom(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	data := "listen_address: 0.0.0.0\n"
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if cfg.ListenAddress != "0.0.0.0" {
		t.Errorf("ListenAddress = %q, want 0.0.0.0", cfg.ListenAddress)
	}
}

func TestLoadFrom_TLSDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	data := "repos:\n  - /a\n"
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if !cfg.TLS.IsEnabled() {
		t.Error("TLS.IsEnabled() should default to true")
	}
	if cfg.TLS.Enabled != nil {
		t.Error("TLS.Enabled should be nil when not set in config")
	}
}

func TestTLSConfig_ResolveEnabled(t *testing.T) {
	enabled := true
	disabled := false

	tests := []struct {
		name    string
		enabled *bool
		isWSL   bool
		want    bool
	}{
		{name: "unset non-WSL defaults to HTTPS", enabled: nil, isWSL: false, want: true},
		{name: "unset on WSL defaults to HTTP", enabled: nil, isWSL: true, want: false},
		{name: "explicit true on WSL stays HTTPS", enabled: &enabled, isWSL: true, want: true},
		{name: "explicit false non-WSL stays HTTP", enabled: &disabled, isWSL: false, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := TLSConfig{Enabled: tc.enabled}
			if got := cfg.ResolveEnabled(tc.isWSL); got != tc.want {
				t.Errorf("ResolveEnabled(%v) = %v, want %v", tc.isWSL, got, tc.want)
			}
		})
	}
}

func TestLoadFrom_TLSCustom(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	data := `tls:
  enabled: true
  cert_file: /path/to/cert.pem
  key_file: /path/to/key.pem
`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if !cfg.TLS.IsEnabled() {
		t.Error("TLS.IsEnabled() should be true")
	}
	if cfg.TLS.CertFile != "/path/to/cert.pem" {
		t.Errorf("TLS.CertFile = %q", cfg.TLS.CertFile)
	}
	if cfg.TLS.KeyFile != "/path/to/key.pem" {
		t.Errorf("TLS.KeyFile = %q", cfg.TLS.KeyFile)
	}
}

func TestLoadFrom_AllowedOrigins(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	data := `allowed_origins:
  - https://example.com
  - https://dev.example.com
`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	want := []string{"https://example.com", "https://dev.example.com"}
	if !sliceEqual(cfg.AllowedOrigins, want) {
		t.Errorf("AllowedOrigins = %v, want %v", cfg.AllowedOrigins, want)
	}
}

func TestSaveTo_SecurityConfigRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "security.yaml")

	original := &Config{
		ServerPort:    8420,
		ListenAddress: "0.0.0.0",
		TLS: TLSConfig{
			Enabled:  boolPtr(true),
			CertFile: "/cert.pem",
			KeyFile:  "/key.pem",
		},
		AllowedOrigins: []string{"https://example.com"},
	}

	if err := SaveTo(original, path); err != nil {
		t.Fatalf("SaveTo: %v", err)
	}

	loaded, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if loaded.ListenAddress != "0.0.0.0" {
		t.Errorf("ListenAddress = %q, want 0.0.0.0", loaded.ListenAddress)
	}
	if !loaded.TLS.IsEnabled() {
		t.Error("TLS.IsEnabled() should be true")
	}
	if loaded.TLS.CertFile != "/cert.pem" {
		t.Errorf("TLS.CertFile = %q", loaded.TLS.CertFile)
	}
	if !sliceEqual(loaded.AllowedOrigins, []string{"https://example.com"}) {
		t.Errorf("AllowedOrigins = %v", loaded.AllowedOrigins)
	}
}
