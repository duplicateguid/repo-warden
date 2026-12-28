package git

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"slices"
	"strings"
)

// idEscapeByte marks a byte that is hex-escaped in a repository ID. "~" is
// used because it is one of the few characters encodeURIComponent leaves
// alone; a percent would itself be re-escaped by the client.
const idEscapeByte = '~'

const idHexDigits = "0123456789ABCDEF"

// idByteAllowed reports whether c may appear literally in a repository ID.
//
// Repository IDs travel through a URL path segment, and the frontend puts them
// there with encodeURIComponent. That escapes characters such as "@", "&",
// "+", ";", "=", "$" and "," which are themselves legal in a path segment, so
// the escape is non-canonical, Go keeps it in URL.RawPath, and chi routes on
// the escaped form — the handler would then compare "foo%40bar" against the
// stored "foo@bar" and return 404 from every per-repository endpoint.
//
// The allowed set is therefore exactly the characters encodeURIComponent never
// escapes, minus the escape marker itself and "." (which collapses to a dash
// below). Keeping it that wide matters: IDs are durable storage keys, so every
// character dropped from this set orphans existing state for paths containing
// it. In particular "_" is common in repository paths and must stay literal.
func idByteAllowed(c byte) bool {
	switch {
	case c >= 'a' && c <= 'z':
		return true
	case c >= 'A' && c <= 'Z':
		return true
	case c >= '0' && c <= '9':
		return true
	default:
		return strings.IndexByte("-_!*'()", c) >= 0
	}
}

// maxIDLen caps a repository ID so it stays a comfortable URL path segment.
const maxIDLen = 64

// idHashLen is the number of hex characters of the full-ID digest appended to
// a truncated ID.
//
// 32 hex characters is 128 bits. A shorter disambiguator is not enough: the
// digest is the *only* thing separating two paths whose surviving tails are
// identical, and such paths are cheap to construct rather than accidental
// (any two distinct prefixes followed by the same long tail qualify). At 32
// bits a birthday collision needs only ~2^16 repositories' worth of search,
// and an earlier 8-character form did collide in practice: "/prefix33273/"
// and "/prefix58725/", each followed by 70 "a" bytes, both produced
// "aaa...aaa-609a1509". A collision is not cosmetic here — findRepoByID
// routes both paths to whichever repository is configured first, and they
// share one set of session, scan and fix state.
const idHashLen = 32

// truncateEscapedID caps id at maxIDLen without ever splitting a "~XX" escape,
// and disambiguates the result with a digest of the untruncated ID.
//
// starts holds the byte offset of every encoded token, so the cut can be moved
// forward to a token boundary. Cutting mid-escape would both corrupt the
// encoding and lose injectivity: "/x@" + 62*"a" and "/40" + 62*"a" encode to
// tails that differ only in the dropped "~", so a naive tail slice gives them
// the same ID and findRepoByID would route both to whichever repo is
// configured first. The digest suffix keeps distinct paths distinct even when
// their surviving tails are identical.
func truncateEscapedID(id string, starts []int) string {
	if len(id) <= maxIDLen {
		return id
	}
	sum := sha256.Sum256([]byte(id))
	suffix := "-" + hex.EncodeToString(sum[:])[:idHashLen]
	budget := maxIDLen - len(suffix)

	cut := len(id) - budget
	// Advance to the first token that starts at or after the cut, so the tail
	// always begins on a token boundary.
	i, _ := slices.BinarySearch(starts, cut)
	if i == len(starts) {
		return suffix[1:]
	}
	return strings.TrimLeft(id[starts[i]:], "-") + suffix
}

func PathToID(p string) string {
	// Simple deterministic ID from path. The input is walked byte-wise (not by
	// rune) so invalid UTF-8 in paths is preserved rather than being decoded
	// to U+FFFD.
	var b strings.Builder
	b.Grow(len(p))
	// starts records where each encoded token begins, so truncation can land
	// on a boundary rather than inside a "~XX" escape.
	starts := make([]int, 0, len(p))
	for i := 0; i < len(p); i++ {
		c := p[i]
		starts = append(starts, b.Len())
		switch {
		case c == '/' || c == '.':
			// Path separators collapse to a dash, which keeps IDs readable.
			// Only these two are collapsed, matching the released format.
			// "\" and ":" are deliberately not: they are ordinary filename
			// bytes on POSIX, so folding them here would make "/tmp/a:b" and
			// "/tmp/a/b" share an ID and route one repository to the other.
			// They are escaped by the default branch instead, which keeps
			// Windows paths URL-safe without losing injectivity.
			_ = b.WriteByte('-')
		case idByteAllowed(c):
			_ = b.WriteByte(c)
		default:
			// Spaces, non-ASCII bytes and the punctuation listed above are
			// hex-escaped. The marker is not in the allowed set, so it escapes
			// to "~7E" and the encoding stays injective — two paths differing
			// only in accented characters keep distinct IDs.
			_ = b.WriteByte(idEscapeByte)
			_ = b.WriteByte(idHexDigits[c>>4])
			_ = b.WriteByte(idHexDigits[c&0x0F])
		}
	}

	id := b.String()
	// Leading dashes come from the root of an absolute path and carry no
	// information. Dropping them shifts the token offsets equally.
	trimmed := strings.TrimLeft(id, "-")
	offset := len(id) - len(trimmed)
	kept := starts[:0:0]
	for _, s := range starts {
		if s >= offset {
			kept = append(kept, s-offset)
		}
	}
	return truncateEscapedID(trimmed, kept)
}

// CanonicalRepoKey returns a stable identity for the repository backing
// repoPath so that path aliases — symlinks, duplicate config entries, and
// linked worktrees — collapse to the same key. It prefers Git's common
// directory and falls back to the resolved absolute path when git is
// unavailable (e.g. the path is not a repository). Distinct repositories always
// get distinct keys, so callers can serialize aliases while keeping unrelated
// repos concurrent.
func CanonicalRepoKey(ctx context.Context, repoPath string) string {
	if out, err := run(ctx, repoPath, gitSubcmdRevParse, "--git-common-dir"); err == nil {
		if dir := strings.TrimSpace(out); dir != "" {
			if !filepath.IsAbs(dir) {
				dir = filepath.Join(repoPath, dir)
			}
			return CanonicalPath(dir)
		}
	}
	return CanonicalPath(repoPath)
}

// CanonicalPath is p as an absolute path with its symlinks resolved, or as far
// as that can be done.
func CanonicalPath(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = p
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	return abs
}
