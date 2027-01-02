package pass

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/agentcli"
	"udit.ca/arcanum/internal/instructions"
	"udit.ca/arcanum/internal/instructions/proposal"
	"udit.ca/arcanum/internal/shellenv"
)

const (
	repoID    = "app"
	longText  = "Always use tabs, and never ever use spaces for it.\n"
	shortText = "Use tabs.\n"
	claudeMD  = "app/CLAUDE.md"
	copilotMD = "app/.github/copilot-instructions.md"
	agentsMD  = "app/AGENTS.md"

	// answers ends a stand-in that gives the text in answer.txt as its answer.
	answers = `n=$(grep -o 'answer-begin-[0-9a-f]*' "$rec/prompt" | head -n 1 | cut -d- -f3)
echo "Here it is."
echo "answer-begin-$n"
cat "$rec/answer.txt"
echo "answer-end-$n"
`
	deadline = 20 * time.Second
)

// fixture is a home with one tracked repository, app, and stand-ins for the CLIs,
// which write down what they were given in rec.
type fixture struct {
	t              *testing.T
	home, bin, rec string
	store          *proposal.Store
	runner         *Runner
	ctx            context.Context
	stop           context.CancelCauseFunc
	refuseWork     bool
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", t.TempDir())
	f := &fixture{t: t, home: home, bin: t.TempDir(), rec: t.TempDir()}
	f.store = proposal.NewStoreWithDir(filepath.Join(home, "state"))
	f.ctx, f.stop = context.WithCancelCause(context.Background())
	for _, dir := range []string{"app/.git", ".claude", ".copilot"} {
		f.must(os.MkdirAll(f.path(dir), 0o755))
	}
	f.write(claudeMD, longText)
	f.answer(shortText)
	f.runner = New(Options{
		Go: func(work func(context.Context)) bool {
			if f.refuseWork {
				return false
			}
			go work(f.ctx)
			return true
		},
		Writable: func(_ context.Context, file instructions.File) error {
			return proposal.Writable(f.env(), file.RepoID, file.ID)
		},
		Propose: func(_ context.Context, draft proposal.Draft) (string, error) {
			p, err := f.store.Create(draft, f.env())
			return p.ID, err
		},
		Model:      func(agentcli.CLI) string { return "some-model" },
		SearchPath: func() string { return f.bin + string(os.PathListSeparator) + "/usr/bin:/bin" },
		CopilotDir: func() string { return f.path(".copilot") },
	})
	f.runner.waitDelay = 200 * time.Millisecond
	t.Cleanup(func() {
		f.stop(ErrStopping)
		if _, ran := f.runner.Current(); ran {
			f.wait()
		}
	})
	return f
}

func (f *fixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) path(rel string) string { return filepath.Join(f.home, filepath.FromSlash(rel)) }

func (f *fixture) write(rel, content string) {
	f.t.Helper()
	f.must(os.MkdirAll(filepath.Dir(f.path(rel)), 0o755))
	f.must(os.WriteFile(f.path(rel), []byte(content), 0o644))
}

func (f *fixture) holds(rel, want string) {
	f.t.Helper()
	if got, err := os.ReadFile(f.path(rel)); err != nil || string(got) != want {
		f.t.Errorf("%s holds %.80q (%v), want %.80q", rel, got, err, want)
	}
}

func (f *fixture) answer(text string) {
	f.t.Helper()
	f.must(os.WriteFile(filepath.Join(f.rec, "answer.txt"), []byte(text), 0o600))
}

// install puts a stand-in for the CLI on the search path.
func (f *fixture) install(cli instructions.Tool, script string) {
	f.t.Helper()
	record := "#!/bin/sh\nrec=" + shellenv.Quote(f.rec) + `
basename "$0" > "$rec/program"
: > "$rec/args"
for arg in "$@"; do printf '%s\n' "$arg" >> "$rec/args"; done
env > "$rec/env"
pwd > "$rec/cwd"
ls -A > "$rec/files"
[ -z "$COPILOT_HOME" ] || cp -r "$COPILOT_HOME" "$rec/home"
cat > "$rec/prompt"
`
	f.must(os.WriteFile(filepath.Join(f.bin, string(cli)), []byte(record+script), 0o755)) //nolint:gosec // it has to be executable
}

func (f *fixture) recorded(name string) string {
	f.t.Helper()
	data, err := os.ReadFile(filepath.Join(f.rec, name))
	if err != nil {
		f.t.Errorf("the CLI did not write down its %s: %v", name, err)
	}
	return string(data)
}

func (f *fixture) env() proposal.Env {
	opts := instructions.Options{Home: f.home, Repos: []instructions.RepoInput{{ID: repoID, Path: f.path("app")}}}
	return proposal.Env{Report: instructions.Build(context.Background(), opts), Home: f.home, ToolDirs: opts.ToolDirs()}
}

func (f *fixture) file(rel string) instructions.File {
	f.t.Helper()
	file, ok := f.env().Report.File(instructions.FileIDOf(f.path(rel)))
	if !ok {
		f.t.Fatalf("%s is not in the report", rel)
	}
	return file
}

func (f *fixture) start(rel string) Pass {
	f.t.Helper()
	p, err := f.runner.Start(context.Background(), KindTighten, f.file(rel), instructions.ToolClaude)
	f.must(err)
	return p
}

// await waits until the stand-in has made the file.
func (f *fixture) await(name string) {
	f.t.Helper()
	for end := time.Now().Add(deadline); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(f.rec, name)); err == nil {
			return
		}
	}
	f.t.Fatalf("the CLI did not make %s", name)
}

// wait returns the pass once it has ended.
func (f *fixture) wait() Pass {
	f.t.Helper()
	for end := time.Now().Add(deadline); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if p, ok := f.runner.Current(); !ok || p.Status != StatusRunning {
			return p
		}
	}
	f.t.Fatal("the pass did not end")
	return Pass{}
}

// tighten runs a pass on the file and wants it to end with the status.
func (f *fixture) tighten(rel string, want Status) Pass {
	f.t.Helper()
	f.start(rel)
	p := f.wait()
	if p.Status != want {
		f.t.Fatalf("status = %s (%s), want %s; output %.300q", p.Status, p.Error, want, p.Output)
	}
	if (p.Status == StatusSucceeded) != (p.ProposalID != "") || (p.Status == StatusSucceeded) != (p.Error == "") {
		f.t.Errorf("pass = %+v", p)
	}
	return p
}

// proposed is the only change of the proposal that the pass made.
func (f *fixture) proposed(p Pass) proposal.Change {
	f.t.Helper()
	made, err := f.store.Get(p.ProposalID)
	f.must(err)
	if len(made.Changes) != 1 || made.Status != proposal.StatusOpen {
		f.t.Fatalf("proposal = %+v", made)
	}
	return made.Changes[0]
}

func (f *fixture) noProposal() {
	f.t.Helper()
	list, err := f.store.List(f.env())
	if err != nil || len(list) != 0 {
		f.t.Errorf("proposals = %+v, %v; want none", list, err)
	}
}

// block is the part of the prompt between the marks of the file's text.
func (f *fixture) block() (before, text, after string) {
	f.t.Helper()
	prompt := f.recorded("prompt")
	_, number, found := strings.Cut(prompt, "answer-begin-")
	if !found {
		f.t.Fatal("the prompt has no marks")
	}
	m := marksWith(number[:32])
	before, rest, _ := strings.Cut(prompt, "\n"+m.fileBegin+"\n")
	text, after, found = strings.Cut(rest, "\n"+m.fileEnd+"\n")
	if !found {
		f.t.Fatalf("the prompt has no block: %.300q", prompt)
	}
	return before, text, after
}
