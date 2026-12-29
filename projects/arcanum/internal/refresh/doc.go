// Package refresh fetches repositories and fast-forwards their eligible branches,
// and syncs many of them, holding each in the repository lock.
// It must not decide when to run; internal/scheduler and the callers do.
// Entry points: RefreshRepo, RefreshAll, PreviewRepo, SyncAll, SyncHeld.
package refresh
