package instructions

import (
	"errors"
	"testing"
)

func TestUserScopeCannotExposeFiles(t *testing.T) {
	cases := []struct {
		name  string
		setup func(fixture)
		rel   string
	}{
		{"import chain through a repository", func(f fixture) {
			f.write(".claude/CLAUDE.md", "@~/code/app/AGENTS.md")
			f.write("code/app/AGENTS.md", "@~/.ssh/id_rsa")
		}, ".ssh/id_rsa"},
		{"linked rules directory", func(f fixture) {
			f.write("rules/a.md", "a")
			f.link(f.path(".ssh/id_rsa"), "rules/b.md")
			f.link(f.path("rules"), ".claude/rules")
		}, ".claude/rules/b.md"},
		{"credentials in the user directory", func(f fixture) {
			f.write(".claude/.credentials.json", "{}")
			f.write(".claude/CLAUDE.md", "@.credentials.json")
		}, ".claude/.credentials.json"},
		{"git config", func(f fixture) {
			f.write("code/app/.git/config", "token")
			f.write("code/app/CLAUDE.md", "@.git/config")
		}, "code/app/.git/config"},
		{"markdown in a git directory", func(f fixture) {
			f.write("code/app/.git/notes.md", "token")
			f.write("code/app/CLAUDE.md", "@.git/notes.md")
		}, "code/app/.git/notes.md"},
		{"link into a git directory", func(f fixture) {
			f.write("code/app/.git/config", "token")
			f.link("../../.git/config", "code/app/.claude/rules/c.md")
		}, "code/app/.claude/rules/c.md"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.write(".ssh/id_rsa", "secret")
			tc.setup(f)
			file := f.file(f.discover(), tc.rel)
			if _, _, err := file.Read(); !errors.Is(err, ErrNotReadable) {
				t.Errorf("Read error = %v", err)
			}
		})
	}
}

func TestInGitDir(t *testing.T) {
	cases := map[string]bool{
		"/r/.git/config": true, "/r/.GIT/config": true, "/r/.git": true,
		"/r/.github/a.md": false, "/r/a.git/a.md": false,
	}
	for path, want := range cases {
		if got := inGitDir(path); got != want {
			t.Errorf("inGitDir(%q) = %v", path, got)
		}
	}
}
