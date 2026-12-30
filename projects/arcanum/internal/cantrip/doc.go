// Package cantrip runs cantrips, the named shell commands of a user or of the
// Codex, across repositories: matching, conditions, placeholders and execution.
// It must not load or save config.yaml; callers pass the cantrips in.
// Entry points: MergeWithCore, Available, Execute, ForService, ValidateCantrip.
package cantrip
