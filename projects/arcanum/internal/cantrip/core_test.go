package cantrip

import (
	"testing"

	"udit.ca/arcanum/internal/config"
)

// ecosystemGroups lists groups that require the Ecosystem field.
var ecosystemGroups = map[string]string{
	"Go":     "go",
	"Node":   "node",
	"Python": "python",
	"Docker": "docker",
	"Rust":   "rust",
	"Helm":   "helm",
	"Golem":  "golem",
	"Make":   "make",
}

func TestCoreCantrips_AllValid(t *testing.T) {
	for name, c := range CoreCantrips() {
		if c.Description == "" {
			t.Errorf("cantrip %q has empty Description", name)
		}
		if c.Run == "" {
			t.Errorf("cantrip %q has empty Run", name)
		}
		if c.Scope == "" {
			t.Errorf("cantrip %q has empty Scope", name)
		}
		if c.Group == "" {
			t.Errorf("cantrip %q has empty Group", name)
		}
	}
}

// The editor cantrip must not hold a request open (or be killed at the
// timeout) while the editor runs, so its detach flag has to survive loading.
func TestCoreCantrips_KeepDetachFlag(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{name: "open-in-editor", want: true},
		// xdg-open can run the file manager or browser in the foreground, where
		// the time limit of a cantrip would end it.
		{name: "open-in-files", want: true},
		{name: "open-remote", want: true},
	}
	core := CoreCantrips()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c, ok := core[tc.name]
			if !ok {
				t.Fatalf("core cantrip %q not found", tc.name)
			}
			if c.Detach != tc.want {
				t.Errorf("Detach = %v, want %v", c.Detach, tc.want)
			}
		})
	}
}

func TestCoreCantrips_AllMarkedCore(t *testing.T) {
	for name, c := range CoreCantrips() {
		if !c.Core {
			t.Errorf("cantrip %q is not marked Core", name)
		}
	}
}

func TestCoreCantrips_NoDuplicateNames(t *testing.T) {
	seen := make(map[string]bool)
	for name := range CoreCantrips() {
		if seen[name] {
			t.Errorf("duplicate cantrip name: %q", name)
		}
		seen[name] = true
	}
}

func TestCoreCantrips_EcosystemCantripsHaveEcosystem(t *testing.T) {
	for name, c := range CoreCantrips() {
		expectedEco, isEcoGroup := ecosystemGroups[c.Group]
		if isEcoGroup && c.Ecosystem != expectedEco {
			t.Errorf("cantrip %q in group %q: expected Ecosystem=%q, got %q",
				name, c.Group, expectedEco, c.Ecosystem)
		}
	}
}

func TestMergeWithCore_UserOverride(t *testing.T) {
	user := map[string]config.Cantrip{
		"gc": {
			Description: "user gc",
			Run:         "echo custom",
			Scope:       "single",
			Group:       "Custom",
		},
	}
	merged := MergeWithCore(user)

	got := merged["gc"]
	if got.Description != "user gc" {
		t.Errorf("expected user override, got Description=%q", got.Description)
	}
	if got.Core {
		t.Error("user override should not be marked Core")
	}
}

func TestMergeWithCore_EmptyUser(t *testing.T) {
	core := CoreCantrips()
	merged := MergeWithCore(nil)

	if len(merged) != len(core) {
		t.Errorf("expected %d cantrips, got %d", len(core), len(merged))
	}
	for name := range core {
		if _, ok := merged[name]; !ok {
			t.Errorf("missing core cantrip %q after merge with empty user", name)
		}
	}
}

func TestMergeWithCore_UserAddsNew(t *testing.T) {
	user := map[string]config.Cantrip{
		"my-cantrip": {
			Description: "custom action",
			Run:         "echo hello",
			Scope:       "single",
			Group:       "Custom",
		},
	}
	merged := MergeWithCore(user)

	coreCount := len(CoreCantrips())
	if len(merged) != coreCount+1 {
		t.Errorf("expected %d cantrips, got %d", coreCount+1, len(merged))
	}
	if _, ok := merged["my-cantrip"]; !ok {
		t.Error("user cantrip 'my-cantrip' missing from merged result")
	}
}

func TestCoreCantrips_ReasonsExplainConditions(t *testing.T) {
	core := CoreCantrips()

	if got := core["open-remote"].Reason; got == "" {
		t.Fatal("open-remote has no reason for a repo without a remote")
	}
	for name, c := range core {
		if c.Reason != "" && c.Condition == "" {
			t.Errorf("%s has a reason but no condition that could fail", name)
		}
	}
}
