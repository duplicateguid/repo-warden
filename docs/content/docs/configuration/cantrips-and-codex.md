+++
title = "Cantrips and Codex"
description = "Your own repository commands and the plugin registry."
icon = "auto_fix_high"
draft = false
toc = true
weight = 470
tags = ["configuration", "cantrips", "codex", "plugins"]
+++

## `cantrips`

Your own commands, keyed by name. A cantrip with the same name as a built-in one replaces it. Manage them with [`arc cantrip`](../../cli-reference/cantrip/), in the Codex, or by editing the file. See [Cantrips](../../plugins/cantrips/) for more.

```yaml
cantrips:
  browse:
    description: Open the repository on GitHub
    run: gh repo view --web
    scope: single
    group: github
```

| Field | Description | Default |
|-------|-------------|---------|
| `description` | Name shown in the dashboard | the cantrip's key |
| `run` | Shell command to run | required |
| `scope` | `single` runs on one repository, `all` on every tracked repository | `single` |
| `group` | Heading to list it under | none |
| `output` | `silent` or `terminal` (run in the dashboard terminal) | `silent` |
| `trigger` | `manual`, `auto` or `badge`. Only `manual` cantrips are offered in the dashboard's menus | `manual` |
| `ecosystem` | Offer it only on repositories with this ecosystem tag | none |
| `condition` | Command that must exit `0` for the cantrip to apply | none |
| `reason` | Explanation shown when the condition fails | none |
| `confirm` | Ask before running | `false` |
| `detach` | Start the command and do not wait for it | `false` |
| `repos` | Glob on repository names, such as `api-*` | all |

`run` and `condition` can use `{repo}` (path), `{repo.name}`, `{repo.branch}`, `{clipboard}` (copy standard input to the clipboard) and `{open}` (open a URL or file). The three `{repo…}` values are already quoted for the shell, so write them outside your own quotes; Arcanum refuses to run a command that puts them inside.

```yaml
run: cat {repo}/README.md      # right
run: echo "{repo.name}"        # refused
```

## `codex`

| Key | Type | Default |
|-----|------|---------|
| `codex.source` | GitHub `owner/repo` | empty |

The repository whose `codex.yaml`, on the `main` branch, [`arc codex`](../../cli-reference/codex/) reads. Empty uses the index built into the binary. The dashboard always uses the built-in index.
