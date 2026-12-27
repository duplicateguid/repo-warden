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

Runs `git fetch --all --prune` and then `git pull` on the current branch, so your git settings decide whether a pull merges or rebases.

```console
$ arc pull --all
  Arcanum — Git Repository Manager

  Pulling all tracked repositories...

  ⟳ atlas-api ✓ OK
  ⟳ billing-service ✓ OK
  ⟳ docs-site ✓ OK
  ⟳ mobile-app ✓ OK
  ⟳ web-client ✗ FAILED

  4 pulled, 1 failed
```

Here `web-client` is on a branch that was deleted on the remote; [`arc sync`](../sync/) handles that case.

```bash
arc pull atlas-api   # one repository
```

| Argument / Flag | Description |
|-----------------|-------------|
| `repo-name` | Repository to pull (see [naming a repository](../../cli-reference/#naming-a-repository)) |
| `--all` | Pull every tracked repository |

One of `repo-name` or `--all` is required. A failed single pull prints git's error and exits non-zero.
