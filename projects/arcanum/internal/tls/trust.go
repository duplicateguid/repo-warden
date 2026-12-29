package tls

import (
	"os"
	"os/exec"
	"path/filepath"
)

// TrustResult reports the outcome of CA trust installation across platforms.
type TrustResult struct {
	LinuxTrusted   bool // the system trust store of Linux or macOS
	WindowsTrusted bool
	Errors         []string
}

// darwinTrustNeedsMkcert is the trust error on macOS when mkcert is missing.
const darwinTrustNeedsMkcert = "the CA was not added to the system keychain; " +
	"run " + brewInstallMkcert + ", then `arc tls trust`"

// isWSLFn is a variable so tests never reach the Windows certutil.exe.
var isWSLFn = isWSL

// runTrustCmd runs a trust-installation command with the process stdio
// attached so an interactive sudo prompt (mkcert) can be answered. It is a
// variable so tests can stub it out.
var runTrustCmd = func(env []string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Env = env
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// InstallCATrust installs the CA certificate into the system and browser
// (NSS) trust stores for the certificates under certDir.
//
// It prefers mkcert, which installs the CA into the system store *and* the
// NSS stores used by Firefox and Chromium-based browsers — the only reliable
// way to get every browser to trust the certificate. When mkcert is
// unavailable it falls back to a system-store-only install, which most
// browsers will not honour; callers should ensure mkcert is present first via
// EnsureMkcert.
//
// On macOS there is no fallback: without mkcert the result only holds an error
// that says how to install it.
//
// This performs privileged operations and may prompt for sudo, so it must
// only be called from interactive contexts (install/`arc tls`), never from
// the unprivileged daemon.
func InstallCATrust(certDir string) *TrustResult {
	if mkcertPath, err := lookMkcertFn(mkcertBinary); err == nil {
		return installWithMkcert(mkcertPath, certDir)
	}
	if onDarwin() {
		return &TrustResult{Errors: []string{darwinTrustNeedsMkcert}}
	}
	return installCATrustFallback(filepath.Join(certDir, "ca.pem"))
}

func installWithMkcert(mkcertPath, certDir string) *TrustResult {
	result := &TrustResult{}

	env := append(os.Environ(), "CAROOT="+certDir)
	if err := runTrustCmd(env, mkcertPath, "-install"); err != nil {
		result.Errors = append(result.Errors, "mkcert -install: "+err.Error())
		return result
	}
	result.LinuxTrusted = true

	// Under WSL, also install into the Windows trust store so a Windows
	// browser pointed at the WSL server trusts the CA. (TLS defaults to HTTP
	// on WSL, so this only matters when the user explicitly opts in.)
	if isWSLFn() {
		result.WindowsTrusted = installWSLWindowsTrust(filepath.Join(certDir, "rootCA.pem"), result)
	}

	return result
}

// IsWSL returns true if running inside Windows Subsystem for Linux.
func IsWSL() bool {
	return isWSL()
}
