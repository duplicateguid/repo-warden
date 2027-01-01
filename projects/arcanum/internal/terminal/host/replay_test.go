package host

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestReplayKeepsTheEndAndTheModes(t *testing.T) {
	const on, off = "\x1b[?2004h", "\x1b[?1049l"
	line := strings.Repeat("x", 99) + "\n"
	var k kept
	k.add([]byte("\x1b[?1049h" + on + "the start"))
	for range 5 * maxKept / len(line) {
		k.add([]byte(line))
	}
	k.add([]byte(off + "the end"))

	got := string(k.replay(false))
	if !strings.HasPrefix(got, resetTerminal) {
		t.Errorf("the replay starts with %q, want a reset", got[:10])
	}
	if strings.Contains(got, "the start") || !strings.HasSuffix(got, "the end") {
		t.Error("the replay has the start, or not the end")
	}
	if len(got) > maxKept+100 || len(got) < maxKept/2 {
		t.Errorf("the replay has %d bytes, want about %d", len(got), maxKept)
	}
	if strings.Index(got, on) != len(resetTerminal)+len("\x1b[?1049h") {
		t.Errorf("the modes set before what is kept are not first: %q", got[:40])
	}
}

func TestReplayKeepsTheLastOfEachMode(t *testing.T) {
	var k kept
	k.data = []byte("\x1b[?25l\x1b[?2004h\x1b[?25h" + strings.Repeat("x", maxKept))
	if got := string(k.replay(false)); !strings.HasPrefix(got, resetTerminal+"\x1b[?2004h\x1b[?25hxxx") {
		t.Errorf("the replay starts with %q", got[:40])
	}
}

// What is kept must not start inside a sequence or a character.
func TestTrimCutsAtAWholeCharacter(t *testing.T) {
	for name, text := range map[string]string{
		"characters of three bytes": strings.Repeat("\u20ac", maxKept),
		"lines":                     strings.Repeat("\n0123456", maxKept/4),
		"sequences":                 strings.Repeat("\x1b[31mred", maxKept/4),
	} {
		t.Run(name, func(t *testing.T) {
			// What comes after it moves the cut to each offset into what repeats.
			for shift := range 8 {
				var k kept
				k.add([]byte(text + strings.Repeat("-", shift)))
				k.trim()
				got := string(k.data)
				if len(got) > maxKept || len(got) < maxKept-16 || !utf8.ValidString(got) {
					t.Errorf("shift %d: kept %d bytes, valid = %v", shift, len(got), utf8.ValidString(got))
				}
				if !strings.HasPrefix(got, text[:3]) {
					t.Errorf("shift %d: kept starts with %q", shift, got[:5])
				}
			}
		})
	}
}

// A page answers a query as if the answer were typed. Only one may.
func TestReplayLeavesOutQueriesThatWereAnswered(t *testing.T) {
	for name, query := range map[string]string{
		"what the terminal is":     "\x1b[c",
		"what it is, in detail":    "\x1b[>0c",
		"where the cursor is":      "\x1b[6n",
		"the version":              "\x1b[>q",
		"a mode":                   "\x1b[?2026$p",
		"the keyboard protocol":    "\x1b[?u",
		"the size of the window":   "\x1b[18t",
		"the background":           "\x1b]11;?\x07",
		"a colour of the palette":  "\x1b]4;1;?\x1b\\",
		"a setting of the program": "\x1bP+q544e\x1b\\",
	} {
		t.Run(name, func(t *testing.T) {
			var k kept
			k.add([]byte("before" + query + "after"))
			if got := string(k.replay(true)); got != resetTerminal+"beforeafter" {
				t.Errorf("answered: %q", got)
			}
			if got := string(k.replay(false)); got != resetTerminal+"before"+query+"after" {
				t.Errorf("not answered: %q", got)
			}
		})
	}
	const shown = "\x1b[31mred\x1b[2J\x1b[1;5H\x1b]0;title\x07\x1b[?25l"
	var k kept
	k.add([]byte(shown))
	if got := string(k.replay(true)); got != resetTerminal+shown {
		t.Errorf("the replay lacks what is no query: %q", got)
	}
}
