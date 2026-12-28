package server

import (
	"encoding/json"
	"net/http"
)

const (
	errRepoNotFound   = "repository not found"
	errSaveFailed     = "failed to save config"
	errNoScanRoots    = "no scan roots configured — add one in Settings or run 'arc scan <path>'"
	errScanPathPrefix = "scan path does not exist or is not a directory: "
	errInvalidJSON    = "invalid JSON"
	errGHNotFound     = "gh CLI not found"
	errReadRepoState  = "reading the repository state failed: "
)

func errorBody(msg string) map[string]string {
	return map[string]string{"error": msg}
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set(headerContentType, mimeApplicationJSON)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
