// Package syncstate keeps, for each repository that cannot be synced, why that
// is. The record outlives the process, and only a successful sync, or removing
// the repository from Arcanum, deletes it.
//
// There is one JSON file per repository, because arc sync and the daemon are
// separate processes and would overwrite each other's entries in a shared file.
//
// Entry points: NewStore, Store.Record and Store.Attach.
package syncstate
