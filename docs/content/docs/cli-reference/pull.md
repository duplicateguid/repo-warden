+++
title = "arc pull"
description = "Pull one or all tracked repositories."
icon = "download"
draft = false
toc = true
weight = 230
+++

## `arc pull [repo-name] [--all]`

Pull one or all tracked repositories.

```bash
# Pull a single repo by name
arc pull my-project

# Pull all tracked repos
arc pull --all
```

**Repo matching:** The `repo-name` argument matches against the directory basename or the full path. For example, if `/home/user/Git/my-project` is tracked, both `my-project` and the full path work.

| Argument / Flag | Required | Description |
|-----------------|----------|-------------|
| `repo-name` | No* | Name or path of the repo to pull |
| `--all` | No* | Pull all tracked repos |

*One of `repo-name` or `--all` is required.

**Output:** Per-repo `✓ OK` or `✗ FAILED` indicators, followed by a summary count.
