package config

import (
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestTLSEnabled_LoadAndRoundTrip(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		want    *bool
		wantWSL bool
		wantNix bool
	}{
		{name: "no tls block", yaml: "repos:\n  - /a\n", wantNix: true},
		{name: "tls block without the key", yaml: "tls:\n  cert_file: \"\"\n", wantNix: true},
		{name: "explicit true", yaml: "tls:\n  enabled: true\n", want: boolPtr(true), wantWSL: true, wantNix: true},
		{name: "explicit false alone", yaml: "tls:\n  enabled: false\n", want: boolPtr(false)},
		{
			name: "explicit false with cert and key",
			yaml: "tls:\n  enabled: false\n  cert_file: /c.pem\n  key_file: /k.pem\n",
			want: boolPtr(false),
		},
		{name: "explicit false beside an unknown key", yaml: "legacy_section: {}\ntls:\n  enabled: false\n", want: boolPtr(false)},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte(tc.yaml), 0o644); err != nil {
				t.Fatal(err)
			}

			cfg := loadTLSConfig(t, path)
			assertTLS(t, cfg.TLS, tc.want, tc.wantNix, tc.wantWSL)

			if err := SaveTo(cfg, path); err != nil {
				t.Fatalf("SaveTo: %v", err)
			}
			assertSavedTLSEnabled(t, path, tc.want)
			assertTLS(t, loadTLSConfig(t, path).TLS, tc.want, tc.wantNix, tc.wantWSL)
		})
	}
}

func loadTLSConfig(t *testing.T, path string) *Config {
	t.Helper()
	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	return cfg
}

func assertTLS(t *testing.T, got TLSConfig, want *bool, wantNix, wantWSL bool) {
	t.Helper()
	assertOptionalBool(t, got.Enabled, want)
	if v := got.ResolveEnabled(false); v != wantNix {
		t.Errorf("ResolveEnabled(false) = %v, want %v", v, wantNix)
	}
	if v := got.ResolveEnabled(true); v != wantWSL {
		t.Errorf("ResolveEnabled(true) = %v, want %v", v, wantWSL)
	}
}

// assertSavedTLSEnabled checks that saving neither adds nor drops tls.enabled.
func assertSavedTLSEnabled(t *testing.T, path string, want *bool) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved struct {
		TLS struct {
			Enabled *bool `yaml:"enabled"`
		} `yaml:"tls"`
	}
	if err := yaml.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	assertOptionalBool(t, saved.TLS.Enabled, want)
}

func assertOptionalBool(t *testing.T, got, want *bool) {
	t.Helper()
	if (got == nil) != (want == nil) {
		t.Fatalf("enabled present = %v, want %v", got != nil, want != nil)
	}
	if got != nil && *got != *want {
		t.Errorf("enabled = %v, want %v", *got, *want)
	}
}
