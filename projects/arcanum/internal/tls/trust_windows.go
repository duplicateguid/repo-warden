//go:build windows

package tls

import (
	"os/exec"
)

func installCATrustFallback(caCertPath string) *TrustResult {
	result := &TrustResult{}

	cmd := exec.Command("certutil", "-addstore", "Root", caCertPath)
	if err := cmd.Run(); err != nil {
		result.Errors = append(result.Errors, "Windows certutil: "+err.Error())
		return result
	}
	result.WindowsTrusted = true

	return result
}

func isWSL() bool {
	return false
}

func installWSLWindowsTrust(_ string, _ *TrustResult) bool {
	return false
}
