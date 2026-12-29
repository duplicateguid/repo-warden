package daemon

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var errStub = errors.New("stub failure")

// stubDaemonDeps replaces every package-level injection point with a hermetic
// stub so that no test can touch the real systemd, sudo, /etc or /var/log.
// Callers override individual stubs afterwards as needed.
func stubDaemonDeps(t *testing.T) string {
	t.Helper()

	home := t.TempDir()

	saved := struct {
		userHomeDir  func() (string, error)
		osExecutable func() (string, error)
		evalSymlinks func(string) (string, error)
		getenvFn     func(string) string
		systemctlFn  func(...string) error
		lingerFn     func() error
		isActiveFn   func() bool
		healthyFn    func() bool
		runSudoFn    func(...string) error
		fileExistsFn func(string) bool
		environFn    func() []string
		mkdirAllFn   func(string, os.FileMode) error
		writeFileFn  func(string, []byte, os.FileMode) error
	}{
		userHomeDir, osExecutable, evalSymlinks, getenvFn, systemctlFn, lingerFn,
		isActiveFn, healthyFn, runSudoFn, fileExistsFn, environFn,
		mkdirAllFn, writeFileFn,
	}

	t.Cleanup(func() {
		userHomeDir = saved.userHomeDir
		osExecutable = saved.osExecutable
		evalSymlinks = saved.evalSymlinks
		getenvFn = saved.getenvFn
		systemctlFn = saved.systemctlFn
		lingerFn = saved.lingerFn
		isActiveFn = saved.isActiveFn
		healthyFn = saved.healthyFn
		runSudoFn = saved.runSudoFn
		fileExistsFn = saved.fileExistsFn
		environFn = saved.environFn
		mkdirAllFn = saved.mkdirAllFn
		writeFileFn = saved.writeFileFn
	})

	userHomeDir = func() (string, error) { return home, nil }
	osExecutable = func() (string, error) { return filepath.Join(home, "bin", "arc"), nil }
	evalSymlinks = func(p string) (string, error) { return p, nil }
	getenvFn = func(string) string { return "" }
	systemctlFn = func(...string) error { return nil }
	lingerFn = func() error { return nil }
	isActiveFn = func() bool { return true }
	healthyFn = func() bool { return true }
	runSudoFn = func(...string) error { return nil }
	fileExistsFn = func(string) bool { return false }
	environFn = func() []string { return []string{"PATH=/usr/bin"} }
	mkdirAllFn = os.MkdirAll
	writeFileFn = os.WriteFile

	return home
}

func TestServiceControlDelegatesToSystemctl(t *testing.T) {
	tests := []struct {
		name     string
		call     func() error
		wantVerb string
	}{
		{name: "start", call: Start, wantVerb: "start"},
		{name: "stop", call: Stop, wantVerb: "stop"},
		{name: "restart", call: Restart, wantVerb: "restart"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stubDaemonDeps(t)

			var got []string
			systemctlFn = func(args ...string) error {
				got = args
				return nil
			}
			if err := tc.call(); err != nil {
				t.Fatalf("%s() unexpected error: %v", tc.name, err)
			}
			if len(got) != 2 || got[0] != tc.wantVerb || got[1] != ServiceName {
				t.Errorf("systemctl args = %v, want [%s %s]", got, tc.wantVerb, ServiceName)
			}
		})
	}
}

func TestServiceControlPropagatesErrors(t *testing.T) {
	stubDaemonDeps(t)
	systemctlFn = func(...string) error { return errStub }

	for name, call := range map[string]func() error{"start": Start, "stop": Stop, "restart": Restart} {
		if err := call(); !errors.Is(err, errStub) {
			t.Errorf("%s() error = %v, want errStub", name, err)
		}
	}
}

func TestRemove(t *testing.T) {
	t.Run("removes unit and reloads", func(t *testing.T) {
		home := stubDaemonDeps(t)
		if err := writeUserFile(UnitPath(home), "unit"); err != nil {
			t.Fatalf("seeding unit file: %v", err)
		}

		var verbs []string
		systemctlFn = func(args ...string) error {
			verbs = append(verbs, args[0])
			return errStub // failures must not abort the teardown
		}

		if err := Remove(); err != nil {
			t.Fatalf("Remove() unexpected error: %v", err)
		}
		if _, err := os.Stat(UnitPath(home)); !os.IsNotExist(err) {
			t.Errorf("unit file still present: %v", err)
		}
		want := []string{"stop", "disable", "daemon-reload"}
		if strings.Join(verbs, ",") != strings.Join(want, ",") {
			t.Errorf("systemctl verbs = %v, want %v", verbs, want)
		}
	})

	t.Run("home directory unavailable", func(t *testing.T) {
		stubDaemonDeps(t)
		userHomeDir = func() (string, error) { return "", errStub }

		if Remove() == nil {
			t.Fatal("Remove() expected error, got nil")
		}
	})
}

func TestEnableLingerAndIsActive(t *testing.T) {
	tests := []struct {
		name       string
		lingerErr  error
		active     bool
		wantLinger bool
	}{
		{name: "linger enabled and active", lingerErr: nil, active: true, wantLinger: true},
		{name: "linger refused and inactive", lingerErr: errStub, active: false, wantLinger: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stubDaemonDeps(t)
			lingerFn = func() error { return tc.lingerErr }
			isActiveFn = func() bool { return tc.active }

			if got := EnableLinger(); got != tc.wantLinger {
				t.Errorf("EnableLinger() = %v, want %v", got, tc.wantLinger)
			}
			if got := IsActive(); got != tc.active {
				t.Errorf("IsActive() = %v, want %v", got, tc.active)
			}
		})
	}
}

func TestRefreshEnv(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		home := stubDaemonDeps(t)

		path, err := RefreshEnv()
		if err != nil {
			t.Fatalf("RefreshEnv() unexpected error: %v", err)
		}
		if path != EnvFilePath(home) {
			t.Errorf("RefreshEnv() = %q, want %q", path, EnvFilePath(home))
		}
	})

	t.Run("home directory unavailable", func(t *testing.T) {
		stubDaemonDeps(t)
		userHomeDir = func() (string, error) { return "", errStub }

		if _, err := RefreshEnv(); err == nil {
			t.Fatal("RefreshEnv() expected error, got nil")
		}
	})
}

func TestStopLegacyService(t *testing.T) {
	tests := []struct {
		name      string
		failVerb  string
		want      bool
		wantVerbs []string
	}{
		{
			name:      "disable then stop on success",
			want:      true,
			wantVerbs: []string{"disable", "stop"},
		},
		{
			name:      "disable failure leaves the service untouched",
			failVerb:  "disable",
			wantVerbs: []string{"disable"},
		},
		{
			name:      "stop failure re-enables the service",
			failVerb:  "stop",
			wantVerbs: []string{"disable", "stop", "enable"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stubDaemonDeps(t)
			var verbs []string
			runSudoFn = func(args ...string) error {
				verbs = append(verbs, args[1])
				if args[1] == tc.failVerb {
					return errStub
				}
				return nil
			}

			if got := stopLegacyService(); got != tc.want {
				t.Errorf("stopLegacyService() = %v, want %v", got, tc.want)
			}
			if strings.Join(verbs, ",") != strings.Join(tc.wantVerbs, ",") {
				t.Errorf("sudo verbs = %v, want %v", verbs, tc.wantVerbs)
			}
		})
	}
}
