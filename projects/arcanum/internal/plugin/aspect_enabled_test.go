package plugin

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAspectManagerEnabledOnDisk(t *testing.T) {
	const name = "demo"
	manifest := "apiVersion: arcanum.dev/v1\nname: demo\nversion: 1.0.0\nshortDescription: d\ntype: full-page\nentrypoint: inline\n"
	tests := []struct {
		name        string
		content     string
		wantEnabled bool
		wantOK      bool
	}{
		{"no enabled key", manifest, true, true},
		{"disabled", manifest + "enabled: false\n", false, true},
		{"unreadable", "name: [", false, false},
		{"missing", "", false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			m := NewAspectManager(dir)
			if tt.content != "" {
				target := filepath.Join(dir, name)
				if err := os.MkdirAll(target, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(target, AspectManifestFileName), []byte(tt.content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			enabled, ok := m.EnabledOnDisk(name)
			if enabled != tt.wantEnabled || ok != tt.wantOK {
				t.Errorf("EnabledOnDisk = %t, %t, want %t, %t", enabled, ok, tt.wantEnabled, tt.wantOK)
			}
			if err := m.Reload(); err != nil {
				t.Fatal(err)
			}
			if got := len(m.List()); (got == 1) != tt.wantOK {
				t.Errorf("after Reload, %d aspects", got)
			}
		})
	}
	if _, ok := NewAspectManager("").EnabledOnDisk(name); ok {
		t.Error("a manager without a directory has nothing to read")
	}
}
