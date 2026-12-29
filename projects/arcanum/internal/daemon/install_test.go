package daemon

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStageUserServiceSuccess(t *testing.T) {
	home := stubDaemonDeps(t)

	var calls [][]string
	systemctlFn = func(args ...string) error {
		calls = append(calls, args)
		return nil
	}

	if err := stageUserService(home); err != nil {
		t.Fatalf("stageUserService() unexpected error: %v", err)
	}

	unit, err := os.ReadFile(UnitPath(home))
	if err != nil {
		t.Fatalf("reading unit file: %v", err)
	}
	if !strings.Contains(string(unit), "ExecStart="+filepath.Join(home, "bin", "arc")) {
		t.Errorf("unit missing ExecStart with resolved binary: %s", unit)
	}
	if len(calls) != 2 {
		t.Fatalf("systemctl calls = %d, want 2 (%v)", len(calls), calls)
	}
	// Staging must not start the service: the legacy one may still hold the
	// port, and starting is the last step of Install.
	wantVerbs := []string{"daemon-reload", "enable"}
	for i, want := range wantVerbs {
		if calls[i][0] != want {
			t.Errorf("call %d = %v, want verb %q", i, calls[i], want)
		}
	}
}

func TestStageUserServiceFailures(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(t *testing.T)
		wantErr string
	}{
		{
			name:    "binary path fails",
			setup:   func(*testing.T) { osExecutable = func() (string, error) { return "", errStub } },
			wantErr: "determining binary path",
		},
		{
			name:    "log dir fails",
			setup:   func(*testing.T) { mkdirAllFn = func(string, os.FileMode) error { return errStub } },
			wantErr: "creating log directory",
		},
		{
			name: "env capture fails",
			setup: func(*testing.T) {
				writeFileFn = func(string, []byte, os.FileMode) error { return errStub }
			},
			wantErr: "capturing environment",
		},
		{
			name: "daemon-reload fails",
			setup: func(*testing.T) {
				systemctlFn = failingSystemctl("daemon-reload")
			},
			wantErr: "reloading systemd",
		},
		{
			name:    "enable fails",
			setup:   func(*testing.T) { systemctlFn = failingSystemctl("enable") },
			wantErr: "enabling service",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			home := stubDaemonDeps(t)
			tc.setup(t)

			err := stageUserService(home)
			if err == nil {
				t.Fatal("stageUserService() expected error, got nil")
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %v, want it to contain %q", err, tc.wantErr)
			}
		})
	}
}

func failingSystemctl(verb string) func(...string) error {
	return func(args ...string) error {
		if len(args) > 0 && args[0] == verb {
			return errStub
		}
		return nil
	}
}

func TestStageUserServiceTemplateFailure(t *testing.T) {
	home := stubDaemonDeps(t)
	// A unit path under a file (not a directory) makes writeUserFile fail.
	blocker := filepath.Join(home, "blocked")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatalf("seeding blocker file: %v", err)
	}
	getenvFn = func(k string) string {
		if k == "XDG_CONFIG_HOME" {
			return blocker
		}
		return ""
	}

	err := stageUserService(home)
	if err == nil {
		t.Fatal("stageUserService() expected error, got nil")
	}
	if !strings.Contains(err.Error(), "writing service file") {
		t.Errorf("error = %v, want it to contain %q", err, "writing service file")
	}
}

func TestInstall(t *testing.T) {
	t.Run("no legacy install", func(t *testing.T) {
		home := stubDaemonDeps(t)

		migration, err := Install()
		if err != nil {
			t.Fatalf("Install() unexpected error: %v", err)
		}
		if migration != nil {
			t.Errorf("migration = %+v, want nil", migration)
		}
		if _, statErr := os.Stat(UnitPath(home)); statErr != nil {
			t.Errorf("unit file not written: %v", statErr)
		}
	})

	t.Run("legacy logs are migrated without a legacy unit", func(t *testing.T) {
		home := stubDaemonDeps(t)
		var checkedLegacyLog bool
		fileExistsFn = func(p string) bool {
			if p == legacyLogFile {
				checkedLegacyLog = true
			}
			return false
		}

		migration, err := Install()
		if err != nil {
			t.Fatalf("Install() unexpected error: %v", err)
		}
		if migration != nil {
			t.Errorf("migration = %+v, want nil", migration)
		}
		if !checkedLegacyLog {
			t.Error("log migration was skipped when no legacy unit was present")
		}
		if _, statErr := os.Stat(UnitPath(home)); statErr != nil {
			t.Errorf("unit file not written: %v", statErr)
		}
	})

	t.Run("home directory unavailable", func(t *testing.T) {
		stubDaemonDeps(t)
		userHomeDir = func() (string, error) { return "", errStub }

		if _, err := Install(); err == nil {
			t.Fatal("Install() expected error, got nil")
		}
	})

	t.Run("legacy service cannot be stopped", func(t *testing.T) {
		stubDaemonDeps(t)
		fileExistsFn = func(p string) bool { return p == legacySystemUnitPath }
		runSudoFn = func(...string) error { return errStub }

		migration, err := Install()
		if !errors.Is(err, ErrLegacyServiceRunning) {
			t.Fatalf("Install() error = %v, want ErrLegacyServiceRunning", err)
		}
		if migration == nil {
			t.Fatal("Install() migration = nil, want a result")
		}
		if migration.Stopped {
			t.Error("migration.Stopped = true, want false")
		}
		if len(migration.ManualSteps) != 4 {
			t.Errorf("ManualSteps = %d, want 4", len(migration.ManualSteps))
		}
	})

	t.Run("legacy service migrated", func(t *testing.T) {
		stubDaemonDeps(t)
		fileExistsFn = func(p string) bool { return p == legacySystemUnitPath }

		migration, err := Install()
		if err != nil {
			t.Fatalf("Install() unexpected error: %v", err)
		}
		if migration == nil {
			t.Fatal("Install() migration = nil, want a result")
		}
		if !migration.Stopped || !migration.Removed {
			t.Errorf("migration = %+v, want Stopped and Removed", migration)
		}
	})

	t.Run("staging failure never touches the legacy service", func(t *testing.T) {
		stubDaemonDeps(t)
		fileExistsFn = func(p string) bool { return p == legacySystemUnitPath }
		osExecutable = func() (string, error) { return "", errStub }
		var sudoCalls [][]string
		runSudoFn = func(args ...string) error {
			sudoCalls = append(sudoCalls, args)
			return nil
		}

		migration, err := Install()
		if err == nil {
			t.Fatal("Install() expected error, got nil")
		}
		if migration != nil {
			t.Errorf("migration = %+v, want nil (the migration must not have started)", migration)
		}
		if len(sudoCalls) != 0 {
			t.Errorf("sudo calls = %v, want none — the legacy service must keep running", sudoCalls)
		}
	})

	t.Run("failed start restores the legacy service", func(t *testing.T) {
		stubDaemonDeps(t)
		fileExistsFn = func(p string) bool { return p == legacySystemUnitPath }
		systemctlFn = failingSystemctl("start")
		var sudoVerbs []string
		runSudoFn = func(args ...string) error {
			sudoVerbs = append(sudoVerbs, args[1])
			return nil
		}

		migration, err := Install()
		if err == nil {
			t.Fatal("Install() expected error, got nil")
		}
		if migration == nil {
			t.Fatal("Install() migration = nil, want the migration result alongside the error")
		}
		if !migration.LegacyRestored {
			t.Error("LegacyRestored = false, want the legacy service brought back")
		}
		if migration.Removed {
			t.Error("Removed = true, want the legacy unit kept when the new service never started")
		}
		want := []string{"disable", "stop", "enable", "start"}
		if len(sudoVerbs) != len(want) {
			t.Fatalf("sudo verbs = %v, want %v", sudoVerbs, want)
		}
		for i, verb := range want {
			if sudoVerbs[i] != verb {
				t.Errorf("sudo verb %d = %q, want %q", i, sudoVerbs[i], verb)
			}
		}
	})
}
