package boundedexec

import (
	"slices"
	"strings"
	"testing"
)

func TestLineWriter(t *testing.T) {
	const maxLine = 8
	cases := []struct {
		name   string
		writes []string
		want   []string
	}{
		{"nothing written", nil, nil},
		{"lines in one write", []string{"a\nb\n"}, []string{"a", "b"}},
		{"a line in two writes", []string{"on", "e\ntwo\n"}, []string{"one", "two"}},
		{"empty lines are kept", []string{"a\n\nb\n"}, []string{"a", "", "b"}},
		{"carriage return at the end", []string{"a\r\nb\rc\n"}, []string{"a", "b\rc"}},
		{"last line without an end", []string{"a\nb"}, []string{"a", "b"}},
		{"a line over the limit comes in pieces", []string{"12345678", "9\n"}, []string{"12345678", "9"}},
		{"a complete line may be longer", []string{"1234567890\n"}, []string{"1234567890"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			w := NewLineWriter(maxLine, func(line string) { got = append(got, line) })
			for _, p := range tc.writes {
				if n, err := w.Write([]byte(p)); n != len(p) || err != nil {
					t.Fatalf("Write(%q) = %d, %v", p, n, err)
				}
			}
			w.Flush()
			if !slices.Equal(got, tc.want) {
				t.Errorf("lines = %q, want %q", got, tc.want)
			}
		})
	}
}

// A line that arrives in many writes must not be lost or cut below the limit.
func TestLineWriterKeepsALongLineWhole(t *testing.T) {
	line := strings.Repeat("x", 1<<16)
	var got []string
	w := NewLineWriter(1<<20, func(l string) { got = append(got, l) })
	for i := 0; i < len(line); i += 1 << 10 {
		_, _ = w.Write([]byte(line[i : i+1<<10]))
	}
	_, _ = w.Write([]byte("\n"))
	if len(got) != 1 || got[0] != line {
		t.Errorf("got %d lines, want the one line", len(got))
	}
}
