package security

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func installFakeBash(t *testing.T) string {
	if runtime.GOOS == "windows" {
		t.Skip("test requires a POSIX sh bash stub, skipping on Windows")
	}
	t.Helper()
	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(dir, "fake-bash.log")
	script := `#!/bin/sh
cmd="$3"
if [ -n "$ARCANUM_FAKE_BASH_LOG" ]; then
  printf '%s|%s\n' "$PWD" "$cmd" >> "$ARCANUM_FAKE_BASH_LOG"
fi
case "$cmd" in
  *"gol build"*)
    exit "${ARCANUM_FAKE_BUILD_EXIT:-0}"
    ;;
  *"gol validate security"*)
    if [ -n "$ARCANUM_FAKE_SCAN_SLEEP" ]; then sleep "$ARCANUM_FAKE_SCAN_SLEEP"; fi
    if [ -z "$ARCANUM_FAKE_SCAN_SILENT" ]; then
      printf 'NAME       INSTALLED  FIXED-IN  TYPE       VULNERABILITY   SEVERITY\n'
      printf 'openssl    1.0.0      1.0.1     deb        CVE-2024-0001  High\n'
    fi
    exit "${ARCANUM_FAKE_SCAN_EXIT:-0}"
    ;;
  *"git worktree remove"*)
    exit "${ARCANUM_FAKE_WORKTREE_REMOVE_EXIT:-0}"
    ;;
  *"gh pr create"*)
    printf 'https://github.com/example/repo/pull/123\n'
    exit "${ARCANUM_FAKE_PR_EXIT:-0}"
    ;;
  *"claude "*|*"copilot "*)
    printf 'agent line one\n'
    printf 'agent line two\n'
    exit "${ARCANUM_FAKE_AGENT_EXIT:-0}"
    ;;
  *)
    printf 'ok\n'
    exit 0
    ;;
esac
`
	bashPath := filepath.Join(binDir, "bash")
	if err := os.WriteFile(bashPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("ARCANUM_FAKE_BASH_LOG", logPath)
	return logPath
}
