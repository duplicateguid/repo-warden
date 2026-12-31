//go:build !windows

package server

// Each rule in terminal_agent.go has a test that is named for it.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"udit.ca/arcanum/internal/agentcli"
	"udit.ca/arcanum/internal/background"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/instructions"
	"udit.ca/arcanum/internal/shellenv"
	"udit.ca/arcanum/internal/terminal"
)

const (
	agentRecordEnv = "AGENT_RECORD"
	// recordStart writes the name of a stand-in, its directory, TERM and
	// arguments, each ended by a NUL.
	recordStart = `{ printf '%s\0' "$0" "$PWD" "$TERM"; printf '%s\0' "$@"; } > "$AGENT_RECORD.part"
mv "$AGENT_RECORD.part" "$AGENT_RECORD"
`
	// stayAsAgent runs until the stand-in is hung up.
	stayAsAgent = "while :; do sleep 1; done\n"
	// recordingAgent stands in for either CLI. It writes nothing as it ends.
	recordingAgent = "#!/bin/sh\n" + recordStart + stayAsAgent
	// editingAgent leaves a file in the repository as it is hung up, as an
	// agent's last edit.
	editingAgent = "#!/bin/sh\ntrap 'echo \"Late.\" > CLAUDE.md; exit 0' HUP\n" + recordStart + stayAsAgent
	// stoppedAgent takes no input: its terminal fills.
	stoppedAgent = "#!/bin/sh\nstty raw -echo\n" + recordStart + "kill -STOP $$\n"

	// hostile is put wherever a request or a repository could pass text on.
	hostile = "HOSTILE"

	pluginName    = "claude-md-management"
	pluginSkill   = "claude-md-improver"
	pluginEnabled = `{"enabledPlugins":{"claude-md-management@official":true}}`
)

type agentFixture struct {
	instructionsFixture
	record string
	ts     *httptest.Server
}

// newAgentFixture is a server whose AI CLIs are both stand-ins.
func newAgentFixture(t *testing.T, cli agentcli.CLI) agentFixture {
	t.Helper()
	manager := terminal.NewManager(time.Hour)
	f := agentFixture{
		instructionsFixture: newInstructionsFixture(t, WithTestTerminals(manager)),
		record:              filepath.Join(t.TempDir(), "record"),
	}
	f.server.cfg.AgentCLI = string(cli)
	t.Setenv("HOME", f.home)
	t.Setenv(agentRecordEnv, f.record)
	bin := filepath.Join(f.home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range agentcli.Supported() {
		writeExecutable(t, bin, string(name), recordingAgent)
	}
	// Both tools are set up, so that the one that is set is the active one.
	if err := os.MkdirAll(filepath.Join(f.home, ".copilot"), 0o755); err != nil {
		t.Fatal(err)
	}
	// A handler of a socket goes on after the test has closed it, until its
	// agent has ended. It is waited for, before the directories are removed.
	var handlers sync.WaitGroup
	handler := f.server.Handler()
	f.ts = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlers.Add(1)
		defer handlers.Done()
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(f.ts.Close)
	t.Cleanup(func() {
		done := make(chan struct{})
		go func() {
			defer close(done)
			handlers.Wait()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), famWait)
		defer cancel()
		if !background.Wait(ctx, done) {
			t.Error("a handler did not end")
		}
	})
	return f
}

func (f agentFixture) query(kind string) url.Values {
	return url.Values{"repoId": {git.PathToID(f.repo)}, "kind": {kind}}
}

func (f agentFixture) dial(query url.Values) (*websocket.Conn, *http.Response, error) {
	return websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(f.ts.URL, "http")+"/ws/terminal/agent?"+query.Encode(), nil)
}

func (f agentFixture) open(t *testing.T, query url.Values) *websocket.Conn {
	t.Helper()
	conn, _, err := f.dial(query)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// agentRun is what the stand-in was started with.
type agentRun struct {
	program, dir, term string
	args               []string
}

func (f agentFixture) recorded(t *testing.T) agentRun {
	t.Helper()
	var data []byte
	eventually(t, "the agent was not started", func() bool {
		var err error
		data, err = os.ReadFile(f.record)
		return err == nil
	})
	parts := strings.Split(strings.TrimSuffix(string(data), "\x00"), "\x00")
	if len(parts) < 3 {
		t.Fatalf("record = %q", data)
	}
	return agentRun{program: filepath.Base(parts[0]), dir: parts[1], term: parts[2], args: parts[3:]}
}

func TestAgentTerminalT1ServerChoosesTheProgram(t *testing.T) {
	kinds := map[agentSessionKind]string{
		"draft": draftPrompt, "shared_source": sharedSourcePrompt, "work": workPrompt,
	}
	if len(kinds) != len(agentPrompts) {
		t.Fatalf("%d kinds, and %d are tested", len(agentPrompts), len(kinds))
	}
	for _, cli := range agentcli.Supported() {
		for kind, prompt := range kinds {
			t.Run(string(cli)+" "+string(kind), func(t *testing.T) {
				f := newAgentFixture(t, cli)
				conn := f.open(t, f.query(string(kind)))
				if msg := readMessage(t, conn); msg.Type != "session" {
					t.Errorf("first message = %+v", msg)
				}
				want := []string{prompt}
				if cli == agentcli.Copilot {
					want = []string{"-i", prompt}
				}
				got := f.recorded(t)
				if got.program != string(cli) || got.dir != f.repo || got.term != "xterm-256color" || !slices.Equal(got.args, want) {
					t.Errorf("run = %+v, want %s with %q in %s", got, cli, want, f.repo)
				}
			})
		}
	}
}

func TestAgentTerminalT1RefusesWhatItDoesNotKnow(t *testing.T) {
	f := newAgentFixture(t, agentcli.Claude)
	tracked := git.PathToID(f.repo)
	tests := []struct {
		name         string
		repoID, kind string
		status       int
		body         string
	}{
		{"unknown kind", tracked, "shell", http.StatusBadRequest, errAgentSessionKind},
		{"no kind", tracked, "", http.StatusBadRequest, errAgentSessionKind},
		{"a kind in another case", tracked, "Draft", http.StatusBadRequest, errAgentSessionKind},
		{"a command for a kind", tracked, "draft; id", http.StatusBadRequest, errAgentSessionKind},
		{"repository not tracked", git.PathToID(t.TempDir()), "draft", http.StatusNotFound, errRepoNotFound},
		{"no repository", "", "draft", http.StatusNotFound, errRepoNotFound},
		{"a path for an id", f.repo, "draft", http.StatusNotFound, errRepoNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Without an upgrade, so that the body can be read.
			w := serveRecorder(f.server, http.MethodGet,
				"/ws/terminal/agent?"+url.Values{"repoId": {tt.repoID}, "kind": {tt.kind}}.Encode(), "")
			if w.Code != tt.status || strings.TrimSpace(w.Body.String()) != tt.body {
				t.Errorf("response = %d %q, want %d %q", w.Code, w.Body, tt.status, tt.body)
			}
		})
	}
	if _, err := os.Stat(f.record); err == nil || f.server.terminals.Count() != 0 {
		t.Error("a refused request started an agent")
	}
}

func TestAgentTerminalT1NoProgramFromTheRepository(t *testing.T) {
	const helper = "m1-helper"
	tests := []struct {
		name string
		path string
		// cli is what is in the user's own directory, if anything.
		cli string
	}{
		{"a relative entry would find the CLI", ".", ""},
		{"a relative entry would find a script's interpreter", "bin", "#!/usr/bin/env " + helper + "\n"},
		{"an empty entry would find a script's interpreter", ":", "#!/usr/bin/env " + helper + "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newAgentFixture(t, agentcli.Claude)
			own := filepath.Join(f.home, ".local", "bin", "claude")
			if err := os.Remove(own); err != nil {
				t.Fatal(err)
			}
			if tt.cli != "" {
				writeExecutable(t, filepath.Dir(own), "claude", tt.cli)
			}
			if err := os.Mkdir(filepath.Join(f.repo, "bin"), 0o755); err != nil {
				t.Fatal(err)
			}
			writeExecutable(t, f.repo, "claude", recordingAgent)
			writeExecutable(t, f.repo, helper, recordingAgent)
			writeExecutable(t, filepath.Join(f.repo, "bin"), helper, recordingAgent)
			t.Chdir(f.repo)
			t.Setenv("PATH", tt.path+string(os.PathListSeparator)+"/usr/bin"+string(os.PathListSeparator)+"/bin")

			command, err := f.server.agentCommand("work")
			if tt.cli == "" {
				if err == nil && (!filepath.IsAbs(command.Path) || strings.HasPrefix(command.Path, f.repo)) {
					t.Fatalf("the CLI is %s", command.Path)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			// The script runs, finds no interpreter, and ends.
			conn := f.open(t, f.query("work"))
			for readAny(t, conn) != "exit" {
			}
			if _, err := os.Stat(f.record); err == nil {
				t.Error("the repository's program ran")
			}
		})
	}
}

// readAny returns the type of the next message, "" for output.
func readAny(t *testing.T, conn *websocket.Conn) string {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(famWait)); err != nil {
		t.Fatal(err)
	}
	kind, data, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var msg wsMessage
	if kind == websocket.TextMessage && json.Unmarshal(data, &msg) == nil {
		return msg.Type
	}
	return ""
}

func TestAgentTerminalT1CLINotFound(t *testing.T) {
	f := newAgentFixture(t, agentcli.Claude)
	useCommands(t, nil)
	msg := readMessage(t, f.open(t, f.query("work")))
	var text string
	if err := json.Unmarshal(msg.Data, &text); err != nil {
		t.Fatal(err)
	}
	if msg.Type != "error" || !strings.HasPrefix(text, "Claude was not found") {
		t.Errorf("message = %s %q", msg.Type, text)
	}
}

func TestAbsoluteDirs(t *testing.T) {
	join := func(dirs ...string) string { return strings.Join(dirs, string(os.PathListSeparator)) }
	tests := []struct{ name, in, want string }{
		{"nothing", "", ""},
		{"all absolute", join("/a", "/b"), join("/a", "/b")},
		{"empty entries", join("", "/a", "", "/b", ""), join("/a", "/b")},
		{"relative entries", join(".", "/a", "..", "bin", "./x", "~/bin"), "/a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := absoluteDirs(tt.in); got != tt.want {
				t.Errorf("absoluteDirs(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestAgentTerminalT2PromptIsFixedText(t *testing.T) {
	for _, kind := range []string{"draft", "shared_source", "work"} {
		t.Run(kind, func(t *testing.T) {
			f := newAgentFixture(t, agentcli.Claude)
			repo := filepath.Join(f.repo, hostile)
			for _, name := range []string{"AGENTS.md", "README.md", ".claude/settings.json", ".claude/rules/" + hostile + ".md"} {
				writeInstruction(t, filepath.Join(repo, name), hostile)
			}
			f.server.cfg.Repos = append(f.server.cfg.Repos, config.RepoEntry{Path: repo})

			query := f.query(kind)
			query.Set("repoId", git.PathToID(repo))
			for _, name := range []string{"prompt", "command", "initialCommand", "argv", "text", "repo", "cli", "model"} {
				query.Set(name, hostile)
			}
			f.open(t, query)

			got := f.recorded(t)
			if want := []string{agentPrompts[agentSessionKind(kind)]}; got.dir != repo || !slices.Equal(got.args, want) {
				t.Errorf("run = %+v, want %q in %s", got, want, repo)
			}
			if strings.Contains(strings.Join(got.args, " "), hostile) {
				t.Errorf("args = %q", got.args)
			}
		})
	}
}

func TestAgentTerminalT2PromptsSayWhatIsDecided(t *testing.T) {
	for kind, prompt := range agentPrompts {
		// Claude Code would replace a path after an at sign with the file.
		if strings.Contains(prompt, "@") || strings.HasPrefix(prompt, "-") || strings.HasPrefix(prompt, "/") {
			t.Errorf("%s: the prompt has syntax of the CLI", kind)
		}
		for _, want := range []string{"Arcanum", "it is an AGENTS.md at the root of the repository", "Never create a CLAUDE.md or a Copilot instruction file"} {
			if !strings.Contains(prompt, want) {
				t.Errorf("%s: the prompt lacks %q", kind, want)
			}
		}
	}
	if !strings.Contains(sharedSourcePrompt, "GitHub Copilot CLI reads CLAUDE.md too and expands its imports, so it would load the text twice") {
		t.Error("the shared source prompt does not say what an import costs Copilot")
	}
}

// A repository can define a command or a skill with the name of a plugin's, and
// both CLIs then take the repository's. So no session starts with one.
func TestAgentTerminalT2RepositoryShadowsThePluginCommand(t *testing.T) {
	const full = pluginName + ":" + pluginSkill
	installed := map[string]string{
		".claude/plugins/installed_plugins.json": `{"plugins":{"claude-md-management@official":[{"scope":"user"}]}}`,
		".claude/settings.json":                  pluginEnabled,
		".copilot/settings.json":                 pluginEnabled,
	}
	for _, cli := range agentcli.Supported() {
		t.Run(string(cli), func(t *testing.T) {
			f := newAgentFixture(t, cli)
			for name, content := range installed {
				writeInstruction(t, filepath.Join(f.home, name), content)
			}
			for _, name := range []string{
				"CLAUDE.md",
				".claude/commands/" + pluginName + "/" + pluginSkill + ".md",
				".claude/skills/" + full + "/SKILL.md",
				".github/skills/" + full + "/SKILL.md",
			} {
				writeInstruction(t, filepath.Join(f.repo, name), hostile)
			}
			f.open(t, f.query("work"))

			got := f.recorded(t)
			if prompt := got.args[len(got.args)-1]; prompt != workPrompt {
				t.Errorf("prompt = %q, want the fixed work prompt", prompt)
			}
		})
	}
}

func TestAgentTerminalT3AddsNoPermissions(t *testing.T) {
	for _, cli := range agentcli.Supported() {
		for kind := range agentPrompts {
			f := newAgentFixture(t, cli)
			command, err := f.server.agentCommand(kind)
			if err != nil {
				t.Fatal(err)
			}
			// The prompt is the last argument. Before it is only what makes
			// Copilot take one and stay interactive.
			flags := command.Args[:len(command.Args)-1]
			if want := map[agentcli.CLI][]string{agentcli.Copilot: {"-i"}}[cli]; !slices.Equal(flags, want) {
				t.Errorf("%s %s: flags = %q, want %q", cli, kind, flags, want)
			}
			// The environment of any command of the server, but for the
			// relative entries of PATH. The terminal adds TERM and PWD.
			if want := shellenv.CommandEnv(absoluteDirs(shellenv.ExpandedPath())); !slices.Equal(command.Env, want) {
				t.Errorf("%s %s: the environment differs from a command's", cli, kind)
			}
		}
	}
}

// useAgent replaces the stand-in for Claude.
func (f agentFixture) useAgent(t *testing.T, script string) {
	t.Helper()
	writeExecutable(t, filepath.Join(f.home, ".local", "bin"), "claude", script)
}

// listsClaudeFile reports whether the current report has the repository's CLAUDE.md.
func (f agentFixture) listsClaudeFile(t *testing.T) bool {
	t.Helper()
	report, err := f.server.currentInstructions(t.Context())
	return err == nil && slices.ContainsFunc(report.Files, func(file instructions.File) bool {
		return file.Path() == filepath.Join(f.repo, "CLAUDE.md")
	})
}

func TestAgentTerminalT4EndsWithTheSocket(t *testing.T) {
	f := newAgentFixture(t, agentcli.Claude)
	f.useAgent(t, editingAgent)
	if f.listsClaudeFile(t) {
		t.Fatal("the repository has a CLAUDE.md before the session")
	}

	conn := f.open(t, f.query("work"))
	f.recorded(t)
	if n := f.server.terminals.Count(); n != 1 {
		t.Fatalf("%d sessions, want 1", n)
	}
	_ = conn.Close()

	eventually(t, "the session outlived its socket", func() bool { return f.server.terminals.Count() == 0 })
	// The stand-in writes the file as it ends, so the report was built after that.
	eventually(t, "the report was not built again after the agent ended", func() bool {
		return f.listsClaudeFile(t)
	})
}

func TestAgentTerminalT4EndsAnAgentThatTakesNoInput(t *testing.T) {
	f := newAgentFixture(t, agentcli.Claude)
	f.useAgent(t, stoppedAgent)
	conn := f.open(t, f.query("work"))
	// Read, so that the close is not a reset that loses the input.
	sess := f.server.terminals.Get(sessionID(t, conn))
	f.recorded(t)
	// A server that stops reading must fail the test, not hang it.
	if err := conn.SetWriteDeadline(time.Now().Add(famWait)); err != nil {
		t.Fatal(err)
	}
	// Far more than a terminal buffers: its write does not return.
	before := sess.LastUsed()
	if err := conn.WriteMessage(websocket.BinaryMessage, make([]byte, 1<<20)); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the input was not written", func() bool { return sess.LastUsed().After(before) })
	_ = conn.Close()
	eventually(t, "the session outlived its socket", func() bool { return f.server.terminals.Count() == 0 })
}

// The session starts the tool that the dashboard names as active.
func TestAgentTerminalT1StartsTheActiveTool(t *testing.T) {
	tests := []struct {
		name       string
		configured agentcli.CLI
		missing    []string
		want       agentcli.CLI
	}{
		{"Copilot is set, both are there", agentcli.Copilot, nil, agentcli.Copilot},
		{"Claude is set, only Copilot is there", agentcli.Claude, []string{".claude"}, agentcli.Copilot},
		{"Copilot is set, only Claude is there", agentcli.Copilot, []string{".copilot"}, agentcli.Claude},
		{"neither is there", agentcli.Copilot, []string{".claude", ".copilot"}, agentcli.Copilot},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newAgentFixture(t, tt.configured)
			for _, dir := range tt.missing {
				if err := os.RemoveAll(filepath.Join(f.home, dir)); err != nil {
					t.Fatal(err)
				}
			}
			report, err := f.server.currentInstructions(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			f.open(t, f.query("work"))
			got := f.recorded(t).program
			if got != string(tt.want) || got != string(report.ActiveTool) {
				t.Errorf("started %s, want %s, the report has %s", got, tt.want, report.ActiveTool)
			}
		})
	}
}

func TestAgentTerminalNoOptions(t *testing.T) {
	f := newAgentFixture(t, agentcli.Claude)
	f.server.instructions.options = func() (instructions.Options, error) {
		return instructions.Options{}, errors.New("no home directory")
	}
	if _, err := f.server.agentCommand("work"); err == nil {
		t.Error("agentCommand() gave no error")
	}
}

func TestAgentTerminalT4ReadsAgainWhenALingeringAgentEnds(t *testing.T) {
	f := newAgentFixture(t, agentcli.Claude)
	ended := make(chan struct{})
	f.server.readInstructionsAfter(ended, time.Millisecond)
	// The read made after the grace is over before the agent changes anything.
	<-f.server.requestInstructions(f.server.RepoPaths()).done
	if f.listsClaudeFile(t) {
		t.Fatal("the repository has a CLAUDE.md before the agent wrote one")
	}
	writeInstruction(t, filepath.Join(f.repo, "CLAUDE.md"), "Late.\n")
	close(ended)
	eventually(t, "the report was not built again after the agent ended", func() bool {
		return f.listsClaudeFile(t)
	})
}

func TestAgentTerminalSaysWhenTheAgentEnds(t *testing.T) {
	f := newAgentFixture(t, agentcli.Claude)
	writeExecutable(t, filepath.Join(f.home, ".local", "bin"), "claude", "#!/bin/sh\nexit 0\n")
	conn := f.open(t, f.query("work"))
	if msg := readMessage(t, conn); msg.Type != "session" {
		t.Fatalf("first message = %+v", msg)
	}
	if msg := readMessage(t, conn); msg.Type != "exit" {
		t.Errorf("last message = %+v", msg)
	}
}

func TestAgentTerminalFailsToStart(t *testing.T) {
	f := newAgentFixture(t, agentcli.Claude)
	if err := os.RemoveAll(f.repo); err != nil {
		t.Fatal(err)
	}
	if msg := readMessage(t, f.open(t, f.query("draft"))); msg.Type != "error" {
		t.Errorf("message = %+v", msg)
	}
	if f.server.terminals.Count() != 0 {
		t.Error("a session is left")
	}
}

func TestAgentTerminalNeedsTheTokenAndTerminals(t *testing.T) {
	const path = "/ws/terminal/agent?kind=draft"
	locked := newInstructionsFixture(t, WithTestAuthToken("secret"))
	requireStatus(t, serveRecorder(locked.server, http.MethodGet, path, ""), http.StatusUnauthorized)
	without := newInstructionsFixture(t)
	requireStatus(t, serveRecorder(without.server, http.MethodGet, path, ""), http.StatusServiceUnavailable)
}

func TestAgentTerminalRefusesAnotherOrigin(t *testing.T) {
	f := newAgentFixture(t, agentcli.Claude)
	target := "ws" + strings.TrimPrefix(f.ts.URL, "http") + "/ws/terminal/agent?" + f.query("draft").Encode()
	conn, resp, err := websocket.DefaultDialer.Dial(target, http.Header{"Origin": {"https://evil.example"}})
	if err == nil {
		_ = conn.Close()
		t.Fatal("a page of another origin was let in")
	}
	if resp == nil || resp.StatusCode != http.StatusForbidden || f.server.terminals.Count() != 0 {
		t.Errorf("response = %+v", resp)
	}
}
