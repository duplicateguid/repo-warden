package config

import (
	"os"
	"path/filepath"
	"testing"

	"udit.ca/arcanum/internal/notification"
)

// These tests cover the seam where the notification preference migrations
// actually run for real users: config.LoadFrom. The unit tests in
// internal/notification build Preferences values directly, so they all start
// with SchemaVersion 0 and never exercise the interaction with LoadFrom's
// DefaultPreferences() seed -- which is precisely where a migration can be
// silently skipped.

func loadFromYAML(t *testing.T, body string) *Config {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	cfg.NotificationPrefs.Normalize()
	return cfg
}

// A config file predating schema_version must still be migrated. LoadFrom seeds
// the struct with DefaultPreferences(), which carries the current stamp, so
// without explicitly clearing it the file would inherit a version it never
// claimed and every migration would be skipped.
func TestLoadFromMigratesSuccessFloor(t *testing.T) {
	cfg := loadFromYAML(t, `
notification_preferences:
  enabled: true
  categories:
    refresh:   { enabled: true, min_severity: success }
    security:  { enabled: true, min_severity: warning }
    command:   { enabled: true, min_severity: info }
`)

	prefs := cfg.NotificationPrefs

	// success floor -> warning + success on
	if got := prefs.Categories[notification.CategoryRefresh]; got.MinSeverity != notification.SeverityWarning || !got.IncludeSuccess {
		t.Errorf("refresh = %+v, want MinSeverity=warning IncludeSuccess=true", got)
	}
	// warning floor -> warning + success off
	if got := prefs.Categories[notification.CategorySecurity]; got.MinSeverity != notification.SeverityWarning || got.IncludeSuccess {
		t.Errorf("security = %+v, want MinSeverity=warning IncludeSuccess=false", got)
	}
	// info floor -> info + success on
	if got := prefs.Categories[notification.CategoryCommand]; got.MinSeverity != notification.SeverityInfo || !got.IncludeSuccess {
		t.Errorf("command = %+v, want MinSeverity=info IncludeSuccess=true", got)
	}

	if prefs.SchemaVersion != notification.CurrentSchemaVersion {
		t.Errorf("SchemaVersion = %d, want %d", prefs.SchemaVersion, notification.CurrentSchemaVersion)
	}
}

// The most common legacy shape: a single global floor and no category map at
// all. migrateLegacy seeds categories from DefaultCategoryPreferences (where
// IncludeSuccess is true) and then overwrites only the floor, so the success
// pass must actively clear the flag for floors that used to exclude success.
func TestLoadFromMigratesLegacyGlobalFloor(t *testing.T) {
	tests := []struct {
		name           string
		globalSeverity string
		wantFloor      notification.Severity
		wantSuccess    bool
	}{
		{"global info", "info", notification.SeverityInfo, true},
		{"global success", "success", notification.SeverityWarning, true},
		{"global warning", "warning", notification.SeverityWarning, false},
		{"global error", "error", notification.SeverityError, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := loadFromYAML(t, `
notification_preferences:
  enabled: true
  min_severity: `+tt.globalSeverity+`
`)
			prefs := cfg.NotificationPrefs
			for _, c := range notification.AllCategories() {
				got := prefs.Categories[c]
				if got.MinSeverity != tt.wantFloor {
					t.Errorf("category %q: MinSeverity = %q, want %q", c, got.MinSeverity, tt.wantFloor)
				}
				if got.IncludeSuccess != tt.wantSuccess {
					t.Errorf("category %q: IncludeSuccess = %v, want %v", c, got.IncludeSuccess, tt.wantSuccess)
				}
			}

			// The migrated config must deliver exactly what the old global
			// ladder (info < success < warning < error) delivered.
			oldRank := map[string]int{"info": 0, "success": 1, "warning": 2, "error": 3}
			for _, sev := range []notification.Severity{
				notification.SeverityInfo, notification.SeveritySuccess,
				notification.SeverityWarning, notification.SeverityError,
			} {
				want := oldRank[string(sev)] >= oldRank[tt.globalSeverity]
				got := prefs.ShouldDeliver(notification.New(notification.EventCommandComplete, sev, "t"))
				if got != want {
					t.Errorf("severity %q: ShouldDeliver = %v, want %v", sev, got, want)
				}
			}
		})
	}
}

// A config already on the current schema must not be re-migrated: doing so
// would force IncludeSuccess back on and destroy the combination the two-axis
// model exists to make expressible.
func TestLoadFromPreservesExplicitSuccessOptOut(t *testing.T) {
	cfg := loadFromYAML(t, `
notification_preferences:
  schema_version: 1
  enabled: true
  categories:
    refresh: { enabled: true, min_severity: info, include_success: false }
`)

	got := cfg.NotificationPrefs.Categories[notification.CategoryRefresh]
	if got.IncludeSuccess {
		t.Fatal("IncludeSuccess was forced back on, discarding the user's opt-out")
	}
	if got.MinSeverity != notification.SeverityInfo {
		t.Errorf("MinSeverity = %q, want info", got.MinSeverity)
	}
}

// A brand-new install has no file at all and must come back stamped, so the
// migrations never run against defaults.
func TestLoadFromFreshInstallIsStamped(t *testing.T) {
	cfg, err := LoadFrom(filepath.Join(t.TempDir(), "does-not-exist.yaml"))
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if cfg.NotificationPrefs.SchemaVersion != notification.CurrentSchemaVersion {
		t.Errorf("SchemaVersion = %d, want %d",
			cfg.NotificationPrefs.SchemaVersion, notification.CurrentSchemaVersion)
	}
	for _, c := range notification.AllCategories() {
		if !cfg.NotificationPrefs.Categories[c].IncludeSuccess {
			t.Errorf("category %q: IncludeSuccess = false, want true on a fresh install", c)
		}
	}
}
