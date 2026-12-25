+++
title = "Releases"
description = "How releases are cut, what they contain, and how auto-update uses them."
icon = "new_releases"
draft = false
toc = true
weight = 490
+++

Releases are published to [GitHub Releases](https://github.com/duplicateguid/repo-warden/releases)
by the [`ci` workflow](https://github.com/duplicateguid/repo-warden/blob/main/.github/workflows/ci.yaml),
which calls [golem's shared CI](https://github.com/duplicateguid/golem).

## Cutting a Release

Bump [`version.yaml`](https://github.com/duplicateguid/repo-warden/blob/main/version.yaml)
in a pull request. Merging it to `main` publishes a release for that version.

- The build and its tests must pass before anything is published.
- The tag is the bare version, such as `0.69.1`, with no `v` prefix.
- Release notes list the commits since the last release. The **What's New** dialog shows them.
- A merge that leaves the version unchanged publishes nothing.
- Pushing a tag by hand does not start a release.

## Retrying a Release

Re-run the failed jobs, or start the workflow again on `main`:

```bash
gh workflow run ci.yaml --repo duplicateguid/repo-warden --ref main
```

If the tag for that version already exists, the run publishes nothing.

## Assets

| Asset | Description |
|-------|-------------|
| `arc` | Linux/amd64 binary with the web dashboard embedded |
| `SHA256SUMS` | Checksum of `arc`, in `sha256sum` format |

No other platforms are published. On anything other than Linux/amd64 the updater refuses to
update and leaves the installed binary in place.

## Auto-Update

`arc update` and the daemon's periodic check read the latest release and download
its `arc` and `SHA256SUMS` assets with the `gh` CLI, and install `arc` only if its checksum
matches. Both asset names must stay exactly as above, and `SHA256SUMS` must list `arc`.
See [`arc update`](../cli-reference/update/) for its behaviour and
the [`auto_update`](../configuration/) setting to turn the daemon check off.

## Building Release Artifacts Locally

```bash
task build-arcanum
```

This writes `arc` and `SHA256SUMS` to `artifacts/projects/arcanum`, the same files a
release contains. It needs the same tools as a
[source build](../getting-started/#prerequisites), and publishes nothing.
