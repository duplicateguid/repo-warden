package cantrip

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	repoPathVar   = "{repo}"
	repoNameVar   = "{repo.name}"
	repoBranchVar = "{repo.branch}"
	clipboardVar  = "{clipboard}"
	openVar       = "{open}"

	branchLookupTimeout = 5 * time.Second

	controlCharacterFmt = "refusing to run in %q: its %s contains a control character"
)

// TemplateVars holds the raw, unquoted values available for cantrip command
// expansion. Expand quotes them.
type TemplateVars struct {
	RepoPath   string // absolute path
	RepoName   string // directory basename
	RepoBranch string // current branch, empty on a detached HEAD
}

// shellSafeWord matches values no shell gives a special meaning to.
var shellSafeWord = regexp.MustCompile(`^[A-Za-z0-9_@+:,./-]+$`)

// shellQuoteEscaper moves single quotes and backslashes outside the quoted
// text. POSIX only needs that for the quote, but fish also treats a backslash
// as an escape inside single quotes.
var shellQuoteEscaper = strings.NewReplacer(`'`, `'\''`, `\`, `'\\'`)

// shellQuote returns value as one literal shell word. Values made only of safe
// characters are returned unchanged. Keep it in step with shellQuote in
// src/app/lib/cantripPalette.ts, which expands terminal cantrips.
func shellQuote(value string) string {
	if shellSafeWord.MatchString(value) {
		return value
	}
	return "'" + shellQuoteEscaper.Replace(value) + "'"
}

// Expand replaces template variables in a cantrip run string.
//
// The {repo}, {repo.name} and {repo.branch} values are already shell-quoted, so
// cantrip authors must write them outside any quotes of their own. A quoted
// value joins the text next to it into one word, so close the quotes around
// the variable to embed it:
//
//	cd {repo}                      right
//	echo "== "{repo.name}" =="     right
//	cat {repo}/README.md           right
//	echo "== {repo.name} =="       wrong: a hostile name can run commands
//	sh -c 'cd {repo}'              wrong: the value is parsed by two shells
//
// ValidatePlaceholders refuses a template that breaks this rule.
//
// {clipboard} and {open} expand to trusted commands and are not quoted.
func Expand(run string, v TemplateVars) string {
	r := strings.NewReplacer(
		repoPathVar, shellQuote(v.RepoPath),
		repoNameVar, shellQuote(v.RepoName),
		repoBranchVar, shellQuote(v.RepoBranch),
		clipboardVar, ClipboardCommand(),
		openVar, OpenCommand(),
	)
	return r.Replace(run)
}

// expandForRepo expands run for the repository or subpath at dir. It refuses a
// value holding a control character. The branch costs a git process, so it is
// only looked up when run mentions it.
func expandForRepo(run, dir string, env []string) (string, error) {
	if err := ValidatePlaceholders(run); err != nil {
		return "", err
	}
	vars := TemplateVars{RepoPath: dir, RepoName: filepath.Base(dir)}
	usesBranch := strings.Contains(run, repoBranchVar)
	if usesBranch {
		vars.RepoBranch = currentBranch(dir, env)
	}
	usesPath := usesBranch || strings.Contains(run, repoPathVar) || strings.Contains(run, repoNameVar)
	if usesPath && hasControlCharacter(dir) {
		return "", fmt.Errorf(controlCharacterFmt, dir, "path")
	}
	if hasControlCharacter(vars.RepoBranch) {
		return "", fmt.Errorf(controlCharacterFmt, dir, "branch name")
	}
	return Expand(run, vars), nil
}

// currentBranch returns the branch checked out at dir, or "" when HEAD is
// detached or dir is not a git repository.
func currentBranch(dir string, env []string) string {
	ctx, cancel := context.WithTimeout(context.Background(), branchLookupTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "branch", "--show-current")
	if len(env) > 0 {
		cmd.Env = env
	}
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
