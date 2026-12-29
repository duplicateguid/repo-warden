// Package session stores the output of the commands run in each repository, so
// that it survives a restart, within a size limit.
// It must not run commands; it only keeps what callers hand it.
// Entry points: NewStore, Store.Append, Store.Load, Store.Recent.
package session
