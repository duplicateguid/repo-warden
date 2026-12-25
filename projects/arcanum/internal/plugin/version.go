package plugin

import (
	"cmp"
	"strconv"
	"strings"
)

type semver struct {
	core [3]int
	pre  []string // pre-release identifiers; empty for a release
}

// parseSemver reads a version leniently. Build metadata is ignored.
func parseSemver(s string) semver {
	s, _, _ = strings.Cut(strings.TrimPrefix(s, "v"), "+")
	core, pre, isPre := strings.Cut(s, "-")
	var v semver
	for i, part := range strings.SplitN(core, ".", len(v.core)) {
		v.core[i], _ = strconv.Atoi(part)
	}
	if isPre {
		v.pre = strings.Split(pre, ".")
	}
	return v
}

// compareSemver returns -1, 0 or 1 as a is older than, equal to or newer than b.
func compareSemver(a, b string) int {
	va, vb := parseSemver(a), parseSemver(b)
	for i := range va.core {
		if c := cmp.Compare(va.core[i], vb.core[i]); c != 0 {
			return c
		}
	}
	return comparePrerelease(va.pre, vb.pre)
}

// comparePrerelease orders pre-release identifiers. A release, which has none,
// is newer than any pre-release of the same version.
func comparePrerelease(a, b []string) int {
	if len(a) == 0 || len(b) == 0 {
		return cmp.Compare(len(b), len(a))
	}
	for i := 0; i < min(len(a), len(b)); i++ {
		if c := compareIdentifier(a[i], b[i]); c != 0 {
			return c
		}
	}
	return cmp.Compare(len(a), len(b))
}

// compareIdentifier compares numbers numerically and ranks them below words.
func compareIdentifier(a, b string) int {
	na, errA := strconv.Atoi(a)
	nb, errB := strconv.Atoi(b)
	switch {
	case errA == nil && errB == nil:
		return cmp.Compare(na, nb)
	case errA == nil:
		return -1
	case errB == nil:
		return 1
	default:
		return strings.Compare(a, b)
	}
}
