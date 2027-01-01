package instructions

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestFixSupport(t *testing.T) {
	const text = "@AGENTS.md\nkeep\n```\n@AGENTS.md\n```\n@other.md\n"
	want := "keep\n```\n@AGENTS.md\n```\n@other.md\n"
	if got := StripImports(".", text, map[string]bool{"AGENTS.md": true}); got != want {
		t.Errorf("StripImports = %q", got)
	}
	cases := []struct {
		text         string
		points, link bool
	}{
		{"@AGENTS.md\n", true, true},
		{"Read [this](AGENTS.md).\n\nAnd more.\n", false, true},
		{"`@AGENTS.md`\n", false, false},
	}
	for _, c := range cases {
		if got := PointsToAgents(".", c.text); got != c.points {
			t.Errorf("PointsToAgents(%q) = %v", c.text, got)
		}
		if got := LinksToAgents(".", c.text); got != c.link {
			t.Errorf("LinksToAgents(%q) = %v", c.text, got)
		}
	}
}

func TestMemoryAbove(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, "code", "app")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	opts := Options{Home: home}
	if MemoryAbove(context.Background(), root, opts) {
		t.Error("nothing is above")
	}
	if err := os.WriteFile(filepath.Join(home, "code", "CLAUDE.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !MemoryAbove(context.Background(), root, opts) {
		t.Error("code/CLAUDE.md is above")
	}
}
