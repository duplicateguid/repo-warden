package config

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestIsAutoSyncExcluded(t *testing.T) {
	tests := []struct {
		name     string
		excluded []string
		id       string
		want     bool
	}{
		{"nil list", nil, "a", false},
		{"empty list", []string{}, "a", false},
		{"present", []string{"a", "b"}, "b", true},
		{"absent", []string{"a", "b"}, "c", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &Config{AutoSyncExcludedRepos: tt.excluded}
			if got := c.IsAutoSyncExcluded(tt.id); got != tt.want {
				t.Errorf("IsAutoSyncExcluded(%q) = %v, want %v", tt.id, got, tt.want)
			}
		})
	}
}

func TestAutoSyncExcludedRepos_YAMLRoundTrip(t *testing.T) {
	tests := []struct {
		name string
		in   []string
	}{
		{"populated", []string{"repo-a", "repo-b"}},
		{"unset", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := SaveTo(&Config{AutoSyncExcludedRepos: tt.in}, path); err != nil {
				t.Fatalf("SaveTo: %v", err)
			}
			loaded, err := LoadFrom(path)
			if err != nil {
				t.Fatalf("LoadFrom: %v", err)
			}
			if !sliceEqual(loaded.AutoSyncExcludedRepos, tt.in) {
				t.Errorf("auto_sync_excluded_repos = %v, want %v", loaded.AutoSyncExcludedRepos, tt.in)
			}
		})
	}
}

func TestAutoSyncExcludedRepos_JSONRoundTrip(t *testing.T) {
	data, err := json.Marshal(&Config{AutoSyncExcludedRepos: []string{"x"}})
	if err != nil {
		t.Fatal(err)
	}
	var got Config
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if !sliceEqual(got.AutoSyncExcludedRepos, []string{"x"}) {
		t.Errorf("json round-trip = %v", got.AutoSyncExcludedRepos)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if _, ok := raw["auto_sync_excluded_repos"]; !ok {
		t.Error("json key auto_sync_excluded_repos missing")
	}
}
