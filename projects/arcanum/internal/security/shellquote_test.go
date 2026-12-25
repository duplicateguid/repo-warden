package security

import (
	"os/exec"
	"strings"
	"testing"
)

// The commands in this package are built as strings and handed to a shell, and
// on Windows that shell is Git Bash while the paths are native. A raw
// interpolation is not a spaces problem, it is a total loss: Bash reads every
// backslash as an escape, so C:\Users\jane\repo arrives as C:Usersjanerepo.
func TestShellQuote(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
	}{
		{"a posix path", "/home/jane/repo-security-fix"},
		{"a windows path", `C:\Users\jane\repo-security-fix`},
		{"a windows path with a space", `C:\Users\Jane Doe\repo-security-fix`},
		{"a branch name", "security/fix-cves-1737000000"},
		{"an apostrophe", "Jane's repo"},
		{"shell expansions", "$HOME `id` ${x} $(id)"},
		{"a double quote", `say "hi"`},
		{"a trailing backslash", `C:\Users\jane\`},
		{"an empty string", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// A quoted word must survive a real shell byte for byte. Comparing
			// against a hand-written expectation would only restate the
			// implementation; running it is the actual claim.
			got := runThroughShell(t, shellQuote(tc.in))
			if got != tc.in {
				t.Errorf("through the shell = %q, want %q", got, tc.in)
			}
		})
	}
}

// The regression this guards: the worktree path reached git mangled, so every
// security fix on Windows failed against a path that never existed.
func TestWorktreeCommandsKeepWindowsPathsIntact(t *testing.T) {
	const worktree = `C:\Users\jane\repo-security-fix`
	const branch = "security/fix-cves-1737000000"

	for _, tc := range []struct {
		name string
		cmd  string
		want []string
	}{
		{
			"worktree add",
			"git worktree add " + shellQuote(worktree) + " -b " + shellQuote(branch),
			[]string{"git", "worktree", "add", worktree, "-b", branch},
		},
		{
			"worktree remove",
			"git worktree remove " + shellQuote(worktree) + " --force",
			[]string{"git", "worktree", "remove", worktree, "--force"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := shellArgv(t, tc.cmd)
			if len(got) != len(tc.want) {
				t.Fatalf("argv = %q, want %q", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("argv[%d] = %q, want %q", i, got[i], tc.want[i])
				}
			}
		})
	}
}

// runThroughShell returns the single word that the shell parses out of word.
func runThroughShell(t *testing.T, word string) string {
	t.Helper()
	argv := shellArgv(t, word)
	if len(argv) != 1 {
		t.Fatalf("shell split %s into %d words, want exactly one", word, len(argv))
	}
	return argv[0]
}

// shellArgv reports how a POSIX shell splits command into words, one per line.
func shellArgv(t *testing.T, command string) []string {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no POSIX shell available to parse the command")
	}
	// Replacing the command name with a printf of every argument reports the
	// argv the real command would have received.
	script := `set -- ` + command + `; for a in "$@"; do printf '%s\n' "$a"; done`
	out, err := exec.Command(sh, "-c", script).Output()
	if err != nil {
		t.Fatalf("running %q: %v", script, err)
	}
	return strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
}
