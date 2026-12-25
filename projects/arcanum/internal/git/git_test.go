package git

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// mockRunner lets tests supply canned responses keyed by "repoPath arg1 arg2 …".
type mockRunner struct {
	responses map[string]struct {
		output string
		err    error
	}
}

func (m *mockRunner) Run(repoPath string, args ...string) (string, error) {
	key := strings.Join(append([]string{repoPath}, args...), " ")
	if resp, ok := m.responses[key]; ok {
		return resp.output, resp.err
	}
	return "", fmt.Errorf("unexpected call: %s", key)
}

type resp struct {
	output string
	err    error
}

func newMock(entries map[string]resp) *mockRunner {
	m := &mockRunner{responses: make(map[string]struct {
		output string
		err    error
	})}
	for k, v := range entries {
		m.responses[k] = struct {
			output string
			err    error
		}{v.output, v.err}
	}
	return m
}

// useMock installs a mock runner and restores the real one on cleanup.
func useMock(t *testing.T, m *mockRunner) {
	t.Helper()
	SetRunner(m)
	t.Cleanup(func() { SetRunner(execRunner{}) })
}

func TestDefaultRunner(t *testing.T) {
	if DefaultRunner() == nil {
		t.Fatal("expected default runner")
	}
}

func TestGetRepoFullName(t *testing.T) {
	tests := []struct {
		name   string
		remote string
		err    error
		want   string
	}{
		{name: "ssh", remote: "git@github.com:owner/repo.git", want: "owner/repo"},
		{name: "ssh without suffix", remote: "git@github.com:owner/repo", want: "owner/repo"},
		{name: "https", remote: "https://github.com/owner/repo.git", want: "owner/repo"},
		{name: "https without suffix", remote: "https://github.com/owner/repo", want: "owner/repo"},
		{name: "non github", remote: "https://example.com/owner/repo.git", want: ""},
		{name: "runner error", err: fmt.Errorf("no remote"), want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoPath := "/repo-" + strings.ReplaceAll(tc.name, " ", "-")
			useMock(t, newMock(map[string]resp{
				repoPath + " remote get-url origin": {output: tc.remote, err: tc.err},
			}))
			if got := GetRepoFullName(repoPath); got != tc.want {
				t.Fatalf("GetRepoFullName() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSetRemoteURL(t *testing.T) {
	tests := []struct {
		name    string
		output  string
		err     error
		wantErr bool
	}{
		{name: "success"},
		{name: "runner error includes output", output: "fatal: no such remote", err: fmt.Errorf("exit 2"), wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoPath := "/repo-" + strings.ReplaceAll(tc.name, " ", "-")
			useMock(t, newMock(map[string]resp{
				repoPath + " remote set-url origin git@github.com:owner/repo.git": {output: tc.output, err: tc.err},
			}))
			err := SetRemoteURL(repoPath, remoteOrigin, "git@github.com:owner/repo.git")
			if tc.wantErr && err == nil {
				t.Fatal("expected error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.output != "" && err != nil && !strings.Contains(err.Error(), tc.output) {
				t.Fatalf("error %q does not contain %q", err.Error(), tc.output)
			}
		})
	}
}

func TestSwitchOriginToSSH(t *testing.T) {
	tests := []struct {
		name    string
		remote  string
		getErr  error
		setErr  error
		want    string
		wantErr string
	}{
		{name: "converts https", remote: "https://github.com/owner/repo.git", want: "git@github.com:owner/repo.git"},
		{name: "already ssh", remote: "git@github.com:owner/repo.git", wantErr: "already using SSH"},
		{name: "unknown protocol", remote: "file:///repo.git", wantErr: "unrecognized remote"},
		{name: "get error", getErr: fmt.Errorf("no remote"), wantErr: "getting remote URL"},
		{name: "set error", remote: "https://github.com/owner/repo.git", setErr: fmt.Errorf("denied"), wantErr: "setting remote URL"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoPath := "/repo-" + strings.ReplaceAll(tc.name, " ", "-")
			entries := map[string]resp{
				repoPath + " remote get-url origin": {output: tc.remote, err: tc.getErr},
			}
			if tc.remote == "https://github.com/owner/repo.git" && tc.getErr == nil {
				entries[repoPath+" remote set-url origin git@github.com:owner/repo.git"] = resp{err: tc.setErr}
			}
			useMock(t, newMock(entries))
			got, err := SwitchOriginToSSH(repoPath)
			if tc.wantErr != "" {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error %q does not contain %q", err.Error(), tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("SwitchOriginToSSH() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDefaultResolveRepoVersionReadsFile(t *testing.T) {
	dir := t.TempDir()
	versionPath := filepath.Join(dir, versionFileName)
	data := []byte("major: 1\nminor: 2\npatch: 3\n")
	if err := os.WriteFile(versionPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := defaultResolveRepoVersion(dir); got != "1.2.3" {
		t.Fatalf("defaultResolveRepoVersion() = %q, want 1.2.3", got)
	}
}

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
// "/tmp/a/b" share an ID, which routed one repository's requests to the other
// and let one repository's legacy state file be mistaken for the other's
// migration destination.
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
// repository and let the ID migration discard one repository's state as an
// already-occupied destination.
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

// LegacyPathToID must keep reproducing the pre-escaping format exactly: it is
// only used to find state persisted under the old key, so any drift silently
// orphans that state instead of migrating it.
func TestLegacyPathToID(t *testing.T) {
	tests := []struct {
		name string
		path string
		want string
	}{
		{"typical path", "/home/user/repo", "home-user-repo"},
		// The released version mapped only "/" and "." — backslash and colon
		// were left literal, and existing Windows keys contain them.
		{"windows path keeps backslash and colon", `C:\git\MyApp`, `C:\git\MyApp`},
		{"posix path with a backslash", `/a\b`, `a\b`},
		{"posix path with a colon", "/a:b", "a:b"},
		{"space was left literal", "/my repo", "my repo"},
		{"non-ascii was left literal", "/caf\u00e9", "caf\u00e9"},
		{"at sign was left literal", `C:\src\foo@bar`, `C:\src\foo@bar`},
		{"long path truncated to 64", "/" + strings.Repeat("a", 100), strings.Repeat("a", 64)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := LegacyPathToID(tt.path); got != tt.want {
				t.Errorf("LegacyPathToID(%q) = %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}

// Paths made only of characters that were already safe must keep their ID, so
// the overwhelming majority of installs need no migration at all.
func TestPathToIDIsStableForPlainPaths(t *testing.T) {
	paths := []string{
		"/home/user/repo",
		"/home/user/my_repo",
		"/home/user/repo-name",
	}
	for _, p := range paths {
		if got, want := PathToID(p), LegacyPathToID(p); got != want {
			t.Errorf("PathToID(%q) = %q, want it unchanged from the legacy %q", p, got, want)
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

// ---------------------------------------------------------------------------
// timeAgo
// ---------------------------------------------------------------------------

func TestTimeAgo(t *testing.T) {
	tests := []struct {
		name   string
		offset time.Duration
		want   string
	}{
		{"zero", 0, "just now"},
		{"30s", 30 * time.Second, "just now"},
		{"1m", 1 * time.Minute, "1m ago"},
		{"5m", 5 * time.Minute, "5m ago"},
		{"1h", 1 * time.Hour, "1h ago"},
		{"3h", 3 * time.Hour, "3h ago"},
		{"1d", 24 * time.Hour, "1d ago"},
		{"3d", 3 * 24 * time.Hour, "3d ago"},
		{"1w", 7 * 24 * time.Hour, "1w ago"},
		{"3w", 3 * 7 * 24 * time.Hour, "3w ago"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Add a small buffer so we don't land exactly on a boundary.
			got := timeAgo(time.Now().Add(-tt.offset - 500*time.Millisecond))
			if got != tt.want {
				t.Errorf("timeAgo(-%v) = %q, want %q", tt.offset, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// countUncommitted
// ---------------------------------------------------------------------------

func TestCountUncommitted(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  int
	}{
		{"empty", "", 0},
		{"single line", "M  file.go", 1},
		{"two lines", "M  a.go\nA  b.go", 2},
		{"three lines", "M  a.go\nA  b.go\n?? c.go", 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := countUncommitted(tt.input)
			if got != tt.want {
				t.Errorf("countUncommitted(%q) = %d, want %d", tt.input, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// detectConflicts
// ---------------------------------------------------------------------------

func TestDetectConflicts(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  bool
	}{
		{"empty", "", false},
		{"modified only", "M  file.go", false},
		{"UU conflict", "UU file.go", true},
		{"AA conflict", "AA file.go", true},
		{"DD conflict", "DD file.go", true},
		{"DU conflict", "DU file.go", true},
		{"UD conflict", "UD file.go", true},
		{"AU conflict", "AU file.go", true},
		{"mixed with one conflict", "M  a.go\nUU b.go\nA  c.go", true},
		{"multiple non-conflict", "M  a.go\nA  b.go\n?? c.go", false},
		{"short line", "M", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := detectConflicts(tt.input)
			if got != tt.want {
				t.Errorf("detectConflicts(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// determineStatus
// ---------------------------------------------------------------------------

func TestDetermineStatus(t *testing.T) {
	tests := []struct {
		name        string
		uncommitted int
		ahead       int
		behind      int
		want        RepoStatus
	}{
		{"clean", 0, 0, 0, StatusClean},
		{"uncommitted", 1, 0, 0, StatusUncommitted},
		{"ahead", 0, 1, 0, StatusAhead},
		{"behind", 0, 0, 1, StatusBehind},
		{"diverged", 0, 1, 1, StatusDiverged},
		{"uncommitted takes priority", 5, 3, 2, StatusUncommitted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := determineStatus(tt.uncommitted, tt.ahead, tt.behind)
			if got != tt.want {
				t.Errorf("determineStatus(%d,%d,%d) = %q, want %q",
					tt.uncommitted, tt.ahead, tt.behind, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// parseBranch (uses runner)
// ---------------------------------------------------------------------------

func TestParseBranch(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		useMock(t, newMock(map[string]resp{
			"/repo rev-parse --abbrev-ref HEAD": {output: "main"},
		}))
		branch, err := parseBranch("/repo")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if branch != "main" {
			t.Errorf("got %q, want %q", branch, "main")
		}
	})

	t.Run("error", func(t *testing.T) {
		useMock(t, newMock(map[string]resp{
			"/repo rev-parse --abbrev-ref HEAD": {err: fmt.Errorf("not a git repo")},
		}))
		_, err := parseBranch("/repo")
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})
}

// ---------------------------------------------------------------------------
// parseAheadBehind (uses runner)
// ---------------------------------------------------------------------------

func TestParseAheadBehind(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		useMock(t, newMock(map[string]resp{
			"/repo rev-parse --abbrev-ref @{upstream}":               {output: "origin/main"},
			"/repo rev-list --left-right --count HEAD...@{upstream}": {output: "3\t2"},
		}))
		a, b := parseAheadBehind("/repo")
		if a != 3 || b != 2 {
			t.Errorf("got (%d,%d), want (3,2)", a, b)
		}
	})

	t.Run("no upstream", func(t *testing.T) {
		useMock(t, newMock(map[string]resp{
			"/repo rev-parse --abbrev-ref @{upstream}": {err: fmt.Errorf("no upstream")},
		}))
		a, b := parseAheadBehind("/repo")
		if a != 0 || b != 0 {
			t.Errorf("got (%d,%d), want (0,0)", a, b)
		}
	})

	t.Run("malformed rev-list", func(t *testing.T) {
		useMock(t, newMock(map[string]resp{
			"/repo rev-parse --abbrev-ref @{upstream}":               {output: "origin/main"},
			"/repo rev-list --left-right --count HEAD...@{upstream}": {output: "garbage"},
		}))
		a, b := parseAheadBehind("/repo")
		if a != 0 || b != 0 {
			t.Errorf("got (%d,%d), want (0,0)", a, b)
		}
	})

	t.Run("rev-list error", func(t *testing.T) {
		useMock(t, newMock(map[string]resp{
			"/repo rev-parse --abbrev-ref @{upstream}":               {output: "origin/main"},
			"/repo rev-list --left-right --count HEAD...@{upstream}": {err: fmt.Errorf("fail")},
		}))
		a, b := parseAheadBehind("/repo")
		if a != 0 || b != 0 {
			t.Errorf("got (%d,%d), want (0,0)", a, b)
		}
	})
}

// ---------------------------------------------------------------------------
// GetRepoInfo (integration-level with mock runner)
// ---------------------------------------------------------------------------

const testRepo = "/repo"

func repoMock(overrides map[string]resp) *mockRunner {
	defaults := map[string]resp{
		testRepo + " rev-parse --abbrev-ref HEAD":                      {output: "main"},
		testRepo + " status --porcelain":                               {output: ""},
		testRepo + " rev-parse --abbrev-ref @{upstream}":               {output: "origin/main"},
		testRepo + " rev-list --left-right --count HEAD...@{upstream}": {output: "0\t0"},
		testRepo + " log -1 --format=%cr":                              {output: "2 hours ago"},
	}
	for k, v := range overrides {
		defaults[k] = v
	}
	return newMock(defaults)
}

func TestGetRepoInfo_Clean(t *testing.T) {
	useMock(t, repoMock(nil))
	info, err := GetRepoInfo(testRepo)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Branch != "main" {
		t.Errorf("Branch = %q, want %q", info.Branch, "main")
	}
	if info.Status != StatusClean {
		t.Errorf("Status = %q, want %q", info.Status, StatusClean)
	}
	if info.Ahead != 0 || info.Behind != 0 {
		t.Errorf("Ahead/Behind = (%d,%d), want (0,0)", info.Ahead, info.Behind)
	}
	if info.UncommittedChanges != 0 {
		t.Errorf("UncommittedChanges = %d, want 0", info.UncommittedChanges)
	}
	if info.LastCommit != "2 hours ago" {
		t.Errorf("LastCommit = %q, want %q", info.LastCommit, "2 hours ago")
	}
}

func TestGetRepoInfo_Uncommitted(t *testing.T) {
	useMock(t, repoMock(map[string]resp{
		testRepo + " status --porcelain": {output: "M  file.go"},
	}))
	info, err := GetRepoInfo(testRepo)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Status != StatusUncommitted {
		t.Errorf("Status = %q, want %q", info.Status, StatusUncommitted)
	}
	if info.UncommittedChanges != 1 {
		t.Errorf("UncommittedChanges = %d, want 1", info.UncommittedChanges)
	}
}

func TestGetRepoInfo_Conflict(t *testing.T) {
	useMock(t, repoMock(map[string]resp{
		testRepo + " status --porcelain": {output: "UU conflicted.go"},
	}))
	info, err := GetRepoInfo(testRepo)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Status != StatusConflict {
		t.Errorf("Status = %q, want %q", info.Status, StatusConflict)
	}
}

func TestGetRepoInfo_Diverged(t *testing.T) {
	useMock(t, repoMock(map[string]resp{
		testRepo + " rev-list --left-right --count HEAD...@{upstream}": {output: "2\t3"},
	}))
	info, err := GetRepoInfo(testRepo)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Status != StatusDiverged {
		t.Errorf("Status = %q, want %q", info.Status, StatusDiverged)
	}
	if info.Ahead != 2 || info.Behind != 3 {
		t.Errorf("Ahead/Behind = (%d,%d), want (2,3)", info.Ahead, info.Behind)
	}
}

func TestGetRepoInfo_Ahead(t *testing.T) {
	useMock(t, repoMock(map[string]resp{
		testRepo + " rev-list --left-right --count HEAD...@{upstream}": {output: "5\t0"},
	}))
	info, err := GetRepoInfo(testRepo)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Status != StatusAhead {
		t.Errorf("Status = %q, want %q", info.Status, StatusAhead)
	}
}

func TestGetRepoInfo_Behind(t *testing.T) {
	useMock(t, repoMock(map[string]resp{
		testRepo + " rev-list --left-right --count HEAD...@{upstream}": {output: "0\t4"},
	}))
	info, err := GetRepoInfo(testRepo)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Status != StatusBehind {
		t.Errorf("Status = %q, want %q", info.Status, StatusBehind)
	}
}

func TestGetRepoInfo_BranchError(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		testRepo + " rev-parse --abbrev-ref HEAD": {err: fmt.Errorf("not a git repo")},
	}))
	_, err := GetRepoInfo(testRepo)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestGetRepoInfo_StatusError(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		testRepo + " rev-parse --abbrev-ref HEAD": {output: "main"},
		testRepo + " status --porcelain":          {err: fmt.Errorf("status failed")},
	}))
	_, err := GetRepoInfo(testRepo)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestGetRepoInfo_NoUpstream(t *testing.T) {
	useMock(t, repoMock(map[string]resp{
		testRepo + " rev-parse --abbrev-ref @{upstream}": {err: fmt.Errorf("no upstream")},
	}))
	info, err := GetRepoInfo(testRepo)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Status != StatusClean {
		t.Errorf("Status = %q, want %q", info.Status, StatusClean)
	}
	if info.Ahead != 0 || info.Behind != 0 {
		t.Errorf("Ahead/Behind = (%d,%d), want (0,0)", info.Ahead, info.Behind)
	}
}

// ---------------------------------------------------------------------------
// Fetch
// ---------------------------------------------------------------------------

func TestFetch_Success(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		"/repo fetch --all": {output: ""},
	}))
	if err := Fetch("/repo"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestFetch_Failure(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		"/repo fetch --all": {output: "fatal: could not read from remote", err: fmt.Errorf("exit status 128")},
	}))
	err := Fetch("/repo")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "fatal: could not read from remote") {
		t.Errorf("error %q should contain fetch output", err)
	}
}

// ---------------------------------------------------------------------------
// Pull
// ---------------------------------------------------------------------------

func TestPull_Success(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		"/repo fetch --all --prune": {output: ""},
		"/repo pull":                {output: "Already up to date."},
	}))
	if err := Pull("/repo"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPull_FetchFailure(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		"/repo fetch --all --prune": {output: "fatal: no remote", err: fmt.Errorf("exit status 128")},
	}))
	err := Pull("/repo")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "fatal: no remote") {
		t.Errorf("error %q should contain fetch output", err)
	}
}

func TestPull_PullFailure(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		"/repo fetch --all --prune": {output: ""},
		"/repo pull":                {output: "fatal: refused", err: fmt.Errorf("exit status 1")},
	}))
	err := Pull("/repo")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "fatal: refused") {
		t.Errorf("error %q should contain pull output", err)
	}
}

// ---------------------------------------------------------------------------
// getLastPullTime
// ---------------------------------------------------------------------------

func TestGetLastPullTime(t *testing.T) {
	t.Run("file exists", func(t *testing.T) {
		dir := t.TempDir()
		gitDir := filepath.Join(dir, ".git")
		if err := os.MkdirAll(gitDir, 0o755); err != nil {
			t.Fatal(err)
		}
		fh := filepath.Join(gitDir, "FETCH_HEAD")
		if err := os.WriteFile(fh, []byte("dummy"), 0o644); err != nil {
			t.Fatal(err)
		}
		got := getLastPullTime(dir)
		if got != "just now" {
			t.Errorf("getLastPullTime() = %q, want %q", got, "just now")
		}
	})

	t.Run("file missing", func(t *testing.T) {
		dir := t.TempDir()
		got := getLastPullTime(dir)
		if got != "never" {
			t.Errorf("getLastPullTime() = %q, want %q", got, "never")
		}
	})
}

// ---------------------------------------------------------------------------
// IsGitHubRemote
// ---------------------------------------------------------------------------

func TestIsGitHubRemote(t *testing.T) {
	tests := []struct {
		name string
		mock map[string]resp
		want bool
	}{
		{
			name: "github https",
			mock: map[string]resp{testRepo + " remote get-url origin": {output: "https://github.com/user/repo.git"}},
			want: true,
		},
		{
			name: "github ssh",
			mock: map[string]resp{testRepo + " remote get-url origin": {output: "git@github.com:user/repo.git"}},
			want: true,
		},
		{
			name: "azure devops",
			mock: map[string]resp{testRepo + " remote get-url origin": {output: "https://dev.azure.com/org/project/_git/repo"}},
			want: false,
		},
		{
			name: "error",
			mock: map[string]resp{testRepo + " remote get-url origin": {err: fmt.Errorf("no remote")}},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			got := IsGitHubRemote(testRepo)
			if got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDetectProtocol(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want RemoteProtocol
	}{
		{"GitHub HTTPS", "https://github.com/owner/repo.git", ProtocolHTTPS},
		{"GitHub SSH git@", "git@github.com:owner/repo.git", ProtocolSSH},
		{"SSH protocol prefix", "ssh://git@github.com/owner/repo.git", ProtocolSSH},
		{"HTTP", "http://github.com/owner/repo.git", ProtocolHTTPS},
		{"TFS HTTPS", "https://tfsserver.example.com/tfs/DefaultCollection/Project/_git/Repo", ProtocolHTTPS},
		{"Empty string", "", ProtocolUnknown},
		{"Local path", "/tmp/repo.git", ProtocolUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := DetectProtocol(tt.url)
			if got != tt.want {
				t.Errorf("DetectProtocol(%q) = %q, want %q", tt.url, got, tt.want)
			}
		})
	}
}

func TestConvertHTTPSToSSH(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{
			name:  "GitHub HTTPS",
			input: "https://github.com/owner/repo.git",
			want:  "git@github.com:owner/repo.git",
		},
		{
			name:  "GitLab HTTPS",
			input: "https://gitlab.com/owner/repo.git",
			want:  "git@gitlab.com:owner/repo.git",
		},
		{
			name:  "GitLab nested groups",
			input: "https://gitlab.com/group/subgroup/repo.git",
			want:  "git@gitlab.com:group/subgroup/repo.git",
		},
		{
			name:  "Bitbucket HTTPS",
			input: "https://bitbucket.org/owner/repo.git",
			want:  "git@bitbucket.org:owner/repo.git",
		},
		{
			name:  "TFS/Azure DevOps HTTPS",
			input: "https://tfsserver.example.com/tfs/DefaultCollection/Project/_git/Repo",
			want:  "git@tfsserver.example.com:tfs/DefaultCollection/Project/_git/Repo",
		},
		{
			name:  "No trailing .git",
			input: "https://github.com/owner/repo",
			want:  "git@github.com:owner/repo",
		},
		{
			name:    "Already SSH git@",
			input:   "git@github.com:owner/repo.git",
			wantErr: true,
		},
		{
			name:    "Already SSH protocol",
			input:   "ssh://git@github.com/owner/repo.git",
			wantErr: true,
		},
		{
			name:    "Empty string",
			input:   "",
			wantErr: true,
		},
		{
			name:    "No path",
			input:   "https://github.com/",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ConvertHTTPSToSSH(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Errorf("ConvertHTTPSToSSH(%q) expected error, got %q", tt.input, got)
				}
				return
			}
			if err != nil {
				t.Errorf("ConvertHTTPSToSSH(%q) unexpected error: %v", tt.input, err)
				return
			}
			if got != tt.want {
				t.Errorf("ConvertHTTPSToSSH(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestVersionFromFile(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{"valid", "major: 1\nminor: 2\npatch: 3\n", "1.2.3"},
		{"zeros", "major: 0\nminor: 0\npatch: 0\n", "0.0.0"},
		{"missing patch", "major: 1\nminor: 2\n", ""},
		{"empty", "", ""},
		{"invalid yaml", "major: : :\n", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, versionFileName)
			if err := os.WriteFile(path, []byte(tt.content), 0o644); err != nil {
				t.Fatalf("writing version.yaml: %v", err)
			}
			if got := versionFromFile(path); got != tt.want {
				t.Errorf("versionFromFile() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestVersionFromFile_Missing(t *testing.T) {
	if got := versionFromFile(filepath.Join(t.TempDir(), "nope.yaml")); got != "" {
		t.Errorf("versionFromFile(missing) = %q, want empty", got)
	}
}

func TestResolveRepoVersion_CachesByMtime(t *testing.T) {
	versionCacheMu.Lock()
	versionCache = map[string]versionCacheEntry{}
	versionCacheMu.Unlock()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, versionFileName), []byte("major: 1\nminor: 0\npatch: 0\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	calls := 0
	orig := VersionResolverFunc
	VersionResolverFunc = func(string) string {
		calls++
		return "resolved"
	}
	t.Cleanup(func() { VersionResolverFunc = orig })

	if got := resolveRepoVersion(dir); got != "resolved" {
		t.Fatalf("resolveRepoVersion() = %q, want resolved", got)
	}
	if got := resolveRepoVersion(dir); got != "resolved" {
		t.Fatalf("cached resolveRepoVersion() = %q, want resolved", got)
	}
	if calls != 1 {
		t.Errorf("resolver called %d times, want 1 (cached)", calls)
	}
}

func TestDefaultResolveRepoVersion_FileFirst(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, versionFileName), []byte("major: 2\nminor: 5\npatch: 1\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if got := defaultResolveRepoVersion(dir); got != "2.5.1" {
		t.Errorf("defaultResolveRepoVersion() = %q, want 2.5.1", got)
	}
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
	if got, want := CanonicalRepoKey(link), CanonicalRepoKey(real); got != want {
		t.Fatalf("alias key = %q, want %q", got, want)
	}
}

// runIsolatedGit runs a git command in dir with global/system config disabled
// so a developer's machine-wide git config cannot influence the test.
func runIsolatedGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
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

	mainKey := CanonicalRepoKey(repo)
	worktreeKey := CanonicalRepoKey(worktreeDir)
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
	if CanonicalRepoKey(a) == CanonicalRepoKey(b) {
		t.Fatal("distinct paths collapsed to the same key")
	}
}
