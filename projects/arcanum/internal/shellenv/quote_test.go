package shellenv

import (
	"os/exec"
	"testing"
)

func TestQuote(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{name: "plain path", value: "/home/user/my-repo_1.0", want: "/home/user/my-repo_1.0"},
		{name: "empty", value: "", want: `''`},
		{name: "space", value: "my repo", want: `'my repo'`},
		{name: "command substitution", value: "$(touch x)", want: `'$(touch x)'`},
		{name: "backticks", value: "`touch x`", want: "'`touch x`'"},
		{name: "single quote", value: "it's", want: `'it'\''s'`},
		{name: "double quote", value: `a"b`, want: `'a"b'`},
		{name: "semicolon", value: "a;b", want: `'a;b'`},
		{name: "newline", value: "a\nb", want: "'a\nb'"},
		{name: "trailing newline", value: "a\n", want: "'a\n'"},
		{name: "backslash", value: `a\b`, want: `'a'\\'b'`},
		{name: "backslash then quote", value: `\'$(touch x)`, want: `''\\''\''$(touch x)'`},
		{name: "tilde", value: "~root", want: `'~root'`},
		{name: "assignment", value: "A=b", want: `'A=b'`},
		{name: "placeholder text", value: "{repo.name}", want: `'{repo.name}'`},
	}
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no POSIX shell available")
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Quote(tt.value)
			if got != tt.want {
				t.Errorf("Quote(%q) = %q, want %q", tt.value, got, tt.want)
			}
			out, err := exec.Command(sh, "-c", "printf '<%s>' "+got).Output()
			if err != nil {
				t.Fatal(err)
			}
			if want := "<" + tt.value + ">"; string(out) != want {
				t.Errorf("shell read %q, want %q", out, want)
			}
		})
	}
}
