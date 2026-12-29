package git

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRecoverStashesFails checks that a look at the stashes that was stopped ends
// the sync, and one that failed does not.
func TestRecoverStashesFails(t *testing.T) {
	const list = testRepo + " for-each-ref --format=%(objectname) %(refname) " + autoStashRefs
	for _, want := range []error{errStopped, nil} {
		listErr := want
		if listErr == nil {
			listErr = errTest
		}
		useMock(t, newMock(map[string]resp{list: {err: listErr}}))
		if res, err := recoverStashes(t.Context(), testRepo); res != nil || !errors.Is(err, want) {
			t.Errorf("recoverStashes() = %+v, %v, want %v", res, err, want)
		}
	}
}

// TestRecoverStashesIgnoresABrokenRef has a ref among the auto-stashes that names
// no commit. Git warns of it, and that warning is not an entry to recover.
func TestRecoverStashesIgnoresABrokenRef(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	dir := filepath.Join(e.mine, ".git", filepath.FromSlash(autoStashRefs))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, dir, "broken", "not a commit\n")

	if left, err := recoverStashes(t.Context(), e.mine); left != nil || err != nil {
		t.Errorf("recoverStashes() = %+v, %v, want nothing to recover", left, err)
	}
}

// TestListAutoStashesTakesOnlyItsOwn checks what is read as an entry.
func TestListAutoStashesTakesOnlyItsOwn(t *testing.T) {
	sha := strings.Repeat("a", 40)
	out := strings.Join([]string{
		"warning: ignoring broken ref " + autoStashRefs + "broken",
		sha + " " + autoStashRefs + "one",
		sha + " refs/heads/main",
		"short " + autoStashRefs + "two",
		sha,
	}, "\n")
	useMock(t, newMock(map[string]resp{
		testRepo + " for-each-ref --format=%(objectname) %(refname) " + autoStashRefs: {output: out},
	}))

	stashes, err := listAutoStashes(t.Context(), testRepo)

	if err != nil || len(stashes) != 1 || stashes[0].ref != autoStashRefs+"one" || stashes[0].sha != sha {
		t.Errorf("listAutoStashes() = %+v, %v, want the one entry", stashes, err)
	}
}
