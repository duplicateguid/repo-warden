package config

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"time"

	"gopkg.in/yaml.v3"
	"udit.ca/arcanum/internal/atomicfile"
)

// ErrLoadFmt is the format string used when config loading fails.
const ErrLoadFmt = "loading config: %w"

// ErrBlankConfig reports a config file that exists but holds nothing yet, as
// one caught while another program is rewriting it.
var ErrBlankConfig = errors.New("config file is empty")

func Load() (*Config, error) {
	return LoadFrom(defaultConfigPath())
}

func LoadFrom(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return defaultConfig(), nil
		}
		return nil, err
	}
	return parse(data)
}

// Reload re-reads the config file of a running process. See ReloadFrom.
func Reload() (*Config, error) {
	return ReloadFrom(defaultConfigPath())
}

// ReloadFrom is LoadFrom for a process that already holds a config: a missing
// or blank file is an error, because answering it with the defaults would
// replace the live settings with them.
func ReloadFrom(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, ErrBlankConfig
	}
	return parse(data)
}

// parse applies the contents of a config file on top of the defaults.
func parse(data []byte) (*Config, error) {
	cfg := defaultConfig()
	clearSeededNotificationPrefs(cfg)
	clearSeededSkin(cfg)

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, err
	}
	useEmptyLists(cfg) // a file may say null

	if cfg.ServerPort == 0 {
		cfg.ServerPort = DefaultServerPort
	}

	if cfg.ZellijReapMinAgeMinutes == 0 {
		cfg.ZellijReapMinAgeMinutes = DefaultZellijReapMinAgeMinutes
	}

	cfg.PRLayout = NormalizePRLayout(cfg.PRLayout)
	cfg.Appearance.Skin = NormalizeSkin(cfg.Appearance.Skin, cfg.Appearance.CardStyle)

	if cfg.Copilot.Model == "" {
		cfg.Copilot.Model = DefaultCopilotModel
	}
	cfg.AgentCLI = string(cfg.GetAgentCLI())
	if cfg.Claude.Model == "" {
		cfg.Claude.Model = DefaultClaudeModel
	}
	cfg.Instructions = cfg.Instructions.Normalized()

	return cfg, nil
}

// clearSeededNotificationPrefs prevents the default schema version from hiding
// migrations needed by an older config file. Categories remain seeded so legacy
// global settings can be promoted onto them.
func clearSeededNotificationPrefs(cfg *Config) {
	cfg.NotificationPrefs.SchemaVersion = 0
}

// clearSeededSkin lets the file say whether it names a skin, so that the default
// does not outrank the card_style of a config written before skins.
func clearSeededSkin(cfg *Config) {
	cfg.Appearance.Skin = ""
}

func Save(cfg *Config) error {
	return SaveTo(cfg, defaultConfigPath())
}

func SaveTo(cfg *Config, path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}

	return atomicfile.Update(path, data, 0o644)
}

// ModTime reports when the config file was last written, or the zero time
// when it does not exist. The daemon uses it to notice edits made behind its
// back, such as `arc scan` run from a terminal.
func ModTime() time.Time {
	info, err := os.Stat(defaultConfigPath())
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}
