package cmd

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/plugin"
)

func TestPluginWarnLogger(t *testing.T) {
	tests := []struct {
		name    string
		keyvals []any
		want    string
	}{
		{name: "message only", want: "warning: oops\n"},
		{name: "key values", keyvals: []any{"plugin", "x", "err", "bad"}, want: "warning: oops plugin=x err=bad\n"},
		{name: "dangling key", keyvals: []any{"plugin"}, want: "warning: oops\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			pluginWarnLogger(&out)("oops", tc.keyvals...)
			if out.String() != tc.want {
				t.Errorf("output = %q, want %q", out.String(), tc.want)
			}
		})
	}
}

// TestRegisterRunesWiresThePluginPackage fails if the host version, the warning
// logger or the rune environment is no longer handed to the plugin package.
func TestRegisterRunesWiresThePluginPackage(t *testing.T) {
	runes, out := t.TempDir(), filepath.Join(t.TempDir(), "env")
	for name, extra := range map[string]string{"ready": "", "tooNew": "minArcanumVersion: 9.0.0\n"} {
		writeExecutableRune(t, filepath.Join(runes, name), name, out, extra)
	}
	origVersion, origStderr := Version, os.Stderr
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		Version, os.Stderr = origVersion, origStderr
		configurePlugins()
		_ = read.Close()
	})
	Version, os.Stderr = "1.0.0", write
	plugin.SetHostVersion("")
	plugin.SetWarnLogger(func(string, ...any) {})

	root := &cobra.Command{Use: "arc"}
	registerRunes(root, runes)

	_ = write.Close()
	warnings, err := io.ReadAll(read)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(warnings), "tooNew") {
		t.Errorf("warnings = %q, want one about the rune needing a newer host", warnings)
	}
	if len(root.Commands()) != 1 {
		t.Fatalf("commands = %v, want only the compatible rune", root.Commands())
	}
	root.SetArgs([]string{"ready"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	env, err := os.ReadFile(out)
	if err != nil || strings.TrimSpace(string(env)) != "1.0.0" {
		t.Errorf("ARCANUM_VERSION = %q, %v", env, err)
	}
}

// writeExecutableRune writes a rune that records ARCANUM_VERSION in out.
func writeExecutableRune(t *testing.T, dir, name, out, extra string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		plugin.ManifestFileName: "apiVersion: arcanum.dev/v1\nname: " + name +
			"\nversion: 1.0.0\nshortDescription: test\ncommand: run\nexamples:\n  - arc\n" + extra,
		"run": "#!/bin/sh\necho \"$ARCANUM_VERSION\" > '" + out + "'\n",
	}
	for file, body := range files {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}
