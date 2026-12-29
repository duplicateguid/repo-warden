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

Re-run the failed jobs of the run that the push to `main` started:

```bash
gh run rerun <run-id> --failed --repo duplicateguid/repo-warden
```

A workflow started by hand (`workflow_dispatch`) builds but publishes nothing, since a release needs a push to `main`. If the tag for that version already exists, a run publishes nothing.

## The macOS check

After a run on `main`, the `smoke-macos` job runs [`scripts/smoke-arc.sh`](https://github.com/duplicateguid/repo-warden/blob/main/scripts/smoke-arc.sh) with the `arc-darwin-arm64` binary on a macOS runner. No job waits for it, so the release is already out when it fails: the run turns red, and the fix needs a new version.

## Building the assets locally

```bash
task build-arcanum
```

This writes `arc` and `SHA256SUMS` to `artifacts/projects/arcanum`. The macOS binaries
are built only by CI on `main`, so a local build does not have them. It needs the same tools as a
[source build](../../contributing/setup/), and publishes nothing.
