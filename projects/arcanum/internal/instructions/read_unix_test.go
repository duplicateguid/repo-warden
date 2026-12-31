//go:build unix

package instructions

import (
	"errors"
	"os"
	"syscall"
	"testing"
)

func TestReadFIFODoesNotBlock(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/CLAUDE.md", "x")
	file := f.file(f.discover(), "code/app/CLAUDE.md")
	if err := os.Remove(file.Path()); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(file.Path(), 0o600); err != nil {
		t.Skipf("FIFOs unavailable: %v", err)
	}
	if _, _, err := file.Read(); !errors.Is(err, ErrNotReadable) {
		t.Errorf("Read error = %v", err)
	}
	if _, _, err := newMeter(scopeBudget).readFile(file.Path()); !errors.Is(err, ErrNotReadable) {
		t.Errorf("readFile error = %v", err)
	}
}
