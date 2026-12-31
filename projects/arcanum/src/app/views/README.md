# views

One view per route, with the hooks and helpers that only it uses.

- **Belongs here:** a screen's data loading, state and layout.
- **Does not:** components that several views share (`components/`), the frame around them (`shell/`), or looks that depend on the skin (render a `SkinSlot`).
- **Tabs of one view:** a folder named after it, with their hooks: `familiars/` holds those of `FamiliarsView.tsx`.
- **Start at:** the `*View.tsx` file of the tab; the routes are in `../App.tsx`.
