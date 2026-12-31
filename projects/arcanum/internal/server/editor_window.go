package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/safepath"
	"udit.ca/arcanum/internal/shellenv"
)

const (
	envVisual = "VISUAL"
	envEditor = "EDITOR"

	flagNoWindow = "-nw"

	errEditorNotFoundFmt = "editor %q not found in PATH"
	errEditorFailedFmt   = "failed to open editor: %w"
	errEditorPathFmt     = "cannot open %q: the path is not absolute"
	errPathOutsideRepo   = "path is outside the repository"
	errPathNotInRepo     = "path not found in the repository"

	// loginVarsTimeout bounds the login shell that is asked for the editor.
	loginVarsTimeout = 5 * time.Second
)

// ErrEditorSetting reports that the configuration and the environment name no
// editor that can be started.
var ErrEditorSetting = errors.New("no usable editor: set one in Settings, or as editor in config.yaml")

// loginVarsFn reads variables from the login shell. Tests swap it, since the
// profiles of the machine decide what it returns.
var loginVarsFn = shellenv.LoginVars

// terminalEditors are the editors that need a terminal, each with the arguments
// of which one is what makes it do so. Without any, it always does.
var terminalEditors = map[string][]string{
	"vi":          nil,
	"vim":         nil,
	"nvim":        nil,
	"nano":        nil,
	"hx":          nil,
	"helix":       nil,
	"micro":       nil,
	"kak":         nil,
	"emacs":       {flagNoWindow, "--no-window-system"},
	"emacsclient": {flagNoWindow, "-t", "--tty"},
}

// openInEditorRequest is the optional body of POST /api/repos/{id}/open-in-editor
// and of POST /api/repos/{id}/worktrees/open-in-editor.
type openInEditorRequest struct {
	// Path is, for the repository route, a file or directory in the repository,
	// relative to it or absolute. For the worktree route it is the path of a
	// worktree of the repository, wherever that is, as the worktree list gives
	// it. Without one the repository itself opens.
	Path string `json:"path,omitempty"`
}

// EditorResponse says what a request to open the editor started.
type EditorResponse struct {
	// Editor is the name of the editor's program.
	Editor string `json:"editor"`
	// Terminal is the terminal emulator whose window the editor runs in. It is
	// left out for an editor with a window of its own.
	Terminal string `json:"terminal,omitempty"`
}

// OpenInEditor opens path, a file or directory, in the user's editor. The caller
// has already decided that path may be opened; it must be absolute, which also
// keeps an editor from taking it for an option. Arcanum passes it as one
// argument, through no shell; for an editor in a terminal, see
// openTerminalWindow for what the emulator does with it. The error is
// ErrEditorSetting when there is no editor to start.
func (s *Server) OpenInEditor(ctx context.Context, path string) (EditorResponse, error) {
	if !filepath.IsAbs(path) {
		return EditorResponse{}, fmt.Errorf(errEditorPathFmt, path)
	}
	info, err := os.Stat(path)
	if err != nil {
		return EditorResponse{}, fmt.Errorf(errEditorFailedFmt, err)
	}
	dir := path
	if !info.IsDir() {
		dir = filepath.Dir(path)
	}
	argv, err := s.editorArgv(ctx)
	if err != nil {
		return EditorResponse{}, err
	}
	expandedPath := shellenv.ExpandedPath()
	program, err := findEditor(argv[0], expandedPath)
	if err != nil {
		return EditorResponse{}, err
	}
	opened := EditorResponse{Editor: filepath.Base(argv[0])}
	args := append(slices.Clone(argv[1:]), path)
	if needsTerminal(argv) {
		opened.Terminal, err = s.openTerminalWindow(dir, append([]string{program}, args...)...)
	} else if err = startDetached(dir, program, args, expandedPath); err != nil {
		err = fmt.Errorf(errEditorFailedFmt, err)
	}
	if err != nil {
		return EditorResponse{}, err
	}
	return opened, nil
}

// editorArgv is the editor's program and arguments: the setting, or else
// $VISUAL or $EDITOR of the daemon, or else of the user's login shell, which
// knows them when the service does not.
func (s *Server) editorArgv(ctx context.Context) (argv []string, err error) {
	s.readConfig(func() { argv, err = s.cfg.EditorArgv() })
	if err == nil && len(argv) == 0 {
		argv, err = config.SplitCommand(s.environmentEditor(ctx))
	}
	if err != nil {
		return nil, fmt.Errorf("%w (%w)", ErrEditorSetting, err)
	}
	if len(argv) == 0 || argv[0] == "" {
		return nil, ErrEditorSetting
	}
	return argv, nil
}

// environmentEditor is the command $VISUAL or $EDITOR holds, or "".
func (s *Server) environmentEditor(ctx context.Context) string {
	if command := firstCommand(os.Getenv(envVisual), os.Getenv(envEditor)); command != "" {
		return command
	}
	ctx, cancel := context.WithTimeout(ctx, loginVarsTimeout)
	defer cancel()
	values, err := loginVarsFn(ctx, envVisual, envEditor)
	if err != nil {
		s.logf("editor: %v\n", err)
		return ""
	}
	return firstCommand(values...)
}

// firstCommand is the first of commands that is not blank, or "".
func firstCommand(commands ...string) string {
	for _, command := range commands {
		if argv, err := config.SplitCommand(command); err != nil || len(argv) > 0 {
			return command
		}
	}
	return ""
}

// findEditor is the path of the program: itself when absolute, otherwise where
// it is found in expandedPath.
func findEditor(program, expandedPath string) (string, error) {
	if filepath.IsAbs(program) {
		return program, nil
	}
	path, err := lookPathFn(program, expandedPath)
	if err != nil {
		return "", fmt.Errorf(errEditorNotFoundFmt, program)
	}
	return path, nil
}

// needsTerminal reports whether the editor that argv starts runs in a terminal.
func needsTerminal(argv []string) bool {
	flags, known := terminalEditors[filepath.Base(argv[0])]
	if !known || len(flags) == 0 {
		return known
	}
	return slices.ContainsFunc(argv[1:], func(arg string) bool { return slices.Contains(flags, arg) })
}

// handleRepoOpenInEditor opens a repository, or a file or directory in it that
// the request names, in the user's editor.
func (s *Server) handleRepoOpenInEditor(w http.ResponseWriter, r *http.Request) {
	repoPath := s.findRepoByID(chi.URLParam(r, "id"))
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}
	var body openInEditorRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, errorBody(errInvalidJSON))
		return
	}
	path, err := safepath.Within(repoPath, body.Path)
	if errors.Is(err, safepath.ErrOutside) {
		writeJSON(w, http.StatusBadRequest, errorBody(errPathOutsideRepo))
		return
	}
	if err != nil {
		writeJSON(w, http.StatusNotFound, errorBody(errPathNotInRepo))
		return
	}
	s.respondOpenInEditor(w, r, path)
}

// handleWorktreeOpenInEditor opens a worktree of a repository in the user's
// editor. A worktree may lie outside the repository's directory, so the path is
// not confined to that: it must be one of the repository's own worktrees, as
// for a terminal (see worktreeDir).
func (s *Server) handleWorktreeOpenInEditor(w http.ResponseWriter, r *http.Request) {
	repoPath := s.findRepoByID(chi.URLParam(r, "id"))
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}
	dir, status, msg := s.worktreeDir(repoPath, r)
	if msg != "" {
		writeJSON(w, status, errorBody(msg))
		return
	}
	s.respondOpenInEditor(w, r, dir)
}

// respondOpenInEditor opens path, which has been vetted, and writes the outcome.
func (s *Server) respondOpenInEditor(w http.ResponseWriter, r *http.Request, path string) {
	opened, err := s.OpenInEditor(r.Context(), path)
	switch {
	case errors.Is(err, ErrEditorSetting):
		writeJSON(w, http.StatusConflict, errorBody(err.Error()))
	case err != nil:
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
	default:
		writeJSON(w, http.StatusOK, opened)
	}
}
