package tls

import (
	"errors"
	"os/exec"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/platform"
)

const (
	brewHint       = "brew install mkcert"
	fakeMkcertPath = "/opt/homebrew/bin/mkcert"
)

// useDarwin makes TLS setup behave as on macOS, with or without mkcert, and
// fails the test if it reaches for apt-get or sudo. It returns the trust
// commands that ran.
func useDarwin(t *testing.T, mkcertPresent bool) *[]string {
	t.Helper()
	origCaps, origLook, origApt := capabilitiesFn, lookPathFn, runAptFn
	origMkcert, origRun, origWrite := lookMkcertFn, runTrustCmd, sudoWriteFile
	t.Cleanup(func() {
		capabilitiesFn, lookPathFn, runAptFn = origCaps, origLook, origApt
		lookMkcertFn, runTrustCmd, sudoWriteFile = origMkcert, origRun, origWrite
	})

	capabilitiesFn = func() platform.Capabilities { return platform.For(platform.Darwin) }
	// Only mkcert is ever found, so certutil is always missing.
	lookPathFn = func(name string) (string, error) {
		if mkcertPresent && name == mkcertBinary {
			return fakeMkcertPath, nil
		}
		return "", exec.ErrNotFound
	}
	lookMkcertFn = lookPathFn
	runAptFn = func(pkgs ...string) error {
		t.Errorf("apt-get ran for %v", pkgs)
		return nil
	}
	sudoWriteFile = func(path string, _ []byte) error {
		t.Errorf("sudo wrote %s", path)
		return nil
	}
	ran := &[]string{}
	runTrustCmd = func(_ []string, name string, args ...string) error {
		*ran = append(*ran, strings.Join(append([]string{name}, args...), " "))
		return nil
	}
	return ran
}

func TestEnsureMkcert_Darwin(t *testing.T) {
	t.Run("present without certutil", func(t *testing.T) {
		useDarwin(t, true)
		path, installed, err := EnsureMkcert()
		if path != fakeMkcertPath || installed || err != nil {
			t.Errorf("EnsureMkcert() = %q, %v, %v; want %q, false, nil", path, installed, err, fakeMkcertPath)
		}
	})

	t.Run("missing", func(t *testing.T) {
		useDarwin(t, false)
		path, installed, err := EnsureMkcert()
		if path != "" || installed {
			t.Errorf("EnsureMkcert() = %q, %v; want nothing installed", path, installed)
		}
		if err == nil || !strings.Contains(err.Error(), brewHint) {
			t.Errorf("error = %v, want one that says %q", err, brewHint)
		}
	})
}

func TestInstallCATrust_DarwinWithMkcert(t *testing.T) {
	ran := useDarwin(t, true)

	res := InstallCATrust(t.TempDir())

	if !res.LinuxTrusted {
		t.Errorf("system store not trusted, errors = %v", res.Errors)
	}
	if want := fakeMkcertPath + " -install"; len(*ran) != 1 || (*ran)[0] != want {
		t.Errorf("ran %q, want only %q", *ran, want)
	}
}

func TestBootstrap_DarwinWithoutMkcert(t *testing.T) {
	ran := useDarwin(t, false)

	res, err := Bootstrap(t.TempDir())
	if err != nil {
		t.Fatalf("Bootstrap() error: %v", err)
	}

	if res.UsedMkcert || !errors.Is(res.MkcertErr, errMkcertMissingDarwin) {
		t.Errorf("UsedMkcert = %v, MkcertErr = %v; want the missing mkcert reported", res.UsedMkcert, res.MkcertErr)
	}
	if res.Paths == nil {
		t.Error("certificates were not generated")
	}
	if len(*ran) != 0 {
		t.Errorf("ran %q, want no trust command", *ran)
	}
	if res.Trust.LinuxTrusted || len(res.Trust.Errors) != 1 || !strings.Contains(res.Trust.Errors[0], brewHint) {
		t.Errorf("Trust = %+v, want one error that says %q", res.Trust, brewHint)
	}
}

func TestBootstrap_LinuxReportsMkcertError(t *testing.T) {
	useDarwin(t, false) // restores every seam; the platform and apt-get differ below
	capabilitiesFn = func() platform.Capabilities { return platform.For(platform.Linux) }
	aptErr := errors.New("apt unavailable")
	var pkgs []string
	runAptFn = func(p ...string) error { pkgs = p; return aptErr }
	sudoWriteFile = func(string, []byte) error { return nil }

	res, err := Bootstrap(t.TempDir())
	if err != nil {
		t.Fatalf("Bootstrap() error: %v", err)
	}
	if !errors.Is(res.MkcertErr, aptErr) {
		t.Errorf("MkcertErr = %v, want %v", res.MkcertErr, aptErr)
	}
	if got := strings.Join(pkgs, " "); got != "mkcert libnss3-tools" {
		t.Errorf("apt-get packages = %q", got)
	}
}
