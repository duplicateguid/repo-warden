package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// errReader fails every read, so a copy can be made to fail mid-stream.
type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errStub }

func TestWriteTempCopyReadFailure(t *testing.T) {
	tmp, err := os.CreateTemp(t.TempDir(), "copy-*")
	if err != nil {
		t.Fatalf("creating temp file: %v", err)
	}
	if writeTempCopy(tmp, errReader{}) == nil {
		t.Fatal("writeTempCopy() expected error, got nil")
	}
	// The file must already be closed, so a second close fails.
	if tmp.Close() == nil {
		t.Error("writeTempCopy() should close the temp file on failure")
	}
}

func TestWriteTempCopyChmodFailure(t *testing.T) {
	tmp, err := os.CreateTemp(t.TempDir(), "copy-*")
	if err != nil {
		t.Fatalf("creating temp file: %v", err)
	}
	saved := chmodFileFn
	t.Cleanup(func() { chmodFileFn = saved })
	chmodFileFn = func(*os.File, os.FileMode) error { return errStub }

	if writeTempCopy(tmp, strings.NewReader("payload")) == nil {
		t.Fatal("writeTempCopy() expected error, got nil")
	}
	if tmp.Close() == nil {
		t.Error("writeTempCopy() should close the temp file on failure")
	}
}

func TestMigrateFromSystemService(t *testing.T) {
	tests := []struct {
		name          string
		legacyPresent bool
		sudoFails     func(args []string) bool
		wantNil       bool
		wantStopped   bool
		wantRemoved   bool
		wantSteps     int
	}{
		{
			name:          "no legacy unit",
			legacyPresent: false,
			wantNil:       true,
		},
		{
			name:          "legacy unit stopped",
			legacyPresent: true,
			sudoFails:     func([]string) bool { return false },
			wantStopped:   true,
			// Nothing is deleted yet: removal waits until the user service
			// has actually started.
			wantRemoved: false,
			wantSteps:   0,
		},
		{
			name:          "stop fails",
			legacyPresent: true,
			sudoFails:     func(args []string) bool { return args[1] == "stop" },
			wantSteps:     4,
		},
		{
			name:          "disable fails",
			legacyPresent: true,
			sudoFails:     func(args []string) bool { return args[1] == "disable" },
			wantSteps:     4,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stubDaemonDeps(t)
			fileExistsFn = func(p string) bool { return tc.legacyPresent && p == legacySystemUnitPath }
			runSudoFn = func(args ...string) error {
				if tc.sudoFails != nil && tc.sudoFails(args) {
					return errStub
				}
				return nil
			}

			got := migrateFromSystemService()
			if tc.wantNil {
				if got != nil {
					t.Fatalf("migrateFromSystemService() = %+v, want nil", got)
				}
				return
			}
			if got == nil {
				t.Fatal("migrateFromSystemService() = nil, want a result")
			}
			if got.Stopped != tc.wantStopped {
				t.Errorf("Stopped = %v, want %v", got.Stopped, tc.wantStopped)
			}
			if got.Removed != tc.wantRemoved {
				t.Errorf("Removed = %v, want %v", got.Removed, tc.wantRemoved)
			}
			if len(got.ManualSteps) != tc.wantSteps {
				t.Errorf("ManualSteps = %v, want %d entries", got.ManualSteps, tc.wantSteps)
			}
		})
	}
}

// TestCompleteMigration covers the deletion stage, which only runs once the
// user service is confirmed up.
func TestCompleteMigration(t *testing.T) {
	tests := []struct {
		name        string
		result      *MigrationResult
		sudoFails   func(args []string) bool
		wantRemoved bool
		wantSteps   int
	}{
		{name: "nil result is a no-op", result: nil},
		{
			name:      "never stopped leaves files alone",
			result:    &MigrationResult{},
			sudoFails: func([]string) bool { return true },
		},
		{
			name:        "removes the legacy unit",
			result:      &MigrationResult{Stopped: true},
			wantRemoved: true,
		},
		{
			name:      "rm failure reports manual steps",
			result:    &MigrationResult{Stopped: true},
			sudoFails: func(args []string) bool { return args[0] == "rm" },
			wantSteps: 2,
		},
		{
			name:      "daemon-reload failure reports manual steps",
			result:    &MigrationResult{Stopped: true},
			sudoFails: func(args []string) bool { return args[1] == "daemon-reload" },
			wantSteps: 2,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stubDaemonDeps(t)
			var sudoCalls int
			runSudoFn = func(args ...string) error {
				sudoCalls++
				if tc.sudoFails != nil && tc.sudoFails(args) {
					return errStub
				}
				return nil
			}

			completeMigration(tc.result)

			if tc.result == nil {
				if sudoCalls != 0 {
					t.Errorf("sudo calls = %d, want 0 for a nil result", sudoCalls)
				}
				return
			}
			if tc.result.Removed != tc.wantRemoved {
				t.Errorf("Removed = %v, want %v", tc.result.Removed, tc.wantRemoved)
			}
			if len(tc.result.ManualSteps) != tc.wantSteps {
				t.Errorf("ManualSteps = %v, want %d entries", tc.result.ManualSteps, tc.wantSteps)
			}
			if !tc.result.Stopped && sudoCalls != 0 {
				t.Errorf("sudo calls = %d, want 0 when the legacy service was never stopped", sudoCalls)
			}
		})
	}
}

// TestRestoreLegacyService is the guard for a failed upgrade leaving the host
// with no daemon at all: when the user service will not start, the legacy
// service must be put back.
func TestRestoreLegacyService(t *testing.T) {
	tests := []struct {
		name         string
		result       *MigrationResult
		sudoFails    func(args []string) bool
		wantRestored bool
		wantSteps    int
		wantCalls    int
	}{
		{name: "nil result is a no-op", result: nil},
		{name: "never stopped is a no-op", result: &MigrationResult{}},
		{
			name:         "brings the legacy service back",
			result:       &MigrationResult{Stopped: true},
			wantRestored: true,
			wantCalls:    2,
		},
		{
			name:      "enable failure reports manual steps",
			result:    &MigrationResult{Stopped: true},
			sudoFails: func(args []string) bool { return args[1] == "enable" },
			wantSteps: 2,
			wantCalls: 1,
		},
		{
			name:      "start failure reports manual steps",
			result:    &MigrationResult{Stopped: true},
			sudoFails: func(args []string) bool { return args[1] == "start" },
			wantSteps: 2,
			wantCalls: 2,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stubDaemonDeps(t)
			var calls int
			runSudoFn = func(args ...string) error {
				calls++
				if tc.sudoFails != nil && tc.sudoFails(args) {
					return errStub
				}
				return nil
			}

			restoreLegacyService(tc.result)

			if calls != tc.wantCalls {
				t.Errorf("sudo calls = %d, want %d", calls, tc.wantCalls)
			}
			if tc.result == nil {
				return
			}
			if tc.result.LegacyRestored != tc.wantRestored {
				t.Errorf("LegacyRestored = %v, want %v", tc.result.LegacyRestored, tc.wantRestored)
			}
			if len(tc.result.ManualSteps) != tc.wantSteps {
				t.Errorf("ManualSteps = %v, want %d entries", tc.result.ManualSteps, tc.wantSteps)
			}
			if tc.wantCalls > 0 && tc.result.Stopped {
				t.Error("Stopped must be cleared once the legacy service is running again")
			}
		})
	}
}

func TestMigrateFromSystemServiceManualStepsAreSudoCommands(t *testing.T) {
	stubDaemonDeps(t)
	fileExistsFn = func(p string) bool { return p == legacySystemUnitPath }
	runSudoFn = func(...string) error { return errStub }

	got := migrateFromSystemService()
	if got == nil {
		t.Fatal("migrateFromSystemService() = nil, want a result")
	}
	for _, step := range got.ManualSteps {
		if !strings.HasPrefix(step, "sudo ") {
			t.Errorf("manual step %q should start with sudo", step)
		}
	}
}

func TestMigrateLegacyLogs(t *testing.T) {
	tests := []struct {
		name       string
		exists     func(string) bool
		mkdirFails bool
		skipMkdir  bool
		wantDest   bool
		wantErr    bool
	}{
		{
			name:   "no legacy log",
			exists: func(string) bool { return false },
		},
		{
			name:   "destination already populated",
			exists: func(string) bool { return true },
		},
		{
			name:       "mkdir fails",
			exists:     func(p string) bool { return p == legacyLogFile },
			mkdirFails: true,
			wantErr:    true,
		},
		{
			name:      "copy fails when the destination directory is absent",
			exists:    func(p string) bool { return p == legacyLogFile },
			skipMkdir: true,
			wantErr:   true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			home := stubDaemonDeps(t)
			fileExistsFn = tc.exists
			if tc.mkdirFails {
				mkdirAllFn = func(string, os.FileMode) error { return errStub }
			}
			if tc.skipMkdir {
				mkdirAllFn = func(string, os.FileMode) error { return nil }
			}

			dest, err := migrateLegacyLogs(home)
			if (err != nil) != tc.wantErr {
				t.Fatalf("migrateLegacyLogs() error = %v, wantErr %v", err, tc.wantErr)
			}
			if (dest != "") != tc.wantDest {
				t.Errorf("dest = %q, wantDest %v", dest, tc.wantDest)
			}
		})
	}
}

func TestCopyFile(t *testing.T) {
	t.Run("copies content", func(t *testing.T) {
		dir := t.TempDir()
		src := filepath.Join(dir, "src.log")
		dest := filepath.Join(dir, "dest.log")
		if err := os.WriteFile(src, []byte("log lines"), 0o644); err != nil {
			t.Fatalf("seeding source: %v", err)
		}

		if err := copyFile(src, dest); err != nil {
			t.Fatalf("copyFile() unexpected error: %v", err)
		}
		data, err := os.ReadFile(dest)
		if err != nil {
			t.Fatalf("reading destination: %v", err)
		}
		if string(data) != "log lines" {
			t.Errorf("dest content = %q, want %q", data, "log lines")
		}
	})

	t.Run("errors", func(t *testing.T) {
		dir := t.TempDir()
		src := filepath.Join(dir, "src.log")
		if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
			t.Fatalf("seeding source: %v", err)
		}

		tests := []struct {
			name string
			src  string
			dest string
		}{
			{name: "missing source", src: filepath.Join(dir, "nope.log"), dest: filepath.Join(dir, "out.log")},
			{name: "unwritable destination", src: src, dest: filepath.Join(dir, "missing", "out.log")},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				if copyFile(tc.src, tc.dest) == nil {
					t.Fatal("copyFile() expected error, got nil")
				}
			})
		}
	})

	t.Run("promotion failure leaves no partial destination", func(t *testing.T) {
		dir := t.TempDir()
		src := filepath.Join(dir, "src.log")
		dest := filepath.Join(dir, "dest.log")
		if err := os.WriteFile(src, []byte("log lines"), 0o644); err != nil {
			t.Fatalf("seeding source: %v", err)
		}
		saved := renameFn
		t.Cleanup(func() { renameFn = saved })
		renameFn = func(string, string) error { return errStub }

		if copyFile(src, dest) == nil {
			t.Fatal("copyFile() expected error, got nil")
		}
		// A half-written destination would make migrateLegacyLogs treat the
		// migration as already done and never retry it.
		if _, err := os.Stat(dest); !os.IsNotExist(err) {
			t.Errorf("destination should not exist after a failed copy, stat err = %v", err)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("reading dir: %v", err)
		}
		if len(entries) != 1 {
			t.Errorf("temporary file left behind: %d entries, want 1", len(entries))
		}
	})
}

func TestFileExists(t *testing.T) {
	dir := t.TempDir()
	present := filepath.Join(dir, "present")
	if err := os.WriteFile(present, []byte("x"), 0o644); err != nil {
		t.Fatalf("seeding file: %v", err)
	}

	tests := []struct {
		name string
		path string
		want bool
	}{
		{name: "existing file", path: present, want: true},
		{name: "existing directory", path: dir, want: true},
		{name: "missing path", path: filepath.Join(dir, "absent"), want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := fileExists(tc.path); got != tc.want {
				t.Errorf("fileExists(%q) = %v, want %v", tc.path, got, tc.want)
			}
		})
	}
}
