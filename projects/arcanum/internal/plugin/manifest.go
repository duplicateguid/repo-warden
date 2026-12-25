package plugin

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	// ManifestFileName is the expected rune manifest filename.
	ManifestFileName = "rune.yaml"
	// SupportedAPIVersion is the current manifest schema version.
	SupportedAPIVersion = "arcanum.dev/v1"
)

// PluginManifest represents the contents of a rune.yaml file.
type PluginManifest struct {
	APIVersion        string       `yaml:"apiVersion"`
	Name              string       `yaml:"name"`
	Version           string       `yaml:"version"`
	ShortDescription  string       `yaml:"shortDescription"`
	LongDescription   string       `yaml:"longDescription,omitempty"`
	Command           string       `yaml:"command"`
	Enabled           *bool        `yaml:"enabled,omitempty"` // nil or absent = true
	Author            string       `yaml:"author,omitempty"`
	Homepage          string       `yaml:"homepage,omitempty"`
	MinArcanumVersion string       `yaml:"minArcanumVersion,omitempty"`
	Parent            string       `yaml:"parent,omitempty"` // register under this built-in command
	Examples          []string     `yaml:"examples"`
	Platforms         []Platform   `yaml:"platforms,omitempty"`
	Subcommands       []Subcommand `yaml:"subcommands,omitempty"`
	Source            *SourceInfo  `yaml:"source,omitempty"`
	Hooks             *Hooks       `yaml:"hooks,omitempty"`
}

// Subcommand describes a named sub-action exposed by a rune plugin.
// When subcommands are declared, arcanum registers each one as a
// real Cobra child command so shell completion works natively.
type Subcommand struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	Default     bool   `yaml:"default,omitempty"` // run when parent invoked with no args
}

// Platform describes a platform-specific command override.
type Platform struct {
	OS      string `yaml:"os"`
	Arch    string `yaml:"arch"`
	Command string `yaml:"command,omitempty"`
}

// SourceInfo records where a plugin was installed from.
type SourceInfo struct {
	Type      string `yaml:"type"`                 // "git", "release", "local"
	URL       string `yaml:"url,omitempty"`        // git/release URL
	Ref       string `yaml:"ref,omitempty"`        // git branch/tag
	AssetName string `yaml:"asset-name,omitempty"` // release asset filename
	LocalPath string `yaml:"local-path,omitempty"` // absolute path for local installs
	Path      string `yaml:"path,omitempty"`       // repository subdirectory for git installs
}

// Hooks defines optional shell commands to run on lifecycle events.
type Hooks struct {
	Install string `yaml:"install,omitempty"`
	Update  string `yaml:"update,omitempty"`
}

// ParseManifest reads a rune manifest from the given path and validates it.
func ParseManifest(path string) (*PluginManifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading manifest %s: %w", path, err)
	}

	var m PluginManifest
	if err := yaml.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parsing manifest %s: %w", path, err)
	}

	if err := m.Validate(); err != nil {
		return nil, err
	}

	return &m, nil
}

// Validate checks that all required manifest fields are present and valid.
func (m *PluginManifest) Validate() error {
	if err := validateRequiredFields(m); err != nil {
		return err
	}

	if m.APIVersion != SupportedAPIVersion {
		return fmt.Errorf("unsupported apiVersion %q, expected %q", m.APIVersion, SupportedAPIVersion)
	}

	if err := checkHostVersion(m.Name, m.MinArcanumVersion); err != nil {
		return err
	}

	if err := validateSubcommands(m.Subcommands); err != nil {
		return err
	}

	if err := validateExamples(m.Examples); err != nil {
		return err
	}

	return nil
}

func validateRequiredFields(m *PluginManifest) error {
	if m.APIVersion == "" {
		return fmt.Errorf("plugin manifest missing required field: apiVersion")
	}
	if m.Name == "" {
		return fmt.Errorf("plugin manifest missing required field: name")
	}
	if err := validatePluginName(m.Name); err != nil {
		return fmt.Errorf("plugin manifest: %w", err)
	}
	if m.Version == "" {
		return fmt.Errorf("plugin manifest missing required field: version")
	}
	if m.ShortDescription == "" {
		return fmt.Errorf("plugin manifest missing required field: shortDescription")
	}
	if m.Command == "" {
		return fmt.Errorf("plugin manifest missing required field: command")
	}
	return nil
}

func validateSubcommands(subs []Subcommand) error {
	seen := make(map[string]bool, len(subs))
	defaultCount := 0
	for _, s := range subs {
		if s.Name == "" {
			return fmt.Errorf("subcommand missing required field: name")
		}
		if s.Description == "" {
			return fmt.Errorf("subcommand %q missing required field: description", s.Name)
		}
		if seen[s.Name] {
			return fmt.Errorf("duplicate subcommand name: %q", s.Name)
		}
		seen[s.Name] = true
		if s.Default {
			defaultCount++
		}
	}
	if defaultCount > 1 {
		return fmt.Errorf("at most one subcommand may be marked as default")
	}
	return nil
}

func validateExamples(examples []string) error {
	if len(examples) == 0 {
		return fmt.Errorf("plugin manifest missing required field: examples (at least one usage example)")
	}
	for i, ex := range examples {
		if ex == "" {
			return fmt.Errorf("examples[%d] must not be empty", i)
		}
	}
	return nil
}

// DefaultSubcommand returns the subcommand marked as default, or nil.
func (m *PluginManifest) DefaultSubcommand() *Subcommand {
	for i := range m.Subcommands {
		if m.Subcommands[i].Default {
			return &m.Subcommands[i]
		}
	}
	return nil
}

// IsEnabled returns whether the plugin is enabled.
// A nil or absent Enabled field is treated as true (opt-out model).
func (m *PluginManifest) IsEnabled() bool {
	return m.Enabled == nil || *m.Enabled
}

// SetEnabled sets the plugin's enabled state and persists it to disk.
// Uses yaml.Node round-trip to preserve comments and formatting.
func SetEnabled(pluginDir, name string, enabled bool) error {
	path, err := resolvePluginPath(pluginDir, name)
	if err != nil {
		return err
	}
	return setManifestEnabled(filepath.Join(path, ManifestFileName), fmt.Sprintf("plugin %q", name), enabled)
}

// ResolveCommand determines the executable path for the plugin in the given directory.
func (m *PluginManifest) ResolveCommand(pluginDir string) (string, error) {
	cmd, err := m.resolveCommandName()
	if err != nil {
		return "", err
	}

	resolved := filepath.Join(pluginDir, cmd)

	cleanResolved := filepath.Clean(resolved)
	cleanPluginDir := filepath.Clean(pluginDir)
	if !strings.HasPrefix(cleanResolved, cleanPluginDir+string(filepath.Separator)) && cleanResolved != cleanPluginDir {
		return "", fmt.Errorf("command path %q escapes plugin directory", cmd)
	}

	if err := checkExecutable(resolved); err != nil {
		return "", err
	}

	abs, err := filepath.Abs(resolved)
	if err != nil {
		return "", fmt.Errorf("resolving absolute path: %w", err)
	}

	return abs, nil
}

func (m *PluginManifest) resolveCommandName() (string, error) {
	if len(m.Platforms) == 0 {
		return m.Command, nil
	}

	for _, p := range m.Platforms {
		if p.OS == runtime.GOOS && p.Arch == runtime.GOARCH {
			if p.Command != "" {
				return p.Command, nil
			}
			return m.Command, nil
		}
	}

	return "", fmt.Errorf("plugin does not support %s/%s", runtime.GOOS, runtime.GOARCH)
}

func checkExecutable(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("command not found: %w", err)
	}

	if !info.Mode().IsRegular() {
		return fmt.Errorf("command %s is not a regular file", path)
	}

	if runtime.GOOS != "windows" && info.Mode()&0111 == 0 {
		return fmt.Errorf("command %s is not executable", path)
	}

	return nil
}

// LoadRune reads the manifest of the installed rune called name and returns it
// with the rune's directory.
func LoadRune(pluginDir, name string) (*PluginManifest, string, error) {
	dir, err := resolvePluginPath(pluginDir, name)
	if err != nil {
		return nil, "", err
	}
	m, err := ParseManifest(filepath.Join(dir, ManifestFileName))
	if err != nil {
		return nil, "", err
	}
	return m, dir, nil
}

// manifestFileMode is the permission mode for rune.yaml files.
const manifestFileMode = 0644

// WriteManifest marshals a PluginManifest to YAML and writes it to the given path.
func WriteManifest(path string, m *PluginManifest) error {
	data, err := yaml.Marshal(m)
	if err != nil {
		return fmt.Errorf("marshaling manifest: %w", err)
	}

	if err := os.WriteFile(path, data, manifestFileMode); err != nil {
		return fmt.Errorf("writing manifest %s: %w", path, err)
	}

	_ = os.Chmod(path, manifestFileMode)

	return nil
}
