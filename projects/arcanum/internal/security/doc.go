// Package security scans repositories for vulnerabilities, stores the results,
// and runs the agent that fixes them in a worktree.
// It must not import internal/git, which imports this package, so it runs git
// itself.
// Entry points: NewStore, NewScanner, NewFixer. Fixer.FixAsync runs a fix in the
// daemon, and Fixer.RunFix in the process of a background job.
package security
