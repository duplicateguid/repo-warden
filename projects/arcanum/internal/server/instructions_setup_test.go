package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"udit.ca/arcanum/internal/instructions"
)

const setupPath = instructionsPath + "/setup"

func TestGetInstructionsSetup(t *testing.T) {
	f := newInstructionsFixture(t)
	// An empty PATH: no tool of this machine is run.
	f.server.instructions.setupOptions = func() (instructions.SetupOptions, error) {
		return instructions.SetupOptions{Options: instructions.Options{Home: f.home}}, nil
	}
	w := serveRecorder(f.server, http.MethodGet, setupPath, "")
	requireStatus(t, w, http.StatusOK)
	var rows []instructions.SetupRow
	if err := json.Unmarshal(w.Body.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 7 || rows[0].State != instructions.SetupMissing || rows[0].Command == "" {
		t.Errorf("rows = %+v", rows)
	}
}

func TestGetInstructionsSetupFails(t *testing.T) {
	f := newInstructionsFixture(t)
	f.server.instructions.setupOptions = func() (instructions.SetupOptions, error) {
		return instructions.SetupOptions{}, errors.New("no home")
	}
	w := serveRecorder(f.server, http.MethodGet, setupPath, "")
	requireStatus(t, w, http.StatusInternalServerError)
}
