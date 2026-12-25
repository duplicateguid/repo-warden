package tls

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestEnsureMkcert(t *testing.T) {
	tests := []struct {
		name          string
		mkcertPresent bool
		aptErr        error
		foundAfter    bool
		wantInstalled bool
		wantErr       bool
		wantApt       bool
	}{
		{name: "already present", mkcertPresent: true, wantInstalled: false},
		{name: "installs when missing", foundAfter: true, wantInstalled: true, wantApt: true},
		{name: "apt fails", aptErr: errors.New("boom"), wantErr: true, wantApt: true},
		{name: "missing after install", foundAfter: false, wantErr: true, wantApt: true, wantInstalled: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			origLook, origApt := lookPathFn, runAptFn
			defer func() { lookPathFn, runAptFn = origLook, origApt }()

			calls := 0
			lookPathFn = func(name string) (string, error) {
				if name == "certutil" {
					return "/usr/bin/certutil", nil
				}
				calls++
				if tc.mkcertPresent {
					return "/usr/bin/mkcert", nil
				}
				// First lookup misses; after apt, succeed only if foundAfter.
				if calls > 1 && tc.foundAfter {
					return "/usr/bin/mkcert", nil
				}
				return "", exec.ErrNotFound
			}

			aptCalled := false
			runAptFn = func(pkgs ...string) error {
				aptCalled = true
				return tc.aptErr
			}

			path, installed, err := EnsureMkcert()
			if tc.wantErr && err == nil {
				t.Fatal("expected error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if installed != tc.wantInstalled {
				t.Errorf("installed = %v, want %v", installed, tc.wantInstalled)
			}
			if aptCalled != tc.wantApt {
				t.Errorf("apt called = %v, want %v", aptCalled, tc.wantApt)
			}
			if !tc.wantErr && path == "" {
				t.Error("expected a non-empty mkcert path")
			}
		})
	}
}

func TestEnsureCertutil_InstallsWhenMissing(t *testing.T) {
	origLook, origApt := lookPathFn, runAptFn
	defer func() { lookPathFn, runAptFn = origLook, origApt }()

	lookPathFn = func(name string) (string, error) {
		return "", exec.ErrNotFound
	}
	var got []string
	runAptFn = func(pkgs ...string) error {
		got = pkgs
		return nil
	}

	ensureCertutil()
	if len(got) != 1 || got[0] != "libnss3-tools" {
		t.Errorf("expected libnss3-tools install, got %v", got)
	}
}

func TestInstallCATrust_MkcertPath(t *testing.T) {
	origLook, origRun := lookMkcertFn, runTrustCmd
	defer func() { lookMkcertFn, runTrustCmd = origLook, origRun }()

	lookMkcertFn = func(string) (string, error) { return "/usr/bin/mkcert", nil }

	var ranInstall bool
	runTrustCmd = func(env []string, name string, args ...string) error {
		if len(args) == 1 && args[0] == "-install" {
			ranInstall = true
		}
		return nil
	}

	res := InstallCATrust(t.TempDir())
	if !ranInstall {
		t.Error("expected mkcert -install to run")
	}
	if !res.LinuxTrusted {
		t.Errorf("expected LinuxTrusted=true, errors=%v", res.Errors)
	}
}

func TestInstallCATrust_MkcertError(t *testing.T) {
	origLook, origRun := lookMkcertFn, runTrustCmd
	defer func() { lookMkcertFn, runTrustCmd = origLook, origRun }()

	lookMkcertFn = func(string) (string, error) { return "/usr/bin/mkcert", nil }
	runTrustCmd = func(env []string, name string, args ...string) error {
		return errors.New("mkcert failed")
	}

	res := InstallCATrust(t.TempDir())
	if res.LinuxTrusted {
		t.Error("expected LinuxTrusted=false on mkcert failure")
	}
	if len(res.Errors) == 0 {
		t.Error("expected an error to be recorded")
	}
}

func TestStaleNonMkcertCerts(t *testing.T) {
	write := func(dir, name string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("empty dir is not stale", func(t *testing.T) {
		if staleNonMkcertCerts(t.TempDir()) {
			t.Error("empty dir should not be considered stale")
		}
	})

	t.Run("go-crypto certs are stale", func(t *testing.T) {
		dir := t.TempDir()
		write(dir, "ca.pem")
		write(dir, "server.pem")
		if !staleNonMkcertCerts(dir) {
			t.Error("server.pem without rootCA.pem should be stale")
		}
	})

	t.Run("mkcert certs are not stale", func(t *testing.T) {
		dir := t.TempDir()
		write(dir, "rootCA.pem")
		write(dir, "server.pem")
		if staleNonMkcertCerts(dir) {
			t.Error("presence of rootCA.pem should not be stale")
		}
	})
}

func TestFileStatusHelpers(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "present.pem")
	if err := os.WriteFile(existing, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing.pem")

	tests := []struct {
		name        string
		path        string
		wantExists  bool
		wantMissing bool
	}{
		{
			name:        "existing file",
			path:        existing,
			wantExists:  true,
			wantMissing: false,
		},
		{
			name:        "missing file",
			path:        missing,
			wantExists:  false,
			wantMissing: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fileExists(tt.path); got != tt.wantExists {
				t.Errorf("fileExists() = %v, want %v", got, tt.wantExists)
			}
			if got := pathIsMissing(tt.path); got != tt.wantMissing {
				t.Errorf("pathIsMissing() = %v, want %v", got, tt.wantMissing)
			}
		})
	}
}

func TestCommandAvailable(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "found", err: nil, want: true},
		{name: "missing", err: exec.ErrNotFound, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			look := func(string) (string, error) {
				if tt.err != nil {
					return "", tt.err
				}
				return "/usr/bin/tool", nil
			}
			if got := commandAvailable(look, "tool"); got != tt.want {
				t.Errorf("commandAvailable() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestBootstrap_RegeneratesStaleCerts(t *testing.T) {
	// Simulate an upgrader: go-crypto certs already exist (no rootCA.pem) and
	// mkcert has just become available. Bootstrap must clear the stale certs so
	// they are regenerated, rather than trusting an unrelated CA.
	origLook, origApt := lookPathFn, runAptFn
	origRun, origWrite := runTrustCmd, sudoWriteFile
	defer func() {
		lookPathFn, runAptFn = origLook, origApt
		runTrustCmd, sudoWriteFile = origRun, origWrite
	}()
	lookPathFn = func(string) (string, error) { return "/usr/bin/mkcert", nil }
	runAptFn = func(...string) error { return nil }
	runTrustCmd = func([]string, string, ...string) error { return nil }
	sudoWriteFile = func(string, []byte) error { return nil }

	dir := t.TempDir()
	staleCA := filepath.Join(dir, "ca.pem")
	if err := os.WriteFile(staleCA, []byte("STALE"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "server.pem"), []byte("STALE"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Bootstrap(dir); err != nil {
		t.Fatalf("Bootstrap() error: %v", err)
	}

	// The stale ca.pem must have been replaced by freshly generated content.
	data, err := os.ReadFile(staleCA)
	if err != nil {
		t.Fatalf("read regenerated ca.pem: %v", err)
	}
	if string(data) == "STALE" {
		t.Error("expected stale certificates to be regenerated")
	}
}

func TestInstallCATrust_FallbackWhenNoMkcert(t *testing.T) {
	// lookMkcertFn is forced not-found by TestMain, so InstallCATrust takes the
	// fallback path. Pointing at an empty dir (no ca.pem) exercises the read
	// error branch deterministically, without touching system trust stores.
	res := InstallCATrust(t.TempDir())
	if res.LinuxTrusted {
		t.Error("expected LinuxTrusted=false when CA cert is missing")
	}
	if len(res.Errors) == 0 {
		t.Error("expected an error when CA cert is missing")
	}
}

func TestBootstrap_GeneratesAndTrusts(t *testing.T) {
	// mkcert is "found" for EnsureMkcert (no apt), but the cert-generation /
	// trust dispatch uses the Go-crypto + fallback path (lookMkcertFn is forced
	// not-found by TestMain), so no real mkcert/sudo is executed.
	origLook, origApt := lookPathFn, runAptFn
	origRun, origWrite := runTrustCmd, sudoWriteFile
	defer func() {
		lookPathFn, runAptFn = origLook, origApt
		runTrustCmd, sudoWriteFile = origRun, origWrite
	}()

	lookPathFn = func(string) (string, error) { return "/usr/bin/mkcert", nil }
	runAptFn = func(...string) error { t.Fatal("apt should not run"); return nil }
	runTrustCmd = func([]string, string, ...string) error { return nil }
	sudoWriteFile = func(string, []byte) error { return nil }

	res, err := Bootstrap(t.TempDir())
	if err != nil {
		t.Fatalf("Bootstrap() error: %v", err)
	}
	if !res.UsedMkcert {
		t.Error("expected UsedMkcert=true (mkcert reported present)")
	}
	if res.Paths == nil || res.Trust == nil {
		t.Fatal("expected paths and trust result to be populated")
	}
}

func TestBootstrap_EnsureCertsFailure(t *testing.T) {
	origLook, origApt := lookPathFn, runAptFn
	defer func() { lookPathFn, runAptFn = origLook, origApt }()
	lookPathFn = func(string) (string, error) { return "", exec.ErrNotFound }
	runAptFn = func(...string) error { return errors.New("apt unavailable") }

	dir := t.TempDir()
	certDir := filepath.Join(dir, "not-a-dir")
	if err := os.WriteFile(certDir, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := Bootstrap(certDir)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if res == nil {
		t.Fatal("expected partial result")
	}
}

func TestBootstrap_ClearStaleCertsRemoveError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("chmod-based permission denial is not enforced on Windows")
	}

	origLook, origApt := lookPathFn, runAptFn
	defer func() { lookPathFn, runAptFn = origLook, origApt }()
	lookPathFn = func(string) (string, error) { return "/usr/bin/mkcert", nil }
	runAptFn = func(...string) error { return nil }

	parent := t.TempDir()
	certDir := filepath.Join(parent, "certs")
	if err := os.MkdirAll(certDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(certDir, "server.pem"), []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(parent, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(parent, 0o700) })

	if _, err := Bootstrap(certDir); err == nil {
		t.Fatal("expected error, got nil")
	}
}
