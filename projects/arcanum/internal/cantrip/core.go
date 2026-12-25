package cantrip

import (
	"log"
	"sync"

	"udit.ca/arcanum/internal/codex"
	"udit.ca/arcanum/internal/config"
)

var (
	coreOnce   sync.Once
	coreResult map[string]config.Cantrip
)

// CoreCantrips returns the built-in cantrips that ship with Arcanum.
// Cantrip definitions are loaded from embedded YAML files under
// plugins/cantrips/ and cached after the first call.
func CoreCantrips() map[string]config.Cantrip {
	coreOnce.Do(func() {
		defs, err := codex.LoadCantripFiles()
		if err != nil {
			log.Printf("WARNING: failed to load embedded cantrips: %v", err)
			coreResult = make(map[string]config.Cantrip)
			return
		}

		result := make(map[string]config.Cantrip, len(defs))
		for name, d := range defs {
			result[name] = config.Cantrip{
				Description: d.Description,
				Run:         d.Run,
				Scope:       d.Scope,
				Group:       d.Group,
				Output:      d.Output,
				Trigger:     d.Trigger,
				Ecosystem:   d.Ecosystem,
				Condition:   d.Condition,
				Reason:      d.Reason,
				Confirm:     d.Confirm,
				Detach:      d.Detach,
				Core:        true,
			}
		}
		coreResult = result
	})

	// Return a copy to prevent mutation of the cached map.
	out := make(map[string]config.Cantrip, len(coreResult))
	for k, v := range coreResult {
		out[k] = v
	}
	return out
}

// MergeWithCore merges user-defined cantrips with core cantrips.
// User cantrips take precedence — if a user defines a cantrip with the
// same name as a core cantrip, the user's version wins.
func MergeWithCore(user map[string]config.Cantrip) map[string]config.Cantrip {
	merged := CoreCantrips()
	for name, c := range user {
		merged[name] = c // user wins
	}
	return merged
}
