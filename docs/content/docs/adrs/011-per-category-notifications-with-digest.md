---
date: '2026-12-24'
title: 'Per-Category Notification Preferences with a Global Digest'
draft: false
icon: "notifications"
description: 'Give each notification category its own delivery settings, and roll bursts up on the server into one summary per category.'
weight: 11
tags: ["notifications", "preferences", "digest"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-24 |

## Context and Problem Statement

A refresh across forty repositories produces a notification for each one, while a failed security scan produces one that matters. Users want to be interrupted by the second and not by the first. Which settings can express that?

## Considered Options

1. **Settings per category, plus one digest for all categories**
2. **One global severity floor** and one global desktop switch
3. **Settings per category with a digest window per category**
4. **A digest kept in the browser**

## Decision Outcome

Chosen option: **settings per category, plus one digest for all categories**. How severe an event must be, and whether it may interrupt, differ by category. A burst is a separate problem that no severity floor solves, because routine and important events can share a severity.

**Per category** (`CategoryPreference` in `internal/notification/preferences.go`): enabled, minimum severity, include success, and desktop. Severity is the ladder `info < warning < error`. Success has its own switch because it says how something went, not how serious it is. It was once a step between `info` and `warning`, which made "routine events and problems, but no confirmations" impossible to ask for. Configurations from before that change are converted once, and `schemaVersion` records it, because an old configuration and a new one with success turned off can look the same.

**Digest** (`internal/notification/digest.go`): events are held for a window of 30 seconds, 2, 5 or 15 minutes, then delivered as one summary per category. Errors skip the wait by default. It runs on the server because a browser buffer is lost on reload, and two tabs would each send their own summary.

Muting a category also keeps its events out of the notification panel. An earlier model kept them there as a record; that promise was given up on purpose. Silent events, which only tell the dashboard to refresh, ignore preferences entirely, so switching notifications off does not stop the dashboard from updating.

**Who decides**: the server sends every event with its own two answers, `push` and `inbox`.

- For the panel, a no from the server is final: only the server knows about a change made in another tab. After a yes the event is stored in the browser, and the list still hides what the browser's own copy mutes.
- A toast or desktop popup needs a yes from the server and from the browser's own copy. Something the user just muted then stays quiet while the change is still being saved.

## Consequences

### Positive

- "Security errors on the desktop, refresh results only in the panel" can be expressed directly.
- `info` is a workable default floor, since bursts arrive as one line.
- Individual events are still stored, so a summary loses no detail.

### Negative

- Delivery depends on several questions (deliver, push, inbox, desktop, digest) that must stay consistent. The browser repeats some of the rules, and shared test cases guard the inbox rule.
- Muted events leave no trace in the panel.
- `Normalize()` has to run on stored preferences to fill gaps and convert older shapes.
- One window applies to every category.
