// Package updater replaces the arc binary with a newer GitHub release.
// It must not install a download whose SHA-256 does not match the release's
// SHA256SUMS.
// Entry points: CheckAndUpdate, ForceUpdate, ForceUpdateToVersion,
// FetchReleaseBody.
package updater
