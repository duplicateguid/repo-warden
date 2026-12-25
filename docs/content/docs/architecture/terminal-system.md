---
title: "Terminal System"
description: "Architecture of the xterm.js terminal, PTY backend, WebSocket transport, and TLS security layer."
icon: "terminal"
draft: false
toc: true
weight: 460
tags: ["terminal", "architecture", "websocket", "pty", "tls"]
keywords: ["xterm.js", "pseudo-terminal", "WebSocket", "TLS", "creack/pty"]
---

This document describes the terminal subsystem (see [ADR 007](/docs/adrs/007-pty-terminal-and-command-allowlist/)). It covers the full stack: frontend terminal emulator, WebSocket transport, PTY backend, TLS/HTTPS, and authentication.

## Overview

```
┌─────────────────────────────────────────────────────────┐
│  Browser (Windows / Linux)                              │
│                                                         │
│  xterm.js Terminal                                      │
│  ├── FitAddon (auto-resize to container)                │
│  ├── SearchAddon (loaded, no key binding yet)           │
│  └── WebLinksAddon (clickable URLs)                     │
│           │                                             │
│           │ WebSocket (wss:// or ws://)                  │
│           ▼                                             │
│  ┌─────────────────────────────────────────┐            │
│  │  Go Server (arc daemon foreground)      │            │
│  │                                         │            │
│  │  GET /ws/terminal?repo=...&token=...    │            │
│  │  ├── gorilla/websocket upgrade          │            │
│  │  ├── Token auth validation              │            │
│  │  └── PTY allocation                     │            │
│  │       ├── creack/pty (Linux/WSL)        │            │
│  │       └── unsupported on Windows        │            │
│  │                                         │            │
│  │  WS read  → PTY stdin                   │            │
│  │  PTY stdout → WS write                  │            │
│  │  Resize msg → PTY Setsize()             │            │
│  └─────────────────────────────────────────┘            │
└─────────────────────────────────────────────────────────┘
```

## Frontend

### xterm.js Integration

All terminal output in the web UI uses [xterm.js](https://xtermjs.org/) for the interactive Terminal tab, while other tabs (Golem Ops, Fleet, Cluster) use the enhanced `SessionOutputPane` with virtual scrolling, search, copy, line numbers, and smart links. xterm.js provides:

- Full VT100/VT220 terminal emulation
- Cursor control, line clearing, `\r` overwrite (progress bars work)
- Built-in selection, copy, and paste
- Theme API mapped to `--arc-*` CSS variables
- Unicode support, including nerd font glyphs

### Addons

| Addon | Purpose |
|-------|---------|
| `FitAddon` | Auto-resize terminal to container dimensions |
| `SearchAddon` | Loaded, but the Terminal tab has no search shortcut or overlay |
| `WebLinksAddon` | Clickable URLs in terminal output |

### WebSocket Connection

The frontend connects via WebSocket to `/ws/terminal`:

```typescript
const ws = new WebSocket(`${location.protocol === 'https:' ? 'wss:' : 'ws:'}//${location.host}/ws/terminal?repo=${encodeURIComponent(repoPath)}&token=${token}`);
```

The scheme follows the page: `wss://` over HTTPS, `ws://` over HTTP.

#### Message Protocol

| Direction | Type | Format |
|-----------|------|--------|
| Client → Server | Input | Raw binary (terminal keystrokes) |
| Client → Server | Resize | JSON: `{"type":"resize","data":{"cols":80,"rows":24}}` |
| Server → Client | Output | Raw binary (PTY output) |
| Server → Client | Session | JSON: `{"type":"session","data":"<session-id>"}` |
| Server → Client | Exit | JSON: `{"type":"exit"}` |
| Server → Client | Error | JSON: `{"type":"error","data":"..."}` |

## Backend

### PTY Allocation

Each terminal tab gets its own PTY-backed shell process:

- **Linux/WSL:** `creack/pty` allocates a native Linux pseudo-terminal
- **Windows:** Returns an error — interactive terminal requires WSL

Platform-specific code is isolated behind `//go:build` tags:

```
internal/terminal/
├── pty.go           # Session type (Read/Write/Resize/Close)
├── pty_unix.go      # //go:build !windows — creack/pty implementation
└── pty_windows.go   # //go:build windows — stub returning an error
```

### Shell Environment

The PTY shell inherits the user's full environment:

```go
cmd := exec.Command(shell, "-l")  // login shell ($SHELL or /bin/bash)
cmd.Dir = repoPath
cmd.Env = os.Environ()
```

This ensures tools like `git`, `kubectl`, `gol`, and `helm` are available, matching the user's normal terminal experience.

### Session Lifecycle

| Event | Action |
|-------|--------|
| WebSocket opened | Allocate PTY, start shell, begin I/O bridge |
| Client sends input | Write to PTY stdin |
| PTY produces output | Write to WebSocket |
| Client sends resize | Call `pty.Setsize(rows, cols)` |
| WebSocket closed | Send SIGHUP to shell, clean up PTY |
| Idle timeout (30 min) | Graceful kill + cleanup |
| Server shutdown | Kill all active PTY sessions |

### WebSocket Endpoint

```go
// Route registration (outside /api group — auth via query param)
r.Get("/ws/terminal", func(w http.ResponseWriter, r *http.Request) {
    if !s.wsAuthorized(w, r) { // ?token=
        return
    }
    s.handleTerminalWS(w, r)
})
```

The handler:
1. Requires the auth token in the `token` query parameter, and a `repo` that is tracked
2. Upgrades HTTP to WebSocket via `gorilla/websocket`, rejecting a disallowed `Origin` with `403`
3. Allocates a PTY with the repo path as working directory
4. Spawns two goroutines: PTY→WS and WS→PTY
5. Blocks until the connection closes or the shell exits

## Security

### TLS / HTTPS

TLS is **on by default** (except under WSL, where it defaults to HTTP). It is
configured via `config.yaml`:

```yaml
listen_address: "127.0.0.1"    # default: localhost only
tls:
  enabled:                      # unset = HTTPS, but HTTP on WSL
  cert_file: ""                 # custom cert path (optional)
  key_file: ""                  # custom key path (optional)
```

When `tls.enabled` is unset, Arcanum serves HTTPS everywhere except WSL, where a
Linux server and a Windows browser make cross-OS trust impractical, so it falls
back to HTTP. Set `tls.enabled: true` to force HTTPS, or `tls.enabled: false` to
force HTTP. With TLS off, the auth token and all terminal traffic travel
unencrypted.

#### Certificate Generation & Trust

Trust is set up **once, interactively**, by `arc daemon install` (and `task dev`)
— never by the long-running daemon, which runs unprivileged. The flow:

1. Ensure **mkcert** (and `libnss3-tools` for `certutil`) is installed, installing
   it with `apt-get` if missing.
2. Generate certs under `~/.config/arcanum/tls/`:
   - **CA:** ECDSA P-256, 10-year validity
   - **Server cert:** ECDSA P-256, 1-year validity, auto-renewed
   - **SANs:** `localhost`, `127.0.0.1`, `::1`, `arcanum`, system hostname
3. Run `mkcert -install` to add the CA to the system store **and** the NSS stores
   used by Firefox and Chromium-based browsers — the only reliable way to make
   *every* browser trust the certificate.

This may prompt once for `sudo`. Afterwards HTTPS works in all browsers with no
follow-up commands. The daemon itself only loads the already-generated certs.

If mkcert cannot be installed, Arcanum falls back to generating certs with Go's
`crypto/x509` and installing the CA into the system store only; browsers using
their own NSS store may still warn. Run `arc tls trust` to retry the mkcert path.

#### CLI Commands

```bash
arc tls status       # Show TLS config, cert paths, WSL detection
arc tls trust        # Install mkcert (if needed) + trust the CA in all browsers
arc tls regenerate   # Force-regenerate certificates and reinstall trust
arc tls export-ca    # Print the CA cert path to stdout
```

### Token Authentication

A random 32-byte token is generated on each server startup:

1. The token is embedded into the served HTML page via a `<meta name="arc-auth-token">` tag
2. The frontend JavaScript reads it and includes it in API requests and WebSocket URLs, re-reading it after a daemon restart
3. External API callers (curl, scripts) must send `Authorization: Bearer <token>` (`/api/health` and `/api/version` are exempt)
4. The startup log prints only the first 8 characters; take the full token from the served page

Browser users experience **zero friction** — the token is transparent.

### Other Security Measures

| Measure | Description |
|---------|-------------|
| Localhost binding | Default `127.0.0.1` — not exposed to the network |
| Host header check | Every request must name `localhost`, a loopback IP, `arcanum` ([conditions apply over plain HTTP](../../configuration/#listen_address-and-allowed_origins)), the listen address (any IP when it is a wildcard) or the host of an `allowed_origins` entry; otherwise `421` |
| WebSocket Origin check | No `Origin`, same origin (including the scheme), `allowed_origins`, or the `ARCANUM_DEV_ORIGIN` origin when set; otherwise `403` |
| CORS restriction | Same-origin, plus `allowed_origins` and the `ARCANUM_DEV_ORIGIN` origin when set. A listed origin can read the auth token and open a terminal |
| Security headers | `Content-Security-Policy`, `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`, `Referrer-Policy` |
| Rate limiting | Max 3 concurrent commands per repo, 10 global |
| Command allowlist | The command runner accepts only `arc`, `git`, `gol`, `kubectl`, `helm` prefixes. This is not a security boundary: the terminal is a full shell |

## Configuration Reference

Keys in `~/.config/arcanum/config.yaml` that affect the terminal's transport:

```yaml
# Network
listen_address: "127.0.0.1"    # Bind address (default: localhost only)

# TLS
tls:
  enabled:                      # unset = HTTPS (HTTP on WSL)
  cert_file: ""                 # Path to custom TLS certificate
  key_file: ""                  # Path to custom TLS private key
```

The terminal itself has no config keys: idle sessions are closed after 30 minutes.

## WSL Compatibility

The terminal system is fully compatible with the WSL + Windows browser deployment:

- **PTY:** `creack/pty` works natively in WSL (it's Linux)
- **WebSocket:** WSL2 auto-forwards localhost ports to Windows host
- **TLS trust:** TLS defaults to HTTP under WSL; if you turn it on, the CA is also imported into the Windows trust store via PowerShell interop
- **Performance:** Terminal I/O stays within WSL's Linux kernel; only WebSocket frames cross the WSL2→Windows bridge (sub-ms latency)

## Package Layout

```
projects/arcanum/
├── internal/
│   ├── terminal/              # PTY management
│   │   ├── pty.go             # Session struct (Read/Write/Resize/Close)
│   │   ├── pty_unix.go        # creack/pty implementation
│   │   ├── pty_windows.go     # Windows stub (error)
│   │   ├── manager.go         # Session manager with idle reap
│   │   └── manager_test.go
│   ├── tls/                   # Certificate generation & trust
│   │   ├── generate.go        # CA + server cert generation (mkcert/Go crypto)
│   │   ├── generate_test.go
│   │   ├── trust.go           # Trust store installation interface
│   │   ├── trust_unix.go      # Linux + WSL trust
│   │   └── trust_windows.go   # Windows trust
│   ├── auth/                  # Token authentication
│   │   ├── token.go           # Token generation (crypto/rand)
│   │   ├── token_test.go
│   │   ├── middleware.go      # HTTP middleware (Bearer/query)
│   │   ├── origin.go          # Host and Origin checks
│   │   └── middleware_test.go
│   └── server/
│       ├── terminal_handler.go     # WebSocket endpoint
│       ├── terminal_handler_test.go
│       ├── security.go             # Security headers middleware
│       ├── security_test.go
│       ├── ratelimit.go            # Command concurrency limiter
│       ├── ratelimit_test.go
│       └── ...existing...
├── cmd/
│   ├── tls.go                 # arc tls subcommand
│   └── ...existing...
└── src/app/
    ├── components/
    │   ├── XTerminal.tsx       # xterm.js wrapper (Terminal tab)
    │   ├── SessionOutputPane.tsx # Enhanced output (other tabs)
    │   ├── TerminalSearch.tsx   # Search overlay component
    │   └── ...existing...
    └── lib/
        ├── session-output.ts   # Output types, timestamps, linkify, grouping
        └── command-stream.ts   # SSE streaming + notifications
```