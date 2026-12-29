package cmd

import (
	"errors"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/platform"
	arctls "udit.ca/arcanum/internal/tls"
)

// linuxOnlyWords must not appear in what a macOS user reads.
var linuxOnlyWords = []string{"Linux", "apt-get", "libnss3-tools", "sudo", "browser trust stores"}

func checkTLSText(t *testing.T, goos, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Errorf("missing %q in %q", want, got)
	}
	if goos != platform.Darwin {
		return
	}
	for _, word := range linuxOnlyWords {
		if strings.Contains(got, word) {
			t.Errorf("macOS text mentions %q: %q", word, got)
		}
	}
}

func TestTLSTrustHelpByPlatform(t *testing.T) {
	tests := []struct{ goos, want string }{
		{goos: platform.Linux, want: "installing it (and libnss3-tools) automatically"},
		{goos: platform.Darwin, want: "brew install mkcert"},
	}
	for _, tc := range tests {
		t.Run(tc.goos, func(t *testing.T) {
			trust, _, err := tlsCmd(platform.For(tc.goos)).Find([]string{"trust"})
			if err != nil {
				t.Fatal(err)
			}
			checkTLSText(t, tc.goos, trust.Long, tc.want)
		})
	}
}

func TestPrintBootstrapResultByPlatform(t *testing.T) {
	missing := &arctls.BootstrapResult{MkcertErr: errors.New("run the installer")}
	trusted := &arctls.BootstrapResult{UsedMkcert: true, Trust: &arctls.TrustResult{LinuxTrusted: true}}
	tests := []struct {
		name string
		goos string
		res  *arctls.BootstrapResult
		want string
	}{
		{name: "linux without mkcert", goos: platform.Linux, res: missing, want: "mkcert unavailable — Firefox/Chromium may not trust the certificate"},
		{name: "darwin without mkcert", goos: platform.Darwin, res: missing, want: "browsers will not trust the certificate: run the installer"},
		{name: "linux trusted", goos: platform.Linux, res: trusted, want: "CA installed into system and browser trust stores"},
		{name: "darwin trusted", goos: platform.Darwin, res: trusted, want: "CA installed into the system keychain"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out := captureStdout(t, func() { printBootstrapResult(platform.For(tc.goos), tc.res) })
			checkTLSText(t, tc.goos, out, tc.want)
		})
	}
}
