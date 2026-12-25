package plugin

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

const (
	// AspectManifestFileName is the expected aspect manifest filename.
	AspectManifestFileName = "aspect.yaml"
)

// Valid aspect types.
const (
	AspectTypeDetailPane      = "detail-pane"
	AspectTypeDashboardWidget = "dashboard-widget"
	AspectTypeAnimationLayer  = "animation-layer"
	AspectTypeTheme           = "theme"
	AspectTypeFullPage        = "full-page"
)

// AspectManifest represents the contents of an aspect.yaml file.
type AspectManifest struct {
	APIVersion       string      `yaml:"apiVersion"        json:"apiVersion"`
	Name             string      `yaml:"name"              json:"name"`
	Version          string      `yaml:"version"           json:"version"`
	ShortDescription string      `yaml:"shortDescription"  json:"shortDescription"`
	LongDescription  string      `yaml:"longDescription,omitempty"  json:"longDescription,omitempty"`
	Author           string      `yaml:"author,omitempty"  json:"author,omitempty"`
	Homepage         string      `yaml:"homepage,omitempty" json:"homepage,omitempty"`
	Enabled          *bool       `yaml:"enabled,omitempty" json:"enabled,omitempty"`
	Type             string      `yaml:"type"              json:"type"`
	Entrypoint       string      `yaml:"entrypoint"        json:"entrypoint"`
	Condition        string      `yaml:"condition,omitempty" json:"condition,omitempty"`
	Tabs             []AspectTab `yaml:"tabs,omitempty"    json:"tabs,omitempty"`
	Source           *SourceInfo `yaml:"source,omitempty"  json:"source,omitempty"`
	Hooks            *Hooks      `yaml:"hooks,omitempty"   json:"hooks,omitempty"`
	Examples         []string    `yaml:"examples,omitempty" json:"examples,omitempty"`
}

// AspectTab describes a tab contributed by a detail-pane aspect.
type AspectTab struct {
	ID    string `yaml:"id"             json:"id"`
	Label string `yaml:"label"          json:"label"`
	Icon  string `yaml:"icon,omitempty" json:"icon,omitempty"`
}

// ParseAspectManifest reads an aspect manifest from the given path and validates it.
func ParseAspectManifest(path string) (*AspectManifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading aspect manifest %s: %w", path, err)
	}

	var m AspectManifest
	if err := yaml.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parsing aspect manifest %s: %w", path, err)
	}

	if err := m.Validate(); err != nil {
		return nil, err
	}

	return &m, nil
}

// Validate checks that all required aspect manifest fields are present and valid.
func (m *AspectManifest) Validate() error {
	if m.APIVersion == "" {
		return fmt.Errorf("aspect manifest missing required field: apiVersion")
	}
	if m.APIVersion != SupportedAPIVersion {
		return fmt.Errorf("unsupported apiVersion %q, expected %q", m.APIVersion, SupportedAPIVersion)
	}
	if m.Name == "" {
		return fmt.Errorf("aspect manifest missing required field: name")
	}
	if err := validatePluginName(m.Name); err != nil {
		return fmt.Errorf("aspect manifest: %w", err)
	}
	if m.Version == "" {
		return fmt.Errorf("aspect manifest missing required field: version")
	}
	if m.ShortDescription == "" {
		return fmt.Errorf("aspect manifest missing required field: shortDescription")
	}
	if m.Type == "" {
		return fmt.Errorf("aspect manifest missing required field: type")
	}
	if !isValidAspectType(m.Type) {
		return fmt.Errorf("invalid aspect type %q", m.Type)
	}
	if entry := m.externalEntrypoint(); entry != "" {
		if err := checkLocalPath(entry); err != nil {
			return fmt.Errorf("aspect manifest entrypoint: %w", err)
		}
	}
	return nil
}

// externalEntrypoint returns the entrypoint file named by the manifest, or "" if
// there is none. "inline" marks UI that is built into the main application.
func (m *AspectManifest) externalEntrypoint() string {
	if m.Entrypoint == "inline" {
		return ""
	}
	return m.Entrypoint
}

// IsEnabled returns whether the aspect is enabled.
func (m *AspectManifest) IsEnabled() bool {
	return m.Enabled == nil || *m.Enabled
}

func isValidAspectType(t string) bool {
	switch t {
	case AspectTypeDetailPane, AspectTypeDashboardWidget, AspectTypeAnimationLayer, AspectTypeTheme, AspectTypeFullPage:
		return true
	}
	return false
}

// SetAspectEnabled sets the aspect's enabled state and persists it to disk.
func SetAspectEnabled(aspectDir, name string, enabled bool) error {
	path, err := resolvePluginPath(aspectDir, name)
	if err != nil {
		return err
	}
	return setManifestEnabled(filepath.Join(path, AspectManifestFileName), fmt.Sprintf("aspect %q", name), enabled)
}
