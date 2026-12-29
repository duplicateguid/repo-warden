---
title: "Runes"
description: "CLI plugin system — manifests, installation, and command registration."
icon: "bolt"
draft: false
toc: true
weight: 2
tags: ["plugins", "runes", "cli", "extensibility"]
keywords: ["rune", "plugin", "arcanum", "subcommand"]
---

A **Rune** adds a command to `arc`. It is a standalone executable with a `rune.yaml` manifest, and once installed it behaves like a built-in command, shell completion included.

## Using the bundled `golem` rune

Arcanum ships one rune, `golem`, with the subcommands `build`, `deploy`, `validate` and `repo-version`. There is nothing to install by hand: the daemon writes it to `~/.config/arcanum/runes/golem/`, so `arc golem` works once the daemon has started. It runs the `gol` found on your `PATH`, so install [Golem](https://github.com/duplicateguid/golem) first.

```bash
cd ~/Git/arcanum
arc golem build images
```

Later starts replace its files only when Arcanum bundles a newer version, and keep its enabled state and source. In the dashboard it cannot be disabled or removed.

## Installing and managing runes

```bash
arc rune install <source>
arc rune list [--json]
arc rune info <name>
arc rune update <name>
arc rune update
arc rune disable <name>
arc rune enable <name>
arc rune remove <name> [--yes]
```

- `arc rune install <source>`: install from a local path, git or a release
- `arc rune list [--json]`: list installed runes
- `arc rune info <name>`: manifest, source and commands
- `arc rune update <name>`: update one rune
- `arc rune update`: update all runes
- `arc rune disable <name>`: disable without removing
- `arc rune remove <name> [--yes]`: asks first unless `--yes`

## Sources

```bash
arc rune install <source> [flags]

Flags:
  --force              Overwrite an existing rune with the same name
  --from-source <repo> Clone a monorepo and find the rune in projects/<name>/
  --branch <ref>       Git branch or tag for --from-source (default: main)
```

### Source formats

```bash
# Local path (the directory is copied)
arc rune install ./my-rune
arc rune install ~/Git/my-rune

# GitHub shorthand
arc rune install example-org/arc-git-stats
arc rune install example-org/arc-git-stats@v1.2.0

# Full URL or SSH
arc rune install https://github.com/example-org/arc-git-stats
arc rune install git@github.com:example-org/arc-git-stats.git

# Monorepo subdirectory: installs projects/my-rune/ from the repo
arc rune install my-rune --from-source example-org/monorepo
```

A source is a local path, a GitHub `org/repo` shorthand, or an `https://`, `ssh://` or `user@host:path` git remote; other transports, including `http://` and `git://`, are not cloned.

For a github.com shorthand or URL, the install first looks for a release asset named `arc-rune-*-<os>-<arch>.tar.gz` (using the `gh` CLI): in the release tagged with the `@ref` you give, otherwise in the latest release. If there is no such asset it makes a shallow git clone; more than one matching asset is an error. Sources on other hosts are always cloned. `arc rune update` on a release install reads the newest release tagged `runes/<name>/…`, otherwise the latest release.

A rune containing a symlink that leads outside its directory, or that dangles, is rejected. `install --force` and updates keep the old copy if they fail, and an interrupted operation is recovered by the next install, update or remove of that rune. A lookup with `gh` has 30 seconds, a clone 5 minutes, a download 10 and a hook 20. One that takes longer is stopped and the operation fails, as it does on Ctrl-C.

Credentials in a source URL are not stored, so updating from a private HTTPS repository needs a git credential helper.

### Updating

`arc rune update` (and `arc aspect update`) depends on where the plugin came from:

| Installed from | An update |
|----------------|-----------|
| A git repository | Clones the recorded ref again |
| A release asset | Fetches the newest release |
| A local path | Copies the directory again, only if its version is newer |
| No recorded source | Is skipped |

An update runs `hooks.update`, or `hooks.install` when there is none. It keeps the plugin enabled or disabled as it was, and restores the old copy if it fails.

## Which repository a rune acts on

Arcanum has no `--repo` flag for runes. Arguments are passed to the rune binary unchanged and it runs in your current directory, so `cd` into the repository first:

```bash
cd ~/Git/arcanum && arc golem build images
```

## Environment variables

Rune binaries receive these environment variables:

| Variable | Description |
|----------|-------------|
| `ARCANUM_VERSION` | Arcanum CLI version |
| `ARCANUM_CONFIG_DIR` | Path to `~/.config/arcanum` |
| `ARCANUM_PLUGIN_NAME` | Name of the executing rune |
| `ARCANUM_PLUGIN_DIR` | Absolute path to the rune's install directory |
| `ARCANUM_REPO_PATH` | Repository the rune is run for: the value already set in the environment (the dashboard sets it), otherwise the root of the git repository containing the current directory; empty outside a repository |
| `ARCANUM_VERBOSE` | Currently always `"false"` |

## Writing a rune

Put the executable and a `rune.yaml` like this one in a directory, then `arc rune install ./my-rune`.

```yaml
# ~/.config/arcanum/runes/git-stats/rune.yaml
apiVersion: arcanum.dev/v1
name: git-stats
version: 1.2.0
shortDescription: "Show contribution statistics across all repos"
longDescription: |
    Aggregates git log data across all tracked repos and displays
    contribution stats by author, time range, and repository.
author: example-org
homepage: https://github.com/example-org/arc-git-stats
command: ./bin/git-stats
examples:
    - "arc git-stats --since 30d"
    - "arc git-stats --author udit"
subcommands:
    - name: summary
      description: "Show aggregated summary"
      default: true
    - name: by-author
      description: "Break down by author"
hooks:
    install: task build
    update: task build
source:
    type: git
    url: https://github.com/example-org/arc-git-stats
    ref: main
```

The manifest needs `apiVersion`, `name`, `version`, `shortDescription`, `command` and at least one entry in `examples`, and `command` must be an executable inside the rune directory. `name` starts with a letter or digit, followed by letters, digits, `.`, `_` or `-`, and cannot contain `..`. A rune whose manifest cannot be loaded is skipped with a warning. A rune that sets `minArcanumVersion` is refused by older releases; development builds do not enforce it. A pre-release of Arcanum does not satisfy the release version of the same number, and build metadata is ignored.

To run a different executable on some platforms, add `platforms`. When the list is present, a platform that is not in it is not supported; an entry without `command` uses the top-level one.

```yaml
platforms:
    - os: linux
      arch: amd64
    - os: darwin
      arch: arm64
      command: ./bin/git-stats-darwin
```

### How the commands are registered

Each declared subcommand becomes a command under the rune's name. A subcommand marked `default: true` also runs when you give the rune name alone:

```
arc
├── status          (built-in)
├── pull            (built-in)
├── rune            (built-in — plugin management)
│   ├── install
│   ├── remove
│   ├── list
│   └── ...
├── git-stats       (rune — registered from manifest)
│   ├── summary     (rune subcommand)
│   └── by-author   (rune subcommand)
└── golem           (rune — registered from manifest)
    ├── build
    ├── deploy
    ├── validate
    └── repo-version
```

### Parent commands

A rune can register under an existing built-in command using `parent`:

```yaml
parent: status    # registers as: arc status <rune-name>
```

This is useful for extending built-in commands with plugin-provided sub-actions. Runes cannot register under other runes.
