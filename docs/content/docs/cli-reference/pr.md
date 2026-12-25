+++
title = "arc pr"
description = "Show GitHub pull request status for tracked repositories."
icon = "merge"
draft = false
toc = true
weight = 250
+++

## `arc pr [repo-name] [--all]`

Show GitHub pull request status for the current branch of tracked repositories.

```bash
# Show PRs for all repos that have open PRs
arc pr

# Show PR for a specific repo
arc pr my-project

# Show all repos, including those without PRs
arc pr --all
```

**How it works:** Uses the `gh` CLI to query GitHub for pull requests matching each repo's current branch. Displays a compact line per repo with: PR number, state (Open/Merged/Closed), review decision, CI status, and title.

**Requirements:** The `gh` CLI must be installed and authenticated (`gh auth login`).

| Argument / Flag | Required | Description |
|-----------------|----------|-------------|
| `repo-name` | No | Show PR for a specific repo |
| `--all` | No | Include repos without open PRs |

**Output example:**

```
  my-project · #42 · ● Open · ✓ Approved · CI ✓ · feat: add user auth
  my-lib     · #18 · ● Open · ⏳ Review Required · CI ⏳ · fix: memory leak
```

| Field | Values |
|-------|--------|
| State | `● Open`, `● Merged`, `● Closed` |
| Review | `✓ Approved`, `✗ Changes Requested`, `⏳ Review Required` |
| CI | `CI ✓` (pass), `CI ✗` (fail), `CI ⏳` (pending) |
