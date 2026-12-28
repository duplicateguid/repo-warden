---
date: '2026-12-24'
title: 'Run the git CLI Instead of a Git Library'
draft: false
icon: "commit"
description: 'Read and change repositories by running the installed git binary, not through a Go implementation of git.'
weight: 2
tags: ["architecture", "git"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-24 |

## Context and Problem Statement

Arcanum reports branch, status, ahead and behind counts and worktrees for every tracked repository, and it fetches, pulls, rebases and pushes them. Should it do that with a Go library or with the `git` binary the user already has?

## Considered Options

1. **Run the `git` binary** with `os/exec`
2. **go-git**, a git implementation in pure Go
3. **git2go**, Go bindings for libgit2

## Decision Outcome

Chosen option: **run the `git` binary**, because the dashboard must agree with what the user sees in a terminal. Using the same program, with the same configuration, credential helpers, SSH setup and hooks, gives that agreement without reimplementing any of it.

- Commands in `internal/git` go through a small `Runner` interface that calls `git -C <repo> …`. Tests replace the runner. [ADR 019](../019-bounded-subprocesses/) says how long each may take.
- Status and worktree listings use `--porcelain`, git's stable format for scripts.

## Consequences

### Positive

- Private remotes work with whatever authentication the user has already set up, as long as git does not have to ask for a user name or password.
- Worktrees, hooks and custom configuration behave as they do on the command line.
- No git library or C dependency has to be built in or kept up to date.

### Negative

- `git` must be installed and on `PATH`.
- Every query starts a process, which adds up when many repositories are refreshed.
- Results arrive as text and have to be parsed; commands without a porcelain format are more exposed to changes in git's output.
