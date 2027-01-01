package proposal

import (
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/instructions"
)

const (
	rootAgents  = "code/app/AGENTS.md"
	rootClaude  = "code/app/CLAUDE.md"
	dotClaude   = "code/app/.claude/CLAUDE.md"
	rootCopilot = "code/app/.github/copilot-instructions.md"
	goRules     = "code/app/.github/instructions/go.instructions.md"
	allRules    = "code/app/.github/instructions/all.instructions.md"

	copilotText = "Use spaces.\n"
	claudeText  = "Run the tests.\n"
	sharedText  = "Be kind.\n"
	pointer     = "@AGENTS.md\n"
	fromCopilot = "## From .github/copilot-instructions.md\n\nUse spaces.\n"
	fromClaude  = "## From CLAUDE.md\n\nRun the tests.\n"
)

var nonSlug = regexp.MustCompile(`[^A-Za-z0-9]`)

// session records a Claude session in code/app, so that a repository only
// Copilot can read is a wrong_tool finding.
func (f *fixture) session() {
	f.t.Helper()
	f.write(".claude/projects/"+nonSlug.ReplaceAllString(f.path("code/app"), "-")+"/a.jsonl", "{}")
}

// findingIn returns the repository's finding of one of the kinds that have a fix.
func findingIn(env Env) (string, bool) {
	for _, found := range env.Report.Findings {
		if found.RepoID == appID && (found.Kind == instructions.KindDrift || found.Kind == instructions.KindWrongTool) {
			return found.ID, true
		}
	}
	return "", false
}

func (f *fixture) fix(kind FixKind) (Proposal, Env, error) {
	f.t.Helper()
	env := f.env()
	id, ok := findingIn(env)
	if !ok {
		f.t.Fatalf("no finding to fix in %+v", env.Report.Findings)
	}
	p, err := f.store.Fix(id, kind, env)
	return p, env, err
}

type fixCase struct {
	name  string
	files map[string]string
	links map[string]string // link name to target
	kind  FixKind
	// session makes the repository one that Claude ran in.
	session bool
	// want are the texts after applying; an empty one is a file that is gone.
	want map[string]string
	// reason is a part of the proposal's reason.
	reason string
}

func (c fixCase) run(t *testing.T) {
	f := newFixture(t)
	for rel, text := range c.files {
		f.write(rel, text)
	}
	for name, target := range c.links {
		f.link(target, name)
	}
	if c.session {
		f.session()
	}
	p, _, err := f.fix(c.kind)
	f.must(err)
	if p.Pass != string(c.kind) || !strings.Contains(p.Reason, c.reason) {
		t.Errorf("pass %q, reason %q, want %q", p.Pass, p.Reason, c.reason)
	}
	f.apply(p.ID)
	for rel, want := range c.want {
		f.holds(rel, want)
	}
	f.undo(p.ID)
	for rel, text := range c.files {
		f.holds(rel, text)
	}
}

func TestFix(t *testing.T) {
	cases := []fixCase{
		{
			name: "migrate one Copilot file into a new AGENTS.md", kind: FixMigrate, session: true,
			files:  map[string]string{rootCopilot: copilotText},
			want:   map[string]string{rootCopilot: "", rootAgents: fromCopilot},
			reason: "Moves the text of .github/copilot-instructions.md into AGENTS.md",
		},
		{
			name: "remove one Copilot file", kind: FixRemove, session: true,
			files:  map[string]string{rootCopilot: copilotText},
			want:   map[string]string{rootCopilot: "", rootAgents: ""},
			reason: "Removes .github/copilot-instructions.md.",
		},
		{
			name: "migrate several files, the frontmatter left behind", kind: FixMigrate, session: true,
			files: map[string]string{
				rootCopilot: copilotText, allRules: "---\napplyTo: \"**\"\n---\nBe brief.\n",
			},
			want: map[string]string{
				rootCopilot: "", allRules: "",
				rootAgents: fromCopilot + "\n## From .github/instructions/all.instructions.md\n\nBe brief.\n",
			},
		},
		{
			name: "migrate leaves a scoped file", kind: FixMigrate, session: true,
			files:  map[string]string{rootCopilot: copilotText, goRules: "---\napplyTo: \"**/*.go\"\n---\nTabs.\n"},
			want:   map[string]string{rootCopilot: "", goRules: "---\napplyTo: \"**/*.go\"\n---\nTabs.\n", rootAgents: fromCopilot},
			reason: "go.instructions.md stays, since it loads only for some paths",
		},
		{
			name: "remove takes a scoped file", kind: FixRemove, session: true,
			files: map[string]string{goRules: "---\napplyTo: \"**/*.go\"\n---\nTabs.\n"},
			want:  map[string]string{goRules: ""},
		},
		{
			name: "migrate CLAUDE.md beside AGENTS.md", kind: FixMigrate,
			files: map[string]string{rootAgents: sharedText, rootClaude: claudeText},
			want:  map[string]string{rootClaude: "", rootAgents: sharedText + "\n" + fromClaude},
		},
		{
			name: "remove CLAUDE.md beside AGENTS.md", kind: FixRemove,
			files: map[string]string{rootAgents: sharedText, rootClaude: claudeText},
			want:  map[string]string{rootClaude: "", rootAgents: sharedText},
		},
		{
			name: "migrate CLAUDE.md and the Copilot file with no AGENTS.md", kind: FixMigrate,
			files: map[string]string{rootClaude: claudeText, rootCopilot: copilotText},
			want:  map[string]string{rootClaude: "", rootCopilot: "", rootAgents: fromCopilot + "\n" + fromClaude},
		},
		{
			name: "a text already there is not added twice", kind: FixMigrate,
			files:  map[string]string{rootAgents: "Intro.\n" + claudeText, rootClaude: claudeText},
			want:   map[string]string{rootClaude: "", rootAgents: "Intro.\n" + claudeText},
			reason: "AGENTS.md already holds",
		},
		{
			name: "two sources with one text add it once", kind: FixMigrate,
			files: map[string]string{rootClaude: claudeText, rootCopilot: claudeText},
			want: map[string]string{
				rootClaude: "", rootCopilot: "",
				rootAgents: "## From .github/copilot-instructions.md\n\nRun the tests.\n",
			},
		},
		{
			name: "the ends of AGENTS.md are kept", kind: FixMigrate,
			files: map[string]string{rootAgents: "Be kind.\r\n", dotClaude: claudeText},
			want: map[string]string{
				dotClaude:  "",
				rootAgents: "Be kind.\r\n\r\n## From .claude/CLAUDE.md\r\n\r\nRun the tests.\r\n",
			},
		},
		{
			name: "an AGENTS.md with no last line end", kind: FixMigrate,
			files: map[string]string{rootAgents: "Be kind.", rootClaude: claudeText},
			want:  map[string]string{rootAgents: "Be kind.\n\n" + fromClaude},
		},
		{
			name: "a file that imports AGENTS.md is not copied into itself", kind: FixMigrate,
			files: map[string]string{rootAgents: sharedText, dotClaude: "@../AGENTS.md\n" + claudeText},
			want: map[string]string{
				dotClaude: "", rootAgents: sharedText + "\n## From .claude/CLAUDE.md\n\n" + claudeText,
			},
		},
		{
			name: "a file that imports another source", kind: FixMigrate,
			files: map[string]string{
				rootClaude: "@.github/copilot-instructions.md\n" + claudeText, rootCopilot: copilotText,
			},
			want: map[string]string{rootClaude: "", rootCopilot: "", rootAgents: fromCopilot + "\n" + fromClaude},
		},
		{
			name: "a pointer is not a source", kind: FixMigrate,
			files: map[string]string{rootAgents: sharedText, rootClaude: pointer, rootCopilot: copilotText},
			want: map[string]string{
				rootClaude: pointer, rootCopilot: "", rootAgents: sharedText + "\n" + fromCopilot,
			},
		},
		{
			name: "a source that is a link is left", kind: FixMigrate,
			files: map[string]string{rootAgents: sharedText, "code/app/docs/claude.md": claudeText, rootCopilot: copilotText},
			links: map[string]string{rootClaude: "docs/claude.md"},
			want: map[string]string{
				rootClaude: claudeText, rootCopilot: "", rootAgents: sharedText + "\n" + fromCopilot,
			},
			reason: "CLAUDE.md stays, since it is a link",
		},
		{
			name: "CLAUDE.md that is AGENTS.md is left", kind: FixMigrate,
			files: map[string]string{rootAgents: sharedText, rootCopilot: copilotText},
			links: map[string]string{rootClaude: "AGENTS.md"},
			want: map[string]string{
				rootClaude: sharedText + "\n" + fromCopilot, rootAgents: sharedText + "\n" + fromCopilot,
			},
		},
		{
			name: "a file that a link leads to is left", kind: FixRemove,
			files:  map[string]string{rootClaude: claudeText, rootAgents: sharedText, rootCopilot: copilotText},
			links:  map[string]string{"code/app/.claude/rules/c.md": "../../.github/copilot-instructions.md"},
			want:   map[string]string{rootCopilot: copilotText, rootClaude: ""},
			reason: "copilot-instructions.md stays, since a link leads to it",
		},
	}
	for _, c := range cases {
		t.Run(c.name, c.run)
	}
}

func TestFixRefused(t *testing.T) {
	cases := []struct {
		name    string
		files   map[string]string
		links   map[string]string
		kind    FixKind
		session bool
		want    string
	}{
		{
			name: "removing both files with no AGENTS.md", kind: FixRemove,
			files: map[string]string{rootClaude: claudeText, rootCopilot: copilotText},
			want:  "no file to read",
		},
		{
			name: "every source is a link", kind: FixMigrate,
			files: map[string]string{rootAgents: sharedText, "code/app/docs/claude.md": claudeText},
			links: map[string]string{rootClaude: "docs/claude.md"},
			want:  "nothing to migrate: CLAUDE.md stays",
		},
		{
			name: "CLAUDE.local.md hides AGENTS.md", kind: FixMigrate,
			files: map[string]string{rootClaude: claudeText, rootAgents: sharedText, "code/app/CLAUDE.local.md": "Mine.\n"},
			want:  "would lose",
		},
		{
			name: "CLAUDE.local.md hides a text AGENTS.md already holds", kind: FixMigrate,
			files: map[string]string{rootClaude: claudeText, rootAgents: claudeText, "code/app/CLAUDE.local.md": "Mine.\n"},
			want:  "would lose",
		},
		{
			name: "a CLAUDE.md above hides AGENTS.md", kind: FixMigrate, session: true,
			files: map[string]string{rootCopilot: copilotText, "code/CLAUDE.md": "Above.\n"},
			want:  "no file to read",
		},
		{
			name: "AGENTS.md is a link", kind: FixMigrate, session: true,
			files: map[string]string{rootCopilot: copilotText, "code/app/docs/agents.md": sharedText},
			links: map[string]string{rootAgents: "docs/agents.md"},
			want:  "does not edit through",
		},
		{
			name: "AGENTS.md imports a source", kind: FixRemove,
			files: map[string]string{rootAgents: "@CLAUDE.md\n" + sharedText, rootClaude: claudeText},
			want:  "would be gone",
		},
		{
			name: "a moved file imports another in prose", kind: FixMigrate,
			files: map[string]string{
				rootClaude: "See @.github/copilot-instructions.md first.\n", rootCopilot: copilotText,
			},
			want: "would be gone",
		},
		{
			name: "a rule holds the same text", kind: FixMigrate,
			files: map[string]string{
				rootClaude: claudeText, rootAgents: sharedText, "code/app/.claude/rules/t.md": claudeText,
			},
			want: "loaded twice",
		},
		{
			name: "only imports that would lead elsewhere", kind: FixMigrate,
			files: map[string]string{rootAgents: sharedText, dotClaude: "@rules.txt\n", "code/app/.claude/rules.txt": "x\n"},
			want:  "would lead elsewhere",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			for rel, text := range c.files {
				f.write(rel, text)
			}
			for name, target := range c.links {
				f.link(target, name)
			}
			if c.session {
				f.session()
			}
			env := f.env()
			id, ok := findingIn(env)
			if !ok {
				t.Fatalf("no finding in %+v", env.Report.Findings)
			}
			_, err := f.store.Fix(id, c.kind, env)
			if !errors.Is(err, ErrRefused) || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want a refusal with %q", err, c.want)
			}
			for rel, text := range c.files {
				f.holds(rel, text)
			}
		})
	}
}

func TestFixBadRequests(t *testing.T) {
	f := newFixture(t)
	f.write(rootClaude, claudeText)
	f.write(rootAgents, "@missing.md\n")
	env := f.env()
	drift, ok := findingIn(env)
	if !ok {
		t.Fatal("no finding")
	}
	broken := ""
	for _, found := range env.Report.Findings {
		if found.Kind == instructions.KindBroken {
			broken = found.ID
		}
	}
	partial := f.env()
	for i := range partial.Report.Repos {
		partial.Report.Repos[i].Partial = true
	}
	gone := f.env()
	gone.Report.Repos = nil

	_, err := f.store.Fix("nothing", FixRemove, env)
	wantErr(t, err, ErrNoFinding)
	_, err = f.store.Fix(drift, "tighten", env)
	wantErr(t, err, ErrInvalid)
	_, err = f.store.Fix(broken, FixRemove, env)
	wantErr(t, err, ErrInvalid)
	_, err = f.store.Fix(drift, FixRemove, partial)
	wantErr(t, err, ErrRefused)
	_, err = f.store.Fix(drift, FixRemove, gone)
	wantErr(t, err, ErrRefused)
	// A file that has grown past what is read is not moved or added to.
	large := strings.Repeat("x", MaxFileBytes+1)
	f.write(rootAgents, large)
	_, err = f.store.Fix(drift, FixMigrate, env)
	wantErr(t, err, ErrRefused)
	f.write(rootClaude, large)
	_, err = f.store.Fix(drift, FixRemove, env)
	wantErr(t, err, ErrRefused)
	f.must(os.Remove(f.path(rootClaude)))
	_, err = f.store.Fix(drift, FixRemove, env)
	wantErr(t, err, ErrRefused)
}

func TestFixNames(t *testing.T) {
	long := strings.Repeat("é", maxNameBytes)
	if got := short(long); len(got) > maxNameBytes+len("…") || !strings.HasSuffix(got, "…") {
		t.Errorf("short = %q", got)
	}
	names := strings.Split(strings.Repeat("a,", maxNamed+2), ",")[:maxNamed+2]
	if got := named(names); !strings.HasSuffix(got, "and 2 more") {
		t.Errorf("named = %q", got)
	}
	if got := withoutFrontmatter("---\nopen\n"); got != "---\nopen\n" {
		t.Errorf("unclosed = %q", got)
	}
}
