package instructions

import (
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

const frontmatterFence = "---"

const (
	// maxFrontmatterBytes is the largest frontmatter block that is read. A
	// larger one is ignored, as one that does not parse is.
	maxFrontmatterBytes = 16 << 10
	// maxPatterns is how many globs of one file are kept. They are all that the
	// report lists and the rules check.
	maxPatterns = 100

	pathsField   = "paths"
	applyToField = "applyTo"
)

// frontmatter is the fields read from a rule or an instructions file.
type frontmatter struct {
	Paths   []string
	ApplyTo []string
	// unread reports frontmatter that is there and was not read in full: it is
	// too large, merges mappings, or has a glob too long to keep. The file may
	// then apply to some paths only, and is not taken to load always.
	unread bool
}

var unreadFrontmatter = frontmatter{unread: true}

// patternsOf reads a field that is a YAML list or a comma-separated string. It
// keeps at most maxPatterns globs, none longer than maxGlobBytes, and pays for
// each text it splits and each glob it keeps. ok is false for a value of
// another shape, and once the budget is used up; cut reports that a glob was
// left out for its length.
func patternsOf(m *meter, node *yaml.Node) (patterns []string, cut, ok bool) {
	values, ok := scalars(m, node, maxPatterns)
	if !ok {
		return nil, false, false
	}
	for _, value := range values {
		if len(patterns) == maxPatterns {
			break
		}
		if !m.spend(len(value)) {
			return nil, false, false
		}
		globs := splitPatterns(value)
		cut = cut || slices.ContainsFunc(globs, func(glob string) bool { return len(glob) > maxGlobBytes })
		if patterns, ok = keepPatterns(m, patterns, globs); !ok {
			return nil, false, false
		}
	}
	return patterns, cut, true
}

// keepPatterns adds the globs to patterns, up to maxPatterns, each paid for as
// part of the report. One too long to be checked is left out.
func keepPatterns(m *meter, patterns, globs []string) ([]string, bool) {
	for _, pattern := range globs {
		if len(patterns) == maxPatterns {
			break
		}
		if len(pattern) > maxGlobBytes {
			continue
		}
		if !m.report(len(pattern)) {
			return nil, false
		}
		patterns = append(patterns, pattern)
	}
	return patterns, true
}

// splitPatterns splits at the commas that are not inside braces.
func splitPatterns(value string) []string {
	var patterns []string
	depth, start := 0, 0
	add := func(end int) {
		if pattern := strings.TrimSpace(value[start:end]); pattern != "" {
			patterns = append(patterns, pattern)
		}
	}
	for i, r := range value {
		switch r {
		case '{':
			depth++
		case '}':
			depth--
		case ',':
			if depth <= 0 {
				add(i)
				start = i + 1
			}
		}
	}
	add(len(value))
	return patterns
}

// parseFrontmatter reads the block between the "---" lines that open a file,
// paid for by m. One that is missing, does not parse or names a field twice
// gives the zero value; one that could not be read in full is marked unread.
func parseFrontmatter(m *meter, data []byte) frontmatter {
	text := strings.ReplaceAll(strings.TrimPrefix(string(data), "\ufeff"), "\r\n", "\n")
	rest, ok := strings.CutPrefix(text, frontmatterFence+"\n")
	if !ok {
		return frontmatter{}
	}
	block, _, ok := strings.Cut("\n"+rest, "\n"+frontmatterFence)
	if len(block) > maxFrontmatterBytes {
		// Closed or not within what was read, it is too large to tell.
		return unreadFrontmatter
	}
	if !ok {
		return frontmatter{}
	}
	root, ok := parseYAML(m, []byte(block))
	if !ok {
		return frontmatter{}
	}
	fields, ok := pairs(m, root)
	if !ok && root.Kind == yaml.MappingNode {
		return unreadFrontmatter
	}
	if !ok {
		return frontmatter{}
	}
	var fm frontmatter
	seen := map[string]bool{}
	for _, field := range fields {
		var into *[]string
		switch field.key {
		case pathsField:
			into = &fm.Paths
		case applyToField:
			into = &fm.ApplyTo
		default:
			continue
		}
		patterns, cut, ok := patternsOf(m, field.value)
		if !ok || seen[field.key] {
			return frontmatter{}
		}
		fm.unread = fm.unread || cut
		seen[field.key] = true
		*into = patterns
	}
	return fm
}

// readFrontmatter reads the frontmatter of the file at path, if it may be read.
func (c *collector) readFrontmatter(s *scope, path string) frontmatter {
	at := c.w.walk(path)
	if !at.regular || !c.mayServe(s.trust(), path, at) {
		return frontmatter{}
	}
	data, _, err := c.m.readFile(at.resolved)
	if err != nil {
		return frontmatter{}
	}
	return parseFrontmatter(c.m, data)
}
