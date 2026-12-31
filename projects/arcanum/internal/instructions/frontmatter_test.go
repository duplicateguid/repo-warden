package instructions

import (
	"slices"
	"testing"
)

func TestParseFrontmatter(t *testing.T) {
	cases := []struct {
		name  string
		text  string
		paths []string
		apply []string
	}{
		{"list", "---\npaths:\n  - a/**\n  - \"b/*.{x,y}\"\n---\n", []string{"a/**", "b/*.{x,y}"}, nil},
		{"string with BOM and CRLF", "\ufeff---\r\napplyTo: \"a, b,\"\r\n---\r\n", nil, []string{"a", "b"}},
		{"commas in an item of a list", "---\npaths:\n  - \"a/b,c.ts\"\n  - ' d '\n  - ''\napplyTo: [\"e, f\"]\n---\n", []string{"a/b,c.ts", "d"}, []string{"e, f"}},
		{"none", "# title", nil, nil},
		{"unclosed", "---\npaths: a", nil, nil},
		{"bad yaml", "---\npaths: [\n---\n", nil, nil},
		{"wrong type", "---\npaths:\n  k: v\n---\n", nil, nil},
		{"empty block", "---\n---\n", nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fm := parseFrontmatter(nil, []byte(tc.text))
			if !slices.Equal(fm.Paths, tc.paths) || !slices.Equal(fm.ApplyTo, tc.apply) {
				t.Errorf("got %q %q", fm.Paths, fm.ApplyTo)
			}
		})
	}
}
