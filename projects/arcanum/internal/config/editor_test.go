package config

import (
	"errors"
	"slices"
	"testing"
)

func TestEditorArgv(t *testing.T) {
	tests := []struct {
		name, command string
		want          []string
		wantErr       error
	}{
		{name: "empty"},
		{name: "blank", command: " \t\n"},
		{name: "a program", command: "code", want: []string{"code"}},
		{name: "arguments", command: "  emacs\t-nw  ", want: []string{"emacs", "-nw"}},
		{name: "double quotes", command: `"/opt/My Editor/edit" --wait`, want: []string{"/opt/My Editor/edit", "--wait"}},
		{name: "single quotes", command: `'a "b"' c`, want: []string{`a "b"`, "c"}},
		{name: "quotes inside a word", command: `--title="a b"c`, want: []string{"--title=a bc"}},
		{name: "an empty argument", command: `edit ""`, want: []string{"edit", ""}},
		{name: "shell syntax is plain text", command: `edit $HOME ~ $(id); a\ b`, want: []string{"edit", "$HOME", "~", "$(id);", `a\`, "b"}},
		{name: "an open quote", command: `edit "a b`, wantErr: ErrUnclosedQuote},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := (&Config{Editor: tt.command}).EditorArgv()
			if !errors.Is(err, tt.wantErr) || !slices.Equal(got, tt.want) {
				t.Errorf("EditorArgv() = %q, %v, want %q, %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}
