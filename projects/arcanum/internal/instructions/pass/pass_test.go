package pass

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/instructions"
	"udit.ca/arcanum/internal/instructions/proposal"
)

func TestTheToolThatReadsTheFileWorksOnIt(t *testing.T) {
	const claude, copilot = instructions.ToolClaude, instructions.ToolCopilot
	both := []instructions.Tool{claude, copilot}
	for _, tt := range []struct {
		name      string
		readBy    []instructions.Tool
		active    instructions.Tool
		installed []instructions.Tool
		want      instructions.Tool
	}{
		{"a Claude file", both[:1], copilot, both, claude},
		{"a Copilot file", both[1:], claude, both, copilot},
		{"a Claude file with only Copilot", both[:1], claude, both[1:], copilot},
		{"a Copilot file with only Claude", both[1:], copilot, both[:1], claude},
		{"a shared file", both, copilot, both, copilot},
		{"a file that neither reads by itself", nil, claude, both, claude},
		{"none installed", both, claude, nil, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			for _, tool := range tt.installed {
				f.install(tool, "")
			}
			tool, program, err := f.runner.agentFor(instructions.File{Tools: tt.readBy}, tt.active)
			if tool != tt.want || errors.Is(err, ErrNoCLI) != (tt.want == "") {
				t.Errorf("tool = %q, %v, want %q", tool, err, tt.want)
			}
			if tt.want != "" && program != filepath.Join(f.bin, string(tt.want)) {
				t.Errorf("program = %s", program)
			}
		})
	}
	f := newFixture(t)
	if _, err := f.runner.Start(t.Context(), KindTighten, f.file(claudeMD), claude); !errors.Is(err, ErrNoCLI) {
		t.Errorf("err = %v, want %v", err, ErrNoCLI)
	}
}

func TestParse(t *testing.T) {
	m := marksWith("7")
	for _, tt := range []struct {
		name, answer, want string
		err                error
	}{
		{"alone", "answer-begin-7\na\n\nb\nanswer-end-7\n", "a\n\nb", nil},
		{"with talk around it", "Sure.\n answer-begin-7 \r\n\r\n  a\r\nanswer-end-7\nDone.", "  a", nil},
		{"none", "a", "", errNoAnswer},
		{"no end", "answer-begin-7\na", "", errNoAnswer},
		{"no begin", "a\nanswer-end-7", "", errNoAnswer},
		{"the wrong way round", "answer-end-7\na\nanswer-begin-7", "", errNoAnswer},
		{"two begins", "answer-begin-7\nanswer-begin-7\na\nanswer-end-7", "", errNoAnswer},
		{"two ends", "answer-begin-7\na\nanswer-end-7\nanswer-end-7", "", errNoAnswer},
		{"the file's marks in it", "answer-begin-7\nfile-begin-7\na\nanswer-end-7", "", errNoAnswer},
		{"another number", "answer-begin-8\na\nanswer-end-8", "", errNoAnswer},
		{"empty", "answer-begin-7\n \n\nanswer-end-7", "", errEmpty},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := m.parse(tt.answer); got != tt.want || !errors.Is(err, tt.err) {
				t.Errorf("parse = %q, %v, want %q, %v", got, err, tt.want, tt.err)
			}
		})
	}
}

func TestOnlyTheBodyIsReplaced(t *testing.T) {
	for _, tt := range []struct{ name, whole, body, want string }{
		{"plain", "long text\n", "long text", "a\nb\n"},
		{"no line end", "long text", "long text", "a\nb"},
		{"frontmatter", "---\npaths: '*.go'\n---\n\nlong text\n\n", "long text", "---\npaths: '*.go'\n---\n\na\nb\n\n"},
		{"Windows line ends", "---\r\nx: y\r\n---\r\nlong\r\ntext\r\n", "long\r\ntext", "---\r\nx: y\r\n---\r\na\r\nb\r\n"},
		{"mixed line ends", "long\r\ntext\n", "long\r\ntext", "a\nb\n"},
		{"frontmatter without an end", "---\nlong text\n", "---\nlong text", "a\nb\n"},
		{"a rule further down", "long\n---\ntext\n", "long\n---\ntext", "a\nb\n"},
		{"frontmatter after a byte order mark", "\ufeff---\nx: y\n---\nlong text\n", "long text", "\ufeff---\nx: y\n---\na\nb\n"},
		{"a longer closing fence", "---\nx: y\n----\nlong text\n", "long text", "---\nx: y\n----\na\nb\n"},
		{"blanks after the first fence", "--- \nx: y\n---\nlong text\n", "long text", "--- \nx: y\n---\na\nb\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			src := split(tt.whole)
			if src.body != tt.body || src.head+src.body+src.tail != tt.whole {
				t.Errorf("source = %+v", src)
			}
			if got, err := src.with("a\nb"); got != tt.want || err != nil {
				t.Errorf("text = %q, %v, want %q", got, err, tt.want)
			}
		})
	}
}

// The answer cannot say when the file loads: not where there was no frontmatter.
func TestTheAnswerAddsNoFrontmatter(t *testing.T) {
	for name, tt := range map[string]struct{ whole, body string }{
		"a block":                   {"a long enough text of the file\n", "---\npaths: x\n---\na"},
		"after a byte order mark":   {"a long enough text of the file\n", "\ufeff---\npaths: x\n---\na"},
		"a longer closing fence":    {"a long enough text of the file\n", "---\npaths: x\n----\na"},
		"closing an unclosed block": {"---\na long enough text of the file\n", "---\npaths: x\n---\na"},
		// Forms that only Claude Code reads as frontmatter.
		"closed in the line":        {"a long enough text of the file\n", "---\npaths: \"src/**\" ---\na"},
		"closed after a comment":    {"a long enough text of the file\n", "---\npaths: \"src/**\"\n# x ---\na"},
		"an indented closing fence": {"a long enough text of the file\n", "---\npaths: \"src/**\"\n ---\na"},
		"a no-break space":          {"a long enough text of the file\n", "---\u00a0\npaths: \"src/**\"\n---\na"},
		"after white space":         {"a long enough text of the file\n", "\u00a0\u2028 \t---\npaths: x\n---\na"},
		"after invisible marks":     {"a long enough text of the file\n", "\ufeff\ufeff\u200b\u2060\ufe0f\u034f---\npaths: x\n---\na"},
		"only blank lines before":   {"\n\na long enough text of the file\n", "---\npaths: x ---\na"},
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := split(tt.whole).with(tt.body); !errors.Is(err, errFrontmatter) {
				t.Errorf("text = %q, %v, want %v", got, err, errFrontmatter)
			}
		})
	}
}

// A code fence around the whole answer is not part of the file's new text.
func TestTheAnswerIsNotInACodeFence(t *testing.T) {
	const plain, fenced = "a long enough text of the file\n", "```sh\nmake it, and then test it\n```\n"
	for name, tt := range map[string]struct {
		whole, body string
		want        error
	}{
		"backticks":               {plain, "```\nshort\n```", errCodeFence},
		"with a language":         {plain, "```markdown\nshort\n```", errCodeFence},
		"tildes":                  {plain, "~~~\nshort\n~~~", errCodeFence},
		"blank lines around":      {plain, "  \n```\nshort\n```\n \t", errCodeFence},
		"only at the start":       {plain, "```\na\n```\nb", nil},
		"only at the end":         {plain, "a\n```\nb\n```", nil},
		"as the file is":          {fenced, "```sh\nmake\n```", nil},
		"under frontmatter":       {"---\nx: y\n---\n" + plain, "```\nshort\n```", errCodeFence},
		"as the body of the file": {"---\nx: y\n---\n" + fenced, "```sh\nmake\n```", nil},
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := split(tt.whole).with(tt.body); !errors.Is(err, tt.want) {
				t.Errorf("text = %q, %v, want %v", got, err, tt.want)
			}
		})
	}
}

// A pass is made only where Arcanum and Claude Code agree on what the
// frontmatter of the file is.
func TestWhichFrontmatterAPassIsMadeWith(t *testing.T) {
	for name, tt := range map[string]struct {
		text    string
		offered bool
	}{
		"none":                       {"text\n", true},
		"a rule further down":        {"text\n---\nmore\n", true},
		"a block":                    {"---\npaths: x\n---\ntext\n", true},
		"a longer closing fence":     {"---\npaths: x\n----\ntext\n", true},
		"blanks after the first":     {"--- \npaths: x\n---\ntext\n", true},
		"an empty block":             {"---\n---\ntext\n", true},
		"dashes in the body":         {"---\nx: y\n---\n---\ntext --- more\n", true},
		"dashes inside a line":       {"---\ndescription: a --- b\n---\ntext\n", false},
		"dashes indented":            {"---\nx: |\n ---\n---\ntext\n", false},
		"dashes in a comment":        {"---\nx: y\n# ---\n---\ntext\n", false},
		"no closing line":            {"---\ntext\n", false},
		"closed inside a line":       {"---\npaths: x ---\ntext\n", false},
		"a no-break space":           {"---\u00a0\npaths: x\n---\ntext\n", false},
		"blank lines before":         {"\n\n---\npaths: x\n---\ntext\n", false},
		"invisible characters first": {"\u200b---\npaths: x\n---\ntext\n", false},
		"a mark and no closing line": {"\ufeff---\ntext\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.write(claudeMD, tt.text)
			_, err := readSource(f.file(claudeMD))
			if tt.offered != (err == nil) || !tt.offered && !errors.Is(err, ErrNotOffered) {
				t.Errorf("err = %v, offered want %v", err, tt.offered)
			}
		})
	}
}

// A pass that was stopped after the agent answered stores nothing.
func TestAStoppedPassProposesNothing(t *testing.T) {
	f := newFixture(t)
	j := &job{}
	j.stop, j.cancel = context.WithCancelCause(context.Background())
	j.cancel(errCancelled)
	if id, err := f.runner.propose(j, proposal.Draft{}); id != "" || !errors.Is(err, context.Canceled) {
		t.Errorf("propose = %q, %v", id, err)
	}
}

func TestWhyAFileIsNotWritable(t *testing.T) {
	for name, tt := range map[string]struct{ err, want error }{
		"refused":  {proposal.ErrRefused, ErrNotOffered},
		"replaced": {proposal.ErrStale, instructions.ErrChanged},
		"another":  {os.ErrPermission, os.ErrPermission},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.runner.opts.Writable = func(context.Context, instructions.File) error { return tt.err }
			_, err := f.runner.Start(t.Context(), KindTighten, f.file(claudeMD), instructions.ToolClaude)
			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestTheFrontmatterIsKeptWhateverTheAgentSays(t *testing.T) {
	const rule, front = "app/.claude/rules/go.md", "---\npaths: '*.go'\n---\n"
	f := newFixture(t)
	f.write(rule, front+longText)
	f.install(instructions.ToolClaude, answers)
	p := f.tighten(rule, StatusSucceeded)
	if _, text, _ := f.block(); text != strings.TrimRight(longText, "\n") {
		t.Errorf("block = %q", text)
	}
	if got := f.proposed(p).Text; got != front+shortText {
		t.Errorf("proposed %q", got)
	}
}

func TestPassesThatMakeNoProposal(t *testing.T) {
	for name, tt := range map[string]struct{ answer, script, want string }{
		"the same text":    {longText, answers, errNotShorter.Error()},
		"an empty text":    {"", answers, errEmpty.Error()},
		"a CLI that fails": {shortText, answers + "exit 2", "running the Claude CLI: exit status 2"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.answer(tt.answer)
			f.install(instructions.ToolClaude, tt.script)
			if p := f.tighten(claudeMD, StatusFailed); p.Error != tt.want {
				t.Errorf("error = %q, want %q", p.Error, tt.want)
			}
			f.noProposal()
		})
	}
}

func TestAFileEditedMeanwhileGetsNoProposal(t *testing.T) {
	f := newFixture(t)
	f.install(instructions.ToolClaude, "echo mine > '"+f.path(claudeMD)+"'\n"+answers)
	if p := f.tighten(claudeMD, StatusFailed); !strings.Contains(p.Error, proposal.ErrStale.Error()) {
		t.Errorf("error = %q", p.Error)
	}
	f.noProposal()
}

func TestNoPrivateDirectory(t *testing.T) {
	f := newFixture(t)
	f.install(instructions.ToolClaude, answers)
	t.Setenv("TMPDIR", f.path("gone"))
	f.tighten(claudeMD, StatusFailed)
}

func TestCopilotWithoutASignIn(t *testing.T) {
	for name, set := range map[string]func(f *fixture){
		"no config":   func(*fixture) {},
		"no JSON":     func(f *fixture) { f.write(".copilot/config.json", "{") },
		"no users":    func(f *fixture) { f.write(".copilot/config.json", "{}") },
		"a directory": func(f *fixture) { f.must(os.Mkdir(f.path(".copilot/config.json"), 0o755)) },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			set(f)
			w, err := newWorkdir()
			f.must(err)
			defer w.remove()
			f.must(w.signIn(f.path(".copilot")))
			if names, err := os.ReadDir(w.home); err != nil || len(names) != 0 {
				t.Errorf("home holds %v, %v", names, err)
			}
		})
	}
}

// The directories are the user's alone, as is what is written in them.
func TestTheWorkDirectoryIsPrivate(t *testing.T) {
	f := newFixture(t)
	f.write(".copilot/config.json", `{"lastLoggedInUser":{"host":"h","login":"me"}}`)
	w, err := newWorkdir()
	f.must(err)
	defer w.remove()
	f.must(w.signIn(f.path(".copilot")))
	for path, want := range map[string]os.FileMode{
		w.root: privatePerm, w.cwd: privatePerm, w.home: privatePerm,
		filepath.Join(w.home, copilotConfigName): secretPerm,
	} {
		info, err := os.Stat(path)
		f.must(err)
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s: mode %o, want %o", path, got, want)
		}
	}
}
