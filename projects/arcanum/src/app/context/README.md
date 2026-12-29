# context

React contexts for state that distant parts of the dashboard share: one provider and its `use...` hook per file.

- **Belongs here:** state with one owner for the whole app, such as appearance, notifications or session output.
- **Does not:** state that only one view uses (keep it in `views/`), or logic that needs no provider (`hooks/` or `lib/`).
- **Start at:** the `use...` hook of the context you need; its provider is in the same file.
