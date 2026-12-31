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

// The cases are those of the review of the report. What counts as an import is
// documented at https://code.claude.com/docs/en/memory#import-additional-files:
// "Import parsing skips Markdown code spans and fenced code blocks", so spans and
// fences are read as CommonMark (https://spec.commonmark.org/0.31.2/) has them.
// The page does not say how indented code, a "#" part, or a missing reference
// that is a handle, a package or a version are read; those rows are the
// report's own choice, which is to raise no false finding.
func TestImportsAreReadAsMarkdown(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/a.md", "a")
	f.write("code/app/john.smith", "j")
	f.write("code/app/AGENTS.md", "rules")
	const bare, path = "AGENTS.md", "./AGENTS.md"
	named, explicit := []string{bare}, []string{path}
	cases := []struct {
		name string
		text string
		want []string
	}{
		{"nested fences", "````md\n```sh\n@x.md\n```\n````\n@a.md", []string{"a.md"}},
		{"other character does not close", "~~~\n```\n@x.md\n~~~\n@a.md", []string{"a.md"}},
		{"closer with text after it", "```\n``` sh\n@x.md\n```\n@a.md", []string{"a.md"}},
		{"fence in a list item", "- ```\n  @x.md\n  ```\n- @a.md", []string{"a.md"}},
		{"unclosed fence", "```\n@x.md", nil},
		{"triple backticks in a line", "``` @x.md ``` @a.md", []string{"a.md"}},
		{"double backtick span", "Write `` @x.md `` to import.", nil},
		{"backtick inside a span", "`` a ` @x.md `` @a.md", []string{"a.md"}},
		{"multi-line span", "Write `foo\n@x.md bar` to import.", nil},
		{"no span over a blank line", "a ` b\n\n@a.md `", []string{"a.md"}},
		{"no span over list items", "- a ` b\n- @a.md `", []string{"a.md"}},
		{"no span over a heading", "# a `\n@a.md `", []string{"a.md"}},
		{"no span over table rows", "| ` |\n| @a.md ` |", []string{"a.md"}},
		{"unmatched backtick", "a `` b @a.md `", []string{"a.md"}},
		{"escaped backtick", "\\` @a.md `", []string{"a.md"}},
		{"indented code", "Example:\n\n    @x.md\n\n\t@y.md\n@a.md", []string{"a.md"}},
		{"indented code after a heading", "# Use\n    @x.md", nil},
		{"indented continuation of a paragraph", "see\n    @a.md", []string{"a.md"}},
		{"indented text of a list item", "- one\n\n    @a.md", []string{"a.md"}},
		{"nested list item", "- one\n    - two\n\n        @a.md", []string{"a.md"}},
		{"code in a list item", "- one\n\n      @x.md", nil},
		{"code after a list", "- one\n\ntext\n\n    @x.md", nil},
		{"text of an empty list item", "-\n\n  @a.md", []string{"a.md"}},
		{"code as a list item", "-      x\n\n  @a.md", []string{"a.md"}},
		{"deeper text of an empty list item", "-\n\n     @a.md", []string{"a.md"}},
		{"deeper text after code as a list item", "-     x\n\n     @a.md", []string{"a.md"}},
		{"text of a list item far from its marker", "-    x\n\n      @a.md", []string{"a.md"}},
		{"code in a list item far from its marker", "-    x\n\n         @x.md", nil},
		{"handle", "ask @john.doe", nil},
		{"scoped package", "use @scope/pkg.js", nil},
		{"version", "since @1.2.3 and @v2.0.0-rc.1", nil},
		{"existing file with any extension", "@john.smith", []string{"john.smith"}},
		{"missing path with any extension", "@./x.js @../y.go", []string{"./x.js", "../y.go"}},
		{"missing text file", "@docs/x.md @x.json", []string{"docs/x.md", "x.json"}},
		{"fragment", "See @a.md#part, and @a.md.", []string{"a.md"}},
		{"fragment alone", "@#123", nil},
		{"strong emphasis", "**See @./AGENTS.md**", explicit},
		{"emphasis", "*see @./AGENTS.md*", explicit},
		{"underscore emphasis", "_see @./AGENTS.md_", explicit},
		{"strikethrough", "~~see @./AGENTS.md~~", explicit},
		{"line break tag", "@./AGENTS.md<br>", explicit},
		{"cell without a space", "| see @./AGENTS.md|", explicit},
		{"ellipsis", "@./AGENTS.md…", explicit},
		{"entity", "@./AGENTS.md&nbsp;x", explicit},
		{"hard line break", "see @./AGENTS.md\\\nx", explicit},
		{"emphasis and a full stop", "**See @./AGENTS.md**.", explicit},
		{"name in strong emphasis", "**See @AGENTS.md**", named},
		{"emphasis before the sign", "**@AGENTS.md**", named},
		{"other marks before the sign", "_@AGENTS.md_ ~~@a.md~~", []string{bare, "a.md"}},
		{"brackets before the sign", "(@AGENTS.md) [@a.md]", []string{bare, "a.md"}},
		{"cell and tag before the sign", "|@AGENTS.md|\n<br>@a.md</br>", []string{bare, "a.md"}},
		{"link text", "[see @AGENTS.md](x)", named},
		{"reference link text", "[see @AGENTS.md][x]", named},
		{"tail after the plain one", "@AGENTS.md **@AGENTS.md**", named},
		{"plain one after the tail", "**@AGENTS.md** @AGENTS.md", named},
		{"missing with a tail", "**@./x.md** @docs/y.md<br>", nil},
		{"missing with a tail and without", "**@./x.md** @./x.md", []string{"./x.md"}},
		{"comment opened in a code span", "Use `<!--` to open.\n@AGENTS.md\nand `-->` to close.", named},
		{"backtick in a comment", "<!-- ` -->\n@a.md `", []string{"a.md"}},
		{"comment opened in a span, then a comment", "`<!--` <!-- @x.md --> @a.md", []string{"a.md"}},
		{"span closed inside a comment", "` <!-- ` @a.md -->", []string{"a.md"}},
		{"unclosed comment", "<!-- @a.md", []string{"a.md"}},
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
