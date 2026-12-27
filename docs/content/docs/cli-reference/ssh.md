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

{{< cli "ssh-dry-run" >}}

{{< cli "ssh" >}}

| Argument / Flag | Description |
|-----------------|-------------|
| `repo-name` | Repository to switch |
| `--all` | Switch every tracked repository |
| `--dry-run` | Preview without changing remotes |

One of `repo-name` or `--all` is required. Naming a repository that already uses SSH is an error. With `--all`, any remote that is not HTTPS is listed as `already SSH` and left alone.
