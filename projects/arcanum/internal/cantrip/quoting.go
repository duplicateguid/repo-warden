package cantrip

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"udit.ca/arcanum/internal/config"
)

// Expand quotes the repository values itself, which only protects them where
// the shell is reading plain code. The scanner below finds the placeholders
// that sit anywhere else. Keep it in step with the one in
// src/app/lib/cantripPalette.ts; both run testdata/placeholder_cases.json.

// shellFrame is the construct the scanner is inside.
type shellFrame int

const (
	frameCode shellFrame = iota // the template itself
	frameParen
	frameParam
	frameSingle
	frameANSI
	frameDouble
	frameBacktick
)

const (
	escapeChar = `\`
	// wordBreaks are the characters after which "#" starts a comment.
	wordBreaks = " \t\n;&|()<>"
	hereString = "<<<"
	hereDoc    = "<<"
)

// Reasons a placeholder is refused. Each is formatted with the placeholder.
const (
	quotedReason    = `%[1]s is inside quotes; write it outside them, for example echo "== "%[1]s" =="`
	backtickReason  = `%s is inside backticks; use $(…) instead`
	paramReason     = `%s is inside ${…}; write it outside the braces`
	hereDocReason   = `%s follows a here-document (<<), where quoting does not protect it`
	backslashReason = `%s follows a backslash; remove the backslash`
)

var repoPlaceholders = []string{repoPathVar, repoNameVar, repoBranchVar}

var errUnsafePlaceholder = errors.New("unsafe placeholder")

// placeholderError says why a placeholder is refused.
type placeholderError struct{ message string }

func (e *placeholderError) Error() string { return e.message }

func (e *placeholderError) Unwrap() error { return errUnsafePlaceholder }

type quoteScanner struct {
	template string
	pos      int
	stack    []shellFrame
	hereDoc  bool
}

// ValidatePlaceholders returns an error when a repository placeholder sits
// where its shell-quoted value would not be read as one literal word.
func ValidatePlaceholders(template string) error {
	s := &quoteScanner{template: template, stack: []shellFrame{frameCode}}
	for s.pos < len(s.template) {
		if err := s.next(); err != nil {
			return err
		}
	}
	return nil
}

// ValidateCantrip checks the placeholders of everything c runs in a shell.
func ValidateCantrip(c config.Cantrip) error {
	fields := []struct{ name, template string }{{"run", c.Run}, {"condition", c.Condition}}
	for _, field := range fields {
		if err := ValidatePlaceholders(field.template); err != nil {
			return fmt.Errorf("%s: %w", field.name, err)
		}
	}
	return nil
}

func (s *quoteScanner) rest() string { return s.template[s.pos:] }

func (s *quoteScanner) top() shellFrame { return s.stack[len(s.stack)-1] }

func (s *quoteScanner) push(frame shellFrame, width int) {
	s.stack = append(s.stack, frame)
	s.pos += width
}

func (s *quoteScanner) pop() {
	s.stack = s.stack[:len(s.stack)-1]
	s.pos++
}

// placeholderAt returns the repository placeholder text starts with, or "".
func placeholderAt(text string) string {
	for _, placeholder := range repoPlaceholders {
		if strings.HasPrefix(text, placeholder) {
			return placeholder
		}
	}
	return ""
}

func (s *quoteScanner) next() error {
	if placeholder := placeholderAt(s.rest()); placeholder != "" {
		s.pos += len(placeholder)
		return refusal(s.contextReason(), placeholder)
	}
	if escaped, ok := strings.CutPrefix(s.rest(), escapeChar); ok && placeholderAt(escaped) != "" {
		reason := s.contextReason()
		if reason == "" {
			reason = backslashReason
		}
		return refusal(reason, placeholderAt(escaped))
	}
	s.step()
	return nil
}

func refusal(reason, placeholder string) error {
	if reason == "" {
		return nil
	}
	return &placeholderError{message: fmt.Sprintf(reason, placeholder)}
}

// contextReason says why the current position cannot hold a placeholder, or "".
func (s *quoteScanner) contextReason() string {
	// Backticks strip backslashes from everything inside them, however deep.
	for _, frame := range s.stack {
		if frame == frameBacktick {
			return backtickReason
		}
	}
	switch s.top() {
	case frameSingle, frameANSI, frameDouble:
		return quotedReason
	case frameParam:
		return paramReason
	}
	if s.hereDoc {
		return hereDocReason
	}
	return ""
}

// step consumes the next shell token.
func (s *quoteScanner) step() {
	switch s.top() {
	case frameSingle:
		s.stepQuoted('\'')
	case frameANSI:
		s.stepEscapable('\'')
	case frameDouble:
		s.stepDouble()
	default:
		s.stepCode()
	}
}

// stepQuoted reads text in which only the closing quote is special.
func (s *quoteScanner) stepQuoted(closing byte) {
	if s.template[s.pos] == closing {
		s.pop()
		return
	}
	s.pos++
}

// stepEscapable is stepQuoted for quotes that also honour backslashes.
func (s *quoteScanner) stepEscapable(closing byte) {
	if s.template[s.pos] == escapeChar[0] {
		s.pos += 2
		return
	}
	s.stepQuoted(closing)
}

func (s *quoteScanner) stepDouble() {
	if s.template[s.pos] == '`' {
		s.push(frameBacktick, 1)
		return
	}
	if !s.openExpansion() {
		s.stepEscapable('"')
	}
}

// openExpansion enters $( or ${ at the current position.
func (s *quoteScanner) openExpansion() bool {
	rest := s.rest()
	switch {
	case strings.HasPrefix(rest, "$$"):
		s.pos += 2
	case strings.HasPrefix(rest, "$("):
		s.push(frameParen, 2)
	// "${repo}" holds a placeholder, not the start of a parameter expansion.
	case strings.HasPrefix(rest, "${") && placeholderAt(rest[1:]) == "":
		s.push(frameParam, 2)
	default:
		return false
	}
	return true
}

// stepCode reads unquoted shell text.
func (s *quoteScanner) stepCode() {
	if s.openQuote() || s.openExpansion() || s.closeFrame() || s.skipComment() || s.readRedirect() {
		return
	}
	if s.template[s.pos] == escapeChar[0] {
		s.pos += 2
		return
	}
	s.pos++
}

func (s *quoteScanner) openQuote() bool {
	rest := s.rest()
	switch {
	case strings.HasPrefix(rest, "$'"):
		s.push(frameANSI, 2)
	case rest[0] == '\'':
		s.push(frameSingle, 1)
	case rest[0] == '"':
		s.push(frameDouble, 1)
	case rest[0] == '(':
		s.push(frameParen, 1)
	case rest[0] == '`' && s.top() != frameBacktick:
		s.push(frameBacktick, 1)
	default:
		return false
	}
	return true
}

func (s *quoteScanner) closeFrame() bool {
	closers := map[byte]shellFrame{')': frameParen, '}': frameParam, '`': frameBacktick}
	frame, ok := closers[s.template[s.pos]]
	if !ok || s.top() != frame {
		return false
	}
	s.pop()
	return true
}

func (s *quoteScanner) skipComment() bool {
	if s.template[s.pos] != '#' || (s.pos > 0 && !strings.ContainsRune(wordBreaks, rune(s.template[s.pos-1]))) {
		return false
	}
	if end := strings.IndexByte(s.rest(), '\n'); end >= 0 {
		s.pos += end
		return true
	}
	s.pos = len(s.template)
	return true
}

func (s *quoteScanner) readRedirect() bool {
	switch {
	case strings.HasPrefix(s.rest(), hereString):
		s.pos += len(hereString)
	case strings.HasPrefix(s.rest(), hereDoc):
		s.hereDoc = true
		s.pos += len(hereDoc)
	default:
		return false
	}
	return true
}

// hasControlCharacter reports whether value holds a control character or a
// Unicode line separator. No repository path or branch legitimately does.
func hasControlCharacter(value string) bool {
	return strings.IndexFunc(value, func(r rune) bool {
		return unicode.IsControl(r) || r == '\u2028' || r == '\u2029'
	}) >= 0
}
