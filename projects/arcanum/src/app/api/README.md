# api

The dashboard's REST calls: one file per domain, with its types in `types/`.

- **Belongs here:** a request to the Arcanum server, the types of what it sends and returns, and the parsing of what comes back.
- **Does not:** React components, hooks or state. Do not call `fetch` elsewhere; `lib/command-stream.ts` is the one exception.
- **Generated:** `generated/` holds the types and constants that `internal/tsgen` writes from the Go source. Never edit it by hand: change the Go type and run `task generate-types`. The files in `types/` re-export them.
- **Start at:** `client.ts`, the only file the rest of the app imports. `request.ts` sends every JSON request, and `api.ts` merges the domains into `api`.
