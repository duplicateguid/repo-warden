package cmd

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/plugin"
	"udit.ca/arcanum/internal/plugin/plugintest"
)

func boolPtrRune(v bool) *bool {
	return &v
}

func testRuneManifest(overrides func(*plugin.PluginManifest)) *plugin.PluginManifest {
	m := &plugin.PluginManifest{
		APIVersion:       plugin.SupportedAPIVersion,
		Name:             "demo-rune",
		Version:          "1.2.3",
		ShortDescription: "Demo rune",
		Command:          "demo",
		Author:           "Rune Author",
		Homepage:         "https://example.test/rune",
		Examples:         []string{"arc demo-rune --help"},
		Platforms: []plugin.Platform{
			{OS: "linux", Arch: "amd64"},
			{OS: "darwin", Arch: "arm64"},
		},
		Subcommands: []plugin.Subcommand{
			{Name: "scan", Description: "Scan things", Default: true},
			{Name: "show", Description: "Show things"},
		},
		Source: &plugin.SourceInfo{Type: "git", URL: "https://example.test/demo.git", Ref: "main"},
	}
	if overrides != nil {
		overrides(m)
	}
	return m
}

func testDiscoveredRune() *plugin.DiscoveredPlugin {
	return &plugin.DiscoveredPlugin{
		Manifest:   testRuneManifest(nil),
		Dir:        "/runes/demo-rune",
		BinaryPath: "/runes/demo-rune/demo",
	}
}

func captureStdoutRune(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	os.Stdout = w
	done := make(chan string, 1)
	go func() {
		var b strings.Builder
		_, _ = io.Copy(&b, r)
		done <- b.String()
	}()
	fn()
	_ = w.Close()
	os.Stdout = old
	out := <-done
	_ = r.Close()
	return out
}

func TestRunePureFormatters(t *testing.T) {
	t.Parallel()

	t.Run("runeSource", func(t *testing.T) {
		t.Parallel()
		tests := []struct {
			name string
			m    *plugin.PluginManifest
			want string
		}{
			{name: "nil source", m: testRuneManifest(func(m *plugin.PluginManifest) { m.Source = nil }), want: "(local)"},
			{name: "empty source URL", m: testRuneManifest(func(m *plugin.PluginManifest) { m.Source.URL = "" }), want: "(local)"},
			{name: "source URL", m: testRuneManifest(nil), want: "https://example.test/demo.git"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				if got := runeSource(tc.m); got != tc.want {
					t.Fatalf("runeSource() = %q, want %q", got, tc.want)
				}
			})
		}
	})

	t.Run("runeSourceType", func(t *testing.T) {
		t.Parallel()
		tests := []struct {
			name string
			m    *plugin.PluginManifest
			want string
		}{
			{name: "nil source", m: testRuneManifest(func(m *plugin.PluginManifest) { m.Source = nil }), want: "local"},
			{name: "empty source type", m: testRuneManifest(func(m *plugin.PluginManifest) { m.Source.Type = "" }), want: "local"},
			{name: "source type", m: testRuneManifest(nil), want: "git"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				if got := runeSourceType(tc.m); got != tc.want {
					t.Fatalf("runeSourceType() = %q, want %q", got, tc.want)
				}
			})
		}
	})

	t.Run("runeEnabledStatus", func(t *testing.T) {
		t.Parallel()
		tests := []struct {
			name string
			m    *plugin.PluginManifest
			want string
		}{
			{name: "nil enabled defaults enabled", m: testRuneManifest(nil), want: "enabled"},
			{name: "explicit enabled", m: testRuneManifest(func(m *plugin.PluginManifest) { m.Enabled = boolPtrRune(true) }), want: "enabled"},
			{name: "disabled", m: testRuneManifest(func(m *plugin.PluginManifest) { m.Enabled = boolPtrRune(false) }), want: "disabled"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				if got := runeEnabledStatus(tc.m); got != tc.want {
					t.Fatalf("runeEnabledStatus() = %q, want %q", got, tc.want)
				}
			})
		}
	})

	t.Run("formatSource", func(t *testing.T) {
		t.Parallel()
		tests := []struct {
			name string
			src  *plugin.SourceInfo
			want string
		}{
			{name: "nil", src: nil, want: ""},
			{name: "type only", src: &plugin.SourceInfo{Type: "local"}, want: "local"},
			{name: "type URL and ref", src: &plugin.SourceInfo{Type: "git", URL: "https://example.test/demo.git", Ref: "main"}, want: "git https://example.test/demo.git @main"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				if got := formatSource(tc.src); got != tc.want {
					t.Fatalf("formatSource() = %q, want %q", got, tc.want)
				}
			})
		}
	})

	t.Run("formatPlatforms", func(t *testing.T) {
		t.Parallel()
		tests := []struct {
			name      string
			platforms []plugin.Platform
			want      string
		}{
			{name: "empty", platforms: nil, want: ""},
			{name: "single", platforms: []plugin.Platform{{OS: "linux", Arch: "amd64"}}, want: "linux/amd64"},
			{name: "multiple", platforms: []plugin.Platform{{OS: "linux", Arch: "amd64"}, {OS: "darwin", Arch: "arm64"}}, want: "linux/amd64, darwin/arm64"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				if got := formatPlatforms(tc.platforms); got != tc.want {
					t.Fatalf("formatPlatforms() = %q, want %q", got, tc.want)
				}
			})
		}
	})

	t.Run("runeCommand", func(t *testing.T) {
		t.Parallel()
		tests := []struct {
			name string
			m    *plugin.PluginManifest
			want string
		}{
			{name: "top level", m: testRuneManifest(nil), want: "demo-rune"},
			{name: "parent command", m: testRuneManifest(func(m *plugin.PluginManifest) { m.Parent = "repo" }), want: "repo demo-rune"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				if got := runeCommand(tc.m); got != tc.want {
					t.Fatalf("runeCommand() = %q, want %q", got, tc.want)
				}
			})
		}
	})
}

func TestPrintRunesJSON(t *testing.T) {
	out := captureStdoutRune(t, func() {
		if err := printRunesJSON(os.Stdout, []*plugin.DiscoveredPlugin{testDiscoveredRune()}); err != nil {
			t.Fatalf("printRunesJSON() error: %v", err)
		}
	})

	var entries []runeEntry
	if err := json.Unmarshal([]byte(out), &entries); err != nil {
		t.Fatalf("printRunesJSON() invalid JSON: %v\n%s", err, out)
	}
	if len(entries) != 1 {
		t.Fatalf("printRunesJSON() entries = %d, want 1", len(entries))
	}
	if entries[0].Name != "demo-rune" || entries[0].SourceType != "git" {
		t.Fatalf("printRunesJSON() entry = %+v, want demo-rune git", entries[0])
	}
}

func TestPrintRunesTable(t *testing.T) {
	out := captureStdoutRune(t, func() {
		if err := printRunesTable(os.Stdout, []*plugin.DiscoveredPlugin{testDiscoveredRune()}); err != nil {
			t.Fatalf("printRunesTable() error: %v", err)
		}
	})

	for _, want := range []string{"NAME", "demo-rune", "https://example.test/demo.git"} {
		if !strings.Contains(out, want) {
			t.Fatalf("printRunesTable() missing %q in %q", want, out)
		}
	}
}

func TestPrintRuneInfo(t *testing.T) {
	out := captureStdoutRune(t, func() {
		printRuneInfo(os.Stdout, testRuneManifest(func(m *plugin.PluginManifest) {
			m.Parent = "repo"
		}), "/runes/demo-rune")
	})

	for _, want := range []string{"Name:", "demo-rune", "Usage:", "arc repo demo-rune", "Subcommands:", "* scan", "Examples:"} {
		if !strings.Contains(out, want) {
			t.Fatalf("printRuneInfo() missing %q in %q", want, out)
		}
	}
}

func TestPrintRuneSectionsSkipEmpty(t *testing.T) {
	tests := []struct {
		name string
		fn   func()
	}{
		{name: "subcommands", fn: func() { printRuneSubcommands(os.Stdout, nil) }},
		{name: "examples", fn: func() { printRuneExamples(os.Stdout, nil) }},
		{name: "field", fn: func() { printField(os.Stdout, "Empty", "") }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out := captureStdoutRune(t, tc.fn)
			if out != "" {
				t.Fatalf("%s printed %q, want empty output", tc.name, out)
			}
		})
	}
}

func TestPrintRuneFields(t *testing.T) {
	out := captureStdoutRune(t, func() {
		printRuneFields(os.Stdout, testRuneManifest(func(m *plugin.PluginManifest) {
			m.Enabled = boolPtrRune(false)
		}), "/runes/demo-rune")
	})

	for _, want := range []string{"Status:            disabled", "Platforms:         linux/amd64, darwin/arm64", "Installed at:      /runes/demo-rune"} {
		if !strings.Contains(out, want) {
			t.Fatalf("printRuneFields() missing %q in %q", want, out)
		}
	}
}

func TestPrintRuneSubcommands(t *testing.T) {
	out := captureStdoutRune(t, func() {
		printRuneSubcommands(os.Stdout, []plugin.Subcommand{
			{Name: "scan", Description: "Scan things", Default: true},
			{Name: "show", Description: "Show things"},
		})
	})

	for _, want := range []string{"Subcommands:", "* scan", "show"} {
		if !strings.Contains(out, want) {
			t.Fatalf("printRuneSubcommands() missing %q in %q", want, out)
		}
	}
}

func TestPrintRuneExamples(t *testing.T) {
	out := captureStdoutRune(t, func() {
		printRuneExamples(os.Stdout, []string{"arc demo-rune scan", "arc demo-rune show"})
	})

	for _, want := range []string{"Examples:", "arc demo-rune scan", "arc demo-rune show"} {
		if !strings.Contains(out, want) {
			t.Fatalf("printRuneExamples() missing %q in %q", want, out)
		}
	}
}

func TestPrintField(t *testing.T) {
	out := captureStdoutRune(t, func() {
		printField(os.Stdout, "Name", "demo-rune")
	})

	if !strings.Contains(out, "Name:              demo-rune") {
		t.Fatalf("printField() = %q, want name field", out)
	}
}

func TestPrintUpdateResult(t *testing.T) {
	tests := []struct {
		name   string
		result *plugin.UpdateResult
		want   string
	}{
		{name: "skipped", result: &plugin.UpdateResult{Name: "demo-rune", Skipped: true}, want: "skipped (no updatable source)"},
		{name: "up to date", result: &plugin.UpdateResult{Name: "demo-rune", OldVersion: "1.2.3", UpToDate: true}, want: "already up-to-date (v1.2.3)"},
		{name: "updated", result: &plugin.UpdateResult{Name: "demo-rune", OldVersion: "1.2.3", NewVersion: "1.2.4"}, want: "updated v1.2.3 → v1.2.4"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out := captureStdoutRune(t, func() {
				printUpdateResult(os.Stdout, tc.result)
			})
			if !strings.Contains(out, tc.want) {
				t.Fatalf("printUpdateResult() missing %q in %q", tc.want, out)
			}
		})
	}
}

func TestShowRuneInfo(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	runeDir := filepath.Join(config.RunesDir(), "demo-rune")
	if err := os.MkdirAll(runeDir, 0755); err != nil {
		t.Fatalf("creating rune dir: %v", err)
	}
	if err := plugintest.WriteManifest(filepath.Join(runeDir, plugin.ManifestFileName), testRuneManifest(nil)); err != nil {
		t.Fatalf("writing manifest: %v", err)
	}

	var out strings.Builder
	cmd := &cobra.Command{}
	cmd.SetOut(&out)
	if err := showRuneInfo(cmd, "demo-rune"); err != nil {
		t.Fatalf("showRuneInfo() error: %v", err)
	}

	for _, want := range []string{"Name:", "demo-rune", "Installed at:", runeDir} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("showRuneInfo() missing %q in %q", want, out.String())
		}
	}
}
