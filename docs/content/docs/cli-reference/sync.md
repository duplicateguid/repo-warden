+++
title = "arc sync"
description = "Context-aware sync for default, merged and task branches."
icon = "sync"
draft = false
toc = true
weight = 270
+++

## `arc sync [repo-name] [--all] [--dry-run]`

Smart sync — context-aware workflow that handles default branches, merged PRs, and active task branches.

```bash
# Sync a specific repo
arc sync my-project

# Sync all tracked repos
arc sync --all

# Preview what would happen
arc sync --all --dry-run
```

`--dry-run` does not fetch. It reports `would fast-forward <default>` for a repository on the default branch and `would rebase onto origin/<default> & push` for one on a task branch.

**How it works:** For each repo, `arc sync` picks the right strategy:

| Situation | Action |
|-----------|--------|
| **On default branch** (main, master, release/*) | `fetch --all --prune` → `pull --ff-only` |
| **On task branch with merged PR** (remote branch deleted) | Checkout default branch → delete stale local branch → `pull --ff-only` |
| **On task branch with active remote** | `fetch --all --prune` → `rebase origin/<branch>` (only if behind/diverged) → `rebase origin/<default>` → `push --force-with-lease=<branch>:<fetched sha>` |

The default branch is auto-detected from `refs/remotes/origin/HEAD`, falling back to checking for `origin/main` or `origin/master`. Handles branch names with slashes (e.g. `release/1.0`).

**Merged PR detection:** After fetching with `--prune`, if the current branch was pushed (it has an upstream configured) and its remote-tracking branch no longer exists, the branch is assumed merged. The repo is checked out to the default branch and the stale local branch is deleted. A branch that was never pushed is local work: it is skipped as `no upstream branch` and left alone. If the default branch cannot be fast-forwarded afterwards, it is reset to the remote only when it holds no commits of its own; otherwise it is left as it is and the result says so.

**Safety checks:**
- Uncommitted changes are stashed before the sync and restored afterwards; `--dry-run` marks such repos `(will auto-stash)`
- Skips repos with an active rebase or merge in progress
- Skips repos with no upstream tracking branch
- Shared branches: if collaborators pushed to the branch, their commits are rebased in first (like `git pull --rebase`); on conflict the repo is skipped as `diverged from origin/<branch>; resolve manually` and nothing is pushed. The only exemption is a remote tip that this clone itself pushed (e.g. after `arc amend --no-push`): that is a local rewrite, and is pushed over. A remote commit that was ever part of this clone's local history (found in the HEAD reflog, e.g. pulled and then amended or rebased away) or that shares author and author date with a local-only commit is treated as a rewrite of local work (author metadata alone is not proof of independence, since `--reset-author` changes it): it is never rebased onto, and the repo is skipped as `diverged from origin/<branch>; resolve manually`, as is a rebase that would drop a local commit. Merge commits are not counted. A local merge commit (e.g. a merge of the default branch) is only rebased over when re-merging its parents reproduces its exact tree; one carrying extra content (conflict resolution, `--no-commit` edits) is skipped with `local merge commit has content a rebase would drop; resolve manually`, since a rebase would silently drop that content. The same check covers every merge in the final rebase onto the default branch, including merges that came from collaborators; if one is unsafe, the original head is restored and the repo is skipped. If a push times out after the remote accepted it, the next sync sees a diverged remote and skips; once you have confirmed the remote tip is yours, reset the local branch to `origin/<branch>` manually
- If rebasing onto the default branch fails (conflicts), automatically aborts and restores the original state
- If nothing changed relative to the remote branch, nothing is pushed
- Branches whose push target (`<branch>@{push}`, honoring `pushRemote`, `remote.pushDefault` and push refspecs) is not `origin/<branch>` are skipped before anything is modified
- Pushes with `--force-with-lease=<branch>:<sha>` pinned to the remote SHA fetched at the start, so anything pushed afterwards is never overwritten
- If the push fails, reverts to the pre-rebase state

**Worktree clean-up:** with [`worktree_auto_prune`]({{< relref "/docs/configuration" >}}#worktree_auto_prune) on (off by default), each successfully synced repository then has its landed and orphaned worktrees removed, by the same rules as the [prune]({{< relref "/docs/plugins/familiars" >}}#what-prune-keeps) on the dashboard. **A removed worktree takes its git-ignored files (build output, a local `.env`) with it.** Each removal, and each worktree kept with the reason, is printed. If the live agent sessions cannot all be read, nothing is removed. A repository whose sync failed is not pruned, and that is printed or logged. `--dry-run` removes nothing.

The dashboard server's scheduled auto-sync (`refresh_interval`) does the same after it syncs, except for repositories in `auto_sync_excluded_repos`, and writes the same lines to its log. A manual refresh, **Sync all** on the dashboard and `arc refresh` never remove worktrees.

| Argument / Flag | Required | Description |
|-----------------|----------|-------------|
| `repo-name` | No* | Name or path of the repo |
| `--all` | No* | Sync all tracked repos |
| `--dry-run` | No | Show what would happen without making changes |

*One of `repo-name` or `--all` is required.

**Output:**

| Symbol | Meaning |
|--------|---------|
| `✓ rebased onto origin/main` | Rebased and pushed |
| `✓ fast-forwarded main` | Default branch updated |
| `♻ merged branch feature/x removed, now on main` | Cleaned up merged branch |
| `⏭ rebase or merge in progress` | Skipped (reason shown) |
| `✗ rebase conflicts (auto-aborted)` | Failed (restored, reason shown) |

Summary line when using `--all`: `3 synced, 1 cleaned, 2 skipped, 1 failed`
