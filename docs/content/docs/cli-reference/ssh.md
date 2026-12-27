+++
title = "arc ssh"
description = "Switch a repository origin remote from HTTPS to SSH."
icon = "key"
draft = false
toc = true
weight = 280
tags = ["cli", "git", "ssh"]
+++

## `arc ssh [repo-name] [--all] [--dry-run]`

Rewrites an HTTPS `origin` URL to the `git@host:path` form.

```console
$ arc ssh --all --dry-run
  Arcanum — Git Repository Manager

  Previewing HTTPS → SSH conversion for all repos...

  • atlas-api
    from: https://github.com/example-org/atlas-api.git
      to: git@github.com:example-org/atlas-api.git
  • docs-site already SSH

  1 would switch, 1 skipped, 0 failed
```

```console
$ arc ssh atlas-api
  ⟳ atlas-api ✓ → git@github.com:example-org/atlas-api.git
```

| Argument / Flag | Description |
|-----------------|-------------|
| `repo-name` | Repository to switch |
| `--all` | Switch every tracked repository |
| `--dry-run` | Preview without changing remotes |

One of `repo-name` or `--all` is required. Naming a repository that already uses SSH is an error. With `--all`, any remote that is not HTTPS is listed as `already SSH` and left alone.
