package git

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"udit.ca/arcanum/internal/testenv"
)

// TestMain isolates the process and gives it the git identity and config that
// the tests with real repositories share. Setting them here rather than in each
// test is what lets those tests run in parallel.
func TestMain(m *testing.M) {
	cleanup, err := testenv.Isolate()
	if err == nil {
		err = setGitTestEnv(filepath.Join(os.Getenv("HOME"), ".gitconfig"))
	}
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "test isolation: %v\n", err)
		os.Exit(1)
	}
	code := m.Run()
	cleanup()
	os.Exit(code)
}

func setGitTestEnv(globalConfig string) error {
	for name, value := range gitTestEnv(globalConfig) {
		if err := os.Setenv(name, value); err != nil {
			return err
		}
	}
	return nil
}
