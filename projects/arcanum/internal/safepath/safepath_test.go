package safepath

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestJoinAcceptsSingleElement(t *testing.T) {
	const dir = "base"
	tests := []struct {
		desc, prefix, name, suffix, want string
	}{
		{"bare name", "", "repo", "", "repo"},
		{"suffix", "", "home-user-repo", ".json", "home-user-repo.json"},
		{"prefix and suffix", "fix-", "repo", ".json", "fix-repo.json"},
		{"escaped id", "", "C~3A~5Cgit", ".json", "C~3A~5Cgit.json"},
		{"single dots inside the name", "", ".a.b", "", ".a.b"},
	}
	for _, tc := range tests {
		t.Run(tc.desc, func(t *testing.T) {
			got, err := Join(dir, tc.prefix, tc.name, tc.suffix)
			if err != nil {
				t.Fatalf("Join() error = %v", err)
			}
			if want := filepath.Join(dir, tc.want); got != want {
				t.Errorf("Join() = %q, want %q", got, want)
			}
		})
	}
}

func TestJoinRejectsUnsafeName(t *testing.T) {
	names := []string{
		"", ".", "..", "../x", "/etc/passwd", "a/b", "a/", "a/../b", "/../x", "a..b", `a\b`, `..\x`,
	}
	affixes := []struct{ prefix, suffix string }{{"", ""}, {"fix-", ".json"}}
	for _, name := range names {
		for _, a := range affixes {
			t.Run(a.prefix+name+a.suffix, func(t *testing.T) {
				got, err := Join(t.TempDir(), a.prefix, name, a.suffix)
				if !errors.Is(err, ErrInvalidName) {
					t.Errorf("Join(%q) error = %v, want ErrInvalidName", name, err)
				}
				if got != "" {
					t.Errorf("Join(%q) = %q, want no path", name, got)
				}
			})
		}
	}
}
