package server

import (
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/git"
)

const (
	resumeID     = "0f9d3c1e-58a2-4c7b-9e11-6a2b7c3d4e5f"
	zellijLive   = "live"
	recordedArgs = "args"
)

// useCommands makes lookPathFn find only the given executables.
func useCommands(t *testing.T, paths map[string]string) {
	t.Helper()
	saved := lookPathFn
	lookPathFn = func(name, _ string) (string, error) {
		if path, ok := paths[name]; ok {
			return path, nil
		}
		return "", errors.New(name + " not found")
	}
	t.Cleanup(func() { lookPathFn = saved })
}

// recordingZellij writes a zellij stand-in that lists the given sessions and
// writes the arguments of any other call, one per line, to the returned file.
func recordingZellij(t *testing.T, sessions string) (zellij, argsFile string) {
	t.Helper()
	dir := t.TempDir()
	argsFile = filepath.Join(dir, recordedArgs)
	zellij = writeScript(t, filepath.Join(dir, cmdZellij),
		"if [ \"$1\" = list-sessions ]; then printf '%s' '"+sessions+"'; exit 0; fi\n"+
			"printf '%s\\n' \"$@\" > "+argsFile)
	return zellij, argsFile
}

// recorded returns the arguments a recordingZellij was called with, or nil
// when it opened no pane.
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

func TestHandleResumeFamiliar_ZellijPane(t *testing.T) {
	dir := t.TempDir()
	zellij, argsFile := recordingZellij(t, zellijLive+"\n")
	const claude = "/opt/demo/bin/claude"

	tests := []struct {
		name       string
		commands   map[string]string
		wantClaude string
	}{
		{"claude found", map[string]string{cmdZellij: zellij, cmdClaude: claude}, claude},
		{"claude left to the pane's PATH", map[string]string{cmdZellij: zellij}, cmdClaude},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useCommands(t, tt.commands)
			source := &fakeSource{}
			s := newFamServer(t, newFamGit(), source)
			source.set(famSession(resumeID, dir, familiar.StatusIdle))

			var got familiar.ResumeResponse
			if status := serve(t, s, http.MethodPost, resumePath(resumeID), "", &got); status != http.StatusOK {
				t.Fatalf("status %d", status)
			}
			if want := (familiar.ResumeResponse{Method: familiar.ResumeMethodZellij, Session: zellijLive}); got != want {
				t.Errorf("response = %+v, want %+v", got, want)
			}
			// Every value is an argument of its own, after the constant script.
			want := []string{"--session", zellijLive, "action", "new-pane", "--",
				"bash", "-c", zellijResumeScript, "bash", dir, tt.wantClaude, resumeID}
			if args := recorded(t, argsFile); !slices.Equal(args, want) {
				t.Errorf("zellij ran with %q, want %q", args, want)
			}
		})
	}
}

func TestHandleResumeFamiliar_Clipboard(t *testing.T) {
	dir := t.TempDir()
	exited, exitedArgs := recordingZellij(t, "old EXITED\n")
	refusing := fakeZellij(t, zellijLive+"\n", 1)

	tests := []struct {
		name     string
		commands map[string]string
	}{
		{"zellij is not installed", nil},
		{"no running zellij session", map[string]string{cmdZellij: exited}},
		{"zellij refuses the pane", map[string]string{cmdZellij: refusing}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useCommands(t, tt.commands)
			source := &fakeSource{}
			s := newFamServer(t, newFamGit(), source)
			source.set(famSession(resumeID, dir+"/", familiar.StatusWaiting))

			var got familiar.ResumeResponse
			if status := serve(t, s, http.MethodPost, resumePath(resumeID), "", &got); status != http.StatusOK {
				t.Fatalf("status %d", status)
			}
			want := familiar.ResumeResponse{
				Method:  familiar.ResumeMethodClipboard,
				Command: "cd -- '" + dir + "' && claude --resume " + resumeID,
			}
			if got != want {
				t.Errorf("response = %+v, want %+v", got, want)
			}
			if args := recorded(t, exitedArgs); args != nil {
				t.Errorf("a pane was opened: %q", args)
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

	tests := []struct {
		name string
		id   string
		// cwd is the directory of the live session with the requested id;
		// none is registered when it is "-".
		cwd  string
		fail bool
		want int
	}{
		{name: "option-like id", id: "-p", cwd: parent, want: http.StatusBadRequest},
		{name: "long option id", id: "--dangerously-skip-permissions", cwd: parent, want: http.StatusBadRequest},
		{name: "id with a space", id: "a b", cwd: parent, want: http.StatusBadRequest},
		{name: "id with a command separator", id: "a;touch pwned", cwd: parent, want: http.StatusBadRequest},
		{name: "id with a substitution", id: "$(touch pwned)", cwd: parent, want: http.StatusBadRequest},
		{name: "id with a quote", id: "a'b", cwd: parent, want: http.StatusBadRequest},
		{name: "id with a newline", id: "a\nb", cwd: parent, want: http.StatusBadRequest},
		{name: "id with a path", id: "../x", cwd: parent, want: http.StatusBadRequest},
		{name: "percent-encoded id", id: "a%62", cwd: parent, want: http.StatusBadRequest},
		{name: "id too long", id: strings.Repeat("a", 129), cwd: parent, want: http.StatusBadRequest},
		{name: "no live session with the id", id: other, cwd: "-", want: http.StatusNotFound},
		{name: "sessions unreadable", id: resumeID, cwd: parent, fail: true, want: http.StatusServiceUnavailable},
		{name: "session without a directory", id: resumeID, cwd: "", want: http.StatusConflict},
		{name: "session in a relative directory", id: resumeID, cwd: ".", want: http.StatusConflict},
		{name: "session directory gone", id: resumeID, cwd: filepath.Join(parent, "gone"), want: http.StatusConflict},
		{name: "session directory is a file", id: resumeID, cwd: file, want: http.StatusConflict},
		{name: "directory unsafe to paste", id: resumeID, cwd: quoted, want: http.StatusConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			zellij, argsFile := recordingZellij(t, "old EXITED\n")
			useCommands(t, map[string]string{cmdZellij: zellij})
			source := &fakeSource{}
			s := newFamServer(t, newFamGit(), source)
			if tt.cwd != "-" {
				source.set(famSession(tt.id, tt.cwd, familiar.StatusIdle))
			}
			if tt.fail {
				source.fail()
			}

			var body map[string]string
			if status := serve(t, s, http.MethodPost, resumePath(tt.id), "", &body); status != tt.want {
				t.Fatalf("status %d, want %d (%v)", status, tt.want, body)
			}
			if body[jsonKeyError] == "" || body["command"] != "" {
				t.Errorf("body = %v, want an error and no command", body)
			}
			if args := recorded(t, argsFile); args != nil {
				t.Errorf("a pane was opened: %q", args)
			}
		})
	}
}

// The stand-in runs the pane command as Zellij does, by argv, so a directory
// that is expanded anywhere shows up as a wrong directory or a stray file. A
// directory that cannot be pasted safely is still resumed in a pane.
func TestHandleResumeFamiliar_HostileDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("these names are not valid on Windows")
	}
	for i, name := range []string{"$(touch pwned)", "`touch pwned`", "it's", `say "hi"`, "a;touch pwned", "-L", `back\slash\`} {
		t.Run("name-"+string(rune('0'+i)), func(t *testing.T) {
			parent := t.TempDir()
			cwd := filepath.Join(parent, name)
			work := filepath.Join(parent, "work")
			bin := filepath.Join(parent, "bin")
			for _, dir := range []string{cwd, work, bin} {
				if err := os.Mkdir(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			ranFile := filepath.Join(bin, "ran")
			claude := writeScript(t, filepath.Join(bin, cmdClaude), "{ pwd -P; printf '%s\\n' \"$@\"; } > "+ranFile)
			zellij := writeScript(t, filepath.Join(bin, cmdZellij),
				"if [ \"$1\" = list-sessions ]; then echo "+zellijLive+"; exit 0; fi\n"+
					"while [ \"$1\" != -- ]; do shift; done\nshift\ncd "+work+"\nexec \"$@\"")
			useCommands(t, map[string]string{cmdZellij: zellij, cmdClaude: claude})

			source := &fakeSource{}
			s := newFamServer(t, newFamGit(), source)
			source.set(famSession(resumeID, cwd, familiar.StatusIdle))
			var got familiar.ResumeResponse
			if status := serve(t, s, http.MethodPost, resumePath(resumeID), "", &got); status != http.StatusOK {
				t.Fatalf("status %d", status)
			}
			if got.Method != familiar.ResumeMethodZellij || got.Command != "" {
				t.Fatalf("response = %+v", got)
			}

			resolved, err := filepath.EvalSymlinks(cwd)
			if err != nil {
				t.Fatal(err)
			}
			ran, err := os.ReadFile(ranFile)
			if err != nil {
				t.Fatal(err)
			}
			if want := resolved + "\n--resume\n" + resumeID + "\n"; string(ran) != want {
				t.Errorf("claude ran as %q, want %q", ran, want)
			}
			if stray, _ := os.ReadDir(work); len(stray) != 0 {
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
// Zellij stand-in that records the pane it is asked for.
func terminalServer(t *testing.T, repoPath string, worktrees []git.WorktreeInfo, listErr error) (base, argsFile string) {
	t.Helper()
	zellij, argsFile := recordingZellij(t, zellijLive+"\n")
	useCommands(t, map[string]string{cmdZellij: zellij})
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
	ts := newTestServer(cfg, &mockGit{
		listWorktrees: func(string) ([]git.WorktreeInfo, error) { return worktrees, listErr },
	}, &mockScanner{}, nil)
	t.Cleanup(ts.Close)
	return ts.URL + "/api/repos/" + git.PathToID(repoPath) + "/terminal", argsFile
}

func TestHandleRepoTerminal_WorktreePath(t *testing.T) {
	parent := t.TempDir()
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
		// wantDir is the directory of the pane, "" when none may open.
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
					t.Errorf("a pane was opened: %q", args)
				}
				return
			}
			if len(args) == 0 || args[len(args)-1] != tt.wantDir {
				t.Errorf("pane opened with %q, want it in %q", args, tt.wantDir)
			}
		})
	}
}
