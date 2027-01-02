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

func TestFrontmatterLength(t *testing.T) {
	for name, tt := range map[string]struct {
		text string
		want int
	}{
		"none":                    {"a\n---\n", 0},
		"not closed":              {"---\na\n", 0},
		"only the first fence":    {"---", 0},
		"closed":                  {"---\na: 1\n---\nb\n", 13},
		"empty, with no line end": {"---\n---", 7},
		"a byte order mark":       {"\ufeff---\n---\nb", 11},
		"Windows line ends":       {"---\r\n---\r\nb", 10},
		"a longer closing fence":  {"---\n----\nb", 9},
		"blanks after the first":  {"--- \n---\nb", 9},
	} {
		t.Run(name, func(t *testing.T) {
			if got := FrontmatterLength(tt.text); got != tt.want {
				t.Errorf("length = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestReviewOnlyFrontmatter(t *testing.T) {
	for name, tt := range map[string]struct {
		text  string
		want  bool
		apply int
	}{
		"code review only":    {"---\napplyTo: '**'\nexcludeAgent: \"cloud-agent\"\n---\n", true, 1},
		"without quotes":      {"---\nexcludeAgent: cloud-agent\n---\n", true, 0},
		"the coding agent":    {"---\napplyTo: '**'\nexcludeAgent: code-review\n---\n", false, 1},
		"a list":              {"---\nexcludeAgent: [cloud-agent]\n---\n", false, 0},
		"named twice":         {"---\napplyTo: '**'\nexcludeAgent: cloud-agent\nexcludeAgent: cloud-agent\n---\n", false, 0},
		"in the text":         {"---\napplyTo: '**'\n---\nexcludeAgent: cloud-agent\n", false, 1},
		"globs that are none": {"---\napplyTo: {a: b}\nexcludeAgent: cloud-agent\n---\n", false, 0},
	} {
		t.Run(name, func(t *testing.T) {
			fm := parseFrontmatter(nil, []byte(tt.text))
			if fm.reviewOnly != tt.want || len(fm.ApplyTo) != tt.apply {
				t.Errorf("frontmatter = %+v, want review only %v", fm, tt.want)
			}
		})
	}
}
