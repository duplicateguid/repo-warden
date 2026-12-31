package instructions

import (
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"
)

const (
	projectsDirName  = "projects"
	transcriptSuffix = ".jsonl"
	worktreesMarker  = "--claude-worktrees-"
	sessionWindow    = 30 * 24 * time.Hour
	// maxSlugLen is where Claude Code cuts a long directory name and appends a
	// hash of the path.
	maxSlugLen = 200
)

// projectSlug is the name Claude Code gives a path's directory under
// ~/.claude/projects: each UTF-16 unit that is not an ASCII letter or digit
// becomes a dash. The documentation does not state this; it is how the
// directories Claude Code writes are named.
func projectSlug(path string) string {
	var b strings.Builder
	for _, r := range path {
		if r < 0x80 && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			b.WriteRune(r)
			continue
		}
		b.WriteString(strings.Repeat("-", max(utf16.RuneLen(r), 1)))
	}
	return b.String()
}

// projectMatches reports whether a projects directory holds the sessions of the
// repository with the slug, or of one of its Claude worktrees.
func projectMatches(dir, slug string) bool {
	if len(slug) > maxSlugLen {
		return strings.HasPrefix(dir, slug[:maxSlugLen]+"-")
	}
	return dir == slug || strings.HasPrefix(dir, slug+worktreesMarker)
}

// sessions30d counts the transcripts of the repository changed in the last 30
// days, from their names and times; none is opened.
func (c *collector) sessions30d(repo string) int {
	projects := filepath.Join(c.opts.ClaudeDir, projectsDirName)
	entries, err := os.ReadDir(projects)
	if err != nil {
		return 0
	}
	slug := projectSlug(repo)
	since := c.opts.Now().Add(-sessionWindow)
	count := 0
	for _, e := range entries {
		if c.ctx.Err() != nil {
			break
		}
		if e.IsDir() && projectMatches(e.Name(), slug) {
			count += changedSince(filepath.Join(projects, e.Name()), since)
		}
	}
	return count
}

func changedSince(dir string, since time.Time) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	count := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), transcriptSuffix) {
			continue
		}
		if info, err := e.Info(); err == nil && !info.ModTime().Before(since) {
			count++
		}
	}
	return count
}
