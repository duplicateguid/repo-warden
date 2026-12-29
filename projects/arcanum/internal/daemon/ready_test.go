package daemon

import (
	"errors"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/health"
)

func TestAwaitServiceReady(t *testing.T) {
	tests := []struct {
		name    string
		active  bool
		healthy bool
		want    bool
	}{
		{name: "active and serving", active: true, healthy: true, want: true},
		{name: "active but never answers", active: true},
		{name: "not even running", healthy: true},
		{name: "neither"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stubDaemonDeps(t)
			isActiveFn = func() bool { return tc.active }
			probed := false
			healthyFn = func() bool { probed = true; return tc.healthy }

			if got := awaitServiceReady(); got != tc.want {
				t.Errorf("awaitServiceReady() = %v, want %v", got, tc.want)
			}
			if !tc.active && probed {
				t.Error("health endpoint probed for a unit that is not even active")
			}
		})
	}
}

// TestIsServingProbesTheConfiguredAddress proves the readiness verdict comes
// from the daemon's own health endpoint on the address it is configured to
// serve, and that an unreadable config counts as not ready.
func TestIsServingProbesTheConfiguredAddress(t *testing.T) {
	tests := []struct {
		name      string
		loadErr   error
		probeOK   bool
		wantURL   string
		wantReady bool
	}{
		{
			name: "healthy daemon", probeOK: true,
			wantURL: "http://localhost:8420", wantReady: true,
		},
		{name: "nothing answers", wantURL: "http://localhost:8420"},
		{name: "config cannot be read", loadErr: errStub},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			savedLoad, savedProbe := loadConfigFn, healthProbeFn
			t.Cleanup(func() { loadConfigFn, healthProbeFn = savedLoad, savedProbe })

			loadConfigFn = func() (*config.Config, error) {
				if tc.loadErr != nil {
					return nil, tc.loadErr
				}
				tlsOff := false
				return &config.Config{
					ServerPort: 8420,
					TLS:        config.TLSConfig{Enabled: &tlsOff},
				}, nil
			}
			var gotURL string
			healthProbeFn = func(cfg *config.Config) bool {
				gotURL = health.LocalBaseURL(cfg)
				return tc.probeOK
			}

			if got := isServingImpl(); got != tc.wantReady {
				t.Errorf("isServingImpl() = %v, want %v", got, tc.wantReady)
			}
			if gotURL != tc.wantURL {
				t.Errorf("probed URL = %q, want %q", gotURL, tc.wantURL)
			}
		})
	}
}

func TestInstallRestoresLegacyWhenServiceNeverBecomesReady(t *testing.T) {
	stubDaemonDeps(t)
	fileExistsFn = func(p string) bool { return p == legacySystemUnitPath }
	healthyFn = func() bool { return false }
	var sudoVerbs []string
	runSudoFn = func(args ...string) error {
		sudoVerbs = append(sudoVerbs, args[1])
		return nil
	}

	migration, err := Install()
	if !errors.Is(err, ErrServiceNotReady) {
		t.Fatalf("Install() error = %v, want ErrServiceNotReady", err)
	}
	if migration == nil {
		t.Fatal("Install() migration = nil, want the migration result alongside the error")
	}
	if !migration.LegacyRestored {
		t.Error("LegacyRestored = false, want the legacy service brought back")
	}
	if migration.Removed {
		t.Error("Removed = true, want the legacy unit kept when the new service never became ready")
	}
	want := []string{"disable", "stop", "enable", "start"}
	if strings.Join(sudoVerbs, ",") != strings.Join(want, ",") {
		t.Errorf("sudo verbs = %v, want %v", sudoVerbs, want)
	}
}

// TestInstallRollsBackTheStagedUnitOnFailure proves no failed install can leave
// an enabled user unit behind: default.target would otherwise start it at the
// next login while the legacy system daemon is still running, and the two would
// fight over the same port.
func TestInstallRollsBackTheStagedUnitOnFailure(t *testing.T) {
	tests := []struct {
		name    string
		setup   func()
		wantErr error
	}{
		{
			name: "legacy service could not be stopped",
			setup: func() {
				runSudoFn = func(...string) error { return errStub }
			},
			wantErr: ErrLegacyServiceRunning,
		},
		{
			name:    "start failed",
			setup:   func() { systemctlFn = failingSystemctl("start") },
			wantErr: nil,
		},
		{
			name:    "service never became ready",
			setup:   func() { healthyFn = func() bool { return false } },
			wantErr: ErrServiceNotReady,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stubDaemonDeps(t)
			fileExistsFn = func(p string) bool { return p == legacySystemUnitPath }
			tc.setup()
			// Wrap whatever the case installed so the verbs are recorded
			// without changing its behaviour.
			var verbs []string
			inner := systemctlFn
			systemctlFn = func(args ...string) error {
				verbs = append(verbs, args[0])
				return inner(args...)
			}

			_, err := Install()
			if err == nil {
				t.Fatal("Install() error = nil, want a failure")
			}
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Fatalf("Install() error = %v, want %v", err, tc.wantErr)
			}
			if strings.Count(strings.Join(verbs, ","), "disable") == 0 {
				t.Errorf("systemctl verbs = %v, want the staged unit disabled", verbs)
			}
		})
	}
}
