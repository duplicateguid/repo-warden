package security

import (
	"slices"
	"strings"
	"testing"
)

func TestLineWriter(t *testing.T) {
	long := strings.Repeat("x", maxOutputLine)
	tests := []struct {
		name   string
		writes []string
		want   []string
	}{
		{name: "nothing"},
		{name: "several lines in one write", writes: []string{"a\nb\n"}, want: []string{"a", "b"}},
		{name: "a line over several writes", writes: []string{"a", "b", "c\nd\n"}, want: []string{"abc", "d"}},
		{name: "empty lines are kept", writes: []string{"\n\na\n"}, want: []string{"", "", "a"}},
		{name: "carriage returns before the end are dropped", writes: []string{"a\r\nb\rc\r\n"}, want: []string{"a", "b\rc"}},
		{name: "a last line without an end", writes: []string{"a\nb"}, want: []string{"a", "b"}},
		{name: "an endless line comes in pieces", writes: []string{long, "tail\n"}, want: []string{long, "tail"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			w := &lineWriter{emit: func(line string) { got = append(got, line) }}
			for _, s := range tt.writes {
				if n, err := w.Write([]byte(s)); n != len(s) || err != nil {
					t.Fatalf("Write() = %d, %v, want %d", n, err, len(s))
				}
			}
			w.flush()
			if !slices.Equal(got, tt.want) {
				t.Errorf("%d lines, want %d: %.200q", len(got), len(tt.want), got)
			}
		})
	}
}
