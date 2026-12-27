+++
title = "Publishing a release"
description = "How maintainers cut and retry a release."
icon = "publish"
draft = false
toc = true
weight = 493
tags = ["release", "golem", "ci"]
+++

The [`ci` workflow](https://github.com/duplicateguid/repo-warden/blob/main/.github/workflows/ci.yaml), which calls [golem's shared CI](https://github.com/duplicateguid/golem), publishes releases.

## Cutting a release

Bump [`version.yaml`](https://github.com/duplicateguid/repo-warden/blob/main/version.yaml)
in a pull request. Merging it to `main` publishes a release for that version.

- The build and its tests must pass before anything is published.
- The tag is the bare version, such as `0.69.1`, with no `v` prefix.
- Release notes list the commits since the last release. The **What's New** dialog shows them.
- A merge that leaves the version unchanged publishes nothing.
- Pushing a tag by hand does not start a release.

## Retrying a release

Re-run the failed jobs, or start the workflow again on `main`:

```bash
gh workflow run ci.yaml --repo duplicateguid/repo-warden --ref main
```

If the tag for that version already exists, the run publishes nothing.

## Building the assets locally

```bash
task build-arcanum
```

This writes `arc` and `SHA256SUMS` to `artifacts/projects/arcanum`, the same files a
release contains. It needs the same tools as a
[source build](../../contributing/setup/), and publishes nothing.
