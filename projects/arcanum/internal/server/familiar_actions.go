package server

import (
	"cmp"
	"fmt"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/shellenv"
)

const (
	// cmdClaude is the name of the Claude Code executable.
	cmdClaude = "claude"

	flagResume = "--resume"

	// resumeCommandFmt is the command to copy. It takes a directory that
	// copyablePath accepts and a session id that sessionIDPattern accepts, and
	// nothing else may be put into it.
	resumeCommandFmt = "cd -- '%s' && " + cmdClaude + " " + flagResume + " %s"

	// copyablePunctuation are the characters, besides letters and digits, that
	// mean nothing to a shell inside single quotes: no quote, no backslash
	// (fish reads one inside single quotes) and no control character.
	copyablePunctuation = "/._-+=:,@% "

	errFamiliarsOff     = "the Familiars aspect is disabled"
	errSessionIDForm    = "the session id is not in a form that can be resumed"
	errSessionUnknown   = "no agent session with this id has ended since Arcanum started; reload the page"
	errSessionStarting  = "this session was resumed a moment ago; if no window shows it, try again in half a minute"
	errSessionLiveFmt   = "This session is already running: process %d in %s"
	errSessionInApp     = "this session belongs to the Claude desktop app; open it there"
	errSessionsPartial  = "some agent sessions cannot be read, so this one may still be running"
	errSessionDirGone   = "the session's directory is unknown or no longer exists"
	errResumeNotCopyFmt = "no terminal window could be opened, and the session's directory has characters that are not safe to paste into a shell; open a terminal in that directory and run: " + cmdClaude + " " + flagResume + " %s"

	// codeSessionLive marks the refusal to resume a session that is running.
	codeSessionLive = "session_live"
	jsonKeyCode     = "code"

	unknownDirectory = "an unknown directory"
)

// sessionIDPattern is the shape of a session id that may be put on a command
// line or in a command to copy. Claude's ids are UUIDs. The first character
// keeps an id from being read as an option, and the others mean nothing to any
// shell.
var sessionIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`)

// handleResumeFamiliar resumes a session that has ended, in a new terminal
// window in the session's directory. When no window can be opened it returns the
// command to copy instead.
//
// A second process on a live session would write to the same transcript, so a
// live one is refused, with where it is running. One whose window was just
// opened is refused too, until it has had time to register. The id is checked for its
// shape and must be that of a session the watcher saw end, whose directory is
// the one used: the request names no path.
func (s *Server) handleResumeFamiliar(w http.ResponseWriter, r *http.Request) {
	if !s.familiarsEnabled() {
		writeJSON(w, http.StatusNotFound, errorBody(errFamiliarsOff))
		return
	}
	id := chi.URLParam(r, "sessionId")
	if !sessionIDPattern.MatchString(id) {
		writeJSON(w, http.StatusBadRequest, errorBody(errSessionIDForm))
		return
	}
	// Taken before the live sessions are read, so that a second request cannot
	// find it ended after the first one has started it.
	watcher := s.familiars.watcher.Load()
	ended, known, starting := watcher.TakeEnded(id)
	status, body := s.resumeRefusal(id, ended, known, starting)
	if body != nil {
		// Returning a session that another request holds would release it.
		if known && !starting {
			watcher.ReturnEnded(ended)
		}
		writeJSON(w, status, body)
		return
	}

	dir := filepath.Clean(ended.Cwd)
	terminal, err := s.resumeInWindow(dir, id)
	if err == nil {
		writeJSON(w, http.StatusOK, familiar.ResumeResponse{Method: familiar.MethodTerminal, Terminal: terminal})
		return
	}
	s.logf("familiars: resume: %v\n", err)
	watcher.ReturnEnded(ended)
	command, ok := resumeCommand(dir, id)
	if !ok {
		writeJSON(w, http.StatusConflict, errorBody(fmt.Sprintf(errResumeNotCopyFmt, id)))
		return
	}
	writeJSON(w, http.StatusOK, familiar.ResumeResponse{Method: familiar.MethodClipboard, Command: command})
}

// resumeRefusal is the response that refuses to resume the session, or a nil
// body when it may be resumed: it is known to have ended, no live session has
// its id, it is not already starting, and its directory exists.
func (s *Server) resumeRefusal(id string, ended familiar.Session, known, starting bool) (status int, body map[string]string) {
	snap, err := s.liveSessions()
	if err != nil {
		return http.StatusServiceUnavailable, errorBody(errReadSessions + err.Error())
	}
	live, found := latestSession(snap.Sessions, id)
	switch {
	case found:
		where := cmp.Or(live.Cwd, unknownDirectory)
		body = errorBody(fmt.Sprintf(errSessionLiveFmt, live.PID, where))
		body[jsonKeyCode] = codeSessionLive
		return http.StatusConflict, body
	case !known:
		return http.StatusNotFound, errorBody(errSessionUnknown)
	case starting:
		return http.StatusConflict, errorBody(errSessionStarting)
	case ended.HostSessionID != "" || ended.Origin == familiar.OriginClaudeDesktop:
		return http.StatusConflict, errorBody(errSessionInApp)
	case !snap.Available || snap.Skipped > 0:
		return http.StatusServiceUnavailable, errorBody(errSessionsPartial)
	case !filepath.IsAbs(ended.Cwd) || !isExistingDir(ended.Cwd):
		return http.StatusConflict, errorBody(errSessionDirGone)
	}
	return 0, nil
}

// resumeInWindow resumes the session in a new terminal window in dir and
// returns the terminal emulator's name. id must match sessionIDPattern.
func (s *Server) resumeInWindow(dir, id string) (terminal string, err error) {
	claude, err := lookPathFn(cmdClaude, shellenv.ExpandedPath())
	if err != nil {
		return "", err
	}
	return s.openTerminalWindow(dir, claude, flagResume, id)
}

// resumeCommand is the command that resumes a session when pasted into a
// shell. ok is false when the directory or the id has a character that some
// shell might act on: quoting rules differ between shells, so such a command
// is not offered at all.
func resumeCommand(dir, id string) (command string, ok bool) {
	if !sessionIDPattern.MatchString(id) || !copyablePath(dir) {
		return "", false
	}
	return fmt.Sprintf(resumeCommandFmt, dir, id), true
}

// copyablePath reports whether an absolute path is made only of letters,
// digits and copyablePunctuation.
func copyablePath(path string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	for _, r := range path {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(copyablePunctuation, r) {
			return false
		}
	}
	return true
}
