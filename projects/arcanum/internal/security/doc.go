// Package security scans repositories for vulnerabilities, stores the results,
// and runs the agent that fixes them in a worktree.
// It must not import internal/git, which imports this package, so it runs git
// itself.
// Entry points: NewStore, NewScanner, NewFixer.
package security
