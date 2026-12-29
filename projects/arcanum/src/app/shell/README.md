# shell

The frame around every view: the panel, its header, the navigation and the Summons count.

- **Belongs here:** what stays on screen while the route changes, and the list of destinations.
- **Does not:** the content of a tab (`views/`), or a skin's own version of a piece of the frame (`skins/`).
- **Start at:** `AppShell.tsx` for the layout; `destinations.ts` to add or gate a destination.
