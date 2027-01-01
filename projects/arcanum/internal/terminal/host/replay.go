package host

import (
	"bytes"
	"fmt"
	"regexp"
	"unicode/utf8"
)

const (
	// maxKept is how much output is kept for a page that attaches later.
	maxKept = 256 << 10

	// sequenceEnds are the characters that cannot be inside of a sequence: the
	// start of the next one, and the end of a line.
	sequenceEnds = "\x1b\n"
	// resetTerminal empties a terminal and has it forget its modes.
	resetTerminal = "\x1bc"
)

// modeChange is a sequence that sets or resets private modes of a terminal, such
// as the alternate screen or bracketed paste.
var modeChange = regexp.MustCompile(`\x1b\[\?([0-9;]+)([hl])`)

// query is a sequence that a terminal answers as if the answer were typed.
var query = regexp.MustCompile(`\x1b\[[>=?]?[0-9;]*c` + // what the terminal is
	`|\x1b\[\??[0-9;]*n` + // its status, or the place of the cursor
	`|\x1b\[>[0-9;]*q` + // its version
	`|\x1b\[\??[0-9;]*\$p` + // one of its modes
	`|\x1b\[\?u` + // its keyboard protocol
	`|\x1b\[(?:1[1-9]|2[01])(?:;[0-9]+)*t` + // its window
	`|\x1b\](?:1[0-9]|4;[0-9]+);\?(?:\x07|\x1b\\)` + // its colours
	`|\x1bP[+$]q[^\x1b]*\x1b\\`) // its settings

// kept is the end of what a program printed, and the modes that what came before
// it had set: without them a page would, for one, paste as if it were typing.
type kept struct {
	data  []byte
	modes []mode
}

type mode struct {
	// params are the numbers of the modes, as the program wrote them.
	params string
	// action is 'h' for on and 'l' for off.
	action string
}

// add keeps output. It lets go of old output only once as much as is kept would
// go, so that not every call moves all of it.
func (k *kept) add(output []byte) {
	k.data = append(k.data, output...)
	if len(k.data) > 2*maxKept {
		k.trim()
	}
}

// trim lets go of all but the last maxKept bytes or a little less, so that what
// is left does not start inside a sequence or a character.
func (k *kept) trim() {
	if len(k.data) <= maxKept {
		return
	}
	cut := len(k.data) - maxKept
	// The next sequence can be far away, in output that has few. A line is near,
	// and no sequence goes on over its end.
	if next := bytes.IndexAny(k.data[cut:], sequenceEnds); next >= 0 {
		cut += next
	}
	for cut < len(k.data) && !utf8.RuneStart(k.data[cut]) {
		cut++
	}
	for _, change := range modeChange.FindAllSubmatch(k.data[:cut], -1) {
		k.setMode(mode{params: string(change[1]), action: string(change[2])})
	}
	k.data = append([]byte(nil), k.data[cut:]...)
}

// setMode remembers the last change of the modes, in the order of the changes.
func (k *kept) setMode(change mode) {
	modes := k.modes[:0]
	for _, m := range k.modes {
		if m.params != change.params {
			modes = append(modes, m)
		}
	}
	k.modes = append(modes, change)
}

// replay is what brings the terminal of a page to where the program left it, also
// one that showed the session before. A query was answered by the page that was
// there when the program asked it. So answered says to leave them out: the
// program would take a second answer for input.
func (k *kept) replay(answered bool) []byte {
	k.trim()
	out := []byte(resetTerminal)
	for _, m := range k.modes {
		out = fmt.Appendf(out, "\x1b[?%s%s", m.params, m.action)
	}
	if answered {
		return append(out, query.ReplaceAll(k.data, nil)...)
	}
	return append(out, k.data...)
}
