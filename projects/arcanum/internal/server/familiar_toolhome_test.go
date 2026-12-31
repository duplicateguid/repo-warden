package server

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/instructions"
)

func TestHandleListFamiliarsToolFound(t *testing.T) {
	tests := []struct {
		name string
		// dir is made under the home directory, unless empty.
		dir  string
		err  error
		want bool
	}{
		{name: "neither tool"},
		{name: "claude", dir: ".claude", want: true},
		{name: "copilot", dir: ".copilot", want: true},
		{name: "unknown home", dir: ".claude", err: errors.New("no home")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			if tt.dir != "" {
				if err := os.Mkdir(filepath.Join(home, tt.dir), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			s := newFamServer(t, newFamGit(), &fakeSource{missing: true})
			s.instructions.options = func() (instructions.Options, error) {
				return instructions.Options{Home: home}, tt.err
			}

			var resp familiar.ListResponse
			if status := serve(t, s, http.MethodGet, "/api/familiars", "", &resp); status != http.StatusOK {
				t.Fatalf("status %d", status)
			}
			if resp.ToolFound != tt.want || resp.Available {
				t.Errorf("toolFound = %v, available = %v, want %v and false", resp.ToolFound, resp.Available, tt.want)
			}
		})
	}
}
