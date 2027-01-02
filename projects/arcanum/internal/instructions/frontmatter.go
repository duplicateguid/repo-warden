package instructions

import (
	"strings"

	"gopkg.in/yaml.v3"
)

const frontmatterFence = "---"

const (
	// maxFrontmatterBytes is the largest frontmatter block that is read. A
	// larger one is ignored, as one that does not parse is.
	maxFrontmatterBytes = 16 << 10
	// maxPatterns is how many globs of one file are kept. They are all that the
	// report lists and the rules check. A file that reaches past this limit, or
	// that of maxFrontmatterBytes or maxGlobBytes, leaves its scope partial.
	maxPatterns = 100

	pathsField   = "paths"
	applyToField = "applyTo"

	// excludeAgentField names a Copilot agent that does not read the file, which
	// leaves code review when it is cloudAgent.
	excludeAgentField = "excludeAgent"
	cloudAgent        = "cloud-agent"
)

// frontmatter is the fields read from a rule or an instructions file.
type frontmatter struct {
	Paths   []string
	ApplyTo []string
	// reviewOnly reports that only Copilot code review reads the file.
	reviewOnly bool
	// unread reports that the file may have paths that are not in Paths: its
	// frontmatter is too large or merges mappings, or a glob of its paths was
	// left out. It is then not taken to load always.
	unread bool
	// limited reports that a limit kept some of it from being read or kept.
	limited bool
}

// patternsOf reads a field that is a YAML list, of a glob an item, or a
// comma-separated string. It keeps at most maxPatterns globs, none longer than
// maxGlobBytes, and pays for each text it splits and each glob it keeps. ok is
// false for a value of another shape, and once the budget is used up; cut
// reports that a limit left a glob out, or a value that may hold one.
func patternsOf(m *meter, node *yaml.Node) (patterns []string, cut, ok bool) {
	values, ok := scalars(m, node, maxPatterns)
	if !ok {
		return nil, false, false
	}
	node = deref(node)
	cut = len(node.Content) > len(values)
	for _, value := range values {
		if !m.spend(len(value)) {
			return nil, false, false
		}
		var left bool
		if patterns, left, ok = keepPatterns(m, patterns, globsOf(node.Kind, value)); !ok {
			return nil, false, false
		}
		cut = cut || left
	}
	return patterns, cut, true
}

// keepPatterns adds the globs to patterns, up to maxPatterns, each paid for as
// part of the report. One too long to be checked is left out. cut reports that
// one was left out, for its length or its number.
func keepPatterns(m *meter, patterns, globs []string) (kept []string, cut, ok bool) {
	for _, pattern := range globs {
		if len(patterns) == maxPatterns {
			return patterns, true, true
		}
		if len(pattern) > maxGlobBytes {
			cut = true
			continue
		}
		if !m.report(len(pattern)) {
			return nil, false, false
		}
		patterns = append(patterns, pattern)
	}
	return patterns, cut, true
}

// globsOf are the globs in one text of a field of the kind: a text on its own
// lists them between commas, and an item of a list is one, commas and all.
func globsOf(kind yaml.Kind, value string) []string {
	if kind == yaml.ScalarNode {
		return splitPatterns(value)
	}
	if item := strings.TrimSpace(value); item != "" {
		return []string{item}
	}
	return nil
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

const byteOrderMark = "\ufeff"

// fences finds the frontmatter that opens text: a line "---", after a byte order
// mark if there is one, up to the next line that starts with "---". length is how
// much of text it takes, with the mark and both fences, and is 0 unless it is
// closed. block is what stands between the fences, each line after a "\n" and
// with Unix line ends, or all that follows the first fence when there is no
// second. A first line with blanks after the fence opens one too, and strict
// reports that it has none.
func fences(text string) (block string, length int, strict bool) {
	rest := strings.TrimPrefix(text, byteOrderMark)
	first, rest, found := strings.Cut(rest, "\n")
	if !found || strings.TrimRight(first, " \t\r") != frontmatterFence {
		return "", 0, false
	}
	strict = strings.TrimSuffix(first, "\r") == frontmatterFence
	start := len(text) - len(rest)
	at := start
	for line := range strings.Lines(rest) {
		if strings.HasPrefix(line, frontmatterFence) {
			block = strings.TrimSuffix("\n"+unixLines(text[start:at]), "\n")
			return block, at + len(line), strict
		}
		at += len(line)
	}
	return "\n" + unixLines(rest), 0, strict
}

func unixLines(text string) string { return strings.ReplaceAll(text, "\r\n", "\n") }

// FrontmatterLength is how many bytes at the start of text are its frontmatter,
// with a byte order mark before it and both fences, or 0 without one. It finds
// what the report reads, and also one whose first fence has blanks after it.
func FrontmatterLength(text string) int {
	_, length, _ := fences(text)
	return length
}

// parseFrontmatter reads the block between the "---" lines that open a file,
// paid for by m. One that is missing, does not parse or names a field twice
// gives the zero value; one that could not be read in full is marked unread, and
// limited where that is for its size.
func parseFrontmatter(m *meter, data []byte) frontmatter {
	block, length, strict := fences(string(data))
	if !strict {
		return frontmatter{}
	}
	if len(block) > maxFrontmatterBytes {
		// Closed or not within what was read, it is too large to tell.
		return frontmatter{unread: true, limited: true}
	}
	if length == 0 {
		return frontmatter{}
	}
	root, ok := parseYAML(m, []byte(block))
	if !ok {
		return frontmatter{}
	}
	fields, ok := pairs(m, root)
	if !ok && root.Kind == yaml.MappingNode {
		return frontmatter{unread: true}
	}
	if !ok {
		return frontmatter{}
	}
	return patternFields(m, fields)
}

// patternFields reads the fields that hold globs, and excludeAgent. None is
// used if one of them is named twice, or one for globs has no globs for a value.
func patternFields(m *meter, fields []yamlPair) frontmatter {
	var fm frontmatter
	seen := map[string]bool{}
	for _, field := range fields {
		var into *[]string
		switch field.key {
		case pathsField:
			into = &fm.Paths
		case applyToField:
			into = &fm.ApplyTo
		case excludeAgentField:
			if seen[field.key] {
				return frontmatter{}
			}
			seen[field.key] = true
			fm.reviewOnly = field.value.Kind == yaml.ScalarNode && field.value.Value == cloudAgent
			continue
		default:
			continue
		}
		patterns, cut, ok := patternsOf(m, field.value)
		if !ok || seen[field.key] {
			return frontmatter{}
		}
		fm.limited = fm.limited || cut
		// Only paths decide whether a rule loads always.
		fm.unread = fm.unread || cut && field.key == pathsField
		seen[field.key] = true
		*into = patterns
	}
	return fm
}

// readFrontmatter reads the frontmatter of the file at path, if it may be read.
// A limit that kept some of it out leaves the scope partial. That is decided
// after the file was allowed, and so tells nothing of one that is not served.
func (c *collector) readFrontmatter(s *scope, path string) frontmatter {
	at := c.w.walk(path)
	if !at.regular || !c.mayServe(s.trust(), path, at) {
		return frontmatter{}
	}
	data, _, err := c.m.readFile(at.resolved)
	if err != nil {
		return frontmatter{}
	}
	fm := parseFrontmatter(c.m, data)
	s.partial = s.partial || fm.limited
	return fm
}
