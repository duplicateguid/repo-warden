---
date: '2026-12-29'
title: 'Background Scans Yield'
draft: false
icon: "low_priority"
description: 'Scan every repository daily from the one scan queue, in a lane that waits for, and gives way to, every other scan, at low CPU and I/O priority.'
weight: 27
tags: ["architecture", "security", "reliability"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-29 |

## Context and Problem Statement

A sync scans only a repository that it changed, so the result of a quiet repository grows old while new vulnerabilities are published. A daily scan of all of them closes that gap, but it can take hours, on a machine that somebody works on. How should those scans share it with the ones that somebody waits for?

## Considered Options

1. **One queue, first come, first served**, with the daily scans added to it
2. **A second scanner for the daily scans**, running beside the first
3. **One queue with a background lane** that yields to every other scan

## Decision Outcome

Chosen option: **a background lane**. Scans still run one at a time, and a daily scan never makes anybody wait.

- In one queue without lanes, a scan that the user starts would wait behind every repository that was due.
- A second scanner would double the load when it matters most, and two scans of one repository would write the same SBOMs and reports.
- **A background scan is taken only while no other scan waits.** A scan that the user or a sync asks for, of any repository, stops a running background scan. That one saves and publishes nothing, and is queued again, unless the new scan is of the same repository and so does its work. The end of the service does the same, so the last result stays.
- **Its commands run at `nice 19` and in the idle I/O class on Linux**, and elsewhere at the usual priority.
- **It is news only when it finds more** vulnerabilities than the last completed scan. Otherwise its events are silent and no notification is raised: views refresh when a scan completes, and a failed one shows the next time the page loads the repository.
- **The server feeds it one due repository at a time.** A repository is due when its stored result is more than 24 hours old or there is none, so no other state is kept. SBOMs that exist are not rebuilt.

### Positive Consequences

- The findings of an unchanged repository are at most about a day old while the daemon runs and the scans keep up.
- A scan that somebody waits for does not wait behind background scans.

### Negative Consequences

- The work of a stopped background scan is lost. While other scans keep arriving, it may not finish for a long time.
- Low priority does not reach work that another process does, such as an image build in the Docker daemon.
- A daily scan that fails replaces the stored findings until a later scan completes. Only their number, `lastCompletedTotal`, is kept.
- A golem repository whose build always fails is built again on every daily scan.
- For a golem repository, the scan reads the SBOMs of the last build, which may be older than the checked-out commit.

## Links

- Builds on [ADR 019](../019-bounded-subprocesses/)
