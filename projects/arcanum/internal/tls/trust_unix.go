//go:build !windows

package tls

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// installCATrustFallback installs the CA into the OS trust store only. It is
// used when mkcert is unavailable; browsers using their own NSS store
// (Firefox, Chromium) will generally not trust the CA via this path.
func installCATrustFallback(caCertPath string) *TrustResult {
	result := &TrustResult{}

	data, err := os.ReadFile(caCertPath)
	if err != nil {
		result.Errors = append(result.Errors, "read CA cert: "+err.Error())
		return result
	}

	result.LinuxTrusted = installLinuxTrust(data, result)

	if isWSLFn() {
		result.WindowsTrusted = installWSLWindowsTrust(caCertPath, result)
	}

	return result
}

func installLinuxTrust(data []byte, result *TrustResult) bool {
	// Try Debian/Ubuntu path
	debianDir := "/usr/local/share/ca-certificates"
	if fileExists(debianDir) {
		dest := filepath.Join(debianDir, "arcanum-dev-ca.crt")
		if err := sudoWriteFile(dest, data); err != nil {
			result.Errors = append(result.Errors, "write to ca-certificates: "+err.Error())
			return false
		}
		if err := runTrustCmd(os.Environ(), "sudo", "update-ca-certificates"); err != nil {
			result.Errors = append(result.Errors, "update-ca-certificates: "+err.Error())
			return false
		}
		return true
	}

	// Try RHEL/Fedora path
	rhelDir := "/etc/pki/ca-trust/source/anchors"
	if fileExists(rhelDir) {
		dest := filepath.Join(rhelDir, "arcanum-dev-ca.pem")
		if err := sudoWriteFile(dest, data); err != nil {
			result.Errors = append(result.Errors, "write to ca-trust: "+err.Error())
			return false
		}
		if err := runTrustCmd(os.Environ(), "sudo", "update-ca-trust"); err != nil {
			result.Errors = append(result.Errors, "update-ca-trust: "+err.Error())
			return false
		}
		return true
	}

	result.Errors = append(result.Errors, "no supported trust store directory found")
	return false
}

func installWSLWindowsTrust(caCertPath string, result *TrustResult) bool {
	// Use certutil.exe to install the CA in the Windows trust store from WSL.
	winCertutil := "/mnt/c/Windows/System32/certutil.exe"
	if pathIsMissing(winCertutil) {
		result.Errors = append(result.Errors, "certutil.exe not found in WSL")
		return false
	}

	cmd := exec.Command(winCertutil, "-addstore", "Root", caCertPath)
	if err := cmd.Run(); err != nil {
		result.Errors = append(result.Errors, "Windows certutil: "+err.Error())
		return false
	}
	return true
}

// sudoWriteFile writes data to a root-owned path via `sudo tee`, allowing an
// interactive password prompt. It is a variable so tests can stub it.
var sudoWriteFile = func(path string, data []byte) error {
	cmd := exec.Command("sudo", "tee", path)
	cmd.Stdin = strings.NewReader(string(data))
	cmd.Stdout = nil
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func isWSL() bool {
	data, err := os.ReadFile("/proc/version")
	if err != nil {
		return false
	}
	lower := strings.ToLower(string(data))
	return strings.Contains(lower, "microsoft") || strings.Contains(lower, "wsl")
}
