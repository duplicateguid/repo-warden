package plugin

import (
	"os"
	"path/filepath"
	"testing"

	"udit.ca/arcanum/internal/codex"
)

func TestManagersNameTheirKindInErrors(t *testing.T) {
	const missing = "missing"
	dir := t.TempDir()
	_, runeErr := NewManager(dir).Get(missing)
	_, aspectErr := NewAspectManager(dir).Get(missing)
	for want, err := range map[string]error{
		`rune "missing" not found`:   runeErr,
		`aspect "missing" not found`: aspectErr,
	} {
		if err == nil || err.Error() != want {
			t.Errorf("Get() = %v, want %q", err, want)
		}
	}
}

// A scan that fails keeps what the last one found.
func TestRefreshFailureKeepsList(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "aspects")
	writeAspectFixture(t, dir, "kept", nil)
	mgr := NewAspectManager(dir)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if mgr.Refresh() == nil {
		t.Fatal("scanning a file succeeded")
	}
	assertAspectNames(t, mgr.List(), []string{"kept"})
}

func TestAspectManagerMarksCore(t *testing.T) {
	core := codex.CoreAspectNames()[0]
	dir := t.TempDir()
	writeAspectFixture(t, dir, core, nil)
	writeAspectFixture(t, dir, "not-core", nil)
	for _, a := range NewAspectManager(dir).List() {
		if want := a.Manifest.Name == core; a.Core != want {
			t.Errorf("%s: Core = %v, want %v", a.Manifest.Name, a.Core, want)
		}
	}
}
