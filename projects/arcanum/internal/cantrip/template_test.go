package cantrip

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
)

const (
	testBranch = "feature/quoting"
	canaryFile = "pwned"
	// hostileName breaks out of single quotes, double quotes and no quotes.
	hostileName = `x'"; touch pwned; $(touch pwned) ` + "`touch pwned`" + ` #`
)

func TestShellQuote(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{name: "plain path", value: "/home/user/my-repo_1.0", want: "/home/user/my-repo_1.0"},
		{name: "empty", value: "", want: `''`},
		{name: "space", value: "my repo", want: `'my repo'`},
		{name: "command substitution", value: "$(touch x)", want: `'$(touch x)'`},
		{name: "backticks", value: "`touch x`", want: "'`touch x`'"},
		{name: "single quote", value: "it's", want: `'it'\''s'`},
		{name: "double quote", value: `a"b`, want: `'a"b'`},
		{name: "semicolon", value: "a;b", want: `'a;b'`},
		{name: "newline", value: "a\nb", want: "'a\nb'"},
		{name: "trailing newline", value: "a\n", want: "'a\n'"},
		{name: "backslash", value: `a\b`, want: `'a'\\'b'`},
		{name: "backslash then quote", value: `\'$(touch x)`, want: `''\\''\''$(touch x)'`},
		{name: "tilde", value: "~root", want: `'~root'`},
		{name: "assignment", value: "A=b", want: `'A=b'`},
		{name: "placeholder text", value: repoNameVar, want: `'{repo.name}'`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := shellQuote(tt.value)
			if got != tt.want {
				t.Errorf("shellQuote(%q) = %q, want %q", tt.value, got, tt.want)
			}
			out, code, err := runShellFn(t.Context(), t.TempDir(), "printf '<%s>' "+got, nil)
			if err != nil || code != 0 {
				t.Fatalf("shell exit %d, err %v: %s", code, err, out)
			}
			if want := "<" + tt.value + ">"; !strings.HasSuffix(out, want) {
				t.Errorf("shell read %q, want %q", out, want)
			}
		})
	}
}

func TestExpand(t *testing.T) {
	vars := TemplateVars{RepoPath: "/home/user/arcanum", RepoName: "arcanum", RepoBranch: "main"}
	hostile := TemplateVars{RepoPath: "/w/{repo.name} x", RepoName: "$(touch x)"}
	tests := []struct {
		name string
		run  string
		vars TemplateVars
		want string
	}{
		{name: "repo path", run: "cd {repo} && make lint", vars: vars, want: "cd /home/user/arcanum && make lint"},
		{name: "repo name", run: "echo {repo.name}", vars: vars, want: "echo arcanum"},
		{name: "repo branch", run: "echo {repo.branch}", vars: vars, want: "echo main"},
		{name: "embedded in a word", run: `echo "== "{repo.name}" =="`, vars: hostile, want: `echo "== "'$(touch x)'" =="`},
		{name: "path suffix", run: "cat {repo}/README.md", vars: hostile, want: `cat '/w/{repo.name} x'/README.md`},
		{name: "platform commands stay unquoted", run: "{open} . | {clipboard}", want: OpenCommand() + " . | " + ClipboardCommand()},
		{name: "no vars", run: "echo hello", want: "echo hello"},
		{name: "unknown var preserved", run: "echo {unknown}", want: "echo {unknown}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Expand(tt.run, tt.vars); got != tt.want {
				t.Errorf("Expand(%q) = %q, want %q", tt.run, got, tt.want)
			}
		})
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	identity := []string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.test", "-c", "commit.gpgsign=false"}
	if out, err := exec.Command("git", append(identity, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func commitEmpty(t *testing.T, dir string) {
	t.Helper()
	runGit(t, dir, "commit", "--allow-empty", "-m", "c")
}

func TestExecuteAndCondition_PopulateBranch(t *testing.T) {
	onBranch, detached := t.TempDir(), t.TempDir()
	for _, dir := range []string{onBranch, detached} {
		runGit(t, dir, "init", "-b", testBranch)
		commitEmpty(t, dir)
	}
	runGit(t, detached, "checkout", "--detach")

	tests := []struct {
		name string
		dir  string
		want string
	}{
		{name: "on a branch", dir: onBranch, want: testBranch},
		{name: "detached HEAD", dir: detached, want: ""},
		{name: "not a repository", dir: t.TempDir(), want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := append(os.Environ(), "GIT_CEILING_DIRECTORIES="+filepath.Dir(tt.dir))
			c := config.Cantrip{
				Run:       "printf '<%s>' {repo.branch}",
				Condition: "test {repo.branch} = '" + tt.want + "'",
			}
			results := Execute("branch", c, []string{tt.dir}, env)
			if len(results) != 1 {
				t.Fatalf("condition did not see branch %q", tt.want)
			}
			if want := "<" + tt.want + ">"; !strings.HasSuffix(results[0].Output, want) {
				t.Errorf("output = %q, want %q", results[0].Output, want)
			}
		})
	}
}

// hostileRepo clones a repository into a directory with a hostile name and
// leaves it dirty, unpushed, holding a TODO and with a merged branch, so that
// every fleet cantrip reaches the line that prints the name.
func hostileRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	origin := filepath.Join(root, "origin")
	if err := os.Mkdir(origin, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, origin, "init", "-b", "main")
	commitEmpty(t, origin)

	repo := filepath.Join(root, hostileName)
	runGit(t, root, "clone", origin, repo)
	runGit(t, repo, "branch", "merged")
	commitEmpty(t, repo)
	if err := os.WriteFile(filepath.Join(repo, "a.go"), []byte("// TODO: x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return repo
}

// Every bundled cantrip that names the repository must print a hostile name
// literally instead of running it.
func TestCoreCantrips_HostileRepoName(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not allow these characters in directory names")
	}
	tested := 0
	for name, c := range CoreCantrips() {
		if !strings.Contains(c.Run, "{repo") {
			continue
		}
		tested++
		t.Run(name, func(t *testing.T) {
			repo := hostileRepo(t)
			results := Execute(name, c, []string{repo}, nil)
			if len(results) != 1 {
				t.Fatalf("got %d results, want 1", len(results))
			}
			if !strings.Contains(results[0].Output, hostileName) {
				t.Errorf("output does not hold the literal name: %q", results[0].Output)
			}
			if _, err := os.Stat(filepath.Join(repo, canaryFile)); !os.IsNotExist(err) {
				t.Errorf("the repository name ran as a command (stat err: %v)", err)
			}
		})
	}
	if tested == 0 {
		t.Fatal("no bundled cantrip uses a repo variable; this test checks nothing")
	}
}
