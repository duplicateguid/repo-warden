package plugin

import (
	"os"
	"path/filepath"
	"testing"

	"udit.ca/arcanum/internal/plugin/plugintest"
)

const (
	safeTestName        = "good-plugin_1.0"
	safeTestVersion     = "1.0.0"
	safeTestDescription = "safety test"
	sentinelContent     = "keep me"
)

// unsafePluginNames lists names that must never be joined into a path.
func unsafePluginNames() map[string]string {
	return map[string]string{
		"parent":        "..",
		"current":       ".",
		"sibling":       "../victim",
		"nested":        "a/b",
		"inner climb":   "a/../../victim",
		"absolute path": "/tmp/victim",
		"backslash":     `..\victim`,
		"empty":         "",
	}
}

// newSentinelTree returns a plugin root holding one valid rune and one valid
// aspect manifest, next to a "victim" directory outside that root. The returned
// check fails the test if anything in the tree was deleted or rewritten.
func newSentinelTree(t *testing.T) (root string, check func(t *testing.T)) {
	t.Helper()
	base := t.TempDir()
	root = filepath.Join(base, "plugins")
	files := []string{
		filepath.Join(base, "victim", ManifestFileName),
		filepath.Join(base, "victim", AspectManifestFileName),
		filepath.Join(base, "config.yaml"),
		filepath.Join(root, "installed", "keep.txt"),
	}
	for _, f := range files {
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatalf("creating sentinel dir: %v", err)
		}
		if err := os.WriteFile(f, []byte(sentinelContent), 0o644); err != nil {
			t.Fatalf("writing sentinel: %v", err)
		}
	}
	return root, func(t *testing.T) {
		t.Helper()
		for _, f := range files {
			got, err := os.ReadFile(f)
			if err != nil {
				t.Errorf("sentinel was removed: %v", err)
				continue
			}
			if string(got) != sentinelContent {
				t.Errorf("sentinel %s was rewritten to %q", f, got)
			}
		}
	}
}

func TestUnsafeNamesAreRejectedByEveryEntryPoint(t *testing.T) {
	entryPoints := map[string]func(root, name string) error{
		"Remove":           func(root, name string) error { return Remove(name, root) },
		"Manager.Remove":   func(root, name string) error { return NewManager(root).Remove(name) },
		"Aspect.Remove":    func(root, name string) error { return NewAspectManager(root).Remove(name) },
		"SetEnabled":       func(root, name string) error { return SetEnabled(root, name, false) },
		"SetAspectEnabled": func(root, name string) error { return SetAspectEnabled(root, name, false) },
		"Update": func(root, name string) error {
			_, err := Update(t.Context(), name, root)
			return err
		},
	}

	for entry, call := range entryPoints {
		for label, name := range unsafePluginNames() {
			t.Run(entry+"/"+label, func(t *testing.T) {
				root, check := newSentinelTree(t)
				err := call(root, name)
				want := validatePluginName(name)
				if err == nil || want == nil || err.Error() != want.Error() {
					t.Errorf("error = %v, want name validation error %v", err, want)
				}
				check(t)
			})
		}
	}
}

func TestInstallForceRejectsEscapingManifestName(t *testing.T) {
	for label, name := range unsafePluginNames() {
		t.Run(label, func(t *testing.T) {
			root, check := newSentinelTree(t)
			source := t.TempDir()
			manifest := validSafetyManifest(name)
			if err := plugintest.WriteManifest(filepath.Join(source, ManifestFileName), manifest); err != nil {
				t.Fatalf("writing source manifest: %v", err)
			}
			if _, err := Install(t.Context(), source, root, InstallOpts{Force: true}); err == nil {
				t.Errorf("Install() with manifest name %q succeeded, want error", name)
			}
			check(t)
		})
	}
}

func TestInstallAndRemoveValidName(t *testing.T) {
	root, check := newSentinelTree(t)
	source := t.TempDir()
	if err := plugintest.WriteManifest(filepath.Join(source, ManifestFileName), validSafetyManifest(safeTestName)); err != nil {
		t.Fatalf("writing source manifest: %v", err)
	}
	if _, err := Install(t.Context(), source, root, InstallOpts{}); err != nil {
		t.Fatalf("Install() error: %v", err)
	}
	if err := Remove(safeTestName, root); err != nil {
		t.Fatalf("Remove() error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, safeTestName)); !os.IsNotExist(err) {
		t.Errorf("plugin directory still present, stat error = %v", err)
	}
	check(t)
}

func TestRemoveUnlinksSymlinkWithoutFollowingIt(t *testing.T) {
	root, check := newSentinelTree(t)
	link := filepath.Join(root, "linked")
	if err := os.Symlink(filepath.Join(filepath.Dir(root), "victim"), link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := Remove("linked", root); err != nil {
		t.Fatalf("Remove() error: %v", err)
	}
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Errorf("symlink still present, lstat error = %v", err)
	}
	check(t)
}

func TestManifestNameValidation(t *testing.T) {
	validators := map[string]func(name string) error{
		"rune":   func(name string) error { return validSafetyManifest(name).Validate() },
		"aspect": func(name string) error { return validSafetyAspect(name).Validate() },
	}
	for kind, validate := range validators {
		t.Run(kind+"/valid", func(t *testing.T) {
			if err := validate(safeTestName); err != nil {
				t.Errorf("Validate() error: %v", err)
			}
		})
		for label, name := range unsafePluginNames() {
			t.Run(kind+"/"+label, func(t *testing.T) {
				if validate(name) == nil {
					t.Errorf("Validate() accepted name %q", name)
				}
			})
		}
	}
}

func TestEnsureDirectChild(t *testing.T) {
	root := filepath.Join(t.TempDir(), "root")
	tests := []struct {
		name    string
		root    string
		path    string
		wantErr bool
	}{
		{name: "child", root: root, path: filepath.Join(root, "a")},
		{name: "relative root", root: "plugins", path: filepath.Join("plugins", "a")},
		{name: "root itself", root: root, path: root, wantErr: true},
		{name: "parent", root: root, path: filepath.Dir(root), wantErr: true},
		{name: "sibling sharing prefix", root: root, path: root + "-other", wantErr: true},
		{name: "grandchild", root: root, path: filepath.Join(root, "a", "b"), wantErr: true},
		{name: "unrelatable", root: root, path: "relative", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := ensureDirectChild(tc.root, tc.path); (err != nil) != tc.wantErr {
				t.Errorf("ensureDirectChild() error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func validSafetyManifest(name string) *PluginManifest {
	return &PluginManifest{
		APIVersion:       SupportedAPIVersion,
		Name:             name,
		Version:          safeTestVersion,
		ShortDescription: safeTestDescription,
		Command:          "run",
		Examples:         []string{"arc run"},
	}
}

func validSafetyAspect(name string) *AspectManifest {
	return &AspectManifest{
		APIVersion:       SupportedAPIVersion,
		Name:             name,
		Version:          safeTestVersion,
		ShortDescription: safeTestDescription,
		Type:             AspectTypeTheme,
	}
}
