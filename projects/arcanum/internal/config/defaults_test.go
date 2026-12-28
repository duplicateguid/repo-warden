package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFrom_ZellijReapDefaultsAndDisable(t *testing.T) {
	dir := t.TempDir()

	tests := []struct {
		name         string
		yaml         string
		wantInterval int
		wantMinAge   int
	}{
		{
			name:         "missing keys default on",
			yaml:         "repos:\n  - /a\n",
			wantInterval: DefaultZellijReapIntervalMinutes,
			wantMinAge:   DefaultZellijReapMinAgeMinutes,
		},
		{
			name:         "explicit overrides honored",
			yaml:         "zellij_reap_interval_minutes: 10\nzellij_reap_min_age_minutes: 1\n",
			wantInterval: 10,
			wantMinAge:   1,
		},
		{
			name:         "zero interval disables",
			yaml:         "zellij_reap_interval_minutes: 0\n",
			wantInterval: 0,
			wantMinAge:   DefaultZellijReapMinAgeMinutes,
		},
		{
			name:         "empty interval keeps the default",
			yaml:         "zellij_reap_interval_minutes:\n",
			wantInterval: DefaultZellijReapIntervalMinutes,
			wantMinAge:   DefaultZellijReapMinAgeMinutes,
		},
		{
			name:         "negative interval disables",
			yaml:         "zellij_reap_interval_minutes: -1\n",
			wantInterval: -1,
			wantMinAge:   DefaultZellijReapMinAgeMinutes,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, tc.name+".yaml")
			if err := os.WriteFile(path, []byte(tc.yaml), 0o644); err != nil {
				t.Fatal(err)
			}
			cfg, err := LoadFrom(path)
			if err != nil {
				t.Fatalf("LoadFrom returned error: %v", err)
			}
			if cfg.ZellijReapIntervalMinutes != tc.wantInterval {
				t.Errorf("interval = %d, want %d", cfg.ZellijReapIntervalMinutes, tc.wantInterval)
			}
			if cfg.ZellijReapMinAgeMinutes != tc.wantMinAge {
				t.Errorf("min age = %d, want %d", cfg.ZellijReapMinAgeMinutes, tc.wantMinAge)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// ClusterPollInterval tests
// ---------------------------------------------------------------------------

func TestLoadFrom_ClusterConfigDefaults(t *testing.T) {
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
	if cfg.ClusterPollInterval != DefaultClusterPollInterval {
		t.Errorf("ClusterPollInterval = %d, want %d", cfg.ClusterPollInterval, DefaultClusterPollInterval)
	}
}

func TestLoadFrom_ClusterConfigCustom(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	data := "cluster_poll_interval: 60\n"
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if cfg.ClusterPollInterval != 60 {
		t.Errorf("ClusterPollInterval = %d, want 60", cfg.ClusterPollInterval)
	}
}

func TestLoadFrom_ClusterPollDisabled(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	data := "cluster_poll_interval: 0\n"
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	// 0 means disabled — should remain 0 (not replaced with default)
	if cfg.ClusterPollInterval != 0 {
		t.Errorf("ClusterPollInterval = %d, want 0 (disabled)", cfg.ClusterPollInterval)
	}
}

func TestSaveTo_ClusterConfigRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cluster.yaml")

	original := &Config{
		ServerPort:          8420,
		ClusterPollInterval: 45,
	}

	if err := SaveTo(original, path); err != nil {
		t.Fatalf("SaveTo: %v", err)
	}

	loaded, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if loaded.ClusterPollInterval != 45 {
		t.Errorf("ClusterPollInterval = %d, want 45", loaded.ClusterPollInterval)
	}
}

// ---------------------------------------------------------------------------
// Theme config tests
// ---------------------------------------------------------------------------

func TestLoadFrom_ThemeDefault(t *testing.T) {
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
	if cfg.Theme != DefaultTheme {
		t.Errorf("Theme = %q, want %q", cfg.Theme, DefaultTheme)
	}
}

func TestLoadFrom_ThemeCustom(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	data := "theme: synthwave\n"
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if cfg.Theme != "synthwave" {
		t.Errorf("Theme = %q, want synthwave", cfg.Theme)
	}
}

func TestSaveTo_ThemeRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "theme.yaml")

	original := &Config{
		ServerPort: 8420,
		Theme:      "neon-arcana",
	}

	if err := SaveTo(original, path); err != nil {
		t.Fatalf("SaveTo: %v", err)
	}

	loaded, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if loaded.Theme != "neon-arcana" {
		t.Errorf("Theme = %q, want neon-arcana", loaded.Theme)
	}
}

func TestValidThemes(t *testing.T) {
	expected := []string{"tokyo-night", "neon-arcana", "ember-obsidian", "synthwave", "rose-pine", "arcanum", "obligatory-light"}
	if !sliceEqual(ValidThemes, expected) {
		t.Errorf("ValidThemes = %v, want %v", ValidThemes, expected)
	}
}

// ---------------------------------------------------------------------------
// PRLayout tests
// ---------------------------------------------------------------------------

func TestLoadFrom_PRLayoutDefault(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	if err := os.WriteFile(path, []byte("repos:\n  - /a\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom returned error: %v", err)
	}
	if cfg.PRLayout != DefaultPRLayout {
		t.Errorf("pr_layout = %q, want default %q", cfg.PRLayout, DefaultPRLayout)
	}
}

func TestLoadFrom_PRLayoutNormalization(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		want string
	}{
		{"valid current", "pr_layout: current\n", "current"},
		{"valid a", "pr_layout: a\n", "a"},
		{"valid b", "pr_layout: b\n", "b"},
		{"valid c", "pr_layout: c\n", "c"},
		{"unknown falls back", "pr_layout: bogus\n", DefaultPRLayout},
		{"empty falls back", "pr_layout: \"\"\n", DefaultPRLayout},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.yaml")
			if err := os.WriteFile(path, []byte(tt.yaml), 0o644); err != nil {
				t.Fatal(err)
			}

			cfg, err := LoadFrom(path)
			if err != nil {
				t.Fatalf("LoadFrom returned error: %v", err)
			}
			if cfg.PRLayout != tt.want {
				t.Errorf("pr_layout = %q, want %q", cfg.PRLayout, tt.want)
			}
		})
	}
}

func TestNormalizePRLayout(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"current", "current", "current"},
		{"a", "a", "a"},
		{"b", "b", "b"},
		{"c", "c", "c"},
		{"unknown", "xyz", DefaultPRLayout},
		{"empty", "", DefaultPRLayout},
		{"case sensitive", "C", DefaultPRLayout},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NormalizePRLayout(tt.input); got != tt.want {
				t.Errorf("NormalizePRLayout(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
