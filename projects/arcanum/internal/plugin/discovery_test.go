package plugin

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/plugin/plugintest"
)

// createTestPlugin creates a plugin directory with a valid rune.yaml and executable script.
func createTestPlugin(t *testing.T, dir, name, command string) string {
	t.Helper()

	pluginDir := filepath.Join(dir, name)
	if err := os.MkdirAll(pluginDir, 0755); err != nil {
		t.Fatal(err)
	}

	manifest := &PluginManifest{
		APIVersion:       SupportedAPIVersion,
		Name:             name,
		Version:          "1.0.0",
		ShortDescription: name + " plugin",
		LongDescription:  "A test plugin named " + name,
		Command:          command,
		Author:           "Test Author",
		Examples:         []string{"arc " + name},
	}

	manifestPath := filepath.Join(pluginDir, ManifestFileName)
	if err := plugintest.WriteManifest(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}

	scriptPath := filepath.Join(pluginDir, command)
	if err := os.WriteFile(scriptPath, []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
		t.Fatal(err)
	}

	return pluginDir
}

// createTestPluginDisabled creates a plugin directory with enabled: false.
func createTestPluginDisabled(t *testing.T, dir, name, command string) string {
	t.Helper()

	pluginDir := filepath.Join(dir, name)
	if err := os.MkdirAll(pluginDir, 0755); err != nil {
		t.Fatal(err)
	}

	disabled := false
	manifest := &PluginManifest{
		APIVersion:       SupportedAPIVersion,
		Name:             name,
		Version:          "1.0.0",
		ShortDescription: name + " plugin",
		Command:          command,
		Enabled:          &disabled,
		Examples:         []string{"arc " + name},
	}

	manifestPath := filepath.Join(pluginDir, ManifestFileName)
	if err := plugintest.WriteManifest(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}

	scriptPath := filepath.Join(pluginDir, command)
	if err := os.WriteFile(scriptPath, []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
		t.Fatal(err)
	}

	return pluginDir
}

// createTestPluginWithSubcommands creates a plugin with subcommands.
func createTestPluginWithSubcommands(t *testing.T, dir, name, command string, subs []Subcommand) string {
	t.Helper()

	pluginDir := filepath.Join(dir, name)
	if err := os.MkdirAll(pluginDir, 0755); err != nil {
		t.Fatal(err)
	}

	manifest := &PluginManifest{
		APIVersion:       SupportedAPIVersion,
		Name:             name,
		Version:          "1.0.0",
		ShortDescription: name + " plugin",
		Command:          command,
		Examples:         []string{"arc " + name},
		Subcommands:      subs,
	}

	manifestPath := filepath.Join(pluginDir, ManifestFileName)
	if err := plugintest.WriteManifest(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}

	scriptPath := filepath.Join(pluginDir, command)
	if err := os.WriteFile(scriptPath, []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
		t.Fatal(err)
	}

	return pluginDir
}

func TestDiscover(t *testing.T) {
	t.Run("empty_dir", func(t *testing.T) {
		dir := t.TempDir()
		plugins, err := Discover(dir)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if len(plugins) != 0 {
			t.Errorf("expected 0 plugins, got %d", len(plugins))
		}
	})

	t.Run("nonexistent_dir", func(t *testing.T) {
		plugins, err := Discover("/nonexistent/path")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if plugins != nil {
			t.Errorf("expected nil, got %v", plugins)
		}
	})

	t.Run("path_is_file", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "not-a-dir")
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Discover(path); err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("empty_string", func(t *testing.T) {
		plugins, err := Discover("")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if plugins != nil {
			t.Errorf("expected nil, got %v", plugins)
		}
	})

	t.Run("finds_valid_plugins", func(t *testing.T) {
		dir := t.TempDir()
		createTestPlugin(t, dir, "beta-plugin", "beta-plugin")
		createTestPlugin(t, dir, "alpha-plugin", "alpha-plugin")

		plugins, err := Discover(dir)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(plugins) != 2 {
			t.Fatalf("expected 2 plugins, got %d", len(plugins))
		}

		// Verify sorted by name
		if plugins[0].Manifest.Name != "alpha-plugin" {
			t.Errorf("first plugin = %q, want %q", plugins[0].Manifest.Name, "alpha-plugin")
		}
		if plugins[1].Manifest.Name != "beta-plugin" {
			t.Errorf("second plugin = %q, want %q", plugins[1].Manifest.Name, "beta-plugin")
		}
	})

	t.Run("skips_invalid_plugins", func(t *testing.T) {
		dir := t.TempDir()
		createTestPlugin(t, dir, "valid-plugin", "valid-plugin")

		// Create an invalid plugin (no manifest)
		invalidDir := filepath.Join(dir, "invalid-plugin")
		if err := os.MkdirAll(invalidDir, 0755); err != nil {
			t.Fatal(err)
		}

		plugins, err := Discover(dir)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(plugins) != 1 {
			t.Fatalf("expected 1 plugin, got %d", len(plugins))
		}
		if plugins[0].Manifest.Name != "valid-plugin" {
			t.Errorf("plugin = %q, want %q", plugins[0].Manifest.Name, "valid-plugin")
		}
	})

	t.Run("skips_files_in_plugin_dir", func(t *testing.T) {
		dir := t.TempDir()
		createTestPlugin(t, dir, "my-plugin", "my-plugin")

		// Create a stray file
		if err := os.WriteFile(filepath.Join(dir, "stray.txt"), []byte("hi"), 0644); err != nil {
			t.Fatal(err)
		}

		plugins, err := Discover(dir)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(plugins) != 1 {
			t.Fatalf("expected 1 plugin, got %d", len(plugins))
		}
	})

	t.Run("name_mismatch", func(t *testing.T) {
		dir := t.TempDir()

		// Create plugin dir "wrong-name" but manifest says name: "right-name"
		pluginDir := filepath.Join(dir, "wrong-name")
		if err := os.MkdirAll(pluginDir, 0755); err != nil {
			t.Fatal(err)
		}
		m := &PluginManifest{
			APIVersion:       SupportedAPIVersion,
			Name:             "right-name",
			Version:          "1.0.0",
			ShortDescription: "test",
			Command:          "cmd",
			Examples:         []string{"arc right-name"},
		}
		if err := plugintest.WriteManifest(filepath.Join(pluginDir, ManifestFileName), m); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pluginDir, "cmd"), []byte("#!/bin/sh\n"), 0755); err != nil {
			t.Fatal(err)
		}

		plugins, err := Discover(dir)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(plugins) != 0 {
			t.Errorf("expected 0 plugins (name mismatch), got %d", len(plugins))
		}
	})
}

func TestSetPluginPackageHooks(t *testing.T) {
	origWarn := logWarnFn
	t.Cleanup(func() { logWarnFn = origWarn })

	t.Run("warn logger", func(t *testing.T) {
		calls := 0
		SetWarnLogger(func(msg string, keyvals ...any) {
			calls++
			if msg != "warn" {
				t.Errorf("msg = %q, want warn", msg)
			}
			if len(keyvals) != 2 {
				t.Errorf("keyvals length = %d, want 2", len(keyvals))
			}
		})
		logWarnFn("warn", "k", "v")
		if calls != 1 {
			t.Fatalf("calls = %d, want 1", calls)
		}
	})
}

func TestRegister(t *testing.T) {
	t.Run("registers_plugin_command", func(t *testing.T) {
		dir := t.TempDir()
		createTestPlugin(t, dir, "my-plugin", "my-plugin")

		plugins, err := Discover(dir)
		if err != nil {
			t.Fatal(err)
		}

		root := &cobra.Command{Use: "arc"}
		envFn := func() ExecutionEnv { return ExecutionEnv{} }
		Register(root, plugins, envFn)

		found := false
		for _, cmd := range root.Commands() {
			if cmd.Name() == "my-plugin" {
				found = true
				if cmd.Annotations["type"] != pluginTypeValue {
					t.Error("expected annotation type=plugin")
				}
				break
			}
		}
		if !found {
			t.Error("plugin command not registered")
		}
	})

	t.Run("skips_disabled_plugin", func(t *testing.T) {
		dir := t.TempDir()
		createTestPluginDisabled(t, dir, "disabled-plugin", "disabled-plugin")

		plugins, err := Discover(dir)
		if err != nil {
			t.Fatal(err)
		}

		root := &cobra.Command{Use: "arc"}
		envFn := func() ExecutionEnv { return ExecutionEnv{} }
		Register(root, plugins, envFn)

		for _, cmd := range root.Commands() {
			if cmd.Name() == "disabled-plugin" {
				t.Error("disabled plugin should not be registered")
			}
		}
	})

	t.Run("skips_conflicting_command", func(t *testing.T) {
		dir := t.TempDir()
		createTestPlugin(t, dir, "status", "status")

		plugins, err := Discover(dir)
		if err != nil {
			t.Fatal(err)
		}

		root := &cobra.Command{Use: "arc"}
		root.AddCommand(&cobra.Command{Use: "status", Short: "built-in status"})

		envFn := func() ExecutionEnv { return ExecutionEnv{} }
		Register(root, plugins, envFn)

		// Should still have only the built-in one
		count := 0
		for _, cmd := range root.Commands() {
			if cmd.Name() == "status" {
				count++
			}
		}
		if count != 1 {
			t.Errorf("expected 1 status command, got %d", count)
		}
	})

	t.Run("registers_under_parent", func(t *testing.T) {
		dir := t.TempDir()

		pluginDir := filepath.Join(dir, "my-sub")
		if err := os.MkdirAll(pluginDir, 0755); err != nil {
			t.Fatal(err)
		}
		m := &PluginManifest{
			APIVersion:       SupportedAPIVersion,
			Name:             "my-sub",
			Version:          "1.0.0",
			ShortDescription: "Sub plugin",
			Command:          "my-sub",
			Parent:           "status",
			Examples:         []string{"arc status my-sub"},
		}
		if err := plugintest.WriteManifest(filepath.Join(pluginDir, ManifestFileName), m); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pluginDir, "my-sub"), []byte("#!/bin/sh\n"), 0755); err != nil {
			t.Fatal(err)
		}

		plugins, err := Discover(dir)
		if err != nil {
			t.Fatal(err)
		}

		root := &cobra.Command{Use: "arc"}
		statusCmd := &cobra.Command{Use: "status", Short: "built-in status"}
		root.AddCommand(statusCmd)

		envFn := func() ExecutionEnv { return ExecutionEnv{} }
		Register(root, plugins, envFn)

		found := false
		for _, cmd := range statusCmd.Commands() {
			if cmd.Name() == "my-sub" {
				found = true
				break
			}
		}
		if !found {
			t.Error("plugin not registered under parent command")
		}
	})

	t.Run("skips_missing_parent", func(t *testing.T) {
		dir := t.TempDir()

		pluginDir := filepath.Join(dir, "orphan")
		if err := os.MkdirAll(pluginDir, 0755); err != nil {
			t.Fatal(err)
		}
		m := &PluginManifest{
			APIVersion:       SupportedAPIVersion,
			Name:             "orphan",
			Version:          "1.0.0",
			ShortDescription: "Orphan plugin",
			Command:          "orphan",
			Parent:           "nonexistent",
			Examples:         []string{"arc nonexistent orphan"},
		}
		if err := plugintest.WriteManifest(filepath.Join(pluginDir, ManifestFileName), m); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pluginDir, "orphan"), []byte("#!/bin/sh\n"), 0755); err != nil {
			t.Fatal(err)
		}

		plugins, err := Discover(dir)
		if err != nil {
			t.Fatal(err)
		}

		root := &cobra.Command{Use: "arc"}
		envFn := func() ExecutionEnv { return ExecutionEnv{} }
		Register(root, plugins, envFn)

		if len(root.Commands()) != 0 {
			t.Errorf("expected 0 commands on root, got %d", len(root.Commands()))
		}
	})

	t.Run("prevents_registering_under_plugin", func(t *testing.T) {
		dir := t.TempDir()

		// Create a "parent" plugin
		createTestPlugin(t, dir, "parent-plug", "parent-plug")

		// Create a child that wants to register under it
		pluginDir := filepath.Join(dir, "child-plug")
		if err := os.MkdirAll(pluginDir, 0755); err != nil {
			t.Fatal(err)
		}
		m := &PluginManifest{
			APIVersion:       SupportedAPIVersion,
			Name:             "child-plug",
			Version:          "1.0.0",
			ShortDescription: "Child plugin",
			Command:          "child-plug",
			Parent:           "parent-plug",
			Examples:         []string{"arc parent-plug child-plug"},
		}
		if err := plugintest.WriteManifest(filepath.Join(pluginDir, ManifestFileName), m); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pluginDir, "child-plug"), []byte("#!/bin/sh\n"), 0755); err != nil {
			t.Fatal(err)
		}

		plugins, err := Discover(dir)
		if err != nil {
			t.Fatal(err)
		}

		root := &cobra.Command{Use: "arc"}
		envFn := func() ExecutionEnv { return ExecutionEnv{} }
		Register(root, plugins, envFn)

		// parent-plug should be registered on root
		parentCmd := findChildCommand(root, "parent-plug")
		if parentCmd == nil {
			t.Fatal("parent-plug not registered")
		}

		// child-plug should NOT be registered under parent-plug (it's a plugin)
		childCmd := findChildCommand(parentCmd, "child-plug")
		if childCmd != nil {
			t.Error("child should not be registered under another plugin")
		}
	})
}

func TestRegister_WithSubcommands(t *testing.T) {
	dir := t.TempDir()
	subs := []Subcommand{
		{Name: "build", Description: "Build the project"},
		{Name: "test", Description: "Run tests", Default: true},
	}
	createTestPluginWithSubcommands(t, dir, "golem", "golem", subs)

	plugins, err := Discover(dir)
	if err != nil {
		t.Fatal(err)
	}

	root := &cobra.Command{Use: "arc"}
	envFn := func() ExecutionEnv { return ExecutionEnv{} }
	Register(root, plugins, envFn)

	pluginCmd := findChildCommand(root, "golem")
	if pluginCmd == nil {
		t.Fatal("golem plugin not registered")
	}

	// Check subcommands
	buildCmd := findChildCommand(pluginCmd, "build")
	if buildCmd == nil {
		t.Error("build subcommand not registered")
	}

	testCmd := findChildCommand(pluginCmd, "test")
	if testCmd == nil {
		t.Error("test subcommand not registered")
	}

	// Default subcommand: parent should have RunE set
	if pluginCmd.RunE == nil {
		t.Error("expected RunE on parent for default subcommand")
	}
}

func TestDiscoverAndRegister(t *testing.T) {
	t.Run("works_with_valid_plugins", func(t *testing.T) {
		dir := t.TempDir()
		createTestPlugin(t, dir, "my-plugin", "my-plugin")

		root := &cobra.Command{Use: "arc"}
		envFn := func() ExecutionEnv { return ExecutionEnv{} }
		DiscoverAndRegister(root, dir, envFn)

		if findChildCommand(root, "my-plugin") == nil {
			t.Error("plugin not registered")
		}
	})

	t.Run("handles_nonexistent_dir", func(t *testing.T) {
		root := &cobra.Command{Use: "arc"}
		envFn := func() ExecutionEnv { return ExecutionEnv{} }
		// Should not panic
		DiscoverAndRegister(root, "/nonexistent/path", envFn)
	})

	t.Run("handles_empty_string", func(t *testing.T) {
		root := &cobra.Command{Use: "arc"}
		envFn := func() ExecutionEnv { return ExecutionEnv{} }
		DiscoverAndRegister(root, "", envFn)
	})
}

func TestBuildExampleBlock(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		examples []string
		want     string
	}{
		{"empty", nil, ""},
		{"single", []string{"arc my-plugin"}, "  arc my-plugin"},
		{"multiple", []string{"arc foo", "arc foo --bar"}, "  arc foo\n  arc foo --bar"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := buildExampleBlock(tc.examples)
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
