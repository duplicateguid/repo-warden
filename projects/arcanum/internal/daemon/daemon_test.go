package daemon

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/health"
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

func TestXDGPaths(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		home    string
		fn      func(string) string
		wantRel string
		wantAbs string
	}{
		{
			name:    "unit path default",
			home:    "/home/alice",
			fn:      UnitPath,
			wantAbs: "/home/alice/.config/systemd/user/arcanum.service",
		},
		{
			name:    "unit path honours XDG_CONFIG_HOME",
			env:     map[string]string{"XDG_CONFIG_HOME": "/xdg/cfg"},
			home:    "/home/alice",
			fn:      UnitPath,
			wantAbs: "/xdg/cfg/systemd/user/arcanum.service",
		},
		{
			name:    "unit path ignores relative XDG_CONFIG_HOME",
			env:     map[string]string{"XDG_CONFIG_HOME": "relative/cfg"},
			home:    "/home/alice",
			fn:      UnitPath,
			wantAbs: "/home/alice/.config/systemd/user/arcanum.service",
		},
		{
			name:    "log dir default",
			home:    "/home/alice",
			fn:      LogDir,
			wantAbs: "/home/alice/.local/state/arcanum/logs",
		},
		{
			name:    "log dir honours XDG_STATE_HOME",
			env:     map[string]string{"XDG_STATE_HOME": "/xdg/state"},
			home:    "/home/alice",
			fn:      LogDir,
			wantAbs: "/xdg/state/arcanum/logs",
		},
		{
			name:    "log file default",
			home:    "/home/alice",
			fn:      LogFilePath,
			wantAbs: "/home/alice/.local/state/arcanum/logs/arcanum.log",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stubDaemonDeps(t)
			getenvFn = func(k string) string { return tc.env[k] }

			if got := tc.fn(tc.home); got != tc.wantAbs {
				t.Errorf("got %q, want %q", got, tc.wantAbs)
			}
		})
	}
}

func TestHomeDir(t *testing.T) {
	tests := []struct {
		name    string
		stub    func() (string, error)
		want    string
		wantErr bool
	}{
		{name: "success", stub: func() (string, error) { return "/home/bob", nil }, want: "/home/bob"},
		{name: "failure", stub: func() (string, error) { return "", errStub }, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stubDaemonDeps(t)
			userHomeDir = tc.stub

			got, err := homeDir()
			if (err != nil) != tc.wantErr {
				t.Fatalf("homeDir() error = %v, wantErr %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("homeDir() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestEnsureLogDir(t *testing.T) {
	home := stubDaemonDeps(t)

	if err := EnsureLogDir(home); err != nil {
		t.Fatalf("EnsureLogDir() unexpected error: %v", err)
	}
	if info, err := os.Stat(LogDir(home)); err != nil || !info.IsDir() {
		t.Fatalf("log dir not created: err=%v", err)
	}
}

func TestWriteUserFile(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		home := stubDaemonDeps(t)
		path := filepath.Join(home, "nested", "unit.service")

		if err := writeUserFile(path, "hello"); err != nil {
			t.Fatalf("writeUserFile() unexpected error: %v", err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("reading written file: %v", err)
		}
		if string(data) != "hello" {
			t.Errorf("content = %q, want %q", data, "hello")
		}
	})

	t.Run("mkdir failure", func(t *testing.T) {
		home := stubDaemonDeps(t)
		mkdirAllFn = func(string, os.FileMode) error { return errStub }

		err := writeUserFile(filepath.Join(home, "x", "unit.service"), "hello")
		if err == nil {
			t.Fatal("writeUserFile() expected error, got nil")
		}
		if !strings.Contains(err.Error(), "creating") {
			t.Errorf("error = %v, want it to mention creating", err)
		}
	})
}

func TestRenderTemplate(t *testing.T) {
	tests := []struct {
		name     string
		tmpl     string
		data     any
		want     string
		wantErr  bool
		contains string
	}{
		{name: "simple", tmpl: "hi {{.Home}}", data: serviceData{Home: "/h"}, want: "hi /h"},
		{name: "parse error", tmpl: "{{", data: nil, wantErr: true},
		{name: "execute error", tmpl: "{{.Missing}}", data: 42, wantErr: true},
		{
			name:     "service unit",
			tmpl:     serviceTemplate,
			data:     serviceData{BinaryPath: "/usr/bin/arc", Home: "/h", EnvFile: "/h/env"},
			contains: "ExecStart=/usr/bin/arc daemon foreground",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := renderTemplate(tc.tmpl, tc.data)
			if (err != nil) != tc.wantErr {
				t.Fatalf("renderTemplate() error = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.want != "" && got != tc.want {
				t.Errorf("renderTemplate() = %q, want %q", got, tc.want)
			}
			if tc.contains != "" && !strings.Contains(got, tc.contains) {
				t.Errorf("renderTemplate() = %q, want it to contain %q", got, tc.contains)
			}
		})
	}
}

func TestServiceTemplateHasNoSystemDirectives(t *testing.T) {
	unit, err := renderTemplate(serviceTemplate, serviceData{BinaryPath: "/b", Home: "/h", EnvFile: "/e"})
	if err != nil {
		t.Fatalf("renderTemplate() unexpected error: %v", err)
	}

	for _, forbidden := range []string{"User=", "Group=", "multi-user.target"} {
		if strings.Contains(unit, forbidden) {
			t.Errorf("user unit must not contain %q", forbidden)
		}
	}
	if !strings.Contains(unit, "WantedBy=default.target") {
		t.Error("user unit must be wanted by default.target")
	}
}

func TestResolveBinaryPath(t *testing.T) {
	tests := []struct {
		name     string
		exe      func() (string, error)
		eval     func(string) (string, error)
		want     string
		wantErr  string
		wantOKay bool
	}{
		{
			name:     "success",
			exe:      func() (string, error) { return "/usr/local/bin/arc", nil },
			eval:     func(p string) (string, error) { return "/opt/arc/arc", nil },
			want:     "/opt/arc/arc",
			wantOKay: true,
		},
		{
			name:    "executable lookup fails",
			exe:     func() (string, error) { return "", errStub },
			eval:    func(p string) (string, error) { return p, nil },
			wantErr: "determining binary path",
		},
		{
			name:    "symlink resolution fails",
			exe:     func() (string, error) { return "/usr/local/bin/arc", nil },
			eval:    func(string) (string, error) { return "", errStub },
			wantErr: "resolving binary path",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stubDaemonDeps(t)
			osExecutable = tc.exe
			evalSymlinks = tc.eval

			got, err := resolveBinaryPath()
			if tc.wantOKay {
				if err != nil {
					t.Fatalf("resolveBinaryPath() unexpected error: %v", err)
				}
				if got != tc.want {
					t.Errorf("resolveBinaryPath() = %q, want %q", got, tc.want)
				}
				return
			}
			if err == nil {
				t.Fatal("resolveBinaryPath() expected error, got nil")
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %v, want it to contain %q", err, tc.wantErr)
			}
		})
	}
}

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

func TestLogPath(t *testing.T) {
	tests := []struct {
		name string
		home func() (string, error)
		want func(string) string
	}{
		{
			name: "uses user state directory",
			home: nil,
			want: LogFilePath,
		},
		{
			name: "falls back to legacy path",
			home: func() (string, error) { return "", errStub },
			want: func(string) string { return legacyLogFile },
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			home := stubDaemonDeps(t)
			if tc.home != nil {
				userHomeDir = tc.home
			}

			if got, want := LogPath(), tc.want(home); got != want {
				t.Errorf("LogPath() = %q, want %q", got, want)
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
