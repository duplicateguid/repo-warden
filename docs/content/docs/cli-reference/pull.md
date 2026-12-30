+++
title = "arc pull"
description = "Pull one or all tracked repositories."
icon = "download"
draft = false
toc = true
weight = 230
tags = ["cli", "git", "sync"]
+++

## `arc pull [repo-name] [--all]`

Runs `git fetch --all --prune` and then brings the current branch up to its upstream as `git pull` would: your git settings (`pull.rebase`, `pull.ff`) decide whether it merges or rebases. The dashboard's **Pull** does the same.

It never stashes, and it does not overwrite what git would not give back:

| State of the branch | What Pull does |
|---------------------|----------------|
| No commits of its own | Fast-forwards. Uncommitted changes to files that the update does not change stay. It refuses when the update writes a changed, untracked or ignored file, or replaces a checked-out submodule. Your merge strategy settings (such as `-s ours`) are ignored |
| Diverged, or a merge commit is due (`pull.ff=false`) | Rebases or merges. Both need no uncommitted changes to tracked files, no file marked assume-unchanged, and no untracked or ignored file where they write. A merge ignores your `branch.<name>.mergeOptions` (`-X`, `--no-ff` and the rest too); both use the `ort` strategy |
| Only ahead, or up to date | Nothing: there is nothing to bring in, whatever `pull.rebase` says |

A refusal names the files and leaves the repository as it was. A diverged branch with no pull strategy set, or with `pull.ff` or `merge.ff` set to `only`, is refused without a look at the files. A rebase moves only the checked-out branch, whatever `rebase.updateRefs` says. A conflict in a rebase or a merge is left for you to resolve. If git stops part-way through writing the files (for instance on a full disk), the error names the files it left and how to put them back.

Pull does not clear the blocked state of a repository: only [`arc sync`](../sync/) does.

{{< cli "pull" >}}

Here `web-client` is on a branch that was deleted on the remote; [`arc sync`](../sync/) handles that case.

```bash
arc pull atlas-api
```

- `arc pull atlas-api`: one repository

| Argument / Flag | Description |
|-----------------|-------------|
| `repo-name` | Repository to pull (see [naming a repository](../../cli-reference/#naming-a-repository)) |
| `--all` | Pull every tracked repository |

One of `repo-name` or `--all` is required. A failed single pull prints the error and exits non-zero. With `--all`, the error is printed under each repository that failed.
