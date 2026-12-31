package instructions

import (
	"slices"
	"testing"
)

func TestImportParsing(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/a.md", "a")
	f.write("code/app/b c.md", "b")
	f.write("code/app/README", "r")
	cases := []struct {
		name string
		text string
		want []string
	}{
		{"plain and punctuated", "See @a.md, then @README.", []string{"a.md", "README"}},
		{"escaped space", `- @b\ c.md`, []string{"b c.md"}},
		{"code span and fence", "`@a.md`\n```\n@a.md\n~~~\n```\nafter @README", []string{"README"}},
		{"comment", "<!-- @a.md\n-->", nil},
		{"mention and address", "ask @human or a@b.md, @types/node, @\"a.md\"", nil},
		{"missing file with extension", "@missing.md @a.md @a.md", []string{"missing.md", "a.md"}},
	}
	c := f.collector(t.Context())
	c.scoped(f.repo, "app")
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			for _, imported := range c.parseImports(f.path("code/app/CLAUDE.md"), tc.text) {
				got = append(got, imported.Ref)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("refs = %q, want %q", got, tc.want)
			}
		})
	}
}
