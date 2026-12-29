// Package plugin installs, updates, discovers and runs runes and aspects, and
// parses their manifests.
// It must not define what is bundled with arc; that is internal/codex.
// Entry points: Discover, DiscoverAspects, Register, Execute, Install,
// InstallAspect.
package plugin
