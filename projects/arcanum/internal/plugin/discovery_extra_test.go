package plugin

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
)

func TestDiscoverAndRegisterLogsDiscoveryError(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "not-a-directory")
	if err := os.WriteFile(filePath, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	calls := 0
	orig := logWarnFn
	t.Cleanup(func() { logWarnFn = orig })
	SetWarnLogger(func(msg string, keyvals ...any) {
		calls++
		if msg != "plugin discovery failed" {
			t.Fatalf("msg = %q, want plugin discovery failed", msg)
		}
		if len(keyvals) == 0 {
			t.Fatal("expected keyvals")
		}
	})
	DiscoverAndRegister(&cobra.Command{Use: "arc"}, filePath, func() ExecutionEnv { return ExecutionEnv{} })
	if calls != 1 {
		t.Fatalf("warn calls = %d, want 1", calls)
	}
}
