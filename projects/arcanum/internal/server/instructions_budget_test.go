package server

import (
	"net/http"
	"testing"

	"udit.ca/arcanum/internal/config"
)

func TestUpdateConfigWeightBudget(t *testing.T) {
	for _, test := range []struct {
		name, body string
		want       int
		rebuilds   bool
	}{
		{name: "changed", body: `{"instructions":{"weight_budget_tokens":1200}}`, want: 1200, rebuilds: true},
		{name: "below the floor", body: `{"instructions":{"weight_budget_tokens":3}}`, want: config.MinWeightBudgetTokens, rebuilds: true},
		{name: "unchanged", body: `{"instructions":{"weight_budget_tokens":8000}}`, want: config.DefaultWeightBudgetTokens},
		{name: "another setting", body: `{"editor":"vim"}`, want: config.DefaultWeightBudgetTokens},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newInstructionsFixture(t)
			f.server.cfg.Instructions = config.InstructionsConfig{}.Normalized()
			before, err := waitBuild(t, f.server.requestInstructions(f.server.RepoPaths()))
			if err != nil {
				t.Fatal(err)
			}
			if before.WeightBudgetTokens != config.DefaultWeightBudgetTokens {
				t.Fatalf("first report budget = %d", before.WeightBudgetTokens)
			}
			built := f.server.instructions.covering(f.server.RepoPaths())

			requireStatus(t, serveRecorder(f.server, http.MethodPut, "/api/config", test.body), http.StatusOK)

			if got := f.server.cfg.Instructions.WeightBudgetTokens; got != test.want {
				t.Errorf("budget = %d, want %d", got, test.want)
			}
			// The build that was asked for by the save is running or has ended.
			latest := f.server.instructions.current()
			if latest == nil {
				latest = f.server.instructions.covering(f.server.RepoPaths())
			}
			if rebuilt := latest != built; rebuilt != test.rebuilds {
				t.Fatalf("rebuilt = %v, want %v", rebuilt, test.rebuilds)
			}
			after, err := waitBuild(t, latest)
			if err != nil {
				t.Fatal(err)
			}
			if after.WeightBudgetTokens != test.want {
				t.Errorf("report budget = %d, want %d", after.WeightBudgetTokens, test.want)
			}
		})
	}
}
