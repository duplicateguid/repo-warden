// Package scheduler runs the daemon's periodic refresh and keeps the time and
// result of the last one.
// It must not fetch or merge itself; internal/refresh does that.
// Entry points: New, Scheduler.Start, Scheduler.Stop.
package scheduler
