package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/instructions"
)

const (
	instructionsPath = "/api/instructions"
	agentsText       = "Use tabs.\n"
	secretText       = "top secret"
)

// instructionsFixture is a server with one repository and a home directory of
// its own.
type instructionsFixture struct {
	server     *Server
	home, repo string
}

func newInstructionsFixture(t *testing.T, opts ...TestOption) instructionsFixture {
	t.Helper()
	f := instructionsFixture{home: resolvedTempDir(t), repo: resolvedTempDir(t)}
	writeInstruction(t, filepath.Join(f.home, ".claude", "CLAUDE.md"), "Be brief.\n")
	writeInstruction(t, filepath.Join(f.repo, "AGENTS.md"), agentsText)
	opts = append([]TestOption{WithSessionDir(t.TempDir()), WithSecurityDir(t.TempDir()),
		WithPluginDirs(t.TempDir(), t.TempDir())}, opts...)
	f.server = NewWithDeps(&config.Config{Repos: []config.RepoEntry{{Path: f.repo}}}, &mockGit{}, &mockScanner{},
		func(*config.Config) error { return nil }, opts...)
	f.server.logWriter = io.Discard
	f.server.instructions.options = func() (instructions.Options, error) {
		return instructions.Options{Home: f.home}, nil
	}
	t.Cleanup(f.server.Close)
	return f
}

func writeInstruction(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func linkInstruction(t *testing.T, target, path string) {
	t.Helper()
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
}

// file returns the repository's file with the name, from the current report.
func (f instructionsFixture) file(t *testing.T, name string) instructions.File {
	t.Helper()
	report, err := f.server.currentInstructions(t.Context())
	if err != nil {
		t.Error(err)
		return instructions.File{}
	}
	i := slices.IndexFunc(report.Files, func(file instructions.File) bool {
		return file.Path() == filepath.Join(f.repo, name)
	})
	if i < 0 {
		t.Errorf("%s is not listed", name)
		return instructions.File{}
	}
	return report.Files[i]
}

func instructionFilePath(id string) string { return instructionsPath + "/files/" + id }

func TestHandleGetInstructions(t *testing.T) {
	f := newInstructionsFixture(t)
	rr := serveRecorder(f.server, http.MethodGet, instructionsPath, "")
	requireStatus(t, rr, http.StatusOK)
	var report instructions.Report
	if err := json.Unmarshal(rr.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if want := []string{git.PathToID(f.repo)}; !slices.Equal(repoIDs(report), want) {
		t.Errorf("repositories = %q, want %q", repoIDs(report), want)
	}
	if len(report.Files) != 2 || !report.Homes[instructions.ToolClaude].Found {
		t.Errorf("files = %+v, homes = %+v", report.Files, report.Homes)
	}
}

func TestInstructionsHaveNoNullLists(t *testing.T) {
	tests := []struct {
		name  string
		setUp func(t *testing.T, f instructionsFixture)
	}{
		{"files", func(*testing.T, instructionsFixture) {}},
		{"a dangling link", func(t *testing.T, f instructionsFixture) {
			linkInstruction(t, "gone.md", filepath.Join(f.repo, "CLAUDE.md"))
		}},
		{"a repository without files", func(t *testing.T, f instructionsFixture) {
			if err := os.Remove(filepath.Join(f.repo, "AGENTS.md")); err != nil {
				t.Fatal(err)
			}
		}},
		{"nothing at all", func(t *testing.T, f instructionsFixture) {
			f.server.cfg.Repos = nil
			if err := os.RemoveAll(filepath.Join(f.home, ".claude")); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newInstructionsFixture(t)
			tt.setUp(t, f)
			rr := serveRecorder(f.server, http.MethodGet, instructionsPath, "")
			requireStatus(t, rr, http.StatusOK)
			if body := rr.Body.String(); strings.Contains(body, "null") {
				t.Errorf("the report has a null: %s", body)
			}
		})
	}
}

func TestHandleRefreshInstructions(t *testing.T) {
	f := newInstructionsFixture(t)
	f.file(t, "AGENTS.md")
	writeInstruction(t, filepath.Join(f.repo, "CLAUDE.md"), "New.\n")
	rr := serveRecorder(f.server, http.MethodPost, instructionsPath+"/refresh", "")
	requireStatus(t, rr, http.StatusOK)
	var refreshed instructions.Report
	if err := json.Unmarshal(rr.Body.Bytes(), &refreshed); err != nil {
		t.Fatal(err)
	}
	if len(refreshed.Files) != 3 {
		t.Errorf("files = %+v, want the new one too", refreshed.Files)
	}
	f.file(t, "CLAUDE.md")
}

func TestInstructionsListingFails(t *testing.T) {
	for _, request := range []struct{ method, path string }{
		{http.MethodGet, instructionsPath},
		{http.MethodPost, instructionsPath + "/refresh"},
		{http.MethodGet, instructionFilePath("0")},
		{http.MethodPost, instructionFilePath("0") + "/open"},
	} {
		t.Run(request.method+" "+request.path, func(t *testing.T) {
			f := newInstructionsFixture(t)
			f.server.instructions.options = func() (instructions.Options, error) {
				return instructions.Options{}, errors.New("no home")
			}
			rr := serveRecorder(f.server, request.method, request.path, "")
			requireStatus(t, rr, http.StatusInternalServerError)
			if !strings.Contains(rr.Body.String(), errListInstructions+"no home") {
				t.Errorf("body = %s", rr.Body)
			}
		})
	}
}

func TestHandleGetInstructionFile(t *testing.T) {
	const maxBytes = instructions.MaxReadBytes
	tests := []struct {
		name, content string
		want          instructionFileResponse
	}{
		{"short", agentsText, instructionFileResponse{Content: agentsText}},
		{"empty", "", instructionFileResponse{}},
		{"at the limit", strings.Repeat("a", maxBytes), instructionFileResponse{Content: strings.Repeat("a", maxBytes)}},
		{"over it", strings.Repeat("a", maxBytes+1),
			instructionFileResponse{Content: strings.Repeat("a", maxBytes), Truncated: true}},
		{"cut inside a character", strings.Repeat("a", maxBytes-1) + "é",
			instructionFileResponse{Content: strings.Repeat("a", maxBytes-1), Truncated: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newInstructionsFixture(t)
			writeInstruction(t, filepath.Join(f.repo, "AGENTS.md"), tt.content)
			rr := serveRecorder(f.server, http.MethodGet, instructionFilePath(f.file(t, "AGENTS.md").ID), "")
			requireStatus(t, rr, http.StatusOK)
			var got instructionFileResponse
			if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got %d bytes, truncated %v, want %d, %v",
					len(got.Content), got.Truncated, len(tt.want.Content), tt.want.Truncated)
			}
		})
	}
}

// TestInstructionFileRefused covers what neither file route may show or open.
func TestInstructionFileRefused(t *testing.T) {
	outside := resolvedTempDir(t)
	secret := filepath.Join(outside, "secret.md")
	writeInstruction(t, secret, secretText)
	listedThen := func(change func(t *testing.T, path string)) func(*testing.T, instructionsFixture) string {
		return func(t *testing.T, f instructionsFixture) string {
			id := f.file(t, "AGENTS.md").ID
			path := filepath.Join(f.repo, "AGENTS.md")
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			change(t, path)
			return id
		}
	}
	linked := func(target string) func(*testing.T, instructionsFixture) string {
		return func(t *testing.T, f instructionsFixture) string {
			linkInstruction(t, target, filepath.Join(f.repo, "CLAUDE.md"))
			return f.file(t, "CLAUDE.md").ID
		}
	}
	tests := []struct {
		name  string
		setUp func(t *testing.T, f instructionsFixture) (id string)
		want  int
	}{
		{"unknown id", func(*testing.T, instructionsFixture) string { return "0123" }, http.StatusNotFound},
		{"a path for an id", func(*testing.T, instructionsFixture) string {
			return strings.ReplaceAll(secret, "/", "%2F")
		}, http.StatusNotFound},
		{"a repository no longer tracked", func(t *testing.T, f instructionsFixture) string {
			id := f.file(t, "AGENTS.md").ID
			f.server.cfg.Repos = nil
			return id
		}, http.StatusNotFound},
		{"a link out of the repository and the home", linked(secret), http.StatusForbidden},
		{"a dangling link", linked("gone.md"), http.StatusForbidden},
		{"replaced by a link since", listedThen(func(t *testing.T, path string) {
			linkInstruction(t, secret, path)
		}), http.StatusConflict},
		{"removed since", listedThen(func(*testing.T, string) {}), http.StatusConflict},
		{"unreadable since", listedThen(func(t *testing.T, path string) {
			if os.Geteuid() == 0 {
				t.Skip("root reads every file")
			}
			writeInstruction(t, path, secretText)
			if err := os.Chmod(path, 0); err != nil {
				t.Fatal(err)
			}
		}), http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newInstructionsFixture(t)
			editor, record := fakeEditor(t, testEditor, "exit 0")
			useCommands(t, map[string]string{testEditor: editor})
			f.server.cfg.Editor = testEditor
			target := instructionFilePath(tt.setUp(t, f))

			rr := serveRecorder(f.server, http.MethodGet, target, "")
			requireStatus(t, rr, tt.want)
			if strings.Contains(rr.Body.String(), secretText) {
				t.Error("the content was sent")
			}
			requireStatus(t, serveRecorder(f.server, http.MethodPost, target+"/open", ""), tt.want)
			if args := recorded(t, record); args != nil {
				t.Errorf("the editor was started with %q", args)
			}
		})
	}
}

func TestHandleOpenInstructionFile(t *testing.T) {
	f := newInstructionsFixture(t)
	real := filepath.Join(f.home, "dotfiles", "shared.md")
	writeInstruction(t, real, "Shared.\n")
	linkInstruction(t, real, filepath.Join(f.repo, "CLAUDE.md"))
	editor, record := fakeEditor(t, testEditor, "exit 0")
	useCommands(t, map[string]string{testEditor: editor})
	f.server.cfg.Editor = testEditor
	for name, want := range map[string]string{
		"AGENTS.md": filepath.Join(f.repo, "AGENTS.md"),
		"CLAUDE.md": real,
	} {
		t.Run(name, func(t *testing.T) {
			rr := serveRecorder(f.server, http.MethodPost, instructionFilePath(f.file(t, name).ID)+"/open", "")
			requireStatus(t, rr, http.StatusOK)
			var opened EditorResponse
			if err := json.Unmarshal(rr.Body.Bytes(), &opened); err != nil {
				t.Fatal(err)
			}
			if opened.Editor != testEditor {
				t.Errorf("opened %+v", opened)
			}
			if args := recorded(t, record); !slices.Equal(args, []string{filepath.Dir(want), want}) {
				t.Errorf("started with %q, want %q", args, want)
			}
		})
	}
}

func TestInstructionRoutesNeedTheToken(t *testing.T) {
	f := newInstructionsFixture(t, WithTestAuthToken("token"))
	file := instructionFilePath(f.file(t, "AGENTS.md").ID)
	setup := instructionsPath + "/setup/playbook"
	for _, request := range []struct{ method, path string }{
		{http.MethodGet, instructionsPath},
		{http.MethodPost, instructionsPath + "/refresh"},
		{http.MethodGet, file},
		{http.MethodPost, file + "/open"},
		{http.MethodPost, setup + "/preview"},
		{http.MethodPost, setup + "/install"},
		{http.MethodDelete, setup + "/install"},
		{http.MethodGet, setup + "/status"},
	} {
		if rr := serveRecorder(f.server, request.method, request.path, ""); rr.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: status %d, want %d", request.method, request.path, rr.Code, http.StatusUnauthorized)
		}
	}
}

func TestTrimCutRune(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"empty", "", ""},
		{"ascii", "ab", "ab"},
		{"whole character", "aé", "aé"},
		{"cut after one byte", "a\xf0", "a"},
		{"cut after three bytes", "a\xf0\x9f\x98", "a"},
		{"only a part", "\xc3", ""},
		{"not UTF-8", "a\x80\x80\x80\x80\x80", "a\x80\x80\x80\x80\x80"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(trimCutRune([]byte(tt.in))); got != tt.want {
				t.Errorf("trimCutRune(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
