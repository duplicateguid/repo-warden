package pass

import (
	"slices"
	"strings"
	"unicode"
)

// Claude Code takes more for frontmatter than instructions.FrontmatterLength
// does: its pattern is `^---\s*\n([\s\S]*?)---\s*\n?`, whose "\s" holds every
// Unicode space and whose second "---" can stand anywhere. The checks here do not
// follow each form of that, but refuse whatever could be one.
const dashes = "---"

var codeFences = []string{"```", "~~~"}

// invisible reports a character that shows as nothing: white space, a control or
// format character, such as a byte order mark or a zero-width space, or another
// that is not drawn.
func invisible(r rune) bool {
	return unicode.IsSpace(r) || unicode.In(r, unicode.Cc, unicode.Cf,
		unicode.Variation_Selector, unicode.Other_Default_Ignorable_Code_Point)
}

// startsWithDashes reports a text that could open a frontmatter for some reader.
func startsWithDashes(text string) bool {
	return strings.HasPrefix(strings.TrimLeftFunc(text, invisible), dashes)
}

// endsWhereClaudeReads reports whether Claude Code ends the frontmatter on the
// line that Arcanum ends it on: no "---" stands inside a line before that. front
// is what instructions.FrontmatterLength found, with both fences.
func endsWhereClaudeReads(front string) bool {
	_, rest, _ := strings.Cut(front, "\n")
	at := strings.Index(rest, dashes)
	return at == 0 || at > 0 && rest[at-1] == '\n'
}

// inCodeFence reports a text whose first and last lines, blank ones aside, are
// fences of code.
func inCodeFence(text string) bool {
	lines := strings.Split(strings.TrimFunc(text, invisible), "\n")
	return isCodeFence(lines[0]) && isCodeFence(lines[len(lines)-1])
}

func isCodeFence(line string) bool {
	line = strings.TrimFunc(line, invisible)
	return slices.ContainsFunc(codeFences, func(fence string) bool { return strings.HasPrefix(line, fence) })
}
