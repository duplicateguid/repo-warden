package git

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// PathToID
// ---------------------------------------------------------------------------

func TestPathToID(t *testing.T) {
	tests := []struct {
		name string
		path string
		want string
	}{
		{"typical path", "/home/user/repo", "home-user-repo"},
		{"dots in path", "/a/b.c/d", "a-b-c-d"},
		{"empty string", "", ""},
		{"only slashes and dots", "/./.", ""},
		// Truncation keeps the trailing, most specific part of the path and
		// appends a digest of the full ID so long paths cannot collide.
		{"long path truncated to 64", "/" + strings.Repeat("a", 100), strings.Repeat("a", 31) + "-2816597888e4a0d3a36b82b83316ab32"},
		{"no leading dash", "relative/path", "relative-path"},
		{"preserves invalid utf8 bytes", "/a\x80/b\x81", "a~80-b~81"},
		// A Windows path must not leave a drive colon or backslash in the ID:
		// the ID travels through a URL path segment, so either character makes
		// every per-repository endpoint unroutable.
		{"windows path", `C:\git\MyApp`, "C~3A~5Cgit~5CMyApp"},
		{"windows worktree path", `C:\git\worktrees\feature`, "C~3A~5Cgit~5Cworktrees~5Cfeature"},
		// Characters that are legal in a path but that encodeURIComponent
		// would percent-escape must not survive into the ID.
		{"at sign", `C:\src\foo@bar`, "C~3A~5Csrc~5Cfoo~40bar"},
		{"other reserved characters", `/a&b+c;d=e$f,g`, "a~26b~2Bc~3Bd~3De~24f~2Cg"},
		{"space", "/my repo", "my~20repo"},
		{"escape marker is itself escaped", "/a~b", "a~7Eb"},
		// "_" is common in repository paths and is left literal on purpose:
		// IDs are durable storage keys, so every character added to the
		// escaped set orphans state for the paths that contain it.
		{"underscore stays literal", "/my_repo", "my_repo"},
		{"non-ascii is escaped byte-wise", "/caf\u00e9", "caf~C3~A9"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := PathToID(tt.path)
			if got != tt.want {
				t.Errorf("PathToID(%q) = %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}

// ":" and "\" are ordinary filename bytes on POSIX, so they must be escaped
// rather than collapsed to a dash. Collapsing them made "/tmp/a:b" and
// "/tmp/a/b" share an ID, which routed one repository's requests to the other.
func TestPathToIDDoesNotCollapsePosixFilenameBytes(t *testing.T) {
	tests := []struct{ a, b string }{
		{"/tmp/a:b", "/tmp/a/b"},
		{`/tmp/a\b`, "/tmp/a/b"},
		{"/tmp/a:b", `/tmp/a\b`},
	}
	for _, tt := range tests {
		if got, other := PathToID(tt.a), PathToID(tt.b); got == other {
			t.Errorf("PathToID(%q) and PathToID(%q) both = %q", tt.a, tt.b, got)
		}
	}
	// The escapes must still leave the ID safe to put in a URL path segment.
	for _, p := range []string{"/tmp/a:b", `/tmp/a\b`, `C:\git\MyApp`} {
		id := PathToID(p)
		if escaped := encodeURIComponent(id); escaped != id {
			t.Errorf("PathToID(%q) = %q, which encodeURIComponent escapes to %q", p, id, escaped)
		}
	}
}

// Truncation must not split a "~XX" escape, and must keep distinct paths
// distinct. Before the digest suffix, "/x@" + 62*"a" and "/40" + 62*"a"
// produced tails differing only by the dropped "~" and collided, which made
// findRepoByID route both to whichever repo happened to be configured first.
func TestPathToIDTruncationDoesNotCollide(t *testing.T) {
	tail := strings.Repeat("a", 62)
	a, b := PathToID("/x@"+tail), PathToID("/40"+tail)
	if a == b {
		t.Fatalf("PathToID collided across a truncation boundary: both = %q", a)
	}
	for _, id := range []string{a, b} {
		if len(id) > 64 {
			t.Errorf("PathToID = %q, length %d exceeds the 64-byte cap", id, len(id))
		}
		if escaped := encodeURIComponent(id); escaped != id {
			t.Errorf("truncated ID %q is escaped by encodeURIComponent to %q", id, escaped)
		}
		// A dangling escape marker or a stray hex pair means the cut landed
		// inside a token.
		if i := strings.IndexByte(id, idEscapeByte); i >= 0 && i+2 >= len(id) {
			t.Errorf("truncated ID %q ends in a partial escape", id)
		}
	}
}

// The digest suffix is the only thing separating two paths whose surviving
// tails are identical, so it must be wide enough that such pairs cannot be
// found by search. These two inputs are a real collision found against the
// earlier 8-hex-character (32-bit) suffix: both produced
// "aaa...aaa-609a1509", which made findRepoByID route them to the same
// repository.
func TestPathToIDTruncationResistsBirthdaySearch(t *testing.T) {
	tail := strings.Repeat("a", 70)
	tests := []struct {
		name string
		a, b string
	}{
		{"known 32-bit collision", "/prefix33273/" + tail, "/prefix58725/" + tail},
		{"adjacent prefixes", "/p0/" + tail, "/p1/" + tail},
		{"differing prefix length", "/prefix/" + tail, "/prefixprefix/" + tail},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, b := PathToID(tt.a), PathToID(tt.b)
			if a == b {
				t.Fatalf("PathToID(%q) and PathToID(%q) both = %q", tt.a, tt.b, a)
			}
			for _, id := range []string{a, b} {
				if len(id) > 64 {
					t.Errorf("PathToID = %q, length %d exceeds the 64-byte cap", id, len(id))
				}
			}
		})
	}
}

// The disambiguator must stay at least 128 bits wide. Narrowing it is what
// made the collision above reachable, and the failure is silent at runtime.
func TestPathToIDDigestIsAtLeast128Bits(t *testing.T) {
	if idHashLen < 32 {
		t.Errorf("idHashLen = %d hex characters (%d bits), want at least 32 (128 bits)",
			idHashLen, idHashLen*4)
	}
}

// Truncation must stay deterministic and remain a function of the whole path,
// so that two long paths sharing a suffix keep separate IDs.
func TestPathToIDTruncationIsStableAndSuffixSensitive(t *testing.T) {
	long := "/home/user/" + strings.Repeat("deep/", 30) + "repo"
	if PathToID(long) != PathToID(long) {
		t.Error("PathToID is not deterministic for a truncated path")
	}
	if len(PathToID(long)) > 64 {
		t.Errorf("PathToID = %q, longer than the 64-byte cap", PathToID(long))
	}
	other := "/var/lib/" + strings.Repeat("deep/", 30) + "repo"
	if PathToID(long) == PathToID(other) {
		t.Error("two long paths differing only in their prefix share an ID")
	}
}

// IDs are durable storage keys, so a path made only of safe characters must
// keep the same ID from one release to the next.
func TestPathToIDIsStableForPlainPaths(t *testing.T) {
	tests := []struct{ path, want string }{
		{"/home/user/repo", "home-user-repo"},
		{"/home/user/my_repo", "home-user-my_repo"},
		{"/home/user/repo-name", "home-user-repo-name"},
	}
	for _, tt := range tests {
		if got := PathToID(tt.path); got != tt.want {
			t.Errorf("PathToID(%q) = %q, want %q", tt.path, got, tt.want)
		}
	}
}

// An ID is put into a URL path segment by the frontend with
// encodeURIComponent. If that escapes anything, Go keeps the non-canonical
// escape in URL.RawPath, chi routes on it, and the handler compares an escaped
// string against an unescaped one — a 404. So the round-trip must be identity.
func TestPathToIDSurvivesURLRoundTrip(t *testing.T) {
	paths := []string{
		`C:\git\MyApp`,
		`C:\src\foo@bar`,
		`C:\Users\dev\my repo (copy)`,
		`/home/user/a&b+c;d=e$f,g`,
		"/home/user/caf\u00e9",
		"/a\x80/b\x81",
		"/" + strings.Repeat("wea@ther", 20),
	}

	for _, p := range paths {
		id := PathToID(p)
		if escaped := encodeURIComponent(id); escaped != id {
			t.Errorf("PathToID(%q) = %q, which encodeURIComponent escapes to %q", p, id, escaped)
		}
	}
}

// encodeURIComponent mirrors the JavaScript function the frontend uses to place
// a repository ID into a URL path segment. It escapes everything outside
// A-Z a-z 0-9 - _ . ! ~ * ' ( ), which is a strictly larger set than Go's
// url.PathEscape: notably "@", "&", "+", ";", "=", "$" and "," are legal in a
// path segment yet still escaped here, and those are exactly the characters
// that produce a non-canonical RawPath.
func encodeURIComponent(s string) string {
	const unreserved = "-_.!~*'()"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		isAlnum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if isAlnum || strings.IndexByte(unreserved, c) >= 0 {
			_ = b.WriteByte(c)
			continue
		}
		_, _ = fmt.Fprintf(&b, "%%%02X", c)
	}
	return b.String()
}

func TestCanonicalRepoKey_SymlinkAliasesMatch(t *testing.T) {
	tmp := t.TempDir()
	real := filepath.Join(tmp, "real")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(tmp, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}

	// Neither path is a git repo, so CanonicalRepoKey falls back to the resolved
	// absolute path. The symlink alias must collapse to the same key as the real
	// directory so callers serialize mutating work on them.
	if got, want := CanonicalRepoKey(t.Context(), link), CanonicalRepoKey(t.Context(), real); got != want {
		t.Fatalf("alias key = %q, want %q", got, want)
	}
}

// TestCanonicalRepoKey_LinkedWorktreeMatchesMain exercises the successful
// `git rev-parse --git-common-dir` branch: a linked worktree and its main
// checkout share one .git directory, so CanonicalRepoKey must return the same
// key for both, which is the core safety guarantee callers rely on to
// serialize concurrent mutations across worktree aliases.
func TestCanonicalRepoKey_LinkedWorktreeMatchesMain(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not available")
	}

	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}

	runIsolatedGit(t, repo, "init", "-q", "-b", "main")
	runIsolatedGit(t, repo, "config", "user.email", "test@example.com")
	runIsolatedGit(t, repo, "config", "user.name", "Test User")

	filePath := filepath.Join(repo, "file.txt")
	if err := os.WriteFile(filePath, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	runIsolatedGit(t, repo, "add", "file.txt")
	runIsolatedGit(t, repo, "commit", "-q", "-m", "initial commit")

	worktreeDir := filepath.Join(root, "wt")
	runIsolatedGit(t, repo, "worktree", "add", "-q", worktreeDir, "-b", "feature-wt")

	mainKey := CanonicalRepoKey(t.Context(), repo)
	worktreeKey := CanonicalRepoKey(t.Context(), worktreeDir)
	if mainKey != worktreeKey {
		t.Fatalf("linked worktree key = %q, want %q (main repo key)", worktreeKey, mainKey)
	}
}

func TestCanonicalRepoKey_DistinctPathsDiffer(t *testing.T) {
	tmp := t.TempDir()
	a := filepath.Join(tmp, "a")
	b := filepath.Join(tmp, "b")
	for _, d := range []string{a, b} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if CanonicalRepoKey(t.Context(), a) == CanonicalRepoKey(t.Context(), b) {
		t.Fatal("distinct paths collapsed to the same key")
	}
}
