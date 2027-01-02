package config

// JobsConfig holds the settings of the background jobs.
type JobsConfig struct {
	// Enabled has work run in background jobs where pueue is installed. Off, it
	// runs as it does without pueue. Absent means on.
	Enabled *bool `yaml:"enabled,omitempty" json:"enabled,omitempty"`
}

// IsEnabled returns whether work is to run in background jobs (defaults to true).
func (j JobsConfig) IsEnabled() bool { return j.Enabled == nil || *j.Enabled }
