package config

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"
)

func TestConfigIsAutoUpdateEnabled(t *testing.T) {
	falseValue := false
	trueValue := true
	tests := []struct {
		name string
		cfg  Config
		want bool
	}{
		{name: "default true", cfg: Config{}, want: true},
		{name: "explicit false", cfg: Config{AutoUpdate: &falseValue}, want: false},
		{name: "explicit true", cfg: Config{AutoUpdate: &trueValue}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.cfg.IsAutoUpdateEnabled(); got != tt.want {
				t.Fatalf("IsAutoUpdateEnabled() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRepoEntryUnmarshalJSON(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		want    RepoEntry
		wantErr bool
	}{
		{name: "legacy string", data: `"/repo"`, want: RepoEntry{Path: "/repo"}},
		{name: "object", data: `{"path":"/repo","ecosystems":["go"],"ecosystemPaths":{"go":["cmd"]}}`, want: RepoEntry{Path: "/repo", Ecosystems: []string{"go"}, EcosystemPaths: map[string][]string{"go": {"cmd"}}}},
		{name: "invalid", data: `[`, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got RepoEntry
			err := json.Unmarshal([]byte(tt.data), &got)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("UnmarshalJSON() error = nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("UnmarshalJSON() error = %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("UnmarshalJSON() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestConfigDirsUseXDGConfigHome(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", base)

	wantConfig := filepath.Join(base, "arcanum")
	if got := ConfigDir(); got != wantConfig {
		t.Fatalf("ConfigDir() = %q, want %q", got, wantConfig)
	}
	if got := RunesDir(); got != filepath.Join(wantConfig, "runes") {
		t.Fatalf("RunesDir() = %q", got)
	}
	if got := AspectsDir(); got != filepath.Join(wantConfig, "aspects") {
		t.Fatalf("AspectsDir() = %q", got)
	}
}

func TestLoadAndSaveUseDefaultConfigPath(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", base)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() missing config error = %v", err)
	}
	cfg.ServerPort = 9999
	if err := Save(cfg); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	loaded, err := Load()
	if err != nil {
		t.Fatalf("Load() saved config error = %v", err)
	}
	if loaded.ServerPort != 9999 {
		t.Fatalf("Load() ServerPort = %d, want 9999", loaded.ServerPort)
	}
}
