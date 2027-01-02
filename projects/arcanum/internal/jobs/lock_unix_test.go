//go:build unix

package jobs

import (
	"path/filepath"
	"testing"
)

func TestLockDirFails(t *testing.T) {
	if _, err := lockDir(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("a directory that is not there was locked")
	}
}
