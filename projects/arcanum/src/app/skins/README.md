# skins

The overall looks of the dashboard: the registry, the slots a skin may replace, shared primitives, and the `ledger/` and `tarot/` presenters.

- **Belongs here:** presentation that differs between skins. A presenter takes data and callbacks as props.
- **Does not:** fetching, or a comparison with a skin's id outside this directory. A skin's CSS goes in `src/styles/skins/`.
- **Start at:** `registry.ts` and `slots.ts`, after [Adding a skin](../../../../../docs/content/docs/contributing/adding-a-skin.md).
