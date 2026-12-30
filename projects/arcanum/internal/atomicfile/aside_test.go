package atomicfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSetAside(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	const suffix = CorruptSuffix + "20260102T030405Z"
	tests := []struct {
		name  string
		taken []string
		want  string
	}{
		{name: "free name", want: suffix},
		{name: "taken names are kept", taken: []string{suffix, suffix + "-1"}, want: suffix + "-2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "data.json")
			for _, taken := range append(tt.taken, "") {
				if err := os.WriteFile(path+taken, []byte("file"+taken), 0o600); err != nil {
					t.Fatalf("WriteFile: %v", err)
				}
			}

			got, err := SetAside(path, at, 0o600)

			if err != nil || got != path+tt.want {
				t.Fatalf("SetAside = %q, %v, want %q", got, err, path+tt.want)
			}
			if content, err := os.ReadFile(got); err != nil || string(content) != "file" {
				t.Errorf("moved file = %q, %v", content, err)
			}
			for _, taken := range tt.taken {
				if content, err := os.ReadFile(path + taken); err != nil || string(content) != "file"+taken {
					t.Errorf("%s = %q, %v, want it untouched", taken, content, err)
				}
			}
		})
	}
}

func TestSetAsideFails(t *testing.T) {
	tests := []struct {
		name string
		file string
	}{
		{name: "nothing to move", file: "missing"},
		{name: "name too long to reserve", file: strings.Repeat("n", 250)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if _, err := SetAside(filepath.Join(dir, tt.file), time.Now(), 0o600); err == nil {
				t.Fatal("SetAside succeeded")
			}
			if left, err := os.ReadDir(dir); err != nil || len(left) != 0 {
				t.Errorf("left behind = %v, %v", left, err)
			}
		})
	}
}
