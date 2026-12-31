package instructions

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestSessions30d(t *testing.T) {
	f := newFixture(t)
	slug := projectSlug(f.repo)
	write := func(rel string, age time.Duration) {
		full := ".claude/projects/" + rel
		f.write(full, "x")
		when := testNow.Add(-age)
		if err := os.Chtimes(f.path(full), when, when); err != nil {
			t.Fatal(err)
		}
	}
	write(slug+"/new.jsonl", time.Hour)
	write(slug+"/old.jsonl", 31*24*time.Hour)
	write(slug+"/notes.txt", time.Hour)
	write(slug+"/s/subagents/a.jsonl", time.Hour)
	write(slug+"--claude-worktrees-w/w.jsonl", time.Hour)
	write(slug+"-other/o.jsonl", time.Hour)
	if got := f.discover().Repos[0].Sessions30d; got != 2 {
		t.Errorf("Sessions30d = %d, want 2", got)
	}
}

func TestProjectNames(t *testing.T) {
	if got := projectSlug("/h/.config/a_b é😀"); got != "-h--config-a-b----" {
		t.Errorf("slug = %q", got)
	}
	long := strings.Repeat("a", maxSlugLen+5)
	if !projectMatches(long[:maxSlugLen]+"-hash", long) || projectMatches("other", long) {
		t.Error("long names match on the cut prefix")
	}
}
