package config

import "udit.ca/arcanum/internal/instructions"

// DefaultWeightBudgetTokens is the weight budget used when none is configured.
const DefaultWeightBudgetTokens = instructions.DefaultWeightBudgetTokens

// MinWeightBudgetTokens is the lowest weight budget that can be set.
const MinWeightBudgetTokens = 1000

// InstructionsConfig holds the settings of the instruction files report.
type InstructionsConfig struct {
	// WeightBudgetTokens is about how many tokens of the user's own
	// instructions a session may start with before the report says so.
	WeightBudgetTokens int `yaml:"weight_budget_tokens" json:"weight_budget_tokens"`
}

// Normalized returns the settings with a budget that is in range: the default
// when unset or not positive, and no lower than MinWeightBudgetTokens.
func (i InstructionsConfig) Normalized() InstructionsConfig {
	switch {
	case i.WeightBudgetTokens <= 0:
		i.WeightBudgetTokens = DefaultWeightBudgetTokens
	case i.WeightBudgetTokens < MinWeightBudgetTokens:
		i.WeightBudgetTokens = MinWeightBudgetTokens
	}
	return i
}
