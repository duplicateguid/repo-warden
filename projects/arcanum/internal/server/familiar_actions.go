package server

import (
	"fmt"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/familiar"
)

const (
	// cmdClaude is the name of the Claude Code executable.
	cmdClaude = "claude"

	// zellijResumeScript resumes the session given as $3 with the executable
	// given as $2, in the directory given as $1.
	zellijResumeScript = `cd -- "$1" && exec "$2" --resume "$3"`

	// resumeCommandFmt is the command to copy. It takes a directory that
	// copyablePath accepts and a session id that sessionIDPattern accepts, and
	// nothing else may be put into it.
	resumeCommandFmt = "cd -- '%s' && " + cmdClaude + " --resume %s"

	// copyablePunctuation are the characters, besides letters and digits, that
	// mean nothing to a shell inside single quotes: no quote, no backslash
	// (fish reads one inside single quotes) and no control character.
	copyablePunctuation = "/._-+=:,@% "

	errSessionIDForm    = "the session id is not in a form that can be resumed"
	errSessionNotLive   = "no live agent session has this id"
	errSessionDirGone   = "the session's directory is unknown or no longer exists"
	errResumeNotCopyFmt = "there is no Zellij session to resume in, and the session's directory has characters that are not safe to paste into a shell; open a terminal in that directory and run: " + cmdClaude + " --resume %s"
)

// sessionIDPattern is the shape of a session id that may be put on a command
// line or in a command to copy. Claude's ids are UUIDs. The first character
// keeps an id from being read as an option, and the others mean nothing to any
// shell.
var sessionIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`)

// handleResumeFamiliar resumes a live session in a new Zellij pane, in the
// session's directory. Without a running Zellij session it returns the command
// to copy instead.
//
// The id is checked for its shape and must be that of a live session, whose
// directory is the one used: the request names no path. The pane's command is
// built as arguments, never as a shell string.
func (s *Server) handleResumeFamiliar(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "sessionId")
	if !sessionIDPattern.MatchString(id) {
		writeJSON(w, http.StatusBadRequest, errorBody(errSessionIDForm))
		return
	}
	session, found, err := s.liveSession(id)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, errorBody(errReadSessions+err.Error()))
		return
	}
	if !found {
		writeJSON(w, http.StatusNotFound, errorBody(errSessionNotLive))
		return
	}
	if !filepath.IsAbs(session.Cwd) || !isExistingDir(session.Cwd) {
		writeJSON(w, http.StatusConflict, errorBody(errSessionDirGone))
		return
	}
	dir := filepath.Clean(session.Cwd)

	if zellijSession := resumeInZellij(dir, id); zellijSession != "" {
		writeJSON(w, http.StatusOK, familiar.ResumeResponse{Method: familiar.ResumeMethodZellij, Session: zellijSession})
		return
	}
	command, ok := resumeCommand(dir, id)
	if !ok {
		writeJSON(w, http.StatusConflict, errorBody(fmt.Sprintf(errResumeNotCopyFmt, id)))
		return
	}
	writeJSON(w, http.StatusOK, familiar.ResumeResponse{Method: familiar.ResumeMethodClipboard, Command: command})
}

// resumeInZellij resumes the session in a new pane of the first running Zellij
// session and returns that session's name, or "" when there is none or Zellij
// refused the pane. id must match sessionIDPattern.
func resumeInZellij(dir, id string) string {
	expandedPath := buildExpandedPath()
	zellijPath, err := lookPathFn(cmdZellij, expandedPath)
	if err != nil {
		return ""
	}
	// The pane has Zellij's PATH, not this server's, so claude is named in
	// full when it can be found.
	claude, err := lookPathFn(cmdClaude, expandedPath)
	if err != nil {
		claude = cmdClaude
	}
	return runInZellijPane(zellijPath, buildCmdEnv(expandedPath), zellijResumeScript, dir, claude, id)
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
