+++
title = "arc amend"
description = "Amend the last commit and force push with lease."
icon = "edit"
draft = false
toc = true
weight = 240
+++

## `arc amend [repo-name] [--all] [--no-push] [--message "msg"]`

Stage all changes, amend the last commit, and force push with `--force-with-lease`.

```bash
# Amend last commit and force push (most common)
arc amend my-project

# Amend without pushing
arc amend my-project --no-push

# Amend with a new commit message
arc amend my-project -m "fix: correct typo in README"

# Amend all repos with uncommitted changes
arc amend --all
```

**How it works:** Runs `git add -A` to stage all changes, then `git commit --amend --no-edit` (or `--message` if provided), then `git push --force-with-lease`. The `--force-with-lease` flag is always used instead of `--force` for safety — it will fail if someone else has pushed to the branch.

**Safety checks:**
- Refuses if the current branch has no upstream tracking branch
- Uses `--force-with-lease` to prevent overwriting others' work

| Argument / Flag | Required | Description |
|-----------------|----------|-------------|
| `repo-name` | No* | Name or path of the repo |
| `--all` | No* | Amend all repos that have uncommitted changes |
| `--no-push` | No | Skip the force push step (amend only) |
| `-m`, `--message` | No | New commit message (default: keep existing) |

*One of `repo-name` or `--all` is required.

**Output:** Per-repo `✓ Amended & pushed` or `✗ FAILED` indicators, summary count when using `--all`.
