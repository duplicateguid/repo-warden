package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDailyScanDefaultsOnAndCanBeTurnedOff(t *testing.T) {
	tests := map[string]struct {
		file string // empty for no config file
		want bool
	}{
		"no file":     {"", true},
		"key missing": {"refresh_interval: 5\n", true},
		"turned off":  {"daily_scan: false\n", false},
		"turned on":   {"daily_scan: true\n", true},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if tc.file != "" {
				if err := os.WriteFile(path, []byte(tc.file), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			cfg, err := LoadFrom(path)
			if err != nil {
				t.Fatal(err)
			}
			if cfg.DailyScan != tc.want {
				t.Fatalf("daily_scan = %v, want %v", cfg.DailyScan, tc.want)
			}

			// What is saved says the same.
			if err := SaveTo(cfg, path); err != nil {
				t.Fatal(err)
			}
			saved, err := LoadFrom(path)
			if err != nil {
				t.Fatal(err)
			}
			if saved.DailyScan != tc.want {
				t.Errorf("daily_scan after saving = %v, want %v", saved.DailyScan, tc.want)
			}
		})
	}
}
