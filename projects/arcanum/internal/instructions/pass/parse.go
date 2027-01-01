package pass

import (
	"errors"
	"strings"
)

var (
	errNoAnswer = errors.New("the agent's answer does not hold one new text between the lines it was given")
	errEmpty    = errors.New("the agent's answer is an empty text")
)

// parse returns the new text in the answer, without the line ends around it. What
// the agent says before and after it is left out. The marks have to be there once
// each, and nothing of them may be in the text.
func (m marks) parse(answer string) (string, error) {
	lines := strings.Split(strings.ReplaceAll(answer, "\r\n", "\n"), "\n")
	begin, end := -1, -1
	for i, line := range lines {
		switch strings.TrimSpace(line) {
		case m.answerBegin:
			if begin >= 0 {
				return "", errNoAnswer
			}
			begin = i
		case m.answerEnd:
			if end >= 0 {
				return "", errNoAnswer
			}
			end = i
		}
	}
	if begin < 0 || end < begin {
		return "", errNoAnswer
	}
	text := strings.Trim(strings.Join(lines[begin+1:end], "\n"), "\n")
	switch {
	case strings.TrimSpace(text) == "":
		return "", errEmpty
	case strings.Contains(text, m.number):
		return "", errNoAnswer
	}
	return text, nil
}
