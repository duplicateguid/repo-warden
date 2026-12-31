package instructions

import (
	"context"
	"slices"
	"testing"
)

// discoverRepos discovers the repositories at the paths under home, each with
// its path as ID.
func (f fixture) discoverRepos(rels ...string) Report {
	opts := Options{Home: f.home}
	for _, rel := range rels {
		opts.Repos = append(opts.Repos, RepoInput{ID: rel, Path: f.path(rel)})
	}
	return Discover(context.Background(), opts)
}

// assertOwned checks that the file at rel belongs to the repository at repo.
func (f fixture) assertOwned(r Report, rel, repo, name string) {
	f.t.Helper()
	got := f.file(r, rel)
	if got.RepoID != repo || got.Name != name || !got.Readable() {
		f.t.Errorf("repo %q name %q readable %v", got.RepoID, got.Name, got.Readable())
	}
	i := slices.IndexFunc(r.Repos, func(x Repo) bool { return x.RepoID == repo })
	if i < 0 || !slices.Contains(r.Repos[i].FileIDs, got.ID) {
		f.t.Errorf("%s does not list %s", repo, rel)
	}
}

func TestRepositoryClaimsItsImportedFiles(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		repos []string
	}{
		{"user imports a placed file", map[string]string{
			".claude/CLAUDE.md": "@~/code/b/AGENTS.md", "code/b/AGENTS.md": "b",
		}, []string{"code/b"}},
		{"user imports an imported file", map[string]string{
			".claude/CLAUDE.md": "@~/code/b/x.md", "code/b/CLAUDE.md": "@x.md", "code/b/x.md": "x",
		}, []string{"code/b"}},
		{"importer first", map[string]string{
			"code/a/CLAUDE.md": "@../b/AGENTS.md", "code/b/AGENTS.md": "@x.md", "code/b/x.md": "x",
		}, []string{"code/a", "code/b"}},
		{"owner first", map[string]string{
			"code/a/CLAUDE.md": "@../b/AGENTS.md", "code/b/AGENTS.md": "@x.md", "code/b/x.md": "x",
		}, []string{"code/b", "code/a"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			for rel, content := range tc.files {
				f.write(rel, content)
			}
			r := f.discoverRepos(tc.repos...)
			for rel := range tc.files {
				if name, ok := within(f.path("code/b"), f.path(rel)); ok {
					f.assertOwned(r, rel, "code/b", name)
				}
			}
		})
	}
}

func TestNestedRepositoryKeepsItsImportedFile(t *testing.T) {
	for _, repos := range [][]string{{"code/a", "code/a/sub"}, {"code/a/sub", "code/a"}} {
		f := newFixture(t)
		f.write("code/a/CLAUDE.md", "@sub/x.md")
		f.write("code/a/sub/.git/HEAD", "ref")
		f.write("code/a/sub/CLAUDE.md", "@x.md")
		f.write("code/a/sub/x.md", "x")
		f.assertOwned(f.discoverRepos(repos...), "code/a/sub/x.md", "code/a/sub", "x.md")
	}
}

func TestUserDirectoryStaysTheUsers(t *testing.T) {
	f := newFixture(t)
	f.write(".claude/CLAUDE.md", "@x.md")
	f.write(".claude/x.md", "x")
	f.write("CLAUDE.md", "@.claude/x.md")
	r := f.discoverRepos(".")
	if got := f.file(r, ".claude/x.md"); got.RepoID != "" {
		t.Errorf("repo = %q", got.RepoID)
	}
}
