package config

import "testing"

func TestInstructionsConfigNormalized(t *testing.T) {
	for _, test := range []struct {
		name     string
		set, got int
	}{
		{name: "unset", set: 0, got: DefaultWeightBudgetTokens},
		{name: "negative", set: -5, got: DefaultWeightBudgetTokens},
		{name: "below the floor", set: 1, got: MinWeightBudgetTokens},
		{name: "at the floor", set: MinWeightBudgetTokens, got: MinWeightBudgetTokens},
		{name: "above", set: 12000, got: 12000},
	} {
		t.Run(test.name, func(t *testing.T) {
			normalized := InstructionsConfig{WeightBudgetTokens: test.set}.Normalized()
			if normalized.WeightBudgetTokens != test.got {
				t.Errorf("budget = %d, want %d", normalized.WeightBudgetTokens, test.got)
			}
		})
	}
}

func TestParseWeightBudget(t *testing.T) {
	for _, test := range []struct {
		name, yaml string
		want       int
	}{
		{name: "no key", yaml: "server_port: 1\n", want: DefaultWeightBudgetTokens},
		{name: "empty section", yaml: "instructions: {}\n", want: DefaultWeightBudgetTokens},
		{name: "set", yaml: "instructions:\n  weight_budget_tokens: 20000\n", want: 20000},
		{name: "below the floor", yaml: "instructions:\n  weight_budget_tokens: 10\n", want: MinWeightBudgetTokens},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg, err := parse([]byte(test.yaml))
			if err != nil {
				t.Fatal(err)
			}
			if got := cfg.Instructions.WeightBudgetTokens; got != test.want {
				t.Errorf("budget = %d, want %d", got, test.want)
			}
		})
	}
}
