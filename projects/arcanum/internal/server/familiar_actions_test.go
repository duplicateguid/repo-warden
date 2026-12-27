package server

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/git"
)

const (
	resumeID     = "0f9d3c1e-58a2-4c7b-9e11-6a2b7c3d4e5f"
	resumeClaude = "/opt/demo/bin/claude"
	recordedArgs = "args"
)

// testStartGrace is long enough that a loaded machine does not decide whether a
// terminal stand-in started.
const testStartGrace = 10 * time.Second

// useStartGrace sets terminalStartGrace for one test.
func useStartGrace(t *testing.T, grace time.Duration) {
	t.Helper()
	saved := terminalStartGrace
	terminalStartGrace = grace
	t.Cleanup(func() { terminalStartGrace = saved })
}

// useCommands makes lookPathFn find only the given executables, outside any
// systemd service.
func useCommands(t *testing.T, paths map[string]string) {
	t.Helper()
	useStartGrace(t, testStartGrace)
	t.Setenv(envInvocationID, "")
	saved := lookPathFn
	lookPathFn = func(name, _ string) (string, error) {
		if path, ok := paths[name]; ok {
			return path, nil
		}
		return "", errors.New(name + " not found")
	}
	t.Cleanup(func() { lookPathFn = saved })
}

// recorded returns the lines a stand-in wrote to its file, or nil when it was
// not started.
func recorded(t *testing.T, argsFile string) []string {
	t.Helper()
	data, err := os.ReadFile(argsFile)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

func resumePath(id string) string {
	return "/api/familiars/" + url.PathEscape(id) + "/resume"
}

// endedServer serves a session that a poll saw live and later polls did not.
func endedServer(t *testing.T, session familiar.Session) (*Server, *fakeSource) {
	t.Helper()
	source := &fakeSource{}
	s := newFamServer(t, newFamGit(), source)
	source.set(session)
	s.familiars.watcher.Load().Poll()
	source.set()
	// One poll that misses a session does not end it.
	s.familiars.watcher.Load().Poll()
	s.familiars.watcher.Load().Poll()
	return s, source
}

func TestHandleResumeFamiliar_Window(t *testing.T) {
	dir := resolvedTempDir(t)
	terminal, record := fakeTerminal(t, "exit 0")
	useCommands(t, map[string]string{defaultTerminalEmulator: terminal, cmdClaude: resumeClaude})
	s, _ := endedServer(t, famSession(resumeID, dir, familiar.StatusIdle))

	var got familiar.ResumeResponse
	if status := serve(t, s, http.MethodPost, resumePath(resumeID), "", &got); status != http.StatusOK {
		t.Fatalf("status %d", status)
	}
	if want := (familiar.ResumeResponse{Method: familiar.MethodTerminal, Terminal: defaultTerminalEmulator}); got != want {
		t.Errorf("response = %+v, want %+v", got, want)
	}
	want := []string{dir, "--working-directory=" + dir, "-e", resumeClaude, flagResume, resumeID}
	if args := recorded(t, record); !slices.Equal(args, want) {
		t.Errorf("terminal started with %q, want %q", args, want)
	}

	// A second click comes before the new process has registered.
	if err := os.Remove(record); err != nil {
		t.Fatal(err)
	}
	var body map[string]string
	if status := serve(t, s, http.MethodPost, resumePath(resumeID), "", &body); status != http.StatusConflict {
		t.Errorf("second request: status %d, want 409", status)
	}
	// A refused request does not release the first one's hold.
	if status := serve(t, s, http.MethodPost, resumePath(resumeID), "", &body); status != http.StatusConflict ||
		body[jsonKeyError] != errSessionStarting || body[jsonKeyCode] != "" {
		t.Errorf("third request: status %d, body %v", status, body)
	}
	if args := recorded(t, record); args != nil {
		t.Errorf("a second window was opened: %q", args)
	}
}

func TestHandleResumeFamiliar_Clipboard(t *testing.T) {
	dir := t.TempDir()
	terminal, record := fakeTerminal(t, "exit 0")
	failing, _ := fakeTerminal(t, "exit 1")
	tests := []struct {
		name     string
		commands map[string]string
	}{
		{"no terminal emulator", map[string]string{cmdClaude: resumeClaude}},
		{"the terminal emulator fails", map[string]string{cmdClaude: resumeClaude, defaultTerminalEmulator: failing}},
		{"claude is not found", map[string]string{defaultTerminalEmulator: terminal}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useCommands(t, tt.commands)
			s, _ := endedServer(t, famSession(resumeID, dir+"/", familiar.StatusWaiting))
			want := familiar.ResumeResponse{
				Method:  familiar.MethodClipboard,
				Command: "cd -- '" + dir + "' && claude --resume " + resumeID,
			}
			// Nothing was started, so asking again gives the same answer.
			for range 2 {
				var got familiar.ResumeResponse
				if status := serve(t, s, http.MethodPost, resumePath(resumeID), "", &got); status != http.StatusOK {
					t.Fatalf("status %d", status)
				}
				if got != want {
					t.Errorf("response = %+v, want %+v", got, want)
				}
			}
			if args := recorded(t, record); args != nil {
				t.Errorf("a window was opened: %q", args)
			}
		})
	}
}

func TestHandleResumeFamiliar_Concurrent(t *testing.T) {
	const posts = 8
	dir := t.TempDir()
	windows := filepath.Join(dir, "windows")
	terminal := writeScript(t, filepath.Join(dir, defaultTerminalEmulator), "echo window >> "+windows)
	useCommands(t, map[string]string{defaultTerminalEmulator: terminal, cmdClaude: resumeClaude})
	s, _ := endedServer(t, famSession(resumeID, dir, familiar.StatusIdle))
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)

	statuses := make(chan int, posts)
	start := make(chan struct{})
	for range posts {
		go func() {
			<-start
			resp, err := http.Post(ts.URL+resumePath(resumeID), mimeApplicationJSON, nil)
			if err != nil {
				statuses <- 0
				return
			}
			_ = resp.Body.Close()
			statuses <- resp.StatusCode
		}()
	}
	close(start)
	got := map[int]int{}
	for range posts {
		got[<-statuses]++
	}

	if got[http.StatusOK] != 1 || got[http.StatusConflict] != posts-1 {
		t.Errorf("statuses = %v, want one 200 and the rest 409", got)
	}
	if lines := recorded(t, windows); len(lines) != 1 {
		t.Errorf("%d windows were opened, want 1", len(lines))
	}
}

// A live session is refused whatever else is known of it, and the refusal says
// where it runs.
func TestHandleResumeFamiliar_Live(t *testing.T) {
	const pid = 4242
	live := famSession(resumeID, famTree, familiar.StatusBusy)
	live.PID = pid
	lost := live
	lost.Cwd = ""

	tests := []struct {
		name  string
		live  familiar.Session
		where string
	}{
		{"in a known directory", live, famTree},
		{"in an unknown directory", lost, unknownDirectory},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			terminal, record := fakeTerminal(t, "exit 0")
			useCommands(t, map[string]string{defaultTerminalEmulator: terminal, cmdClaude: resumeClaude})
			// It ended once and was started again since the last poll.
			s, source := endedServer(t, famSession(resumeID, t.TempDir(), familiar.StatusIdle))
			source.set(tt.live)

			var body map[string]string
			if status := serve(t, s, http.MethodPost, resumePath(resumeID), "", &body); status != http.StatusConflict {
				t.Fatalf("status %d, want 409", status)
			}
			if body[jsonKeyCode] != codeSessionLive {
				t.Errorf("code = %q, want %q", body[jsonKeyCode], codeSessionLive)
			}
			if want := "process " + strconv.Itoa(pid) + " in " + tt.where; !strings.Contains(body[jsonKeyError], want) {
				t.Errorf("error = %q, want it to say %q", body[jsonKeyError], want)
			}
			if args := recorded(t, record); args != nil {
				t.Errorf("a window was opened: %q", args)
			}
		})
	}
}

func TestHandleResumeFamiliar_Rejected(t *testing.T) {
	parent := t.TempDir()
	quoted := filepath.Join(parent, "it's")
	if err := os.Mkdir(quoted, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(parent, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	const other = "11111111-2222-4333-8444-555555555555"
	in := func(id, cwd string) familiar.Session { return famSession(id, cwd, familiar.StatusIdle) }
	inApp := in(resumeID, parent)
	inApp.HostSessionID = "local_1"
	fromApp := in(resumeID, parent)
	fromApp.Origin = familiar.OriginClaudeDesktop

	tests := []struct {
		name string
		id   string
		// ended is the session that has ended, by default one with this id.
		ended familiar.Session
		after func(*fakeSource)
		want  int
	}{
		{name: "option-like id", id: "-p", want: http.StatusBadRequest},
		{name: "long option id", id: "--dangerously-skip-permissions", want: http.StatusBadRequest},
		{name: "id with a space", id: "a b", want: http.StatusBadRequest},
		{name: "id with a command separator", id: "a;touch pwned", want: http.StatusBadRequest},
		{name: "id with a substitution", id: "$(touch pwned)", want: http.StatusBadRequest},
		{name: "id with a quote", id: "a'b", want: http.StatusBadRequest},
		{name: "id with a newline", id: "a\nb", want: http.StatusBadRequest},
		{name: "id with a path", id: "../x", want: http.StatusBadRequest},
		{name: "percent-encoded id", id: "a%62", want: http.StatusBadRequest},
		{name: "id too long", id: strings.Repeat("a", 129), want: http.StatusBadRequest},
		{name: "unknown id", id: other, ended: in(resumeID, parent), want: http.StatusNotFound},
		{name: "sessions unreadable", id: resumeID, after: (*fakeSource).fail, want: http.StatusServiceUnavailable},
		{name: "no session registry", id: resumeID, after: func(f *fakeSource) { f.missing = true }, want: http.StatusServiceUnavailable},
		{name: "a registry file unreadable", id: resumeID, after: func(f *fakeSource) { f.skipped = 1 }, want: http.StatusServiceUnavailable},
		{name: "desktop app session", id: resumeID, ended: inApp, want: http.StatusConflict},
		{name: "desktop app session without its id", id: resumeID, ended: fromApp, want: http.StatusConflict},
		{name: "session without a directory", id: resumeID, ended: in(resumeID, ""), want: http.StatusConflict},
		{name: "session in a relative directory", id: resumeID, ended: in(resumeID, "."), want: http.StatusConflict},
		{name: "session directory gone", id: resumeID, ended: in(resumeID, filepath.Join(parent, "gone")), want: http.StatusConflict},
		{name: "session directory is a file", id: resumeID, ended: in(resumeID, file), want: http.StatusConflict},
		{name: "no window and a directory unsafe to paste", id: resumeID, ended: in(resumeID, quoted), want: http.StatusConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			commands := map[string]string{cmdClaude: resumeClaude}
			terminal, record := fakeTerminal(t, "exit 0")
			if tt.ended.Cwd != quoted {
				commands[defaultTerminalEmulator] = terminal
			}
			useCommands(t, commands)
			ended := tt.ended
			if ended.ID == "" {
				ended = in(tt.id, parent)
			}
			s, source := endedServer(t, ended)
			if tt.after != nil {
				tt.after(source)
			}

			var body map[string]string
			if status := serve(t, s, http.MethodPost, resumePath(tt.id), "", &body); status != tt.want {
				t.Fatalf("status %d, want %d (%v)", status, tt.want, body)
			}
			if body[jsonKeyError] == "" || body["command"] != "" || body[jsonKeyCode] != "" {
				t.Errorf("body = %v, want an error, no command and no code", body)
			}
			if args := recorded(t, record); args != nil {
				t.Errorf("a window was opened: %q", args)
			}
		})
	}
}

// The stand-in terminal runs its command by argv, so a directory that is
// expanded anywhere shows up as a wrong directory or a stray file.
func TestHandleResumeFamiliar_HostileDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("these names are not valid on Windows")
	}
	for i, name := range []string{"$(touch pwned)", "`touch pwned`", "it's", `say "hi"`, "a;touch pwned", "-L", `back\slash\`} {
		t.Run("name-"+strconv.Itoa(i), func(t *testing.T) {
			parent := resolvedTempDir(t)
			cwd := filepath.Join(parent, name)
			bin := filepath.Join(parent, "bin")
			for _, dir := range []string{cwd, bin} {
				if err := os.Mkdir(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			ranFile := filepath.Join(bin, "ran")
			claude := writeScript(t, filepath.Join(bin, cmdClaude), "{ pwd -P; printf '%s\\n' \"$@\"; } > "+ranFile)
			terminal := writeScript(t, filepath.Join(bin, defaultTerminalEmulator),
				"while [ \"$1\" != -e ]; do shift; done\nshift\nexec \"$@\"")
			useCommands(t, map[string]string{defaultTerminalEmulator: terminal, cmdClaude: claude})

			s, _ := endedServer(t, famSession(resumeID, cwd, familiar.StatusIdle))
			var got familiar.ResumeResponse
			if status := serve(t, s, http.MethodPost, resumePath(resumeID), "", &got); status != http.StatusOK || got.Method != familiar.MethodTerminal {
				t.Fatalf("status %d, response %+v", status, got)
			}
			if ran, want := recorded(t, ranFile), []string{cwd, flagResume, resumeID}; !slices.Equal(ran, want) {
				t.Errorf("claude ran as %q, want %q", ran, want)
			}
			if stray, _ := os.ReadDir(cwd); len(stray) != 0 {
				t.Errorf("the directory name was executed: %v", stray)
			}
		})
	}
}

func TestResumeCommand(t *testing.T) {
	tests := []struct {
		name string
		dir  string
		id   string
		want string
	}{
		{"plain", "/srv/demo/app", resumeID, "cd -- '/srv/demo/app' && claude --resume " + resumeID},
		{"spaces and punctuation", "/srv/My Demo/app_1.2-x+y=z:a,b@c%d", "abc_DEF-1", "cd -- '/srv/My Demo/app_1.2-x+y=z:a,b@c%d' && claude --resume abc_DEF-1"},
		{"letters outside ASCII", "/srv/démo/проект", resumeID, "cd -- '/srv/démo/проект' && claude --resume " + resumeID},
		{"single quote", "/srv/it's", resumeID, ""},
		{"double quote", `/srv/a"b`, resumeID, ""},
		{"backslash", `/srv/a\`, resumeID, ""},
		{"substitution", "/srv/$(id)", resumeID, ""},
		{"backtick", "/srv/`id`", resumeID, ""},
		{"separator", "/srv/a;b", resumeID, ""},
		{"ampersand", "/srv/a&b", resumeID, ""},
		{"pipe", "/srv/a|b", resumeID, ""},
		{"newline", "/srv/a\nb", resumeID, ""},
		{"tab", "/srv/a\tb", resumeID, ""},
		{"escape character", "/srv/a\x1bb", resumeID, ""},
		{"line separator", "/srv/a\u2028b", resumeID, ""},
		{"tilde", "/srv/~x", resumeID, ""},
		{"relative", "srv/demo", resumeID, ""},
		{"empty", "", resumeID, ""},
		{"bad id", "/srv/demo", "a b", ""},
		{"option id", "/srv/demo", "-r", ""},
		{"empty id", "/srv/demo", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := resumeCommand(tt.dir, tt.id)
			if got != tt.want || ok != (tt.want != "") {
				t.Errorf("resumeCommand(%q, %q) = %q, %v, want %q", tt.dir, tt.id, got, ok, tt.want)
			}
		})
	}
}

// terminalServer serves one repository whose worktrees are those given, with a
// terminal stand-in that records how it was started.
func terminalServer(t *testing.T, repoPath string, worktrees []git.WorktreeInfo, listErr error) (base, argsFile string) {
	t.Helper()
	terminal, argsFile := fakeTerminal(t, "exit 0")
	useCommands(t, map[string]string{defaultTerminalEmulator: terminal})
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
	ts := newTestServer(cfg, &mockGit{
		listWorktrees: func(string) ([]git.WorktreeInfo, error) { return worktrees, listErr },
	}, &mockScanner{}, nil)
	t.Cleanup(ts.Close)
	return ts.URL + "/api/repos/" + git.PathToID(repoPath) + "/terminal", argsFile
}

func TestHandleRepoTerminal_WorktreePath(t *testing.T) {
	parent := resolvedTempDir(t)
	repo := filepath.Join(parent, "app")
	tree := filepath.Join(parent, "app-feature")
	outside := filepath.Join(parent, "notes")
	link := filepath.Join(parent, "link")
	for _, dir := range []string{repo, tree, outside} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(tree, link); err != nil {
		t.Skipf("symlinks are not available: %v", err)
	}
	gone := filepath.Join(parent, "app-gone")
	worktrees := []git.WorktreeInfo{
		{Path: repo, IsMain: true},
		{Path: tree},
		{Path: gone, Prunable: true},
	}
	field := func(path string) string { return `{"path":` + strconv.Quote(path) + `}` }

	tests := []struct {
		name    string
		body    string
		listErr error
		want    int
		// wantDir is the directory of the window, "" when none may open.
		wantDir string
	}{
		{name: "no body opens the repository", want: http.StatusOK, wantDir: repo},
		{name: "empty object opens the repository", body: "{}", want: http.StatusOK, wantDir: repo},
		{name: "linked worktree", body: field(tree), want: http.StatusOK, wantDir: tree},
		{name: "linked worktree spelled loosely", body: field(tree + "/./"), want: http.StatusOK, wantDir: tree},
		{name: "main worktree", body: field(repo), want: http.StatusOK, wantDir: repo},
		{name: "directory outside the repository", body: field(outside), want: http.StatusNotFound},
		{name: "dot dot out of a worktree", body: field(tree + "/../notes"), want: http.StatusNotFound},
		{name: "subdirectory of a worktree", body: field(tree + "/pkg"), want: http.StatusNotFound},
		{name: "symlink to a worktree", body: field(link), want: http.StatusNotFound},
		{name: "relative path", body: field("app-feature"), want: http.StatusNotFound},
		{name: "option-like path", body: field("--working-directory=/"), want: http.StatusNotFound},
		{name: "root", body: field("/"), want: http.StatusNotFound},
		{name: "worktree whose directory is gone", body: field(gone), want: http.StatusConflict},
		{name: "malformed body", body: "{", want: http.StatusBadRequest},
		{name: "path of the wrong type", body: `{"path":["` + tree + `"]}`, want: http.StatusBadRequest},
		{name: "worktrees cannot be listed", body: field(tree), listErr: errors.New("boom"), want: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			endpoint, argsFile := terminalServer(t, repo, worktrees, tt.listErr)
			resp, err := http.Post(endpoint, mimeApplicationJSON, strings.NewReader(tt.body))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = resp.Body.Close() }()
			if resp.StatusCode != tt.want {
				t.Fatalf("status %d, want %d", resp.StatusCode, tt.want)
			}
			args := recorded(t, argsFile)
			if tt.wantDir == "" {
				if args != nil {
					t.Errorf("a window was opened: %q", args)
				}
				return
			}
			if want := []string{tt.wantDir, "--working-directory=" + tt.wantDir}; !slices.Equal(args, want) {
				t.Errorf("terminal started with %q, want %q", args, want)
			}
		})
	}
}
