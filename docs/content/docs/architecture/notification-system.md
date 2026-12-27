---
title: "Notification System"
description: "Architecture of the real-time notification system: event bus, digest aggregator, persistent store, WebSocket push, REST API, and the per-category preference model."
icon: "bell"
draft: false
toc: true
weight: 465
tags:
  - architecture
  - notifications
  - websocket
  - real-time
keywords:
  - notification system
  - event bus
  - digest aggregator
  - websocket push
  - per-category preferences
---

This document describes the notification subsystem that provides real-time, persistent, user-configurable notifications across the Arcanum dashboard. It reflects the redesign that replaced the single global severity floor with a per-category delivery contract, added a server-side digest aggregator, and cut the category and event-type inventory down to what the code actually emits.

## Overview

A notification travels from a background operation to the browser through an in-process event bus. Three consumers subscribe to that bus independently: the **store** persists it, the **hub** pushes it over WebSocket, and the **digester** may hold it back and later publish a single roll-up in its place.

```
┌─────────────────────────────────────────────────────────────┐
│  Event Sources (Go backend)                                 │
│  ┌────────────┐ ┌────────────┐ ┌────────────┐ ┌──────────┐  │
│  │ Scheduler  │ │ Security   │ │ Command    │ │ System   │  │
│  │ (refresh)  │ │ (scan/fix) │ │ Runner     │ │ updates  │  │
│  └──────┬─────┘ └──────┬─────┘ └──────┬─────┘ └────┬─────┘  │
│         │              │              │            │        │
│         ▼              ▼              ▼            ▼        │
│  ┌──────────────────────────────────────────────────────┐  │
│  │                  EventBus (pub/sub)                   │  │
│  │      Bounded channels · Fan-out · Drop-oldest        │  │
│  └───┬───────────────────┬────────────────────┬─────────┘  │
│      │                   │                    │            │
│ ┌────▼─────┐      ┌───────▼──────┐     ┌───────▼────────┐   │
│ │  Store    │      │  Hub (WS)    │     │   Digester     │   │
│ │ (JSON)   │      │  Broadcast   │     │ per-category   │   │
│ │ persists │      │  push        │     │ roll-up ───────┼───┼─┐ re-publishes
│ └────┬─────┘      └───────┬──────┘     └────────────────┘   │ │ <cat>.digest
│      │                    │                                 │ │ onto the bus
│      │                    │◀────────────────────────────────┼─┘
│ ┌────▼──────┐      ┌───────▼──────────────────┐             │
│ │ REST API  │      │ WebSocket /ws/notifs     │             │
│ │ /api/notifs│     │ gorilla/websocket        │             │
│ └────┬──────┘      └───────┬──────────────────┘             │
└──────┼───────────────────-─┼───────────────────────────────┘
       │                     │
       ▼                     ▼
┌─────────────────────────────────────────────────────────────┐
│  Browser (React)                                            │
│  NotificationProvider (Context + useReducer)                │
│  ├── useNotifications hook (REST fetch + WS push)           │
│  ├── NotificationBell (header icon + badge)                 │
│  ├── NotificationPanel (popover, single unfiltered list)    │
│  └── SettingsContent → Notifications                        │
└─────────────────────────────────────────────────────────────┘
```

The digester is the only consumer that feeds back into the bus: when a window closes it publishes a synthetic `<category>.digest` event, which the store skips (it is transient) and the hub pushes like any other event.

## Backend Architecture

### Data Model (`internal/notification/types.go`)

Every notification has a deterministic structure:

| Field       | Type                | Description |
|-------------|---------------------|-------------|
| `id`        | `string`            | Random 16-byte hex identifier |
| `type`      | `EventType`         | Dot-separated event type (e.g. `security.scan.complete`) |
| `severity`  | `Severity`          | `info`, `success`, `warning`, or `error` |
| `title`     | `string`            | Human-readable summary |
| `detail`    | `string`            | Optional extended description |
| `repoId`    | `string`            | Optional repository identifier for click-to-navigate |
| `timestamp` | `time.Time`         | When the event occurred |
| `read`      | `bool`              | Whether the user has seen this notification |
| `actionUrl` | `string`            | Optional app-relative path for click-through (see [Click-through and deep links](#click-through-and-deep-links)) |
| `metadata`  | `map[string]string` | Arbitrary key-value pairs |
| `silent`    | `bool`              | Internal signal — pushed to clients but never persisted or surfaced |
| `transient` | `bool`              | Shown but not archived — used for digest roll-ups |

#### `silent` vs `transient`

The two flags both keep a notification out of the store, but for opposite reasons, and they are not interchangeable.

- **`silent`** marks an *internal signal*. It is broadcast over the WebSocket hub so the UI can live-refresh a pane, but it is never persisted, never toasted, and never shown in the notification center. `refresh.pr.complete` and `refresh.ecosystem.complete` are emitted this way: detection and PR-cache refreshes are housekeeping nobody acts on, but the UI needs to know the underlying data changed.
- **`transient`** marks a notification that *should* be shown to the user — as a toast or desktop popup — but must not be archived, because archiving it would double-count. Digest roll-ups are the only transient notifications: the individual events they summarise are already in the store, so persisting the summary too would show the same events twice in the panel.

Both flags are honoured in one place on the persistence side — `Store.SubscribeToBus` skips an event when either `Silent` or `Transient` is set — so the archive stays a faithful record of the individual events and nothing else.

#### Severity and the success axis

Severity is used for two different jobs, and Arcanum keeps them in two different
functions because conflating them is what produced a settings UI that claimed
success was more severe than info.

`SeverityRank` is the **min-severity ladder** — a genuine magnitude:

```
info (0) < warning (1) < error (2)
```

`success` is deliberately **not on this ladder** and ranks `-1`, alongside
unrecognised severities. Success is a *valence*, not a magnitude: "a fix PR was
created" is not more severe than "a refresh finished", it is a different kind of
statement. It is governed instead by each category's `include_success` flag.

`SeverityPriority` is the **prominence ordering**, and does cover all four:

```
info (0) < success (1) < warning (2) < error (3)
```

This is used for display only — chiefly the digest's headline severity and its
breakdown ordering, where a window holding successes and infos should lead with
the success. The original single `SeverityRank` encoded exactly this ordering;
it was always right for prominence and only ever wrong as a filter floor, so it
keeps that job here under a name that says so.

Splitting the axes also makes a previously unsayable preference sayable:
"routine chatter and problems, but no success confirmations" (`min_severity:
info`, `include_success: false`). Under the single ladder, any floor low enough
to include `info` necessarily swept in `success` too.


#### Categories

Categories are derived from the event-type prefix (the text before the first dot). The exception is `session_waiting`, which has no prefix and is looked up: it belongs to `system`. There are four emitted categories.

| Category    | Display label | Notes |
|-------------|---------------|-------|
| `refresh`   | Git           | Background git refresh + sync |
| `security`  | Security      | CVE scans and fixes |
| `command`   | Commands      | Long-running command completion |
| `system`    | System        | Server lifecycle, self-update and agent sessions waiting for you |

`CategoryLabel` is the canonical display name and lives on the server so digest titles rendered server-side read the same as headings rendered in the UI (note `refresh` renders as **Git**).

#### Event types

The concrete event types are the ones actually emitted; dead constants were removed. Two of the refresh events and `familiar_changed` are silent signals rather than user-visible notifications:

| Category  | Event types |
|-----------|-------------|
| refresh   | `complete`, `error`, `diverged`, `pr.complete` *(silent)*, `ecosystem.complete` *(silent)* |
| security  | `scan.complete`, `scan.failed`, `fix.complete`, `fix.failed` |
| command   | `complete` — failures reuse this type with an `error` severity rather than a separate `command.failed` |
| system    | `update`, `session_waiting` |

`familiar_changed` *(silent)* says that [agent sessions or worktree states]({{< relref "/docs/plugins/familiars" >}}) changed. It has no category of its own, which does not matter for a signal that is only pushed to clients.

On top of these, the digester publishes one synthetic event per category, `<category>.digest` (e.g. `refresh.digest`), built by appending `EventDigestSuffix`. `IsDigest()` recognises them and `DigestEventType(cat)` constructs them.

Notifications are created via the `New()` builder with functional options:

```go
n := notification.New(
    notification.EventSecurityFixComplete,
    notification.SeveritySuccess,
    "Security fix PR created for my-repo",
    notification.WithRepoID("my-repo"),
    notification.WithActionURL("/repo/my-repo?tab=security"),
    notification.WithDetail("1 vulnerability remediated"),
)
```

`AsSilent()` and `AsTransient()` set the two flags described above.

### Event Bus (`internal/notification/bus.go`)

The `EventBus` is an in-process pub/sub hub that decouples producers from consumers.

- **Subscribe** with an optional `SubscribeFilter` (by category and/or event types); returns an unsubscribe func.
- **Publish** delivers to all matching subscribers.
- **Bounded channels** (256-event buffer per subscriber, `defaultChannelSize`) stop a slow consumer from blocking publishers.
- **Drop-oldest overflow** — when a subscriber's buffer is full, the oldest event is drained to make room, so a stalled consumer loses history rather than stalling the whole bus.
- **Thread-safe** via `sync.RWMutex`.

```go
bus := notification.NewEventBus()
unsub := bus.Subscribe(notification.SubscribeFilter{
    Categories: []notification.Category{notification.CategorySecurity},
}, func(e notification.Event) {
    log.Printf("Security event: %s", e.Notification.Title)
})
defer unsub()
```

`PublishIfBus(bus, n)` is a nil-safe helper: it is a no-op when the bus is nil, so hooks placed in handlers do not break tests that construct a server without a bus.

### Digest aggregator (`internal/notification/digest.go`)

The `Digester` collapses a burst of notifications into one summary per category. The problem it solves is structural, not cosmetic: a refresh sweep across forty repositories emits one notification *per repo*, so any severity floor low enough to be useful is also low enough to bury the user — which is what pushes people to raise the floor and then miss things. Digest mode inverts that: it buffers a rolling window's arrivals and delivers a single roll-up per category ("Git · 38 notifications — 1 error, 3 warnings across 38 repos"). That is what makes an `info` floor a sane default.

- It lives on the **server**, next to the bus, deliberately. A 15-minute window cannot survive on the client: a reload would discard the buffer and two open tabs would each keep their own.
- Preferences are read **per event** via a `func() Preferences` accessor, so toggling digest mode takes effect immediately without restarting the aggregator.
- When a window closes, `flush` publishes a `<category>.digest` notification carrying the window's worst severity, a severity breakdown in the detail line, and `category`/`count`/`repoCount` metadata. It is marked `AsTransient()`, so the store skips it while the hub still pushes it. A window that held a single notification borrows that notification's title verbatim rather than reading "Git · 1 notification".
- On `Stop()`, any open windows are flushed so a shutdown does not silently swallow buffered notifications.

`ShouldDigest(prefs, n)` decides whether a given notification is buffered instead of delivered immediately. A notification is **not** digested when digest mode is off, when it is `Silent`, when it is itself a digest event, when it is `session_waiting` (a session is stopped until you answer it, so it is never held back), or — if `BreakOutErrors` is set — when it is an `error`. Otherwise it is digested only if it would pass `ShouldDeliver`. The frontend applies the same rule so a notification is never both digested and toasted.

With digest mode off, the frontend can collapse repeats of the same event on the same repository into one toast. `session_waiting` is excluded from this too, because each waiting session needs its own answer.

### How the preference checks compose (`internal/notification/preferences.go`)

Delivery uses each event's per-category contract rather than one flat global filter. The answers to "should this appear at all", "should it pop a desktop notification", and "should it be digested" are three separate questions with three separate functions.

**`ShouldDeliver(n)`** — is this notification allowed through at all? The checks short-circuit in order:

1. master toggle (`Enabled`) — off means nothing is delivered;
2. explicit per-type mute (`MutedTypes`, always fully-qualified event types like `security.scan.failed`, never bare category names);
3. the category contract — the category must exist and be `Enabled`;
4. if the event is a digest, it is delivered here (it summarises notifications that already passed their own checks, so it skips the remaining step);
5. finally, the severity axes: a `success` notification is delivered if and only if the category's `IncludeSuccess` is set; everything else must clear the ladder, `SeverityRank(n.Severity) >= SeverityRank(category.MinSeverity)`.

**`ShouldDesktopNotify(n)`** is strictly narrower: the notification must first be deliverable, *and* its category's `Desktop` flag must be set. Desktop is therefore a per-category decision, not a global one — you can ask for security errors on the desktop and keep refresh summaries in the panel only, which the old single global `browserNotify` could not express.

**`ShouldDigest(prefs, n)`** (above) governs whether delivery is deferred into a roll-up.

`Normalize()` is called on every read and before every write. It fills in anything missing, corrects an unknown digest window or severity, migrates a pre-redesign config (see [Configuration → notification_preferences](/docs/configuration/#notification_preferences) for the on-disk shape and the migration note), and drops categories that no longer exist — so a partial `PUT` from the UI can never leave the stored model half-populated.

### Store (`internal/notification/store.go`)

File-backed persistent storage at `~/.config/arcanum/notifications.json`.

- **Lazy loading** — reads from disk on first access.
- **Auto-pruning** — on every `Add`, removes items older than 30 days (`defaultMaxAge`) and trims to the 500 most recent (`defaultMaxItems`).
- **Atomic writes** — temp file + rename to prevent corruption.
- **Thread-safe** — `sync.RWMutex`.
- **Filtering** — by category, event type, read state, date range, with pagination.
- **Skips signals** — `SubscribeToBus` does not persist a notification whose `Silent` or `Transient` flag is set.

### WebSocket Hub (`internal/notification/hub.go`)

The Hub manages WebSocket connections for real-time push.

- **Client lifecycle** — register/unregister via channels, a goroutine pair (read + write pump) per client.
- **Ping/pong** — 30s ping period (`pingPeriod`), 60s pong timeout (`pongWait`), 10s write deadline (`writeWait`) for connection health.
- **Slow-client drop** — a client whose send buffer (64 items, `sendBufSize`) fills is disconnected rather than allowed to back up the hub.
- **Envelope format** — JSON `{"type":"notification","data":{…}}`, with a `{"type":"connected","data":{}}` envelope sent immediately on connect.
- **Bus integration** — `SubscribeToBusWithPreferences()` wires the hub to broadcast every published event, silent and transient included, since the UI needs both. Each envelope also carries the server's `push` and `inbox` decisions (`ShouldPush` / `ShouldShowInInbox`).

### REST API (`internal/server/notification_handlers.go`)

Nine endpoints under `/api/notifications`, all behind the auth middleware:

| Method | Path | Description |
|--------|------|-------------|
| `GET`    | `/api/notifications`              | List with filters (category, type, read, limit, offset). Results are filtered through `ShouldDeliver` server-side. |
| `POST`   | `/api/notifications/read`         | Mark specific IDs as read |
| `POST`   | `/api/notifications/read-all`     | Mark all as read |
| `DELETE` | `/api/notifications`              | Delete by IDs |
| `GET`    | `/api/notifications/unread-count` | Unread count, filtered through `ShouldDeliver` |
| `GET`    | `/api/notifications/preferences`  | Get preferences (normalised) |
| `PUT`    | `/api/notifications/preferences`  | Update preferences (normalised before persisting) |
| `GET`    | `/api/notifications/metadata`     | Backend-driven lists that populate the settings surfaces |
| `POST`   | `/api/notifications/test`         | Publish a test notification for a category and report whether it is delivered, desktop-notified or digested |

`GET /api/notifications/metadata` exists so the settings UI is driven by the backend rather than a hand-maintained second copy of the same lists. It returns the live `categories`, the offered `digestWindows`, and the `severities` in rank order.

Both preference reads and the list/unread endpoints read the stored preferences **under the config lock** (`notificationPrefs()` wraps the read in `readConfig`) and normalise the copy before use, closing the data race the previous list handler had against `handleUpdatePreferences`.

WebSocket endpoint: `GET /ws/notifications?token=…` (auth via query param, outside the `/api` group).

### Event Sources

Background operations emit events via `PublishIfBus()`:

| Source | Events emitted |
|--------|----------------|
| **Scheduler** (`internal/scheduler/scheduler.go`) | `refresh.complete`, `refresh.error`, `refresh.diverged` |
| **Server sync** (`internal/server/server.go`) | `refresh.complete` (manual sync), `refresh.ecosystem.complete` *(silent)* |
| **PR handlers** (`internal/server/pr_handlers.go`) | `refresh.pr.complete` *(silent)* |
| **Security scanner** (`internal/security/scanner.go`) | `security.scan.complete`, `security.scan.failed` |
| **Security fixer** (`internal/security/fixer.go`) | `security.fix.complete`, `security.fix.failed` |
| **Command runner** (`internal/server/command_runner.go`) | `command.complete` (for commands over the duration threshold; failures carry an `error` severity) |
| **Daemon** (`cmd/daemon_foreground.go`) | `system.update` |
| **Familiar watcher** (`internal/server/familiar_handlers.go`) | `session_waiting`, `familiar_changed` *(silent)* |

## Server Wiring

In `internal/server/server.go`, the subsystem is assembled in `New()`:

1. Create the `EventBus`, `Store`, `Hub`, and `Digester`.
2. Subscribe the store and hub to the bus; the digester subscribes in its own `Start()`.
3. Wire the bus into the scheduler, scanner, fixer, and command runner.
4. Start the hub's `Run()` goroutine and the digester.
5. `setupRoutes()` registers the REST + WebSocket endpoints.
6. `Close()` stops the hub and stops the digester (which flushes any open windows).

The digester reads preferences through `s.notificationPrefs`, so digest settings changed at runtime take effect on the next event.

## Frontend Architecture

### API client & hook (`src/app/api/notifications.ts`, `src/app/hooks/useNotifications.ts`)

`useNotifications()` manages the notification lifecycle: an initial REST fetch, a WebSocket connection with exponential-backoff reconnect, reducer-based state (`APPEND`, `MARK_READ`, `MARK_ALL_READ`, `DELETE`, `SET_ALL`), optimistic updates that reconcile via a refresh on API failure, toast integration (sonner) when the panel is closed, and native desktop notifications when the tab is hidden and permission is granted. Desktop delivery honours the per-category `Desktop` contract via the same `ShouldDesktopNotify` logic mirrored on the client, and digesting is mirrored client-side so a notification is never both toasted and rolled into a digest.

### Context (`src/app/context/NotificationContext.tsx`)

`NotificationProvider` wraps the app in `main.tsx` and exposes `useNotificationContext()` to any component.

### Event-Driven UI Refresh (`src/app/hooks/useLiveRefresh.ts`)

The same WebSocket stream that drives notifications keeps data views live. Every socket message is re-broadcast on a window event, and `useLiveRefresh(eventTypes, handler, opts)` subscribes to a chosen set of event types, debounces bursts, and optionally gates on tab visibility. This is what makes the *silent* signals useful:

- **Repo list** (`views/useRepoWorkspace.ts`) refetches on `refresh.complete`, `refresh.ecosystem.complete`, and `security.scan.complete`; in-flight repos are preserved so background refreshes don't clobber optimistic state.
- **Security tab** (`SecurityTab.tsx`) refetches on `security.scan.complete`/`security.fix.complete` for its repo.
- **Pull Requests view** (`PullRequestsView.tsx`) refetches on the silent `refresh.pr.complete` signal, but only while the tab is visible.
- **Familiars and repository worktrees** (`views/useFamiliars.ts`, `RepoDetailContent.tsx`) refetch on `familiar_changed` and `refresh.pr.complete`, but only while the tab is visible.

### Bell & Panel

The **Bell** (`NotificationBell.tsx`) shows the ringing variant only when something needs attention (an unread `error` or `warning`), a badge that is red only when attention is needed and a quiet pill otherwise, and an accessible name that states what the count means. The **Panel** (`NotificationPanel.tsx`) is a GitHub-style popover showing a single, unfiltered, reverse-chronological list with `IntersectionObserver` auto-mark-as-read (1s visibility threshold, batched), severity icons, click-to-navigate, and relative timestamps.

The panel deliberately has **no category filter**. Each row already states its severity (icon), title, detail, repository and age, so category tabs would restate what the rows say and consume limited popover height. Category is a *routing* concept, decided in preferences before a notification is delivered; by the time something reaches the panel the user has already opted into seeing it. **Clear** clears everything.

### Click-through and deep links

A notification is delivered on three surfaces, and all three follow the same destination.

`notificationDeepLink()` (`src/app/lib/deepLinkNavigation.ts`) is the single rule for what may be followed: an app-relative path, and nothing else. An absolute URL handed to the router resolves as a relative path and lands nowhere; a protocol-relative `//host/path` passes a naive "starts with `/`" test while naming another origin entirely, so both are refused. A row with no followable `actionUrl` falls back to the repo-detail handler inferred from `repoId`, and a row with neither is not interactive.

The **panel** renders inside the router and navigates directly. The **toast** and the **OS popup** cannot: `NotificationProvider` is mounted *above* `BrowserRouter` (see `main.tsx`), so the code that raises them has no `useNavigate`. Rather than move the provider under the router's lifecycle, the intent travels as a request — `requestDeepLink(url)` — and `useDeepLinkNavigation()`, mounted once inside `AppInner`, performs it. The provider says *where to go*; the routed tree owns *going*. A toast offers this as an explicit **Open** action rather than as a whole-surface hit target, because a toast is also how you learn something you did not ask about and a full-width target navigates people reaching for the close button. An OS popup is only ever raised while the window is hidden, so its click is unambiguous; it focuses the window before navigating.

### Settings

The Notifications tab (`components/notifications/NotificationSettings.tsx`) renders the per-category matrix — one row per category with **on/off**, **minimum severity**, **success**, and **desktop** — plus the global digest controls (enable, window, break-out-errors, include-desktop). Its options are populated from `GET /api/notifications/metadata`, and a test-delivery card sends a test notification for a chosen category.

## Design Decisions

1. **In-process bus** — Arcanum is a single-binary local tool, so there is no external broker. The bounded channel with drop-oldest gives back-pressure without blocking producers.
2. **Server-side digest** — a rolling window must survive a browser reload and stay consistent across tabs, which is only possible next to the bus. The individual events are still persisted, so the panel remains a complete archive and a digest can be expanded into its constituents.
3. **Per-category contracts over a global floor** — severity and desktop genuinely differ per category; no single global pair can say "security errors on the desktop, refresh summaries in the panel only." See [ADR 011](/docs/adrs/011-per-category-notifications-with-digest/).
4. **File-backed store** — JSON with atomic writes matches the existing config/session storage pattern; no database dependency.
5. **Preferences in `config.yaml`** — notification preferences live alongside other config under the `notification_preferences` key, using the same load/save cycle, and are normalised on every read and write.
