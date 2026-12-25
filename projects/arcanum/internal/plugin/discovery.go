package plugin

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

// logWarnFn is a package-level function variable for warning logging.
var logWarnFn = func(msg string, keyvals ...any) {
	// No-op by default; replaced via SetWarnLogger when warning logging is wanted.
}

// SetWarnLogger configures the warning logging function used for plugin discovery,
// registration and installation.
func SetWarnLogger(fn func(msg string, keyvals ...any)) {
	logWarnFn = fn
}

// ExecutionEnv holds arcanum runtime context to pass to plugins as environment variables.
type ExecutionEnv struct {
	ArcanumVersion string
	ConfigDir      string
	RepoPath       string // value for EnvRepoPath; empty when there is no repository
	Verbose        bool
}

// DiscoveredPlugin represents a validated plugin ready for execution.
type DiscoveredPlugin struct {
	Manifest   *PluginManifest
	Dir        string // absolute path to plugin directory
	BinaryPath string // resolved absolute path to executable
}

// Discover scans pluginDir for valid plugin subdirectories and returns them sorted by name.
// If pluginDir is empty or doesn't exist, it returns nil, nil.
func Discover(pluginDir string) ([]*DiscoveredPlugin, error) {
	if pluginDir == "" {
		return nil, nil
	}

	entries, err := os.ReadDir(pluginDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("reading plugin directory: %w", err)
	}

	var plugins []*DiscoveredPlugin
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		subdir := filepath.Join(pluginDir, entry.Name())
		p, discoverErr := discoverPlugin(subdir)
		if discoverErr != nil {
			warnSkippedDir(subdir, ManifestFileName, discoverErr)
			continue
		}

		plugins = append(plugins, p)
	}

	sort.Slice(plugins, func(i, j int) bool {
		return plugins[i].Manifest.Name < plugins[j].Manifest.Name
	})

	return plugins, nil
}

// warnSkippedDir reports a plugin that could not be loaded. A directory without a
// manifest is not a plugin and is ignored silently.
func warnSkippedDir(dir, manifestFile string, reason error) {
	if _, err := os.Stat(filepath.Join(dir, manifestFile)); err != nil {
		return
	}
	logWarnFn("skipping plugin that cannot be loaded", "dir", dir, "reason", reason)
}

// discoverPlugin validates a single plugin directory and returns a DiscoveredPlugin.
func discoverPlugin(dir string) (*DiscoveredPlugin, error) {
	manifestPath := filepath.Join(dir, ManifestFileName)
	if _, err := os.Stat(manifestPath); err != nil {
		return nil, fmt.Errorf("manifest not found: %w", err)
	}

	manifest, err := ParseManifest(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("invalid manifest: %w", err)
	}

	dirName := filepath.Base(dir)
	if manifest.Name != dirName {
		return nil, fmt.Errorf("manifest name %q does not match directory name %q", manifest.Name, dirName)
	}

	binaryPath, err := manifest.ResolveCommand(dir)
	if err != nil {
		return nil, fmt.Errorf("resolving command: %w", err)
	}

	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolving absolute path: %w", err)
	}

	return &DiscoveredPlugin{
		Manifest:   manifest,
		Dir:        absDir,
		BinaryPath: binaryPath,
	}, nil
}

// Register adds cobra commands for each discovered plugin to the root command
// (or to a named parent command when the manifest specifies one).
// Plugins whose names conflict with existing commands or that are disabled are skipped.
func Register(root *cobra.Command, plugins []*DiscoveredPlugin, envFn func() ExecutionEnv) {
	for _, p := range plugins {
		if !p.Manifest.IsEnabled() {
			continue
		}

		target := resolveTarget(root, p.Manifest)
		if target == nil {
			continue
		}

		if hasConflict(target, p.Manifest.Name) {
			logWarnFn("skipping plugin: conflicts with existing command",
				logKeyPlugin, p.Manifest.Name, logKeyParent, target.Name())
			continue
		}

		cmd := buildPluginCommand(p, envFn)
		target.AddCommand(cmd)
	}
}

// resolveTarget determines which cobra.Command a plugin should register under.
func resolveTarget(root *cobra.Command, m *PluginManifest) *cobra.Command {
	if m.Parent == "" {
		return root
	}

	parent := findChildCommand(root, m.Parent)
	if parent == nil {
		logWarnFn("skipping plugin: parent command not found",
			logKeyPlugin, m.Name, logKeyParent, m.Parent)
		return nil
	}

	if parent.Annotations != nil && parent.Annotations["type"] == pluginTypeValue {
		logWarnFn("skipping plugin: cannot register under another plugin",
			logKeyPlugin, m.Name, logKeyParent, m.Parent)
		return nil
	}

	return parent
}

// findChildCommand searches the direct children of root for a command with the given name.
func findChildCommand(root *cobra.Command, name string) *cobra.Command {
	for _, cmd := range root.Commands() {
		if cmd.Name() == name {
			return cmd
		}
	}
	return nil
}

// hasConflict checks whether target already has a child command with the given name.
func hasConflict(target *cobra.Command, name string) bool {
	return findChildCommand(target, name) != nil
}

// buildPluginCommand creates a cobra.Command that delegates execution to a plugin binary.
func buildPluginCommand(p *DiscoveredPlugin, envFn func() ExecutionEnv) *cobra.Command {
	desc := p.Manifest.LongDescription
	if desc == "" {
		desc = p.Manifest.ShortDescription
	}
	long := fmt.Sprintf("Version: %s", p.Manifest.Version)
	if desc != "" {
		long = fmt.Sprintf("%s\n\nVersion: %s", desc, p.Manifest.Version)
	}
	if p.Manifest.Author != "" {
		long += fmt.Sprintf("\nAuthor:  %s", p.Manifest.Author)
	}
	long += "\n\nThis command is provided by an arcanum rune plugin."

	cmd := &cobra.Command{
		Use:           p.Manifest.Name,
		Short:         fmt.Sprintf("[rune] %s", p.Manifest.ShortDescription),
		Long:          long,
		Version:       p.Manifest.Version,
		Example:       buildExampleBlock(p.Manifest.Examples),
		SilenceUsage:  true,
		SilenceErrors: true,
		Annotations:   map[string]string{"type": pluginTypeValue},
	}

	if len(p.Manifest.Subcommands) > 0 {
		addPluginSubcommands(cmd, p, envFn)
	} else {
		cmd.DisableFlagParsing = true
		cmd.RunE = func(_ *cobra.Command, args []string) error {
			return Execute(p, args, envFn())
		}
	}

	return cmd
}

// buildExampleBlock joins examples into a single string for cobra's Example field.
func buildExampleBlock(examples []string) string {
	if len(examples) == 0 {
		return ""
	}
	var b strings.Builder
	for i, ex := range examples {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString("  ")
		b.WriteString(ex)
	}
	return b.String()
}

// addPluginSubcommands registers each declared subcommand as a real Cobra
// child command so that shell completion works natively.
func addPluginSubcommands(parent *cobra.Command, p *DiscoveredPlugin, envFn func() ExecutionEnv) {
	for _, sub := range p.Manifest.Subcommands {
		child := buildSubcommand(sub, p, envFn)
		parent.AddCommand(child)
	}

	if def := p.Manifest.DefaultSubcommand(); def != nil {
		defaultName := def.Name
		parent.DisableFlagParsing = true
		parent.RunE = func(_ *cobra.Command, args []string) error {
			return Execute(p, append([]string{defaultName}, args...), envFn())
		}
	}
}

// buildSubcommand creates a single Cobra child command for a plugin subcommand.
func buildSubcommand(sub Subcommand, p *DiscoveredPlugin, envFn func() ExecutionEnv) *cobra.Command {
	subName := sub.Name
	cmd := &cobra.Command{
		Use:                subName,
		Short:              sub.Description,
		DisableFlagParsing: true,
		SilenceUsage:       true,
		SilenceErrors:      true,
		Annotations:        map[string]string{"type": pluginTypeValue},
		RunE: func(_ *cobra.Command, args []string) error {
			return Execute(p, append([]string{subName}, args...), envFn())
		},
	}

	return cmd
}

// DiscoverAndRegister is a convenience function that discovers plugins and registers
// them as subcommands. It logs errors as warnings and never returns an error,
// because plugin issues should not crash arcanum.
func DiscoverAndRegister(root *cobra.Command, pluginDir string, envFn func() ExecutionEnv) {
	plugins, err := Discover(pluginDir)
	if err != nil {
		logWarnFn("plugin discovery failed", "error", err)
		return
	}

	Register(root, plugins, envFn)
}
