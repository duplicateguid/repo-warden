package proposal

import (
	"os"
	"strings"
	"testing"
)

func TestListIsNewestFirstAndSeesChanges(t *testing.T) {
	t.Skip("deferred: instructions-ux")
	f := newFixture(t)
	if list, err := f.store.List(f.env()); err != nil || list == nil || len(list) != 0 {
		t.Errorf("list = %#v, %v, want an empty one", list, err)
	}
	f.write(agentsPath, oldText)
	first := f.create(appID, f.removal(agentsPath))
	second := f.create("", creation(PlaceClaudeMemory, ""))
	for range 2 {
		list, err := f.store.List(f.env())
		f.must(err)
		if len(list) != 2 || list[0].ID != second.ID || list[1].ID != first.ID {
			t.Fatalf("list = %+v", list)
		}
		want := SummaryFile{"~/code/app/AGENTS.md", ActionRemove}
		if list[1].Files[0] != want || list[1].RepoID != appID || list[0].Files[0].Action != ActionCreate {
			t.Errorf("list = %+v", list)
		}
	}
	_, err := f.store.Discard(first.ID)
	f.must(err)
	list, err := f.store.List(f.env())
	f.must(err)
	if list[1].Status != StatusDiscarded {
		t.Errorf("status = %s", list[1].Status)
	}
}

func TestDetailThroughItsLife(t *testing.T) {
	f := newFixture(t)
	f.write("dots/rules/x.md", oldText)
	f.link("../dots/rules", ".claude/rules")
	p := f.create("", f.change(".claude/rules/x.md", newText))
	const diff = "--- a/~/.claude/rules/x.md\n+++ b/~/.claude/rules/x.md\n" +
		"@@ -1,2 +1,2 @@\n Use tabs.\n-Be brief.\n+Be very brief.\n"
	see := func(status Status, stale, problem, copied bool, wantDiff string) {
		t.Helper()
		d, err := f.store.Detail(p.ID, f.env())
		f.must(err)
		c := d.Changes[0]
		if d.Status != status || d.Stale != stale || (d.Problem != "") != problem || (c.CopyPath != "") != copied || c.Diff != wantDiff {
			t.Errorf("detail = %+v", d)
		}
		if c.RealPath != "~/dots/rules/x.md" || c.RealRepoID != dotsID || c.Path != "~/.claude/rules/x.md" {
			t.Errorf("change = %+v", c)
		}
	}
	see(StatusOpen, false, false, false, diff)
	f.write("dots/rules/x.md", "Mine.\n")
	see(StatusOpen, true, true, false, strings.ReplaceAll(diff, "@@ -1,2 +1,2 @@\n Use tabs.\n-Be brief.\n",
		"@@ -1,1 +1,2 @@\n-Mine.\n+Use tabs.\n"))
	f.write("dots/rules/x.md", oldText)
	f.apply(p.ID)
	see(StatusApplied, false, false, true, diff)
	f.write("dots/rules/x.md", "Mine.\n")
	see(StatusApplied, true, true, true, diff)
	f.write("dots/rules/x.md", newText)
	f.undo(p.ID)
	see(StatusUndone, false, false, true, diff)
}

// What a link leads to by now may not be shown.
func TestDetailShowsNoTextFromOutside(t *testing.T) {
	f := newFixture(t)
	f.write(agentsPath, oldText)
	p := f.create(appID, f.change(agentsPath, newText))
	f.write("outside/x.md", secret)
	f.remove(agentsPath)
	f.link(f.path("outside/x.md"), agentsPath)
	d, err := f.store.Detail(p.ID, f.env())
	f.must(err)
	if d.Problem == "" || d.Changes[0].Problem == "" || d.Changes[0].Diff != "" {
		t.Errorf("detail = %+v", d)
	}
}

func TestDetailOfNewAndRemovedFiles(t *testing.T) {
	f := newFixture(t)
	f.write(claudePath, "One.")
	remove := f.removal(claudePath)
	remove.OldHash = HashOf([]byte("One."))
	p := f.create(appID, remove, Change{Place: PlaceRepoAgents, Text: "One.\n", OldHash: Absent})
	want := []string{
		"--- a/~/code/app/CLAUDE.md\n+++ /dev/null\n@@ -1,1 +0,0 @@\n-One.\n\\ No newline at end of file\n",
		"--- /dev/null\n+++ b/~/code/app/AGENTS.md\n@@ -0,0 +1,1 @@\n+One.\n",
	}
	for _, applied := range []bool{false, true} {
		if applied {
			f.apply(p.ID)
		}
		d, err := f.store.Detail(p.ID, f.env())
		f.must(err)
		for i, c := range d.Changes {
			if c.Diff != want[i] || c.RealPath != "" || c.RealRepoID != appID {
				t.Errorf("change = %+v, want the diff %q", c, want[i])
			}
		}
	}
}

func TestDisplay(t *testing.T) {
	env := Env{Home: "/home/me"}
	for path, want := range map[string]string{"/home/me/a/b": "~/a/b", "/home/me": "/home/me", "/etc/x": "/etc/x"} {
		if got := env.Display(path); got != want {
			t.Errorf("Display(%s) = %s", path, got)
		}
	}
}

func TestWriteNewKeepsWhatIsThere(t *testing.T) {
	f := newFixture(t)
	f.write("outside/x.md", oldText)
	dir, err := os.OpenRoot(f.path("outside"))
	f.must(err)
	defer func() { _ = dir.Close() }()
	if err := writeNew(dir, "x.md", fileState([]byte(newText), 0)); err == nil {
		t.Error("it was replaced")
	}
	f.holds("outside/x.md", oldText)
}
