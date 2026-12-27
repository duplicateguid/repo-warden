+++
title = "arc amend"
description = "Amend the last commit and force push with lease."
icon = "edit"
draft = false
toc = true
weight = 240
tags = ["cli", "git"]
+++

## `arc amend [repo-name] [--all] [--no-push] [-m <msg>]`

Stages everything (`git add -A`, including untracked files), amends the last commit and runs `git push --force-with-lease`, which fails if the remote branch has moved since your last fetch.

```console
$ arc amend --all --no-push
  Arcanum — Git Repository Manager

  Amending all repos with uncommitted changes...

  ⟳ billing-service ✓ Amended

  1 amended, 4 skipped, 0 failed
```

```bash
arc amend atlas-api                              # amend and force push
arc amend atlas-api -m "fix: round totals"       # also change the message
```

| Argument / Flag | Description |
|-----------------|-------------|
| `repo-name` | Repository to amend |
| `--all` | Amend every tracked repository that has uncommitted changes |
| `--no-push` | Amend only |
| `-m`, `--message` | New commit message (default: keep the existing one) |

One of `repo-name` or `--all` is required. Pushing needs an upstream branch; without one the command stops before amending. `--no-push` does not need one.
