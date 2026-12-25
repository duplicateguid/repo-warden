+++
title = "arc ssh"
description = "Switch a repository origin remote from HTTPS to SSH."
icon = "key"
draft = false
toc = true
weight = 280
+++

## `arc ssh [repo-name] [--all] [--dry-run]`

Switch a repository's `origin` remote from HTTPS to SSH.

```bash
arc ssh my-project
arc ssh --all --dry-run   # preview every repository
```

One of `repo-name` or `--all` is required.
