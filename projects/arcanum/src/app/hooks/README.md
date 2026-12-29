# hooks

React hooks that are not tied to one view: timers, live refresh, deep links, version checks and the parts of the notification system.

- **Belongs here:** a hook that several parts of the app use, or one that the app as a whole runs.
- **Does not:** a hook only one view calls (it sits beside that view in `views/`), a hook that reads a context (it sits with its provider in `context/`), or markup.
- **Start at:** `useLiveRefresh.ts` for data that updates itself, `useNotifications.ts` for notifications.
