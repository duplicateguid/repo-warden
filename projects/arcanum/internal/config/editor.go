package config

import (
	"errors"
	"strings"
)

// ErrUnclosedQuote reports a command with a quote that is never closed.
var ErrUnclosedQuote = errors.New("a quote is not closed")

// EditorArgv is the editor setting as a program and its arguments, or nil when
// it is empty. See SplitCommand.
func (c *Config) EditorArgv() ([]string, error) {
	return SplitCommand(c.Editor)
}

// SplitCommand splits a command at white space into a program and its
// arguments. Single or double quotes keep the text between them in one piece.
// Nothing else is special: no shell is involved, so variables, "~" and
// backslashes stay as they are.
func SplitCommand(command string) ([]string, error) {
	var (
		argv   []string
		word   strings.Builder
		inWord bool
		quote  rune // the quote that is open, or 0
	)
	for _, r := range command {
		switch {
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			word.WriteRune(r)
		case r == '"' || r == '\'':
			quote, inWord = r, true
		case !strings.ContainsRune(" \t\r\n", r):
			word.WriteRune(r)
			inWord = true
		case inWord:
			argv = append(argv, word.String())
			word.Reset()
			inWord = false
		}
	}
	if quote != 0 {
		return nil, ErrUnclosedQuote
	}
	if inWord {
		argv = append(argv, word.String())
	}
	return argv, nil
}
