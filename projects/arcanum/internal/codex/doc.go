// Package codex is the registry of the plugins and cantrips bundled with arc,
// embedded from registry/, and the reader of Codex indexes.
// It must not drift from plugins/ and codex.yaml at the repository root, which
// publish the same content; tests compare them.
// Entry points: LoadIndex, FetchIndex, Resolve, EnsureCoreRunes,
// EnsureCoreAspects, LoadCantripFiles.
package codex
