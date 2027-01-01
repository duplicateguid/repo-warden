package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/agentcli"
	"udit.ca/arcanum/internal/copilotmodels"
	"udit.ca/arcanum/internal/instructions"
	"udit.ca/arcanum/internal/instructions/pass"
	"udit.ca/arcanum/internal/instructions/proposal"
)

const (
	passesPath      = instructionsPath + "/passes"
	currentPassPath = passesPath + "/current"
	cancelPassPath  = currentPassPath + "/cancel"
	noPassBody      = `{}`

	// tabsAnswer is a Claude CLI that answers with "Tabs.".
	tabsAnswer = `n=$(grep -o 'answer-begin-[0-9a-f]*' | head -n 1 | cut -d- -f3)
printf 'answer-begin-%s\nTabs.\nanswer-end-%s\n' "$n" "$n"`
)

// newPassFixture is an instructionsFixture whose claude runs the script, and leaves
// the file ran in the home directory.
func newPassFixture(t *testing.T, script string) instructionsFixture {
	t.Helper()
	f := newInstructionsFixture(t)
	t.Setenv("HOME", f.home)
	bin := filepath.Join(f.home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	script = "#!/bin/sh\n: > '" + filepath.Join(f.home, "ran") + "'\n" + script
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o755); err != nil { //nolint:gosec // it has to be executable
		t.Fatal(err)
	}
	return f
}

func tightenBody(id string) string { return fmt.Sprintf(`{"kind":"tighten","fileId":%q}`, id) }

func (f instructionsFixture) requestPass(t *testing.T, method, path, body string, want int) *pass.Pass {
	t.Helper()
	rr := serveRecorder(f.server, method, path, body)
	requireStatus(t, rr, want)
	var resp passResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(rr.Body.String(), "null") {
		t.Errorf("a null in %s", rr.Body)
	}
	return resp.Pass
}

func (f instructionsFixture) endedPass(t *testing.T, want pass.Status) pass.Pass {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		p := f.requestPass(t, http.MethodGet, currentPassPath, "", http.StatusOK)
		if p == nil {
			t.Fatal("there is no pass")
			return pass.Pass{}
		}
		if p.Status == pass.StatusRunning {
			continue
		}
		if p.Status != want {
			t.Fatalf("pass = %+v, want it %s", p, want)
		}
		return *p
	}
	t.Fatal("the pass did not end")
	return pass.Pass{}
}

func TestPassRoutes(t *testing.T) {
	t.Skip("deferred: instructions-ux")
	f := newPassFixture(t, tabsAnswer)
	rr := serveRecorder(f.server, http.MethodGet, currentPassPath, "")
	requireStatus(t, rr, http.StatusOK)
	if got := strings.TrimSpace(rr.Body.String()); got != noPassBody {
		t.Errorf("before the first: %s", got)
	}
	file := f.file(t, "AGENTS.md")
	started := f.requestPass(t, http.MethodPost, passesPath, tightenBody(file.ID), http.StatusAccepted)
	if started == nil || started.Status != pass.StatusRunning || started.FileID != file.ID || started.Tool != instructions.ToolClaude {
		t.Fatalf("started = %+v", started)
	}
	ended := f.endedPass(t, pass.StatusSucceeded)
	f.agents(t, agentsText)
	d := proposalDetail(t, serveRecorder(f.server, http.MethodGet, proposalPath(ended.ProposalID, ""), ""), proposal.StatusOpen)
	if !strings.Contains(d.Changes[0].Diff, "-Use tabs.\n+Tabs.\n") || d.Problem != "" {
		t.Errorf("proposal = %+v", d)
	}
	requireStatus(t, serveRecorder(f.server, http.MethodPost, cancelPassPath, ""), http.StatusNotFound)

	// The output goes with the proposal.
	requireStatus(t, serveRecorder(f.server, http.MethodPost, proposalPath(ended.ProposalID, "/discard"), ""), http.StatusOK)
	if _, ok := f.server.passes.Current(); ok {
		t.Error("the discard left the output")
	}
	if p := f.requestPass(t, http.MethodGet, currentPassPath, "", http.StatusOK); p != nil {
		t.Errorf("still there: %+v", p)
	}
}

func TestA5_APassGoesWithADeletedProposal(t *testing.T) {
	t.Skip("deferred: instructions-ux")
	f := newPassFixture(t, tabsAnswer)
	f.requestPass(t, http.MethodPost, passesPath, tightenBody(f.file(t, "AGENTS.md").ID), http.StatusAccepted)
	f.endedPass(t, pass.StatusSucceeded)
	f.server.proposals = proposal.NewStoreWithDir(t.TempDir())
	if p := f.requestPass(t, http.MethodGet, currentPassPath, "", http.StatusOK); p != nil {
		t.Errorf("still there: %+v", p)
	}
}

func TestA5_OnePassForTheServer(t *testing.T) {
	t.Skip("deferred: instructions-ux")
	f := newPassFixture(t, "exec sleep 60")
	body := tightenBody(f.file(t, "AGENTS.md").ID)
	f.requestPass(t, http.MethodPost, passesPath, body, http.StatusAccepted)
	requireStatus(t, serveRecorder(f.server, http.MethodPost, passesPath, body), http.StatusConflict)
	if p := f.requestPass(t, http.MethodPost, cancelPassPath, "", http.StatusAccepted); p == nil {
		t.Error("the cancelled pass is not returned")
	}
	f.endedPass(t, pass.StatusStopped)
}

func TestA4_A6_OnlyARequestForOneFileStartsAPass(t *testing.T) {
	f := newPassFixture(t, tabsAnswer)
	id := f.file(t, "AGENTS.md").ID
	for body, want := range map[string]int{
		"":                                http.StatusBadRequest,
		`{"kind":"tighten"}`:              http.StatusBadRequest,
		`{"kind":"tighten","repoId":"x"}`: http.StatusBadRequest,
		`{"kind":"tighten","repoId":"x","fileId":"` + id + `"}`: http.StatusBadRequest,
		`{"kind":"tighten","fileId":["` + id + `"]}`:            http.StatusBadRequest,
		`{"kind":"tighten","fileId":"` + id + `","text":"x"}`:   http.StatusBadRequest,
		tightenBody(id) + tightenBody(id):                       http.StatusBadRequest,
		tightenBody(strings.Repeat("a", maxPassRequest)):        http.StatusBadRequest,
		`{"kind":"draft","fileId":"` + id + `"}`:                http.StatusBadRequest,
		tightenBody("/etc/passwd"):                              http.StatusNotFound,
	} {
		if rr := serveRecorder(f.server, http.MethodPost, passesPath, body); rr.Code != want {
			t.Errorf("%.80s: status = %d, want %d", body, rr.Code, want)
		}
	}
	// Nor does anything else the page asks for.
	for _, path := range []string{instructionsPath, proposalsPath, currentPassPath} {
		requireStatus(t, serveRecorder(f.server, http.MethodGet, path, ""), http.StatusOK)
	}
	requireStatus(t, serveRecorder(f.server, http.MethodPost, instructionsPath+"/refresh", ""), http.StatusOK)
	if _, err := os.Stat(filepath.Join(f.home, "ran")); err == nil {
		t.Error("the agent was run")
	}
}

// The report serves a note that a CLAUDE.md imports, but no proposal may change
// it, so nothing of it is sent.
func TestNoPassOnAFileThatMayNotBeChanged(t *testing.T) {
	f := newPassFixture(t, tabsAnswer)
	path := filepath.Join(f.home, "notes", "private.md")
	writeInstruction(t, path, "Keep this to yourself, please.\n")
	writeInstruction(t, filepath.Join(f.home, ".claude", "CLAUDE.md"), "@"+path+"\n")
	report, err := f.server.currentInstructions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	note, ok := report.File(instructions.FileIDOf(path))
	if !ok || !note.Readable() {
		t.Fatal("the report does not serve the note")
	}
	requireStatus(t, serveRecorder(f.server, http.MethodPost, passesPath, tightenBody(note.ID)), http.StatusUnprocessableEntity)
	if _, err := os.Stat(filepath.Join(f.home, "ran")); err == nil {
		t.Error("the agent was run")
	}
}

// A relative entry of PATH is looked up from where the CLI runs, so it is neither
// searched nor handed on.
func TestAPassLeavesOutRelativeDirectories(t *testing.T) {
	t.Skip("deferred: instructions-ux")
	f := newInstructionsFixture(t)
	t.Setenv("HOME", f.home)
	work, bin := t.TempDir(), t.TempDir()
	seen := filepath.Join(bin, "path")
	for path, script := range map[string]string{
		filepath.Join(work, "rel", "claude"): "exit 1",
		filepath.Join(bin, "claude"):         "echo \"$PATH\" > '" + seen + "'\n" + tabsAnswer,
	} {
		writeInstruction(t, path, "#!/bin/sh\n"+script+"\n")
		if err := os.Chmod(path, 0o755); err != nil { //nolint:gosec // it has to be executable
			t.Fatal(err)
		}
	}
	t.Chdir(work)
	t.Setenv("PATH", strings.Join([]string{"rel", bin, "/usr/bin", "/bin"}, string(os.PathListSeparator)))
	f.requestPass(t, http.MethodPost, passesPath, tightenBody(f.file(t, "AGENTS.md").ID), http.StatusAccepted)
	f.endedPass(t, pass.StatusSucceeded)
	got, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range filepath.SplitList(strings.TrimSpace(string(got))) {
		if !filepath.IsAbs(dir) {
			t.Errorf("PATH holds %q", dir)
		}
	}
}

func TestPassWithoutAReport(t *testing.T) {
	f := newPassFixture(t, tabsAnswer)
	id := f.file(t, "AGENTS.md").ID
	f.server.instructions = newInstructionsCache()
	f.server.instructions.options = func() (instructions.Options, error) {
		return instructions.Options{}, errors.New("no home")
	}
	requireStatus(t, serveRecorder(f.server, http.MethodPost, passesPath, tightenBody(id)), http.StatusInternalServerError)
}

func TestPassErrorStatus(t *testing.T) {
	for _, tt := range []struct {
		err  error
		want int
	}{
		{fmt.Errorf("%w: too long", pass.ErrNotOffered), http.StatusUnprocessableEntity},
		{pass.ErrBusy, http.StatusConflict},
		{pass.ErrNoCLI, http.StatusConflict},
		{instructions.ErrChanged, http.StatusConflict},
		{pass.ErrStopping, http.StatusServiceUnavailable},
		{errors.New("disk"), http.StatusInternalServerError},
	} {
		if got := passErrorStatus(tt.err); got != tt.want {
			t.Errorf("%v: status = %d, want %d", tt.err, got, tt.want)
		}
	}
}

// Copilot is told who is signed in from the directory that the report names, and a
// proposal that cannot be made ends the pass.
func TestA2_CopilotRunsApartFromTheUsersDirectory(t *testing.T) {
	t.Skip("deferred: instructions-ux")
	f := newPassFixture(t, "")
	writeInstruction(t, filepath.Join(f.home, ".copilot", "config.json"), `{"lastLoggedInUser":{"host":"h","login":"me"}}`)
	writeInstruction(t, filepath.Join(f.home, ".copilot", "copilot-instructions.md"), "Use tabs, always.\n")
	seen := filepath.Join(f.home, "seen")
	// The model list would be asked of the CLI, and a pass does not wait for that.
	f.server.copilotModels = copilotmodels.NewListerFunc(func(context.Context) (string, error) {
		t.Error("the CLI was asked for its models")
		return "", errors.New("not in a pass")
	})
	args := filepath.Join(f.home, "args")
	f.server.cfg.Copilot.Model = "some-model"
	script := "#!/bin/sh\necho \"$*\" > '" + args + "'\ncp \"$COPILOT_HOME/config.json\" '" + seen + "'\n" + tabsAnswer
	if err := os.WriteFile(filepath.Join(f.home, ".local", "bin", "copilot"), []byte(script), 0o755); err != nil { //nolint:gosec // it has to be executable
		t.Fatal(err)
	}
	report, err := f.server.currentInstructions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	id := instructions.FileIDOf(filepath.Join(f.home, ".copilot", "copilot-instructions.md"))
	if _, ok := report.File(id); !ok {
		t.Fatal("the file is not listed")
	}
	f.requestPass(t, http.MethodPost, passesPath, tightenBody(id), http.StatusAccepted)
	if p := f.endedPass(t, pass.StatusSucceeded); p.Tool != instructions.ToolCopilot {
		t.Errorf("tool = %s", p.Tool)
	}
	if got, err := os.ReadFile(args); err != nil || !strings.HasPrefix(string(got), "--model some-model ") {
		t.Errorf("args = %q, %v", got, err)
	}
	data, err := os.ReadFile(seen)
	if err != nil || string(data) != `{"lastLoggedInUser":{"host":"h","login":"me"}}` {
		t.Errorf("config = %s, %v", data, err)
	}
}

func TestAgentModel(t *testing.T) {
	f := newInstructionsFixture(t)
	f.server.cfg.Claude.Model = "opus"
	if got := f.server.agentModel(agentcli.Claude); got != "opus" {
		t.Errorf("model = %q", got)
	}
}
