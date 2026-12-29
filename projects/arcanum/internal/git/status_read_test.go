package git

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseStatus(t *testing.T) {
	const oid = "# branch.oid " + testHead + "\n"
	tests := []struct {
		name     string
		out      string
		want     treeStatus
		wantGone bool
	}{
		{name: "nothing"},
		{name: "ahead and behind", out: onMain(3, 2),
			want: treeStatus{head: testHead, branch: "main", upstream: "origin/main", compared: true, ahead: 3, behind: 2}},
		{name: "no upstream", out: oid + "# branch.head main\n",
			want: treeStatus{head: testHead, branch: "main"}},
		{name: "upstream gone", out: oid + "# branch.head main\n# branch.upstream origin/main\n",
			want: treeStatus{head: testHead, branch: "main", upstream: "origin/main"}, wantGone: true},
		{name: "distance not counted", out: oid + "# branch.head main\n# branch.upstream origin/main\n# branch.ab +? -?\n",
			want: treeStatus{head: testHead, branch: "main", upstream: "origin/main"}, wantGone: true},
		{name: "detached from a branch with an upstream", out: oid + "# branch.head (detached)\n# branch.upstream origin/main\n# branch.ab +1 -1\n",
			want: treeStatus{head: testHead}},
		{name: "before the first commit", out: "# branch.oid (initial)\n# branch.head main\n# branch.upstream origin/main\n? a\n",
			want: treeStatus{branch: "main", upstream: "origin/main", changes: 1}},
		{name: "each kind of change", out: oid + "# branch.head main\n# stash 2\n" +
			"1 M. N... 100644 100644 100644 aaa bbb a.go\n2 R. N... 100644 100644 100644 aaa aaa R100 c.go\tb.go\n? new file\n",
			want: treeStatus{head: testHead, branch: "main", changes: 3}},
		{name: "conflict", out: oid + "# branch.head main\nu AA N... 100644 100644 100644 100644 aaa bbb ccc a.go\n? b\n",
			want: treeStatus{head: testHead, branch: "main", changes: 2, conflict: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseStatus(tt.out)
			if got != tt.want {
				t.Errorf("parseStatus = %+v, want %+v", got, tt.want)
			}
			if got.upstreamGone() != tt.wantGone {
				t.Errorf("upstreamGone = %v, want %v", got.upstreamGone(), tt.wantGone)
			}
		})
	}
}

// Git itself prints what parseStatus expects.
func TestReadStatusOfARealRepository(t *testing.T) {
	repo, _ := freshRepo(t)
	read := func(want treeStatus) {
		t.Helper()
		got, err := readStatus(t.Context(), repo)
		if err != nil {
			t.Fatal(err)
		}
		if got.head == "" {
			t.Error("no commit at HEAD")
		}
		got.head = ""
		if got != want {
			t.Errorf("status = %+v, want %+v", got, want)
		}
	}
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		realGit(t, repo, "add", "a.txt")
	}

	read(treeStatus{branch: "main", upstream: freshOrigin, compared: true})

	realGit(t, repo, "checkout", "-q", "-b", "side")
	write("side\n")
	read(treeStatus{branch: "side", changes: 1})
	realGit(t, repo, "commit", "-q", "-m", "side")

	realGit(t, repo, "checkout", "-q", "main")
	write("main\n")
	realGit(t, repo, "commit", "-q", "-m", "main")
	realGit(t, repo, "config", "status.aheadBehind", "false")
	read(treeStatus{branch: "main", upstream: freshOrigin, compared: true, ahead: 1})

	realGit(t, repo, "checkout", "-q", "--detach", "main")
	read(treeStatus{})
	// The merge conflicts, which git reports as a failure.
	if out, err := run(t.Context(), repo, "-c", "user.name=t", "-c", "user.email=t@example.com", "merge", "side"); err == nil {
		t.Fatalf("the merge did not conflict: %s", out)
	}
	read(treeStatus{changes: 1, conflict: true})
}
