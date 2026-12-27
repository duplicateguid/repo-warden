---
title: "Architecture"
description: "Plugin discovery, execution model, manifests, and filesystem layout."
icon: "architecture"
draft: false
toc: true
weight: 1
tags: ["plugins", "architecture", "runes", "aspects", "cantrips"]
keywords: ["plugin system", "manifest", "discovery", "execution model"]
---

## Design Principles

Arcanum's plugin system follows the same proven architecture as Golem (`internal/plugin/`):

1. **Plugins are standalone executables** — any language, any framework
2. **Manifest-driven discovery** — a YAML file describes the plugin
3. **Convention over configuration** — directory name matches plugin name
4. **Opt-out enablement** — plugins are enabled by default; disable explicitly
5. **Source-tracked installation** — every plugin remembers where it came from
6. **Graceful degradation** — plugin failures never crash Arcanum

## Three-Tier System

| Tier | Name | Manifest | Install Location | Execution |
|------|------|----------|-----------------|-----------|
| **Cantrip** | Lightweight scripts | Inline in `config.yaml` | N/A (config-defined) | Shell command via `arc cantrip run` |
| **Rune** | CLI commands | `rune.yaml` | `~/.config/arcanum/runes/<name>/` | Standalone binary via Cobra registration |
| **Aspect** | Visual/UI plugins | `aspect.yaml` | `~/.config/arcanum/aspects/<name>/` | UI compiled into the dashboard; the manifest gates it |

## Plugin Discovery

On startup, Arcanum scans the plugin directories for valid plugin subdirectories:

```
~/.config/arcanum/
├── runes/
│   ├── git-stats/          ← directory name = plugin name
│   │   ├── rune.yaml       ← manifest (required)
│   │   └── bin/
│   │       └── git-stats   ← executable (referenced by manifest)
│   └── golem/
│       ├── rune.yaml
│       └── bin/
│           └── golem
└── aspects/
    ├── achievements/
    │   └── aspect.yaml
    ├── clusters/
    │   └── aspect.yaml
    ├── familiars/
    │   └── aspect.yaml
    └── pull-requests/
        └── aspect.yaml
```

**Discovery algorithm:**

1. Read all subdirectories in the plugin directory
2. For each subdirectory, look for the manifest file (`rune.yaml` or `aspect.yaml`)
3. Parse and validate the manifest
4. Verify the directory name matches the manifest `name` field
5. Resolve the command path and verify it exists and is executable (rune), or verify the entrypoint is an existing regular file unless it is empty or `inline` (aspect)
6. Skip invalid plugins with a warning (never crash); a directory without a manifest is ignored
7. Sort plugins alphabetically by name

## Plugin Registration (Runes)

Discovered runes are registered as Cobra commands on the root `arc` command:

1. For each enabled rune, create a `cobra.Command` from its manifest
2. If `subcommands` are declared, register each as a child command (enables shell completion)
3. If `parent` is specified, register under that built-in command instead of root
4. Skip plugins that conflict with existing built-in commands
5. Skip disabled plugins

After registration, rune commands are indistinguishable from built-in commands:

```bash
arc golem build images     # ← this is a rune, not a built-in command
arc status                  # ← this is a built-in command
```

## Plugin Execution

When a rune command is invoked:

1. Arcanum resolves the plugin binary path from the manifest
2. Constructs `ARCANUM_*` environment variables:
   ```
   ARCANUM_VERSION=1.0.0
   ARCANUM_CONFIG_DIR=~/.config/arcanum
   ARCANUM_PLUGIN_NAME=git-stats
   ARCANUM_PLUGIN_DIR=~/.config/arcanum/runes/git-stats
   ARCANUM_REPO_PATH=/home/user/Git/my-project   # inherited value, else git root of the cwd; empty outside a repo
   ARCANUM_VERBOSE=false
   ```
3. Forwards all remaining arguments to the plugin binary
4. Connects stdin/stdout/stderr directly (plugins get full terminal access)
5. Returns the plugin's exit code

The binary runs in the current working directory. There is no `--repo` handling for runes, so **any existing CLI tool can be wrapped as a rune without modification**.

## Manifest Schema

### API Version

All manifests must declare `apiVersion: arcanum.dev/v1`. This allows for future schema evolution.

### Common Fields

These fields are shared across `rune.yaml` and `aspect.yaml`:

```yaml
apiVersion: arcanum.dev/v1          # required — schema version
name: my-plugin                     # required — must match directory name (see naming rule below)
version: 1.0.0                      # required — semantic version
shortDescription: "Brief summary"   # required — shown in lists
longDescription: |                  # optional — shown in detail views
    Extended description with full details.
author: username                    # optional — plugin author
homepage: https://example.com       # optional — project URL
enabled: true                       # optional — default true (opt-out model)
examples:                           # required for runes — at least one usage example
    - "arc my-plugin --flag value"
hooks:                              # optional — lifecycle hooks
    install: "task build"           #   shell command to run after install
    update: "task build"            #   shell command to run after update; falls back to install
source:                             # optional — installation source tracking
    type: git                       #   "git", "release", or "local"
    url: https://github.com/...     #   source URL
    ref: main                       #   branch/tag
    local-path: /abs/path           #   for local installs
    path: projects/my-plugin        #   repository subdirectory, for git installs ("." for the whole repository)
```

A name starts with a letter or digit, followed by letters, digits, `.`, `_` or `-`, and cannot contain `..`.

### Rune-Specific Fields

```yaml
command: ./bin/my-binary            # required — path to executable (relative to plugin dir)
minArcanumVersion: 1.0.0            # optional — refused by older releases; not enforced by dev builds
parent: ""                          # optional — register under this built-in command
subcommands:                        # optional — declare sub-actions for shell completion
    - name: build
      description: "Build the project"
      default: false                #   run when parent invoked with no args
platforms:                          # optional — platform-specific command overrides
    - os: linux
      arch: amd64
      command: ./bin/my-binary-linux
    - os: darwin
      arch: arm64
      command: ./bin/my-binary-darwin
```

A pre-release of Arcanum (such as `1.0.0-rc.1`) does not satisfy `minArcanumVersion: 1.0.0`, and build metadata (`+…`) is ignored in the comparison.

### Aspect-Specific Fields

```yaml
type: detail-pane                   # required — detail-pane | dashboard-widget | full-page | animation-layer | theme
entrypoint: inline                  # optional — "inline", or a relative path inside the aspect directory
tabs:                               # optional
    - id: overview
      label: Overview
      icon: info
```

## Installation Sources

A source is a local path, a GitHub `org/repo` shorthand, or an `https://`, `ssh://` or `user@host:path` git remote; other transports, including `http://` and `git://`, are not cloned.

Plugins can be installed from three sources (matching Golem conventions):

### Local Path

```bash
arc rune install ./projects/my-rune
arc rune install ~/Git/my-rune
arc rune install /absolute/path/to/rune
```

Copies the directory to the plugin install location. Records source as `type: local` with the absolute path.

### Git Repository

```bash
arc rune install org/repo                    # GitHub shorthand
arc rune install org/repo@v1.0.0             # Pinned version
arc rune install https://github.com/org/repo # Full URL
arc rune install my-rune --from-source org/monorepo  # Monorepo subdirectory
```

Clones the repository (shallow, depth 1) when it is not on github.com or has no matching release asset. For `--from-source`, looks for the plugin in `projects/<name>/`. Records source as `type: git`.

### GitHub Release

```bash
arc rune install org/repo           # also checks for release assets
```

Releases are looked up (with the `gh` CLI) only for github.com sources. The asset is a platform-specific tarball named `arc-rune-*-{os}-{arch}.tar.gz` for a rune or `arc-aspect-*-{os}-{arch}.tar.gz` for an aspect. An install reads the release tagged with the `@ref` you give, otherwise the repository's latest release. An update reads the newest release tagged `runes/<name>/…` or `aspects/<name>/…`, otherwise the latest release.

More than one matching asset in a release is an error. If the release has no asset for this kind of plugin and platform, an install clones the repository instead. Records source as `type: release`.

### Install and Update Safety

- A plugin tree containing a symlink that leads outside the plugin directory, or that dangles, is rejected.
- `install --force` and updates assemble the new copy beside the old one and keep the old copy if anything fails. An interrupted operation is recovered by the next install, update or remove of that plugin.
- Credentials in a source URL are not stored (an SSH URL keeps its user name). Updating from a private HTTPS repository therefore needs a git credential helper.

## Enable/Disable

Plugins use an opt-out model: a plugin is enabled by default (when `enabled` is absent or `true` in the manifest).

```bash
arc rune disable git-stats    # sets enabled: false in rune.yaml
arc rune enable git-stats     # sets enabled: true
arc aspect disable clusters   # sets enabled: false in aspect.yaml
```

Disabled plugins are not registered as commands and do not appear in the dashboard, but their files remain on disk for easy re-enabling.

## Updates

Each plugin's source info is persisted in the manifest. Updates are source-aware:

| Source Type | Update Strategy |
|-------------|-----------------|
| `git` | Fresh clone of the recorded URL and ref, then replace the plugin directory |
| `release` | Read the newest release tagged for the plugin, else the latest release (github.com only); replace the plugin directory if its version differs, or skip if there is no matching asset |
| `local` | Compare the version in the source directory, re-copy if newer |
| No source | Skipped (manually installed plugins can't auto-update) |

```bash
arc rune update git-stats     # update a specific rune
arc rune update               # update all runes
```

An update keeps the plugin's enabled state, runs the `update` hook (or the `install` hook when there is no `update` hook), and restores the previous copy if anything fails.