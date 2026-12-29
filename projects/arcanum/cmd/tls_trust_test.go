package cmd

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/platform"
	arctls "udit.ca/arcanum/internal/tls"
)

const (
	testBrewHint      = "brew install mkcert"
	testRestartNotice = "Restart `arc daemon foreground`"
)

var errTestNoMkcert = errors.New("mkcert is not installed; run `" + testBrewHint + "`")

// stubTLSSetup replaces the steps that would run mkcert.
func stubTLSSetup(t *testing.T, res *arctls.BootstrapResult, mkcertErr error) {
	t.Helper()
	origBootstrap, origEnsure := bootstrapTLSFn, ensureMkcertFn
	t.Cleanup(func() { bootstrapTLSFn, ensureMkcertFn = origBootstrap, origEnsure })
	bootstrapTLSFn = func(string) (*arctls.BootstrapResult, error) { return res, nil }
	ensureMkcertFn = func() (string, bool, error) { return "", false, mkcertErr }
}

// runTLS runs `arc tls <sub>` and returns everything it printed.
func runTLS(t *testing.T, goos, sub string) (string, error) {
	t.Helper()
	cmd := tlsCmd(platform.For(goos))
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs([]string{sub})
	var err error
	out := captureStdout(t, func() { err = cmd.Execute() })
	return out + buf.String(), err
}

func TestTLSTrustOutcomeByPlatform(t *testing.T) {
	trusted := &arctls.BootstrapResult{UsedMkcert: true, Trust: &arctls.TrustResult{LinuxTrusted: true}}
	noMkcert := &arctls.BootstrapResult{
		MkcertErr: errTestNoMkcert,
		Trust:     &arctls.TrustResult{Errors: []string{"run " + testBrewHint}},
	}
	installFailed := &arctls.BootstrapResult{
		UsedMkcert: true,
		Trust:      &arctls.TrustResult{Errors: []string{"mkcert -install: denied"}},
	}
	tests := []struct {
		name        string
		goos        string
		res         *arctls.BootstrapResult
		wantErr     error
		want        string
		wantRestart bool
	}{
		{name: "darwin trusted", goos: platform.Darwin, res: trusted, want: "system keychain", wantRestart: true},
		{name: "darwin without mkcert", goos: platform.Darwin, res: noMkcert, wantErr: errCANotTrusted, want: testBrewHint},
		{name: "darwin install fails", goos: platform.Darwin, res: installFailed, wantErr: errCANotTrusted, want: "mkcert -install: denied"},
		{name: "darwin no trust result", goos: platform.Darwin, res: &arctls.BootstrapResult{UsedMkcert: true}, wantErr: errCANotTrusted},
		{name: "linux trusted", goos: platform.Linux, res: trusted, want: "browser trust stores"},
		{name: "linux untrusted", goos: platform.Linux, res: noMkcert, want: "run " + testBrewHint},
	}
	for _, tc := range tests {
		for _, sub := range []string{"trust", "regenerate"} {
			t.Run(tc.name+" "+sub, func(t *testing.T) {
				t.Setenv("XDG_CONFIG_HOME", t.TempDir())
				stubTLSSetup(t, tc.res, nil)

				out, err := runTLS(t, tc.goos, sub)

				if !errors.Is(err, tc.wantErr) {
					t.Errorf("error = %v, want %v", err, tc.wantErr)
				}
				if !strings.Contains(out, tc.want) {
					t.Errorf("missing %q in %q", tc.want, out)
				}
				if got := strings.Contains(out, testRestartNotice); got != tc.wantRestart {
					t.Errorf("restart notice = %v, want %v: %q", got, tc.wantRestart, out)
				}
				if tc.goos == platform.Darwin && strings.Count(out, testBrewHint) > 1 {
					t.Errorf("brew hint printed more than once: %q", out)
				}
				if strings.Contains(out, "Usage:") {
					t.Errorf("usage printed: %q", out)
				}
			})
		}
	}
}

func TestTLSRegenerateWithoutMkcert(t *testing.T) {
	tests := []struct {
		goos     string
		wantKept bool
	}{
		{goos: platform.Darwin, wantKept: true},
		{goos: platform.Linux, wantKept: false},
	}
	for _, tc := range tests {
		t.Run(tc.goos, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			stubTLSSetup(t, &arctls.BootstrapResult{}, errTestNoMkcert)
			marker := filepath.Join(config.TLSDir(), "server.pem")
			if err := os.MkdirAll(filepath.Dir(marker), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(marker, []byte("old"), 0o600); err != nil {
				t.Fatal(err)
			}

			out, err := runTLS(t, tc.goos, "regenerate")

			_, statErr := os.Stat(marker)
			if kept := statErr == nil; kept != tc.wantKept {
				t.Errorf("certificates kept = %v, want %v", kept, tc.wantKept)
			}
			if got := errors.Is(err, errTestNoMkcert); got != tc.wantKept {
				t.Errorf("error = %v, output %q", err, out)
			}
		})
	}
}

func TestTLSTrustShortByPlatform(t *testing.T) {
	tests := []struct{ goos, want string }{
		{goos: platform.Linux, want: "system and browser trust stores"},
		{goos: platform.Darwin, want: "system keychain"},
	}
	for _, tc := range tests {
		t.Run(tc.goos, func(t *testing.T) {
			trust, _, err := tlsCmd(platform.For(tc.goos)).Find([]string{"trust"})
			if err != nil {
				t.Fatal(err)
			}
			checkTLSText(t, tc.goos, trust.Short, tc.want)
		})
	}
}
