package server

import (
	"net/http"

	"udit.ca/arcanum/internal/codex"
)

func (s *Server) handleCodexList(w http.ResponseWriter, _ *http.Request) {
	idx, err := codex.LoadIndex()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	writeJSON(w, http.StatusOK, idx)
}

func (s *Server) handleCodexSearch(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query().Get("q")

	idx, err := codex.LoadIndex()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	results := codex.Search(idx, query)

	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

func (s *Server) handleCodexRefresh(w http.ResponseWriter, _ *http.Request) {
	idx, err := codex.LoadIndex()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		jsonKeyStatus: "refreshed",
		"runes":       len(idx.Runes),
		"aspects":     len(idx.Aspects),
		"cantrips":    len(idx.Cantrips),
	})
}
