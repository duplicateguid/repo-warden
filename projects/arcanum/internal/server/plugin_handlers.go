package server

import (
	"encoding/json"
	"net/http"

	"udit.ca/arcanum/internal/plugin"
)

// This file holds the response/parse helpers shared by the aspect and rune HTTP
// handlers, whose enable/disable/install/remove/update flows are structurally
// identical apart from the concrete manager (aspectManager vs runeManager) and a
// few labels. The managers expose parallel method signatures, so the handlers
// pass their bound methods (or values) into these helpers.

// decodeInstallRequest decodes the shared install request body, writing the
// appropriate 400 response and returning ok=false on malformed or blank input.
func decodeInstallRequest(w http.ResponseWriter, r *http.Request) (string, plugin.InstallOpts, bool) {
	var req installRequest
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		writeJSON(w, http.StatusBadRequest, errorBody(errInvalidJSON))
		return "", plugin.InstallOpts{}, false
	}

	if req.Source == "" {
		writeJSON(w, http.StatusBadRequest, errorBody("source is required"))
		return "", plugin.InstallOpts{}, false
	}

	return req.Source, plugin.InstallOpts{
		Force:      req.Force,
		FromSource: req.FromSource,
		Branch:     req.Branch,
	}, true
}

// writeInstallResult writes the 201 response shared by aspect/rune install.
func writeInstallResult(w http.ResponseWriter, name, version string) {
	writeJSON(w, http.StatusCreated, map[string]string{
		jsonKeyStatus: "installed",
		"name":        name,
		"version":     version,
	})
}

// writeUpdateResult writes the update response shared by aspect/rune update.
func writeUpdateResult(w http.ResponseWriter, result *plugin.UpdateResult) {
	writeJSON(w, http.StatusOK, map[string]any{
		"name":       result.Name,
		"oldVersion": result.OldVersion,
		"newVersion": result.NewVersion,
		"upToDate":   result.UpToDate,
		"skipped":    result.Skipped,
	})
}

// setPluginEnabled applies a manager's SetEnabled and writes the standard
// success (`{"status": statusLabel}`) or 500 error response.
func setPluginEnabled(
	w http.ResponseWriter, setEnabled func(string, bool) error, name string, enabled bool, statusLabel string,
) {
	if err := setEnabled(name, enabled); err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{jsonKeyStatus: statusLabel})
}

// removePlugin applies a manager's Remove and writes the standard removed/500
// response.
func removePlugin(w http.ResponseWriter, remove func(string) error, name string) {
	if err := remove(name); err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{jsonKeyStatus: "removed"})
}
