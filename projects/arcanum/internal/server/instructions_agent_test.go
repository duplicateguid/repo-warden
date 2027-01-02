package server

import (
	"net/http"
	"path/filepath"
	"testing"

	"udit.ca/arcanum/internal/instructions"
)

func TestUpdateConfigAgentRebuildsInstructions(t *testing.T) {
	for _, test := range []struct {
		name, body string
		want       instructions.Tool
		rebuilds   bool
	}{
		{name: "changed", body: `{"agent_cli":"copilot"}`, want: instructions.ToolCopilot, rebuilds: true},
		{name: "unchanged", body: `{"agent_cli":"claude"}`, want: instructions.ToolClaude},
		{name: "another setting", body: `{"editor":"vim"}`, want: instructions.ToolClaude},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newInstructionsFixture(t)
			writeInstruction(t, filepath.Join(f.home, ".copilot", "copilot-instructions.md"), "Be brief.\n")
			before, err := f.server.currentInstructions(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if before.ActiveTool != instructions.ToolClaude {
				t.Fatalf("first report activeTool = %q", before.ActiveTool)
			}
			built := f.server.instructions.covering(f.server.RepoPaths())

			requireStatus(t, serveRecorder(f.server, http.MethodPut, "/api/config", test.body), http.StatusOK)

			// The build that was asked for by the save is running or has ended.
			latest := f.server.instructions.current()
			if latest == nil {
				latest = f.server.instructions.covering(f.server.RepoPaths())
			}
			if rebuilt := latest != built; rebuilt != test.rebuilds {
				t.Fatalf("rebuilt = %v, want %v", rebuilt, test.rebuilds)
			}
			after, err := latest.wait(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if after.ActiveTool != test.want {
				t.Errorf("report activeTool = %q, want %q", after.ActiveTool, test.want)
			}
		})
	}
}
