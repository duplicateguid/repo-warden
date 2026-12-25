package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/security"
	"udit.ca/arcanum/internal/session"
)

// A path whose ID differs between the two formats: "@" was literal under the
// released algorithm and is escaped now, so this is exactly the kind of key an
// upgrade would strand.
//
// It deliberately avoids "\" and ":". Those also change ID, but they are legal
// in a POSIX filename and not on Windows, so a fixture using them would make
// this suite unable to create its own state files on the platform this change
// targets.
const migrationRepoPath = "/home/user/team@repo"

func writeStateJSON(t *testing.T, path string, payload map[string]any) {
	t.Helper()
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func readStateJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("state was not migrated to %s: %v", path, err)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("migrated %s is not a JSON object: %v", path, err)
	}
	return out
}

// Repository IDs are durable storage keys: session history, cached scan
// results and resumable fix state all live in per-ID files. Changing the ID
// alphabet must therefore carry that state across rather than orphan it.
func TestMigrateLegacyRepoIDs(t *testing.T) {
	legacy := git.LegacyPathToID(migrationRepoPath)
	current := git.PathToID(migrationRepoPath)
	if legacy == current {
		t.Fatalf("test fixture is useless: %q has the same legacy and current ID", migrationRepoPath)
	}

	t.Run("renames the file and rewrites the embedded ID", func(t *testing.T) {
		dir := t.TempDir()
		writeStateJSON(t, filepath.Join(dir, "fix-"+legacy+".json"), map[string]any{
			"repoId": legacy,
			"status": "failed",
		})

		files := securityStateFiles(dir)
		if errs := migrateLegacyRepoIDs([]string{migrationRepoPath}, files...); len(errs) != 0 {
			t.Fatalf("migrateLegacyRepoIDs() = %v, want no errors", errs)
		}

		got := readStateJSON(t, filepath.Join(dir, "fix-"+current+".json"))
		if got["repoId"] != current {
			// A stale embedded ID means the next SaveFixState writes the
			// legacy filename straight back out.
			t.Errorf("repoId = %v, want the current ID %q", got["repoId"], current)
		}
		if got["status"] != "failed" {
			t.Errorf("unrelated field lost: status = %v", got["status"])
		}
		if _, err := os.Stat(filepath.Join(dir, "fix-"+legacy+".json")); !os.IsNotExist(err) {
			t.Error("legacy fix-state file still present")
		}
	})

	t.Run("covers every state file of every store", func(t *testing.T) {
		sessDir, secDir := t.TempDir(), t.TempDir()
		want := map[string]string{
			filepath.Join(sessDir, legacy+".json"):       "repo_id",
			filepath.Join(secDir, legacy+".json"):        "repoId",
			filepath.Join(secDir, "fix-"+legacy+".json"): "repoId",
		}
		for path, key := range want {
			writeStateJSON(t, path, map[string]any{key: legacy})
		}

		files := append(sessionStateFiles(sessDir), securityStateFiles(secDir)...)
		if errs := migrateLegacyRepoIDs([]string{migrationRepoPath}, files...); len(errs) != 0 {
			t.Fatalf("migrateLegacyRepoIDs() = %v, want no errors", errs)
		}

		for _, p := range []string{
			filepath.Join(sessDir, current+".json"),
			filepath.Join(secDir, current+".json"),
			filepath.Join(secDir, "fix-"+current+".json"),
		} {
			got := readStateJSON(t, p)
			for _, key := range []string{"repo_id", "repoId"} {
				if v, ok := got[key]; ok && v != current {
					t.Errorf("%s: %s = %v, want %q", p, key, v, current)
				}
			}
		}
	})

	t.Run("existing new state is never overwritten", func(t *testing.T) {
		dir := t.TempDir()
		writeStateJSON(t, filepath.Join(dir, legacy+".json"), map[string]any{"repoId": legacy, "marker": "old"})
		writeStateJSON(t, filepath.Join(dir, current+".json"), map[string]any{"repoId": current, "marker": "new"})

		if errs := migrateLegacyRepoIDs([]string{migrationRepoPath}, securityStateFiles(dir)...); len(errs) != 0 {
			t.Fatalf("migrateLegacyRepoIDs() = %v, want no errors", errs)
		}

		if got := readStateJSON(t, filepath.Join(dir, current+".json")); got["marker"] != "new" {
			t.Errorf("marker = %v, want the pre-existing %q", got["marker"], "new")
		}
		// The stale copy must not linger: it would be migrated again once the
		// user clears the current state, resurrecting deleted data.
		if _, err := os.Stat(filepath.Join(dir, legacy+".json")); !os.IsNotExist(err) {
			t.Error("stale legacy file was left behind")
		}
	})

	t.Run("a cleared store is not repopulated from a stale legacy file", func(t *testing.T) {
		dir := t.TempDir()
		writeStateJSON(t, filepath.Join(dir, legacy+".json"), map[string]any{"repoId": legacy})
		writeStateJSON(t, filepath.Join(dir, current+".json"), map[string]any{"repoId": current})

		if errs := migrateLegacyRepoIDs([]string{migrationRepoPath}, securityStateFiles(dir)...); len(errs) != 0 {
			t.Fatalf("migrateLegacyRepoIDs() = %v, want no errors", errs)
		}
		// Simulate the user deleting the repository's scan state.
		if err := os.Remove(filepath.Join(dir, current+".json")); err != nil {
			t.Fatal(err)
		}
		if errs := migrateLegacyRepoIDs([]string{migrationRepoPath}, securityStateFiles(dir)...); len(errs) != 0 {
			t.Fatalf("migrateLegacyRepoIDs() = %v, want no errors", errs)
		}

		if _, err := os.Stat(filepath.Join(dir, current+".json")); !os.IsNotExist(err) {
			t.Error("deleted state was resurrected by a later migration")
		}
	})

	t.Run("is idempotent and tolerates missing state", func(t *testing.T) {
		dir := t.TempDir()
		for i := range 2 {
			if errs := migrateLegacyRepoIDs([]string{migrationRepoPath}, securityStateFiles(dir)...); len(errs) != 0 {
				t.Fatalf("run %d: migrateLegacyRepoIDs() = %v, want no errors", i, errs)
			}
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Fatalf("dir contains %d entries, want none created", len(entries))
		}
	})

	t.Run("unchanged IDs and empty dirs are skipped", func(t *testing.T) {
		dir := t.TempDir()
		const plain = "/home/user/plain-repo"
		if git.LegacyPathToID(plain) != git.PathToID(plain) {
			t.Fatalf("fixture path %q unexpectedly changes ID", plain)
		}
		writeStateJSON(t, filepath.Join(dir, git.PathToID(plain)+".json"), map[string]any{"marker": "keep"})

		files := append(securityStateFiles(""), securityStateFiles(dir)...)
		if errs := migrateLegacyRepoIDs([]string{plain}, files...); len(errs) != 0 {
			t.Fatalf("migrateLegacyRepoIDs() = %v, want no errors", errs)
		}

		if got := readStateJSON(t, filepath.Join(dir, git.PathToID(plain)+".json")); got["marker"] != "keep" {
			t.Errorf("state for an unchanged ID was disturbed: %v", got)
		}
	})

	t.Run("a payload that cannot be patched is reported, not destroyed", func(t *testing.T) {
		dir := t.TempDir()
		src := filepath.Join(dir, legacy+".json")
		if err := os.WriteFile(src, []byte("not json"), 0o644); err != nil {
			t.Fatal(err)
		}

		errs := migrateLegacyRepoIDs([]string{migrationRepoPath}, securityStateFiles(dir)...)
		if len(errs) == 0 {
			t.Fatal("migrateLegacyRepoIDs() = no errors, want the unparseable payload reported")
		}
		// The legacy file is the only copy, so a failed migration must leave it
		// in place for the next startup to retry rather than consume it.
		data, err := os.ReadFile(src)
		if err != nil || string(data) != "not json" {
			t.Fatalf("legacy payload was not preserved: %q, %v", data, err)
		}
		if _, err := os.Stat(filepath.Join(dir, current+".json")); !os.IsNotExist(err) {
			t.Error("a half-migrated file was published under the new ID")
		}
	})
}

// The legacy and current ID namespaces overlap, so one repository's
// destination can be another repository's source. "/foo@bar" migrates
// foo@bar -> foo~40bar, and "/foo~40bar" migrates foo~40bar -> foo~7E40bar:
// the first repository's destination is literally the second's legacy file.
// Treating an occupied destination as authoritative would delete the first
// repository's state and then move the occupant away, losing it for good.
func TestMigrateLegacyRepoIDsHandlesOverlappingIDNamespaces(t *testing.T) {
	const pathA, pathB = "/foo@bar", "/foo~40bar"

	// The premise: A's destination is B's source.
	if git.PathToID(pathA) != git.LegacyPathToID(pathB) {
		t.Fatalf("fixture no longer overlaps: PathToID(%q)=%q, LegacyPathToID(%q)=%q",
			pathA, git.PathToID(pathA), pathB, git.LegacyPathToID(pathB))
	}

	// Both orderings must work; a one-pass migration loses state in at least
	// one of them.
	for _, order := range [][]string{{pathA, pathB}, {pathB, pathA}} {
		t.Run(fmt.Sprintf("order %v", order), func(t *testing.T) {
			dir := t.TempDir()
			writeStateJSON(t, filepath.Join(dir, git.LegacyPathToID(pathA)+".json"),
				map[string]any{"repoId": git.LegacyPathToID(pathA), "owner": "A"})
			writeStateJSON(t, filepath.Join(dir, git.LegacyPathToID(pathB)+".json"),
				map[string]any{"repoId": git.LegacyPathToID(pathB), "owner": "B"})

			if errs := migrateLegacyRepoIDs(order, securityStateFiles(dir)...); len(errs) != 0 {
				t.Fatalf("migrateLegacyRepoIDs() = %v, want no errors", errs)
			}

			for _, tc := range []struct{ path, owner string }{{pathA, "A"}, {pathB, "B"}} {
				got := readStateJSON(t, filepath.Join(dir, git.PathToID(tc.path)+".json"))
				if got["owner"] != tc.owner {
					t.Errorf("%s: owner = %v, want %q — state was crossed over or lost",
						tc.path, got["owner"], tc.owner)
				}
				if got["repoId"] != git.PathToID(tc.path) {
					t.Errorf("%s: repoId = %v, want %q", tc.path, got["repoId"], git.PathToID(tc.path))
				}
			}

			// No staging files may survive a successful run.
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 2 {
				names := make([]string, len(entries))
				for i, e := range entries {
					names[i] = e.Name()
				}
				t.Errorf("dir contains %v, want exactly the two migrated files", names)
			}
		})
	}
}

// Staging must be all-or-nothing. If one repository's legacy file cannot be
// staged, it may still be occupying an already-staged repository's
// destination, and publish would read it as that repository's current state
// and delete its only copy.
func TestMigrateLegacyRepoIDsAbortsWhenStagingFails(t *testing.T) {
	const pathA, pathB = "/foo@bar", "/foo~40bar"
	dir := t.TempDir()

	srcA := filepath.Join(dir, git.LegacyPathToID(pathA)+".json")
	writeStateJSON(t, srcA, map[string]any{"repoId": git.LegacyPathToID(pathA), "owner": "A"})

	// B's legacy file is also A's destination. Making it a directory makes it
	// impossible to stage, without making it invisible.
	srcB := filepath.Join(dir, git.LegacyPathToID(pathB)+".json")
	if srcB != filepath.Join(dir, git.PathToID(pathA)+".json") {
		t.Fatalf("fixture no longer overlaps: %q is not A's destination", srcB)
	}
	if err := os.MkdirAll(srcB, 0o755); err != nil {
		t.Fatal(err)
	}

	if errs := migrateLegacyRepoIDs([]string{pathA, pathB}, securityStateFiles(dir)...); len(errs) == 0 {
		t.Fatal("migrateLegacyRepoIDs() = no errors, want the staging failure reported")
	}

	// A's state must be back where the next startup will look for it.
	if got := readStateJSON(t, srcA); got["owner"] != "A" {
		t.Errorf("owner = %v, want %q — state was lost by an aborted migration", got["owner"], "A")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		names := make([]string, len(entries))
		for i, e := range entries {
			names[i] = e.Name()
		}
		t.Errorf("dir contains %v, want the two original entries and no staging leftovers", names)
	}
}

// Publication must be transactional across the batch. In an overlapping
// namespace, one repository's source name is another's destination, so rolling
// a single failed publish back on its own would restore it on top of a
// destination an earlier publish had already filled — overwriting that
// repository's freshly migrated state.
func TestMigrateLegacyRepoIDsUnwindsPublishedFilesOnFailure(t *testing.T) {
	const pathA, pathB = "/foo@bar", "/foo~40bar"
	dir := t.TempDir()

	srcA := filepath.Join(dir, git.LegacyPathToID(pathA)+".json")
	srcB := filepath.Join(dir, git.LegacyPathToID(pathB)+".json")
	// A's destination is B's source; that overlap is the whole point.
	if srcB != filepath.Join(dir, git.PathToID(pathA)+".json") {
		t.Fatalf("fixture no longer overlaps: %q is not A's destination", srcB)
	}
	writeStateJSON(t, srcA, map[string]any{"repoId": git.LegacyPathToID(pathA), "owner": "A"})
	writeStateJSON(t, srcB, map[string]any{"repoId": git.LegacyPathToID(pathB), "owner": "B"})

	// A publishes cleanly, then B's publish fails: a directory occupies the
	// temporary file it must write through.
	if err := os.MkdirAll(filepath.Join(dir, git.PathToID(pathB)+".json.tmp"), 0o755); err != nil {
		t.Fatal(err)
	}

	if errs := migrateLegacyRepoIDs([]string{pathA, pathB}, securityStateFiles(dir)...); len(errs) == 0 {
		t.Fatal("migrateLegacyRepoIDs() = no errors, want the publish failure reported")
	}

	// Both repositories must be back at their legacy names, with the right
	// owners: A's migrated destination has to be vacated before B is restored
	// onto that same name.
	for _, tc := range []struct{ path, owner string }{{srcA, "A"}, {srcB, "B"}} {
		if got := readStateJSON(t, tc.path); got["owner"] != tc.owner {
			t.Errorf("%s: owner = %v, want %q — an unwind crossed the two repositories over",
				filepath.Base(tc.path), got["owner"], tc.owner)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, git.PathToID(pathB)+".json")); !os.IsNotExist(err) {
		t.Error("a destination was published despite the batch failing")
	}
}

// A failure while publishing the new file must leave the legacy file — the
// only copy — untouched, so the next startup retries instead of losing state.
func TestMigrateLegacyRepoIDsKeepsSourceWhenPublishFails(t *testing.T) {
	legacy := git.LegacyPathToID(migrationRepoPath)
	current := git.PathToID(migrationRepoPath)
	dir := t.TempDir()

	src := filepath.Join(dir, legacy+".json")
	writeStateJSON(t, src, map[string]any{"repoId": legacy, "marker": "keep"})
	// A directory where the temporary file must go makes the write fail after
	// the payload has been parsed and patched.
	if err := os.MkdirAll(filepath.Join(dir, current+".json.tmp"), 0o755); err != nil {
		t.Fatal(err)
	}

	if errs := migrateLegacyRepoIDs([]string{migrationRepoPath}, securityStateFiles(dir)...); len(errs) == 0 {
		t.Fatal("migrateLegacyRepoIDs() = no errors, want the publish failure reported")
	}

	if got := readStateJSON(t, src); got["marker"] != "keep" {
		t.Errorf("legacy state was consumed by a failed migration: %v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, current+".json")); !os.IsNotExist(err) {
		t.Error("a half-migrated file was published under the new ID")
	}
}

// Staging removes the only discoverable copy of a repository's state, so the
// window between stage and publish must be crash-recoverable. A random staging
// name was not: the next startup saw the legacy source missing, concluded
// there was nothing to migrate, and left the data stranded under a name
// nothing would ever look for again.
//
// The staging name is derived from the legacy ID instead, so a restarted
// migration recomputes it and picks the file back up.
func TestMigrateLegacyRepoIDsResumesAfterCrashBetweenStageAndPublish(t *testing.T) {
	legacy := git.LegacyPathToID(migrationRepoPath)
	current := git.PathToID(migrationRepoPath)

	for _, files := range []struct {
		name  string
		build func(string) []repoStateFile
	}{
		{"session", sessionStateFiles},
		{"security", securityStateFiles},
	} {
		t.Run(files.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, f := range files.build(dir) {
				src := filepath.Join(dir, f.name(legacy))
				writeStateJSON(t, src, map[string]any{f.idKey: legacy, "marker": f.name(legacy)})

				// Simulate a process that stopped immediately after staging:
				// the source is gone and the mapping existed only in memory.
				stageForTest(t, f, migrationRepoPath)
				if _, err := os.Stat(src); !os.IsNotExist(err) {
					t.Fatal("staging did not move the legacy source aside")
				}
			}

			// A fresh startup, with no memory of the interrupted run.
			if errs := migrateLegacyRepoIDs([]string{migrationRepoPath}, files.build(dir)...); len(errs) != 0 {
				t.Fatalf("migrateLegacyRepoIDs() = %v, want no errors", errs)
			}

			for _, f := range files.build(dir) {
				dst := filepath.Join(dir, f.name(current))
				got := readStateJSON(t, dst)
				if got["marker"] != f.name(legacy) {
					t.Errorf("%s: recovered payload = %v, want the staged state", dst, got)
				}
				if got[f.idKey] != current {
					t.Errorf("%s: embedded ID = %v, want %q", dst, got[f.idKey], current)
				}
			}
			assertNoStagingLeftovers(t, dir)
		})
	}
}

// An abort restores the legacy source, so a source sitting next to a staged
// file means the staged file is a stale duplicate from an earlier interrupted
// run. The source must win; adopting the leftover would resurrect older state.
func TestMigrateLegacyRepoIDsPrefersRestoredSourceOverStaleStagedFile(t *testing.T) {
	legacy := git.LegacyPathToID(migrationRepoPath)
	current := git.PathToID(migrationRepoPath)
	dir := t.TempDir()
	f := securityStateFiles(dir)[0]

	writeStateJSON(t, f.stagingPath(legacy), map[string]any{"repoId": legacy, "marker": "stale"})
	writeStateJSON(t, filepath.Join(dir, f.name(legacy)), map[string]any{"repoId": legacy, "marker": "authoritative"})

	if errs := migrateLegacyRepoIDs([]string{migrationRepoPath}, f); len(errs) != 0 {
		t.Fatalf("migrateLegacyRepoIDs() = %v, want no errors", errs)
	}

	if got := readStateJSON(t, filepath.Join(dir, f.name(current))); got["marker"] != "authoritative" {
		t.Errorf("migrated payload = %v, want the restored source to win", got)
	}
	assertNoStagingLeftovers(t, dir)
}

// A completed migration must leave no staging files behind, otherwise the next
// startup would adopt them and re-migrate state the user may have since
// deleted.
func assertNoStagingLeftovers(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), stagingPrefix) {
			t.Errorf("staging file %q survived a completed migration", e.Name())
		}
	}
}

// The legacy format truncates to a bare 64-byte tail with no disambiguator, so
// two configured paths sharing their final 64 bytes collapse to one legacy ID
// while their current IDs stay distinct — one legacy file, two candidate
// destinations.
//
// Unhandled, both repositories stage the same file: the first publish consumes
// it, the second fails, the abort restores the legacy name, and every startup
// repeats the same two errors with the state unreachable under either current
// ID. Ownership is resolved from the path recorded inside the payload.
func TestMigrateLegacyRepoIDsResolvesCollidingLegacyIDs(t *testing.T) {
	tail := strings.Repeat("z", 70)
	pathA, pathB := "/p1/"+tail, "/p2/"+tail

	legacy := git.LegacyPathToID(pathA)
	if legacy != git.LegacyPathToID(pathB) {
		t.Fatalf("fixture is useless: %q and %q do not share a legacy ID", pathA, pathB)
	}
	currentA, currentB := git.PathToID(pathA), git.PathToID(pathB)
	if currentA == currentB {
		t.Fatalf("fixture is useless: %q and %q share a current ID", pathA, pathB)
	}

	tests := []struct {
		name      string
		payload   map[string]any
		wantOwner string
		wantErrs  int
	}{
		{"payload names the second repo", map[string]any{"repoId": legacy, "repoPath": pathB, "m": "x"}, currentB, 0},
		{"payload names the first repo", map[string]any{"repoId": legacy, "repoPath": pathA, "m": "x"}, currentA, 0},
		// Refusing to guess keeps the data; guessing an owner would hand one
		// repository's state to another.
		{"payload names an unknown repo", map[string]any{"repoId": legacy, "repoPath": "/somewhere/else", "m": "x"}, "", 1},
		{"payload has no recorded path", map[string]any{"repoId": legacy, "m": "x"}, "", 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			f := securityStateFiles(dir)[0]
			src := filepath.Join(dir, f.name(legacy))
			writeStateJSON(t, src, tt.payload)

			// Two startups: the unresolved cases must stay stable rather than
			// failing identically forever.
			for boot := 1; boot <= 2; boot++ {
				errs := migrateLegacyRepoIDs([]string{pathA, pathB}, f)
				if len(errs) != tt.wantErrs {
					t.Fatalf("boot %d: got %d errors %v, want %d", boot, len(errs), errs, tt.wantErrs)
				}
			}

			if tt.wantOwner == "" {
				if got := readStateJSON(t, src); got["m"] != "x" {
					t.Errorf("unresolvable state was not left intact: %v", got)
				}
				for _, id := range []string{currentA, currentB} {
					if _, err := os.Stat(filepath.Join(dir, f.name(id))); !os.IsNotExist(err) {
						t.Errorf("state was migrated to %s despite an unresolved owner", id)
					}
				}
				assertNoStagingLeftovers(t, dir)
				return
			}

			got := readStateJSON(t, filepath.Join(dir, f.name(tt.wantOwner)))
			if got["m"] != "x" {
				t.Errorf("migrated payload = %v, want the original state", got)
			}
			if got["repoId"] != tt.wantOwner {
				t.Errorf("embedded ID = %v, want %q", got["repoId"], tt.wantOwner)
			}
			loser := currentA
			if tt.wantOwner == currentA {
				loser = currentB
			}
			if _, err := os.Stat(filepath.Join(dir, f.name(loser))); !os.IsNotExist(err) {
				t.Errorf("state was also written under the non-owning ID %s", loser)
			}
			assertNoStagingLeftovers(t, dir)
		})
	}
}

// A repository whose ID is unchanged must still be able to win a contested
// legacy key. A path at exactly the 64-byte cap has legacy == current, so the
// file under that name is its *live current state* — and it is simultaneously
// the legacy name of any longer path sharing that tail. If unchanged
// repositories are left out of the collision group, the longer path walks off
// with that live state, silently and with no error reported.
func TestMigrateLegacyRepoIDsProtectsUnchangedRepoFromCollidingLegacyKey(t *testing.T) {
	short := "/" + strings.Repeat("z", 64)
	long := "/p1/" + strings.Repeat("z", 70)

	shortID := git.PathToID(short)
	if git.LegacyPathToID(short) != shortID {
		t.Fatalf("fixture is useless: %q does not have an unchanged ID", short)
	}
	if git.LegacyPathToID(long) != shortID {
		t.Fatalf("fixture is useless: %q does not collide with %q", long, short)
	}
	longID := git.PathToID(long)

	for _, order := range [][]string{{short, long}, {long, short}} {
		t.Run(fmt.Sprintf("order %v", order), func(t *testing.T) {
			dir := t.TempDir()
			f := securityStateFiles(dir)[0]
			live := filepath.Join(dir, f.name(shortID))
			writeStateJSON(t, live, map[string]any{"repoId": shortID, "repoPath": short, "m": "live"})

			if errs := migrateLegacyRepoIDs(order, f); len(errs) != 0 {
				t.Fatalf("migrateLegacyRepoIDs() = %v, want no errors", errs)
			}

			if _, err := os.Stat(filepath.Join(dir, f.name(longID))); !os.IsNotExist(err) {
				t.Error("the unchanged repository's live state was migrated to the long repository's ID")
			}
			if got := readStateJSON(t, live); got["m"] != "live" || got["repoId"] != shortID {
				t.Errorf("the unchanged repository's live state was altered: %v", got)
			}
			assertNoStagingLeftovers(t, dir)
		})
	}
}

// A stat failure that is not a genuine absence must surface, otherwise a
// permission or I/O problem silently looks like "nothing to migrate".
func TestFileExistsPropagatesUnexpectedErrors(t *testing.T) {
	if runtime.GOOS == "windows" {
		// Statting through a regular-file path component fails with
		// ERROR_PATH_NOT_FOUND on Windows, which maps to fs.ErrNotExist, so
		// this fixture cannot produce a non-absence error there. The behaviour
		// under test is platform-independent; only the way to provoke it is not.
		t.Skip("no portable way to force a non-ENOENT stat failure on Windows")
	}
	dir := t.TempDir()
	// Using a file as a path component makes Stat fail with ENOTDIR rather
	// than ENOENT on Unix-like platforms.
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := fileExists(filepath.Join(blocker, "state.json")); err == nil {
		t.Fatal("fileExists() = nil error, want the underlying stat failure")
	}

	missing, err := fileExists(filepath.Join(dir, "absent.json"))
	if err != nil {
		t.Fatalf("fileExists() on a missing file = %v, want no error", err)
	}
	if missing {
		t.Error("fileExists() = true for a missing file")
	}
}

// migrateRepoState must reach every ID-keyed store the server owns, and must
// tolerate a partially constructed server so startup is never blocked.
func TestServerMigrateRepoState(t *testing.T) {
	legacy := git.LegacyPathToID(migrationRepoPath)
	current := git.PathToID(migrationRepoPath)

	t.Run("migrates state for configured repos", func(t *testing.T) {
		sessDir, secDir := t.TempDir(), t.TempDir()
		writeStateJSON(t, filepath.Join(sessDir, legacy+".json"), map[string]any{"repo_id": legacy})
		writeStateJSON(t, filepath.Join(secDir, "fix-"+legacy+".json"), map[string]any{"repoId": legacy})

		s := &Server{
			cfg: &config.Config{Repos: []config.RepoEntry{
				{Path: migrationRepoPath},
				{Path: ""},
			}},
			logWriter:     io.Discard,
			sessions:      session.NewStoreWithDir(sessDir, 0),
			securityStore: security.NewStoreWithDir(secDir),
		}
		s.migrateRepoState()

		if got := readStateJSON(t, filepath.Join(sessDir, current+".json")); got["repo_id"] != current {
			t.Errorf("session repo_id = %v, want %q", got["repo_id"], current)
		}
		if got := readStateJSON(t, filepath.Join(secDir, "fix-"+current+".json")); got["repoId"] != current {
			t.Errorf("fix-state repoId = %v, want %q", got["repoId"], current)
		}
	})

	t.Run("tolerates a bare server", func(t *testing.T) {
		s := &Server{logWriter: io.Discard}
		s.migrateRepoState()
		if got := s.repoPathsFromConfig(); got != nil {
			t.Fatalf("repoPathsFromConfig() = %v, want nil without a config", got)
		}
	})

	// Pins live in the config file rather than in a per-repo state file, but
	// they are keyed by repository ID just the same, so an unmigrated pin is
	// silently dropped by the UI after an upgrade.
	t.Run("migrates pinned repo IDs and persists them", func(t *testing.T) {
		var saved *config.Config
		s := &Server{
			cfg: &config.Config{
				Repos:       []config.RepoEntry{{Path: migrationRepoPath}},
				PinnedRepos: []string{legacy, "unrelated-pin"},
			},
			logWriter: io.Discard,
			save:      func(c *config.Config) error { saved = c; return nil },
		}
		s.migrateRepoState()

		want := []string{current, "unrelated-pin"}
		if !slices.Equal(s.cfg.PinnedRepos, want) {
			t.Errorf("PinnedRepos = %v, want %v", s.cfg.PinnedRepos, want)
		}
		if saved == nil {
			t.Fatal("migrated pins were not persisted")
		}
	})

	t.Run("migrates auto-sync exclusions and persists them", func(t *testing.T) {
		var saved *config.Config
		s := &Server{
			cfg: &config.Config{
				Repos:                 []config.RepoEntry{{Path: migrationRepoPath}},
				AutoSyncExcludedRepos: []string{legacy, "unrelated"},
			},
			logWriter: io.Discard,
			save:      func(c *config.Config) error { saved = c; return nil },
		}
		s.migrateRepoState()

		want := []string{current, "unrelated"}
		if !slices.Equal(s.cfg.AutoSyncExcludedRepos, want) {
			t.Errorf("AutoSyncExcludedRepos = %v, want %v", s.cfg.AutoSyncExcludedRepos, want)
		}
		if saved == nil {
			t.Fatal("migrated exclusions were not persisted")
		}
	})

	// Rewriting pins is a config write on every startup, so it must happen
	// only when something actually changed.
	t.Run("does not save when no pin changes", func(t *testing.T) {
		saves := 0
		s := &Server{
			cfg: &config.Config{
				Repos:       []config.RepoEntry{{Path: migrationRepoPath}},
				PinnedRepos: []string{current},
			},
			logWriter: io.Discard,
			save:      func(*config.Config) error { saves++; return nil },
		}
		s.migrateRepoState()
		if saves != 0 {
			t.Errorf("save called %d times for an already-current pin list", saves)
		}
	})

	// A failed config write must not block startup.
	t.Run("tolerates a failing config save", func(t *testing.T) {
		s := &Server{
			cfg: &config.Config{
				Repos:       []config.RepoEntry{{Path: migrationRepoPath}},
				PinnedRepos: []string{legacy},
			},
			logWriter: io.Discard,
			save:      func(*config.Config) error { return errors.New("disk full") },
		}
		s.migrateRepoState()
	})
}

func TestMigratePinnedRepoIDs(t *testing.T) {
	legacy := git.LegacyPathToID(migrationRepoPath)
	current := git.PathToID(migrationRepoPath)
	paths := []string{migrationRepoPath}

	tests := []struct {
		name        string
		pinned      []string
		want        []string
		wantChanged bool
	}{
		{"legacy pin is rewritten", []string{legacy}, []string{current}, true},
		{"current pin is untouched", []string{current}, []string{current}, false},
		{"order is preserved", []string{"a", legacy, "b"}, []string{"a", current, "b"}, true},
		{"both forms collapse to one", []string{legacy, current}, []string{current}, true},
		// An unknown pin may belong to a repo the user has not re-added yet.
		{"unknown pin is kept", []string{"who-knows"}, []string{"who-knows"}, false},
		{"empty list", nil, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, changed := migratePinnedRepoIDs(tt.pinned, paths)
			if !slices.Equal(got, tt.want) {
				t.Errorf("migratePinnedRepoIDs() = %v, want %v", got, tt.want)
			}
			if changed != tt.wantChanged {
				t.Errorf("changed = %v, want %v", changed, tt.wantChanged)
			}
		})
	}
}

// Staging removes the legacy source, so the collision resolver cannot find it
// again after an interrupted run. If ownership is read only from the source,
// a crash between stage and publish leaves every candidate skipped and the
// staged payload unreachable forever.
func TestMigrateLegacyRepoIDsRecoversOwnershipFromAStagedFile(t *testing.T) {
	tail := strings.Repeat("z", 70)
	pathA, pathB := "/p1/"+tail, "/p2/"+tail
	legacy := git.LegacyPathToID(pathA)
	currentB := git.PathToID(pathB)

	dir := t.TempDir()
	f := securityStateFiles(dir)[0]
	src := filepath.Join(dir, f.name(legacy))
	writeStateJSON(t, src, map[string]any{"repoId": legacy, "repoPath": pathB, "m": "x"})

	// A run that stopped immediately after staging.
	stageForTest(t, f, pathB)

	if errs := migrateLegacyRepoIDs([]string{pathA, pathB}, f); len(errs) != 0 {
		t.Fatalf("migrateLegacyRepoIDs() = %v, want no errors", errs)
	}
	got := readStateJSON(t, filepath.Join(dir, f.name(currentB)))
	if got["m"] != "x" || got["repoId"] != currentB {
		t.Errorf("recovered payload = %v, want the staged state under %q", got, currentB)
	}
	assertNoStagingLeftovers(t, dir)
}

// One repository's destination is another's legacy source name. If the process
// stops after publishing A but before its staged file is removed, restart sees
// B's staged file next to what looks like B's source but is really A's
// published destination. Treating the source as authoritative there deletes
// B's only payload and then republishes A's state as B.
func TestMigrateLegacyRepoIDsSurvivesACrashAcrossOverlappingNamespaces(t *testing.T) {
	const pathA, pathB = "/foo@bar", "/foo~40bar"
	if git.PathToID(pathA) != git.LegacyPathToID(pathB) {
		t.Fatal("fixture no longer overlaps")
	}

	for _, order := range [][]string{{pathA, pathB}, {pathB, pathA}} {
		t.Run(fmt.Sprintf("order %v", order), func(t *testing.T) {
			dir := t.TempDir()
			f := securityStateFiles(dir)[0]
			for _, tc := range []struct{ path, owner string }{{pathA, "A"}, {pathB, "B"}} {
				writeStateJSON(t, filepath.Join(dir, f.name(git.LegacyPathToID(tc.path))),
					map[string]any{"repoId": git.LegacyPathToID(tc.path), "repoPath": tc.path, "owner": tc.owner})
			}

			// Stage both, publish A, then stop before A's staged file is gone.
			stageForTest(t, f, pathA)
			stageForTest(t, f, pathB)
			writeStateJSON(t, filepath.Join(dir, f.name(git.PathToID(pathA))),
				map[string]any{"repoId": git.PathToID(pathA), "repoPath": pathA, "owner": "A"})

			if errs := migrateLegacyRepoIDs(order, f); len(errs) != 0 {
				t.Fatalf("migrateLegacyRepoIDs() = %v, want no errors", errs)
			}
			for _, tc := range []struct{ path, owner string }{{pathA, "A"}, {pathB, "B"}} {
				got := readStateJSON(t, filepath.Join(dir, f.name(git.PathToID(tc.path))))
				if got["owner"] != tc.owner {
					t.Errorf("%s: owner = %v, want %q - state was crossed over or lost",
						tc.path, got["owner"], tc.owner)
				}
			}
			assertNoStagingLeftovers(t, dir)
		})
	}
}

// Pins are keyed by the same IDs as the state files, so they inherit the same
// collision hazard: a legacy ID claimed by more than one configured repository
// names no single current ID, and an unchanged repository's pin is already
// current and must never be rewritten to a longer path's hashed ID.
func TestMigratePinnedRepoIDsLeavesContestedPinsAlone(t *testing.T) {
	short := "/" + strings.Repeat("z", 64)
	long := "/p1/" + strings.Repeat("z", 70)
	shortID := git.PathToID(short)
	if git.LegacyPathToID(short) != shortID || git.LegacyPathToID(long) != shortID {
		t.Fatal("fixture is useless: the paths do not contest one legacy ID")
	}

	tail := strings.Repeat("y", 70)
	ambA, ambB := "/p1/"+tail, "/p2/"+tail
	ambLegacy := git.LegacyPathToID(ambA)
	if ambLegacy != git.LegacyPathToID(ambB) {
		t.Fatal("fixture is useless: the paths do not share a legacy ID")
	}

	tests := []struct {
		name        string
		pinned      []string
		repoPaths   []string
		want        []string
		wantChanged bool
	}{
		{
			name:      "an unchanged repo keeps its current pin",
			pinned:    []string{shortID},
			repoPaths: []string{short, long},
			want:      []string{shortID},
		},
		{
			name:      "an ambiguous legacy pin is preserved rather than guessed",
			pinned:    []string{ambLegacy},
			repoPaths: []string{ambA, ambB},
			want:      []string{ambLegacy},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, changed := migratePinnedRepoIDs(tt.pinned, tt.repoPaths)
			if changed != tt.wantChanged {
				t.Errorf("changed = %v, want %v", changed, tt.wantChanged)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("pins = %v, want %v", got, tt.want)
			}
		})
	}
}

// "fix-" is a filename prefix, not a separate namespace, so the two security
// file classes share one namespace: the scan destination for "/fix/foo@bar" is
// literally the legacy fix-state file name of "/foo~40bar". Migrating a class
// at a time lets the scan pass read that untouched fix-state file as an
// occupied destination and discard its own staged scan as stale, after which
// the fix pass moves the occupant away and the scan state is gone for good.
func TestMigrateLegacyRepoIDsStagesEveryFileClassTogether(t *testing.T) {
	const scanRepo, fixRepo = "/fix/foo@bar", "/foo~40bar"
	scan, fix := securityStateFiles("")[0], securityStateFiles("")[1]

	// The premise: one file name, two classes, two repositories.
	if scan.name(git.PathToID(scanRepo)) != fix.name(git.LegacyPathToID(fixRepo)) {
		t.Fatalf("fixture no longer overlaps: %q vs %q",
			scan.name(git.PathToID(scanRepo)), fix.name(git.LegacyPathToID(fixRepo)))
	}

	for _, order := range [][]string{{scanRepo, fixRepo}, {fixRepo, scanRepo}} {
		t.Run(fmt.Sprintf("order %v", order), func(t *testing.T) {
			dir := t.TempDir()
			files := securityStateFiles(dir)
			writeStateJSON(t, filepath.Join(dir, files[0].name(git.LegacyPathToID(scanRepo))),
				map[string]any{"repoId": git.LegacyPathToID(scanRepo), "repoPath": scanRepo, "owner": "scan"})
			writeStateJSON(t, filepath.Join(dir, files[1].name(git.LegacyPathToID(fixRepo))),
				map[string]any{"repoId": git.LegacyPathToID(fixRepo), "repoPath": fixRepo, "owner": "fix"})

			if errs := migrateLegacyRepoIDs(order, files...); len(errs) != 0 {
				t.Fatalf("migrateLegacyRepoIDs() = %v, want no errors", errs)
			}

			for _, tc := range []struct {
				f     repoStateFile
				repo  string
				owner string
			}{{files[0], scanRepo, "scan"}, {files[1], fixRepo, "fix"}} {
				dst := filepath.Join(dir, tc.f.name(git.PathToID(tc.repo)))
				got := readStateJSON(t, dst)
				if got["owner"] != tc.owner {
					t.Errorf("%s: owner = %v, want %q - state was crossed over or lost",
						dst, got["owner"], tc.owner)
				}
				if got["repoId"] != git.PathToID(tc.repo) {
					t.Errorf("%s: repoId = %v, want %q", dst, got["repoId"], git.PathToID(tc.repo))
				}
			}
			assertNoStagingLeftovers(t, dir)
		})
	}
}

// Source names collide across file classes too, not just within one. The scan
// source of "/fix/foo@bar" and the fix-state source of "/foo@bar" are both
// "fix-foo@bar.json". Resolving ownership only among repositories inside the
// current class lets whichever class runs first stage the other's payload and
// rewrite its embedded ID for the wrong repository, after which the fix-state
// recovery reads it as a different repository's work.
func TestMigrateLegacyRepoIDsResolvesOwnershipAcrossFileClasses(t *testing.T) {
	const scanRepo, fixRepo = "/fix/foo@bar", "/foo@bar"
	scan, fix := securityStateFiles("")[0], securityStateFiles("")[1]

	// The premise: one source file name, two classes, two repositories.
	contested := scan.name(git.LegacyPathToID(scanRepo))
	if contested != fix.name(git.LegacyPathToID(fixRepo)) {
		t.Fatalf("fixture no longer overlaps: %q vs %q", contested, fix.name(git.LegacyPathToID(fixRepo)))
	}

	for _, order := range [][]string{{scanRepo, fixRepo}, {fixRepo, scanRepo}} {
		t.Run(fmt.Sprintf("order %v", order), func(t *testing.T) {
			dir := t.TempDir()
			files := securityStateFiles(dir)
			// The file is the *fix* payload of "/foo@bar".
			writeStateJSON(t, filepath.Join(dir, contested), map[string]any{
				"repoId": git.LegacyPathToID(fixRepo), "repoPath": fixRepo, "owner": "fix",
			})

			if errs := migrateLegacyRepoIDs(order, files...); len(errs) != 0 {
				t.Fatalf("migrateLegacyRepoIDs() = %v, want no errors", errs)
			}

			dst := filepath.Join(dir, files[1].name(git.PathToID(fixRepo)))
			got := readStateJSON(t, dst)
			if got["owner"] != "fix" || got["repoPath"] != fixRepo {
				t.Errorf("%s: payload = %v, want the fix state of %q", dst, got, fixRepo)
			}
			if got["repoId"] != git.PathToID(fixRepo) {
				t.Errorf("%s: repoId = %v, want %q - staged by the wrong class",
					dst, got["repoId"], git.PathToID(fixRepo))
			}
			assertNoStagingLeftovers(t, dir)
		})
	}
}

// Deleting a repository removes its directory and its config entry but leaves
// its state files behind. A surviving long path can share the 64-byte legacy
// tail of one of those leftovers, and with only one configured claimant there
// is no collision to notice: the leftover would be adopted and rewritten under
// the surviving repository's ID, presenting a stranger's history as its own.
func TestMigrateLegacyRepoIDsIgnoresALeftoverFromARemovedRepo(t *testing.T) {
	tail := strings.Repeat("z", 70)
	configured, removed := "/p1/"+tail, "/p2/"+tail
	legacy := git.LegacyPathToID(configured)
	if legacy != git.LegacyPathToID(removed) {
		t.Fatal("fixture is useless: the paths do not share a legacy ID")
	}

	dir := t.TempDir()
	f := securityStateFiles(dir)[0]
	src := filepath.Join(dir, f.name(legacy))
	writeStateJSON(t, src, map[string]any{"repoId": legacy, "repoPath": removed, "m": "stranger"})

	// Only the surviving repository is configured, so nothing contests the name.
	if errs := migrateLegacyRepoIDs([]string{configured}, f); len(errs) != 0 {
		t.Fatalf("migrateLegacyRepoIDs() = %v, want no errors", errs)
	}

	if _, err := os.Stat(filepath.Join(dir, f.name(git.PathToID(configured)))); !os.IsNotExist(err) {
		t.Error("a removed repository's state was adopted by the surviving repository")
	}
	if got := readStateJSON(t, src); got["m"] != "stranger" || got["repoPath"] != removed {
		t.Errorf("the leftover was not left alone: %v", got)
	}
	assertNoStagingLeftovers(t, dir)
}

// A payload predating the recorded path has no ownership metadata to check, so
// a sole claimant is still the best answer available. Refusing to migrate it
// would strand exactly the state this migration exists to rescue.
func TestMigrateLegacyRepoIDsStillMigratesPayloadsWithoutARecordedPath(t *testing.T) {
	legacy := git.LegacyPathToID(migrationRepoPath)
	current := git.PathToID(migrationRepoPath)

	dir := t.TempDir()
	f := securityStateFiles(dir)[0]
	writeStateJSON(t, filepath.Join(dir, f.name(legacy)), map[string]any{"repoId": legacy, "m": "old"})

	if errs := migrateLegacyRepoIDs([]string{migrationRepoPath}, f); len(errs) != 0 {
		t.Fatalf("migrateLegacyRepoIDs() = %v, want no errors", errs)
	}
	got := readStateJSON(t, filepath.Join(dir, f.name(current)))
	if got["m"] != "old" || got["repoId"] != current {
		t.Errorf("payload = %v, want it migrated to %q", got, current)
	}
}

// Duplicate repository entries are explicitly supported (see
// internal/refresh/refresh.go, which serialises aliases of the same
// repository), so the same path can appear twice in the config. Two identical
// claims stage the same deterministic file twice: the first publish consumes
// it, the second finds nothing, and rollback restores only the legacy source,
// leaving the migration to fail identically on every startup.
func TestMigrateLegacyRepoIDsToleratesDuplicateRepoPaths(t *testing.T) {
	legacy := git.LegacyPathToID(migrationRepoPath)
	current := git.PathToID(migrationRepoPath)

	dir := t.TempDir()
	f := securityStateFiles(dir)[0]
	writeStateJSON(t, filepath.Join(dir, f.name(legacy)), map[string]any{"repoId": legacy, "m": "keep"})

	paths := []string{migrationRepoPath, migrationRepoPath}
	if errs := migrateLegacyRepoIDs(paths, f); len(errs) != 0 {
		t.Fatalf("migrateLegacyRepoIDs() = %v, want no errors", errs)
	}
	got := readStateJSON(t, filepath.Join(dir, f.name(current)))
	if got["m"] != "keep" || got["repoId"] != current {
		t.Errorf("payload = %v, want it migrated to %q", got, current)
	}
	assertNoStagingLeftovers(t, dir)
}

// The migration only runs at construction time, so an ordering slip between
// migrateRepoState and the stores it rewrites turns the whole pass into a
// silent no-op. Exercise it through the real constructor rather than by
// calling migrateRepoState on a hand-built Server.
func TestNewWithDepsMigratesNotificationRepoIDs(t *testing.T) {
	legacy := git.LegacyPathToID(migrationRepoPath)
	current := git.PathToID(migrationRepoPath)

	dir := t.TempDir()
	seed := notification.NewStore(dir)
	n := notification.New(notification.EventRefreshComplete, notification.SeverityInfo, "seeded")
	n.RepoID = legacy
	if err := seed.Add(n); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{Repos: []config.RepoEntry{{Path: migrationRepoPath}}}
	s := NewWithDeps(cfg, nil, nil, func(*config.Config) error { return nil },
		WithPluginDirs(dir, dir), WithSessionDir(t.TempDir()), WithSecurityDir(t.TempDir()))
	_ = s

	items, _, err := notification.NewStore(dir).List(notification.ListFilter{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("got %d notifications, want 1", len(items))
	}
	if items[0].RepoID != current {
		t.Errorf("RepoID = %q, want %q", items[0].RepoID, current)
	}
}

// Rollback and overlapping namespaces interact: a repository's source name can
// be another repository's live destination. After a crash that left A
// published, A is dropped on the retry, so restoring B onto its own source
// name would rename straight over A's live state.
func TestMigrateLegacyRepoIDsDoesNotRestoreOntoALiveDestination(t *testing.T) {
	const pathA, pathB = "/foo@bar", "/foo~40bar"
	if git.PathToID(pathA) != git.LegacyPathToID(pathB) {
		t.Fatal("fixture no longer overlaps")
	}

	dir := t.TempDir()
	f := securityStateFiles(dir)[0]
	for _, tc := range []struct{ path, owner string }{{pathA, "A"}, {pathB, "B"}} {
		writeStateJSON(t, filepath.Join(dir, f.name(git.LegacyPathToID(tc.path))),
			map[string]any{"repoId": git.LegacyPathToID(tc.path), "repoPath": tc.path, "owner": tc.owner})
	}
	// Crash state: both staged, A already published.
	for _, p := range []string{pathA, pathB} {
		stageForTest(t, f, p)
	}
	writeStateJSON(t, filepath.Join(dir, f.name(git.PathToID(pathA))),
		map[string]any{"repoId": git.PathToID(pathA), "repoPath": pathA, "owner": "A"})

	// Make B's publish fail at the atomic write by occupying the temporary
	// name it writes through.
	if err := os.Mkdir(filepath.Join(dir, f.name(git.PathToID(pathB))+".tmp"), 0o755); err != nil {
		t.Fatal(err)
	}

	if errs := migrateLegacyRepoIDs([]string{pathA, pathB}, f); len(errs) == 0 {
		t.Fatal("migrateLegacyRepoIDs() = nil, want a publish failure")
	}

	got := readStateJSON(t, filepath.Join(dir, f.name(git.PathToID(pathA))))
	if got["owner"] != "A" {
		t.Errorf("A's live state = %v, want owner \"A\" - rollback overwrote it", got["owner"])
	}
	// B's payload must survive somewhere the next startup can find it: the
	// deterministic staging name is exactly that place.
	staged, exists, err := readIfExists(f.stagingPath(git.LegacyPathToID(pathB)))
	if err != nil || !exists {
		t.Fatalf("B's staged state was not preserved for retry (exists=%v, err=%v)", exists, err)
	}
	if owner, _ := readEmbeddedString(staged, "repoPath"); owner != pathB {
		t.Errorf("staged payload records %q, want %q", owner, pathB)
	}
}

// Sessions written by Store.Append carry no repo_path, so migration cannot
// rely on one already being there. It instead stamps the owning path as it
// publishes, which is what makes a migrated file distinguishable afterwards:
// with overlapping namespaces A's destination lands on B's legacy name, and
// without that stamp a later startup would take it for B's source.
func TestMigrateLegacyRepoIDsRecordsOwnershipForIDOnlyPayloads(t *testing.T) {
	const pathA, pathB = "/foo@bar", "/foo~40bar"
	if git.PathToID(pathA) != git.LegacyPathToID(pathB) {
		t.Fatal("fixture no longer overlaps")
	}

	dir := t.TempDir()
	f := sessionStateFiles(dir)[0]
	// Only A has state, so B's missing destination offers no corroboration.
	writeStateJSON(t, filepath.Join(dir, f.name(git.LegacyPathToID(pathA))),
		map[string]any{"repo_id": git.LegacyPathToID(pathA), "owner": pathA})

	if errs := migrateLegacyRepoIDs([]string{pathA, pathB}, f); len(errs) != 0 {
		t.Fatalf("first migration = %v, want no errors", errs)
	}
	dst := filepath.Join(dir, f.name(git.PathToID(pathA)))
	if got := readStateJSON(t, dst); got["repo_path"] != pathA {
		t.Fatalf("repo_path = %v, want %q - the destination is not self-identifying", got["repo_path"], pathA)
	}

	// The second startup must leave it alone rather than adopting it for B.
	if errs := migrateLegacyRepoIDs([]string{pathA, pathB}, f); len(errs) != 0 {
		t.Fatalf("second migration = %v, want no errors", errs)
	}
	got := readStateJSON(t, dst)
	if got["owner"] != pathA || got["repo_id"] != git.PathToID(pathA) {
		t.Errorf("A's session = %v, want it untouched - it was taken over by B", got)
	}
	if exists, _ := fileExists(filepath.Join(dir, f.name(git.PathToID(pathB)))); exists {
		t.Error("A's session was republished under B's ID")
	}
	assertNoStagingLeftovers(t, dir)
}

// Loose ID references face the same hazard: one repository's legacy ID can be
// another's current ID, and rewriting it would repoint a valid reference at
// the wrong repository.
func TestUnambiguousIDMappingSkipsKeysThatAreAlreadyCurrentIDs(t *testing.T) {
	const pathA, pathB = "/foo@bar", "/foo~40bar"
	currentA := git.PathToID(pathA)
	if currentA != git.LegacyPathToID(pathB) {
		t.Fatal("fixture no longer overlaps")
	}
	if got, ok := unambiguousIDMapping([]string{pathA, pathB})[currentA]; ok {
		t.Errorf("mapping[%q] = %q, want no entry: it is already %s's current ID", currentA, got, pathA)
	}
}

// An occupied destination is only authoritative if it belongs to this
// repository. Deleting a removed repository leaves its state file behind, and
// that leftover can sit exactly on a surviving repository's new destination
// name - dropping the staged payload there discards live state and keeps a
// dead one.
func TestMigrateLegacyRepoIDsDoesNotDropStateOntoAForeignDestination(t *testing.T) {
	const configured, removed = "/foo@bar", "/foo~40bar"
	if git.PathToID(configured) != git.LegacyPathToID(removed) {
		t.Fatal("fixture no longer overlaps")
	}

	tests := []struct {
		name     string
		occupant map[string]any
		wantErr  bool
	}{
		{
			name:     "stamped with another repository",
			occupant: map[string]any{"repoId": git.PathToID(configured), "repoPath": removed, "owner": "dead"},
			wantErr:  true,
		},
		{
			// An unstamped occupant is indistinguishable from this
			// repository's own post-upgrade state, so it is treated as ours:
			// see destinationBelongsTo. The staged payload is still not lost -
			// it is dropped only because the destination already holds current
			// state under this ID, which is the pre-existing contract.
			name:     "no recorded path at all",
			occupant: map[string]any{"repoId": git.PathToID(configured), "owner": "dead"},
			wantErr:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			f := securityStateFiles(dir)[0]
			src := filepath.Join(dir, f.name(git.LegacyPathToID(configured)))
			writeStateJSON(t, src, map[string]any{"repoId": git.LegacyPathToID(configured), "owner": "live"})
			writeStateJSON(t, filepath.Join(dir, f.name(git.PathToID(configured))), tt.occupant)

			errs := migrateLegacyRepoIDs([]string{configured}, f)
			if (len(errs) != 0) != tt.wantErr {
				t.Fatalf("migrateLegacyRepoIDs() = %v, want an error: %v", errs, tt.wantErr)
			}
			if got := readStateJSON(t, filepath.Join(dir, f.name(git.PathToID(configured)))); got["owner"] != "dead" {
				t.Errorf("occupant = %v, want it preserved", got["owner"])
			}
			if !tt.wantErr {
				return
			}

			// The live payload must still be findable, either where it started
			// or under its deterministic staging name.
			for _, p := range []string{src, f.stagingPath(git.LegacyPathToID(configured))} {
				if data, exists, err := readIfExists(p); err == nil && exists {
					if owner, _ := readEmbeddedString(data, "owner"); owner == "live" {
						return
					}
				}
			}
			t.Error("the configured repository's state was discarded in favour of a removed repository's leftover")
		})
	}
}

// A payload of literal "null" decodes into a nil map, which must not be
// written to: a panic here crashes daemon startup outright.
func TestRewriteRejectsANullPayload(t *testing.T) {
	f := securityStateFiles(t.TempDir())[0]
	if _, err := f.rewrite([]byte("null"), "current", "/repo"); err == nil {
		t.Error("rewrite(null) = nil error, want a rejection")
	}
}

// stageForTest runs the staging pass for one repository, so a test can
// simulate a process that stopped between staging and publishing.
func stageForTest(t *testing.T, f repoStateFile, repo string) {
	t.Helper()
	c := claim{f: f, repo: repo, legacy: git.LegacyPathToID(repo), current: git.PathToID(repo)}
	src, err := attribute([]claim{c}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if src.at == "" {
		t.Fatalf("no legacy source to stage for %q", repo)
	}
	if _, err := c.stage(src); err != nil {
		t.Fatal(err)
	}
}

// A session written by the normal runtime path must record its repository
// path. The whole session API is keyed by ID alone, so without the stamp an
// "unstamped" file no longer proves "written by a version that predates the
// migration" -- and where the legacy and current ID namespaces overlap, one
// repository's live session is exactly another repository's legacy source
// name. The migration then adopts it and carries it off, with no crash and no
// error: the owner loses its history and the neighbour gains one it never had.
//
// The scan and fix stores already stamp on write; sessions were the only class
// that did not.
func TestMigrateLegacyRepoIDsLeavesALiveSessionAlone(t *testing.T) {
	const pathA, pathB = "/foo@bar", "/foo~40bar"
	if git.PathToID(pathA) != git.LegacyPathToID(pathB) {
		t.Fatal("fixture no longer overlaps")
	}
	dir := t.TempDir()
	f := sessionStateFiles(dir)[0]

	store := session.NewStoreWithDir(dir, 1)
	if err := store.Append(git.PathToID(pathA), pathA, session.SessionEntry{Command: "echo hi"}); err != nil {
		t.Fatal(err)
	}
	live := filepath.Join(dir, f.name(git.PathToID(pathA)))

	if errs := migrateLegacyRepoIDs([]string{pathA, pathB}, f); len(errs) != 0 {
		t.Fatalf("migrateLegacyRepoIDs() = %v, want no errors", errs)
	}

	got := readStateJSON(t, live)
	if got[f.pathKey] != pathA {
		t.Errorf("live session = %v, want it left in place and owned by %q", got, pathA)
	}
	if _, exists, err := readIfExists(filepath.Join(dir, f.name(git.PathToID(pathB)))); err != nil {
		t.Fatal(err)
	} else if exists {
		t.Errorf("%s acquired a session it never had", pathB)
	}
	assertNoStagingLeftovers(t, dir)
}

// Legacy IDs only rewrite "/" and ".", so a Windows repository path keeps its
// drive colon and backslashes and cannot be a file name on Windows. Statting
// one there answers ERROR_INVALID_NAME, which Go does not map to
// fs.ErrNotExist, so before this was handled it surfaced as errUnreadable and
// aborted the entire namespace -- on Windows, at every single startup.
//
// The name is legal on Linux, which is what lets this run anywhere: with the
// Windows rule in force the claim must be treated as absent, and crucially
// that must not stop the rest of the namespace from migrating.
func TestMigrateLegacyRepoIDsSkipsNamesWindowsCannotStore(t *testing.T) {
	const windowsPath = `C:\src\repo`
	legacy := git.LegacyPathToID(windowsPath)
	if !strings.ContainsAny(legacy, `:\`) {
		t.Fatalf("fixture no longer exercises a reserved name: %q", legacy)
	}

	restore := reservedFilenameChars
	reservedFilenameChars = "<>:\"/\\|?*\x00"
	t.Cleanup(func() { reservedFilenameChars = restore })

	dir := t.TempDir()
	f := sessionStateFiles(dir)[0]
	normal := migrationRepoPath

	writeStateJSON(t, filepath.Join(dir, f.name(legacy)), map[string]any{"marker": "windows"})
	writeStateJSON(t, filepath.Join(dir, f.name(git.LegacyPathToID(normal))), map[string]any{"marker": "normal"})

	if errs := migrateLegacyRepoIDs([]string{windowsPath, normal}, f); len(errs) != 0 {
		t.Fatalf("migrateLegacyRepoIDs() = %v, want no errors", errs)
	}

	// The unrepresentable claim is inert: nothing consumed, nothing created.
	if _, exists, err := readIfExists(filepath.Join(dir, f.name(legacy))); err != nil {
		t.Fatal(err)
	} else if !exists {
		t.Error("the legacy file was consumed, but on Windows it could never have been read")
	}
	if _, exists, err := readIfExists(filepath.Join(dir, f.name(git.PathToID(windowsPath)))); err != nil {
		t.Fatal(err)
	} else if exists {
		t.Error("a destination was published from a source Windows cannot open")
	}

	// The rest of the namespace still migrates, which is the whole point.
	got := readStateJSON(t, filepath.Join(dir, f.name(git.PathToID(normal))))
	if got["marker"] != "normal" {
		t.Errorf("neighbouring repository = %v, want it migrated", got)
	}
	assertNoStagingLeftovers(t, dir)
}

// migration touches -- sessions, the security store and the runes directory
// that holds notifications -- to the developer's real config directory. The
// migration renames and deletes state files, so it must not run from a test
// that has not isolated all three: `go test` would mutate live state, and
// tests would interfere with one another through a shared filesystem.
//
// A partial override is the interesting case, and the reason this is a table:
// it does not make the migration safe, it only moves the damage to whichever
// store still points at the real directory.
//
// Pins are the observable proxy: they migrate from config alone, with no
// filesystem involvement, so this asserts the gate without going near a real
// state directory.
func TestNewWithDepsMigratesOnlyWithIsolatedDirs(t *testing.T) {
	legacy := git.LegacyPathToID(migrationRepoPath)
	current := git.PathToID(migrationRepoPath)
	if legacy == current {
		t.Fatal("fixture no longer changes the ID")
	}

	for _, tc := range []struct {
		name    string
		session bool
		securit bool
		runes   bool
		want    string
	}{
		{"no overrides at all", false, false, false, legacy},
		{"only the session dir is isolated", true, false, false, legacy},
		{"only the security dir is isolated", false, true, false, legacy},
		{"only the runes dir is isolated", false, false, true, legacy},
		{"the runes dir is still shared", true, true, false, legacy},
		{"the security store is still shared", true, false, true, legacy},
		{"the session store is still shared", false, true, true, legacy},
		{"every store is isolated", true, true, true, current},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.Config{
				Repos:       []config.RepoEntry{{Path: migrationRepoPath}},
				PinnedRepos: []string{legacy},
			}
			var opts []TestOption
			if tc.session {
				opts = append(opts, WithSessionDir(t.TempDir()))
			}
			if tc.securit {
				opts = append(opts, WithSecurityDir(t.TempDir()))
			}
			if tc.runes {
				opts = append(opts, WithPluginDirs(t.TempDir(), t.TempDir()))
			}
			_ = NewWithDeps(cfg, nil, nil, func(*config.Config) error { return nil }, opts...)

			if got := cfg.PinnedRepos[0]; got != tc.want {
				t.Errorf("PinnedRepos[0] = %q, want %q", got, tc.want)
			}
		})
	}
}
