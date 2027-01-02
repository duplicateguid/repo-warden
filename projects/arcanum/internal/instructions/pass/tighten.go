package pass

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"udit.ca/arcanum/internal/instructions"
	"udit.ca/arcanum/internal/instructions/proposal"
)

const (
	tightenReason = "A shorter text, of about %d tokens instead of %d. Check that it still holds every rule."

	lineEnds      = "\r\n"
	bytesPerToken = 4 // as the report estimates them
)

var (
	errNotShorter  = errors.New("the agent's text is not shorter than the file")
	errFrontmatter = errors.New("the agent's text changes the frontmatter of the file")
	errCodeFence   = errors.New("the agent's text is wrapped in a code fence")
)

// source is the text of a file, taken apart. Only the body goes to the agent, and
// the rest is put back around its answer, since the frontmatter says when the file
// loads.
type source struct {
	whole            string
	head, body, tail string
	crlf             bool
}

// readSource reads the file. It fails with ErrNotOffered for one whose text is not
// served, is cut, or cannot be worked on.
func readSource(file instructions.File) (source, error) {
	content, truncated, err := file.Read()
	switch {
	case errors.Is(err, instructions.ErrNotReadable):
		return source{}, fmt.Errorf("%w: %w", ErrNotOffered, err)
	case err != nil:
		return source{}, err
	case truncated:
		return source{}, fmt.Errorf("%w: it is over %d KB", ErrNotOffered, instructions.MaxReadBytes>>10)
	case !utf8.Valid(content) || strings.ContainsRune(string(content), 0):
		return source{}, fmt.Errorf("%w: it is not UTF-8 text", ErrNotOffered)
	}
	src := split(string(content))
	if why := src.unworkable(); why != "" {
		return source{}, fmt.Errorf("%w: %s", ErrNotOffered, why)
	}
	return src, nil
}

// unworkable is why the text cannot be taken apart to be worked on, or empty.
func (s source) unworkable() string {
	front := s.front()
	switch {
	case strings.TrimSpace(s.body) == "":
		return "it holds no text"
	case front == "" && startsWithDashes(s.body):
		return `it starts with "---" but has no frontmatter that Arcanum reads`
	case front != "" && !endsWhereClaudeReads(front):
		return `its frontmatter has "---" inside a line, where Claude Code would end it`
	}
	return ""
}

// front is the frontmatter of the file, or empty.
func (s source) front() string { return s.whole[:instructions.FrontmatterLength(s.whole)] }

func split(whole string) source {
	front := instructions.FrontmatterLength(whole)
	body := strings.TrimLeft(whole[front:], lineEnds)
	head := whole[:len(whole)-len(body)]
	trimmed := strings.TrimRight(body, lineEnds)
	return source{
		whole: whole, head: head, body: trimmed, tail: body[len(trimmed):],
		crlf: strings.Contains(whole, "\r\n") && strings.Count(whole, "\r\n") == strings.Count(whole, "\n"),
	}
}

// with is the whole text with another body, whose lines end in "\n".
func (s source) with(body string) (string, error) {
	// A body can start with a block of its own, which would say when the file loads.
	// With a frontmatter, that one comes first and stays as it is.
	if s.front() == "" && startsWithDashes(body) {
		return "", errFrontmatter
	}
	if inCodeFence(body) && !inCodeFence(s.body) {
		return "", errCodeFence
	}
	if s.crlf {
		body = strings.ReplaceAll(body, "\n", "\r\n")
	}
	text := s.head + body + s.tail
	if len(text) >= len(s.whole) {
		return "", errNotShorter
	}
	return text, nil
}

// draft is the proposal to give the file the text.
func (s source) draft(p Pass, text string) proposal.Draft {
	return proposal.Draft{
		FileID: p.FileID, RepoID: p.RepoID, Pass: string(p.Kind), Tool: p.Tool,
		Reason: fmt.Sprintf(tightenReason, len(text)/bytesPerToken, len(s.whole)/bytesPerToken),
		Changes: []proposal.Change{{
			FileID: p.FileID, Text: text, OldHash: proposal.HashOf([]byte(s.whole)),
		}},
	}
}
