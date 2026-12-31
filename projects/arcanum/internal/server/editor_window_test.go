package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
)

const (
	testEditor = "myeditor"
	// awkwardName would be several words, or a command, to a shell.
	awkwardName = "a b;$(touch pwned) 'c\".md"
)

// useEditorEnv sets what the daemon's environment and the login shell hold.
func useEditorEnv(t *testing.T, visual, editor string, login []string, loginErr error) {
	t.Helper()
	t.Setenv(envVisual, visual)
	t.Setenv(envEditor, editor)
	saved := loginVarsFn
	loginVarsFn = func(ctx context.Context, _ ...string) ([]string, error) {
		if _, bounded := ctx.Deadline(); !bounded {
			t.Error("the login shell has no deadline")
		}
		return login, loginErr
	}
	t.Cleanup(func() { loginVarsFn = saved })
}

// fakeEditor is a stand-in that records its directory and arguments.
func fakeEditor(t *testing.T, name, after string) (editor, record string) {
	t.Helper()
	dir := t.TempDir()
	record = filepath.Join(dir, recordedArgs)
	editor = writeScript(t, filepath.Join(dir, name), "{ pwd -P; printf '%s\\n' \"$@\"; } > "+record+"\n"+after)
	return editor, record
}

func editorServer(t *testing.T, setting string, repos ...string) *Server {
	t.Helper()
	s := terminalOnlyServer(t, "")
	s.cfg.Editor = setting
	for _, repo := range repos {
		s.cfg.Repos = append(s.cfg.Repos, config.RepoEntry{Path: repo})
	}
	return s
}

func awkwardFile(t *testing.T, dir string) string {
	t.Helper()
	file := filepath.Join(dir, awkwardName)
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestEditorArgv(t *testing.T) {
	loginErr := errors.New("profile failed")
	tests := []struct {
		name, setting, visual, editor string
		login                         []string
		loginErr                      error
		want                          []string
		wantErr                       string
	}{
		{name: "the setting comes first", setting: "code -n", visual: "v", editor: "e", want: []string{"code", "-n"}},
		{name: "then VISUAL", visual: "kate -b", editor: "e", want: []string{"kate", "-b"}},
		{name: "then EDITOR", visual: " ", editor: "e", want: []string{"e"}},
		{name: "then VISUAL of the login shell", login: []string{"lv", "le"}, want: []string{"lv"}},
		{name: "then EDITOR of the login shell", login: []string{"", "le"}, want: []string{"le"}},
		{name: "nothing is set", login: []string{"", ""}, wantErr: "set one in Settings"},
		{name: "the login shell fails", loginErr: loginErr, wantErr: "set one in Settings"},
		{name: "an open quote in the setting", setting: `"code`, visual: "v", wantErr: "not closed"},
		{name: "an open quote in the environment", visual: `"code`, editor: "e", wantErr: "not closed"},
		{name: "an empty program", setting: `"" -n`, wantErr: "no usable editor"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useEditorEnv(t, tt.visual, tt.editor, tt.login, tt.loginErr)
			got, err := editorServer(t, tt.setting).editorArgv(t.Context())
			if tt.wantErr != "" {
				if !errors.Is(err, ErrEditorSetting) || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want ErrEditorSetting with %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || !slices.Equal(got, tt.want) {
				t.Errorf("editorArgv() = %q, %v, want %q", got, err, tt.want)
			}
		})
	}
}

func TestNeedsTerminal(t *testing.T) {
	tests := []struct {
		command string
		want    bool
	}{
		{"vi", true}, {"vim", true}, {"/usr/bin/nvim -R", true}, {"nano", true}, {"hx", true},
		{"helix", true}, {"micro", true}, {"kak", true},
		{"emacs", false}, {"emacs -nw", true}, {"emacs -q --no-window-system", true},
		{"emacsclient", false}, {"emacsclient -t", true}, {"emacsclient -c", false},
		{"code", false}, {"gvim", false}, {"kate -b", false},
	}
	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			if got := needsTerminal(strings.Fields(tt.command)); got != tt.want {
				t.Errorf("needsTerminal = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestOpenInEditor(t *testing.T) {
	dir := resolvedTempDir(t)
	file := awkwardFile(t, dir)
	editor, record := fakeEditor(t, testEditor, "exit 0")
	failing, _ := fakeEditor(t, testEditor, "exit 1")
	terminal, terminalRecord := fakeTerminal(t, "exit 0")
	inTerminal := []string{dir, "--working-directory=" + dir, "-e", "/bin/nvim", "-c", "set nu"}
	commands := map[string]string{testEditor: editor, defaultTerminalEmulator: terminal, "nvim": "/bin/nvim"}
	tests := []struct {
		name, setting, path string
		commands            map[string]string // commands, unless set
		record              string
		want                EditorResponse
		wantArgs            []string
		wantErr             string
	}{
		{name: "a file", setting: testEditor + ` --wait "x y"`, path: file, record: record,
			want: EditorResponse{Editor: testEditor}, wantArgs: []string{dir, "--wait", "x y", file}},
		{name: "a directory", setting: testEditor, path: dir, record: record,
			want: EditorResponse{Editor: testEditor}, wantArgs: []string{dir, dir}},
		{name: "a program by its path", setting: editor, path: file, record: record,
			want: EditorResponse{Editor: testEditor}, wantArgs: []string{dir, file}},
		{name: "in a terminal", setting: `nvim -c "set nu"`, path: file, record: terminalRecord,
			want: EditorResponse{Editor: "nvim", Terminal: defaultTerminalEmulator}, wantArgs: append(inTerminal, file)},
		{name: "a relative path", setting: testEditor, path: "-x", wantErr: "not absolute"},
		{name: "a missing path", setting: testEditor, path: filepath.Join(dir, "gone"), wantErr: "no such file"},
		{name: "no editor", path: file, wantErr: ErrEditorSetting.Error()},
		{name: "an editor that is not installed", setting: "nope", path: file, wantErr: `"nope" not found in PATH`},
		{name: "an editor that fails at once", setting: testEditor, path: file,
			commands: map[string]string{testEditor: failing}, wantErr: "failed to open editor: exit status 1"},
		{name: "no terminal", setting: "nvim", path: file,
			commands: map[string]string{"nvim": "/bin/nvim"}, wantErr: "terminal emulator"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useEditorEnv(t, "", "", nil, nil)
			if tt.commands == nil {
				tt.commands = commands
			}
			useCommands(t, tt.commands)
			got, err := editorServer(t, tt.setting).OpenInEditor(t.Context(), tt.path)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("OpenInEditor() = %+v, %v, want %+v", got, err, tt.want)
			}
			if args := recorded(t, tt.record); !slices.Equal(args, tt.wantArgs) {
				t.Errorf("started with %q, want %q", args, tt.wantArgs)
			}
		})
	}
}

func TestHandleRepoOpenInEditor(t *testing.T) {
	base := resolvedTempDir(t)
	repo := filepath.Join(base, "repo")
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	file := awkwardFile(t, repo)
	if err := os.Symlink(awkwardFile(t, base), filepath.Join(repo, "leak")); err != nil {
		t.Fatal(err)
	}
	editor, record := fakeEditor(t, testEditor, "exit 0")
	quoted, err := json.Marshal(openInEditorRequest{Path: awkwardName})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, id, setting, body string
		wantStatus              int
		wantPath, wantErr       string
	}{
		{name: "the repository", setting: testEditor, wantStatus: http.StatusOK, wantPath: repo},
		{name: "a file", setting: testEditor, body: string(quoted), wantStatus: http.StatusOK, wantPath: file},
		{name: "an unknown repository", id: "nope", setting: testEditor, wantStatus: http.StatusNotFound, wantErr: errRepoNotFound},
		{name: "invalid JSON", setting: testEditor, body: "{", wantStatus: http.StatusBadRequest, wantErr: errInvalidJSON},
		{name: "a parent", setting: testEditor, body: `{"path":"../x"}`, wantStatus: http.StatusBadRequest, wantErr: errPathOutsideRepo},
		{name: "a link out", setting: testEditor, body: `{"path":"leak"}`, wantStatus: http.StatusBadRequest, wantErr: errPathOutsideRepo},
		{name: "a missing file", setting: testEditor, body: `{"path":"x"}`, wantStatus: http.StatusNotFound, wantErr: errPathNotInRepo},
		{name: "no editor", wantStatus: http.StatusConflict, wantErr: ErrEditorSetting.Error()},
		{name: "an editor that is not installed", setting: "nope", wantStatus: http.StatusInternalServerError, wantErr: "not found in PATH"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_ = os.Remove(record)
			useEditorEnv(t, "", "", nil, nil)
			useCommands(t, map[string]string{testEditor: editor})
			id := tt.id
			if id == "" {
				id = git.PathToID(repo)
			}
			req := httptest.NewRequest(http.MethodPost, "http://localhost/api/repos/"+id+"/open-in-editor", strings.NewReader(tt.body))
			w := httptest.NewRecorder()
			editorServer(t, tt.setting, repo).Handler().ServeHTTP(w, req)

			if w.Code != tt.wantStatus || !strings.Contains(w.Body.String(), tt.wantErr) {
				t.Fatalf("got %d %s, want %d with %q", w.Code, w.Body, tt.wantStatus, tt.wantErr)
			}
			args := recorded(t, record)
			if tt.wantPath == "" {
				if args != nil {
					t.Errorf("the editor was started with %q", args)
				}
				return
			}
			if want := []string{repo, tt.wantPath}; !slices.Equal(args, want) {
				t.Errorf("started with %q, want %q", args, want)
			}
		})
	}
}

func TestHandleRepoOpenInEditor_NeedsToken(t *testing.T) {
	repo := resolvedTempDir(t)
	s := editorServer(t, testEditor, repo)
	s.authToken = "secret"
	s.setupRoutes()
	req := httptest.NewRequest(http.MethodPost, "http://localhost/api/repos/"+git.PathToID(repo)+"/open-in-editor", nil)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("got %d, want 401", w.Code)
	}
}

func TestApplyPresentConfigFields_Editor(t *testing.T) {
	tests := []struct{ name, body, want string }{
		{"set", `{"editor":" code -n "}`, "code -n"},
		{"cleared", `{"editor":""}`, ""},
		{"left out", `{}`, "old"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var raw map[string]json.RawMessage
			var next config.Config
			if err := errors.Join(json.Unmarshal([]byte(tt.body), &raw), json.Unmarshal([]byte(tt.body), &next)); err != nil {
				t.Fatal(err)
			}
			s := &Server{cfg: &config.Config{Editor: "old"}}
			s.applyPresentConfigFields(raw, &next)
			if s.cfg.Editor != tt.want {
				t.Errorf("editor = %q, want %q", s.cfg.Editor, tt.want)
			}
		})
	}
}
