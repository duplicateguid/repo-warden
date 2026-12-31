package server

import (
	"context"
	"errors"
	"net/http"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/instructions"
)

const (
	routeInstructions    = "/instructions"
	routeInstructionFile = routeInstructions + "/files/{id}"

	errListInstructions        = "listing the instruction files failed: "
	errReadInstructionFile     = "reading the instruction file failed: "
	errInstructionFileNotFound = "instruction file not found"
)

// instructionFileResponse is the content of one instruction file.
type instructionFileResponse struct {
	Content string `json:"content"`
	// Truncated reports that the file is longer than the content, which ends at
	// 256 KB.
	Truncated bool `json:"truncated"`
}

// handleGetInstructions returns the last report of the instruction files.
func (s *Server) handleGetInstructions(w http.ResponseWriter, r *http.Request) {
	report, err := s.currentInstructions(r.Context())
	respondInstructions(w, report, err)
}

// handleRefreshInstructions looks at the files again and returns what it finds.
// The build goes on when the request ends.
func (s *Server) handleRefreshInstructions(w http.ResponseWriter, r *http.Request) {
	s.reloadConfigIfChanged()
	report, err := s.requestInstructions(s.RepoPaths()).wait(r.Context())
	respondInstructions(w, report, err)
}

func respondInstructions(w http.ResponseWriter, report instructions.Report, err error) {
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(errListInstructions+err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, report)
}

// handleGetInstructionFile returns the content of a listed file.
func (s *Server) handleGetInstructionFile(w http.ResponseWriter, r *http.Request) {
	_, content, rejection := s.readInstructionFile(r.Context(), chi.URLParam(r, "id"))
	if rejection != nil {
		writeJSON(w, rejection.status, errorBody(rejection.msg))
		return
	}
	writeJSON(w, http.StatusOK, content)
}

// handleOpenInstructionFile opens a listed file in the user's editor. A file
// whose content is not served is not opened either. For a link the editor gets
// the file it leads to: that one was checked, and an editor that saves by
// renaming would replace the link.
func (s *Server) handleOpenInstructionFile(w http.ResponseWriter, r *http.Request) {
	file, _, rejection := s.readInstructionFile(r.Context(), chi.URLParam(r, "id"))
	if rejection != nil {
		writeJSON(w, rejection.status, errorBody(rejection.msg))
		return
	}
	s.respondOpenInEditor(w, r, file.ResolvedPath())
}

// instructionFileRejection says why a file is neither shown nor opened.
type instructionFileRejection struct {
	status int
	msg    string
}

// readInstructionFile reads the file with the id. The id only has a meaning in
// the current report, so a request cannot name a path, and File.Read checks
// again that the file is the one that was listed.
func (s *Server) readInstructionFile(ctx context.Context, id string) (instructions.File, instructionFileResponse, *instructionFileRejection) {
	reject := func(status int, msg string) (instructions.File, instructionFileResponse, *instructionFileRejection) {
		return instructions.File{}, instructionFileResponse{}, &instructionFileRejection{status, msg}
	}
	report, err := s.currentInstructions(ctx)
	if err != nil {
		return reject(http.StatusInternalServerError, errListInstructions+err.Error())
	}
	file, ok := report.File(id)
	if !ok {
		return reject(http.StatusNotFound, errInstructionFileNotFound)
	}
	content, truncated, err := file.Read()
	switch {
	case errors.Is(err, instructions.ErrNotReadable):
		return reject(http.StatusForbidden, err.Error())
	case errors.Is(err, instructions.ErrChanged):
		return reject(http.StatusConflict, err.Error())
	case err != nil:
		return reject(http.StatusInternalServerError, errReadInstructionFile+err.Error())
	}
	if truncated {
		content = trimCutRune(content)
	}
	return file, instructionFileResponse{Content: string(content), Truncated: truncated}, nil
}

// trimCutRune drops a character that the end of content cuts through.
func trimCutRune(content []byte) []byte {
	for i := len(content) - 1; i >= 0 && i >= len(content)-utf8.UTFMax; i-- {
		if !utf8.RuneStart(content[i]) {
			continue
		}
		if !utf8.FullRune(content[i:]) {
			return content[:i]
		}
		break
	}
	return content
}
