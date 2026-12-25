package codex_test

import (
	"testing"

	"github.com/spf13/cobra"

	"udit.ca/arcanum/internal/codex"
	"udit.ca/arcanum/internal/plugin"
)

// The seeded rune must give `arc golem …` without any install hook.
func TestSeededGolemRuneRegistersCommands(t *testing.T) {
	dir := t.TempDir()
	if err := codex.EnsureCoreRunes(dir); err != nil {
		t.Fatalf("EnsureCoreRunes() error: %v", err)
	}

	root := &cobra.Command{Use: "arc"}
	plugin.DiscoverAndRegister(root, dir, func() plugin.ExecutionEnv { return plugin.ExecutionEnv{} })

	for _, sub := range []string{"build", "deploy", "validate", "repo-version"} {
		t.Run(sub, func(t *testing.T) {
			cmd, _, err := root.Find([]string{"golem", sub})
			if err != nil || cmd.Name() != sub {
				t.Errorf("arc golem %s did not resolve: cmd = %v, err = %v", sub, cmd.Name(), err)
			}
		})
	}
}
