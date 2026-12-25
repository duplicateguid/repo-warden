package cmd

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"udit.ca/arcanum/internal/config"
)

func TestAspectRemoveConfirmation(t *testing.T) {
	const (
		aspectName = "prompted-aspect"
		prompt     = `Remove aspect "prompted-aspect"? [y/N]`
		aborted    = "Aborted."
	)
	tests := []struct {
		name        string
		args        []string
		stdin       io.Reader
		wantRemoved bool
		wantErr     bool
		wantStderr  []string
	}{
		{name: "yes answer", args: []string{aspectName}, stdin: strings.NewReader("Y\n"), wantRemoved: true, wantStderr: []string{prompt}},
		{name: "no answer", args: []string{aspectName}, stdin: strings.NewReader("n\n"), wantStderr: []string{prompt, aborted}},
		{name: "default answer", args: []string{aspectName}, stdin: strings.NewReader("\n"), wantStderr: []string{prompt, aborted}},
		{name: "end of input", args: []string{aspectName}, stdin: strings.NewReader(""), wantStderr: []string{prompt, aborted}},
		{name: "read failure", args: []string{aspectName}, stdin: iotest.ErrReader(errors.New("boom")), wantErr: true, wantStderr: []string{prompt}},
		{name: "yes flag", args: []string{aspectName, "--yes"}, stdin: strings.NewReader(""), wantRemoved: true},
		{name: "traversal name", args: []string{"..", "--yes"}, stdin: strings.NewReader(""), wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			dir := filepath.Join(config.AspectsDir(), aspectName)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatalf("creating aspect dir: %v", err)
			}

			var stdout, stderr bytes.Buffer
			cmd := newAspectRemoveCmd()
			cmd.SetArgs(tc.args)
			cmd.SetIn(tc.stdin)
			cmd.SetOut(&stdout)
			cmd.SetErr(&stderr)

			if err := cmd.Execute(); (err != nil) != tc.wantErr {
				t.Fatalf("Execute() error = %v, wantErr %v", err, tc.wantErr)
			}
			_, statErr := os.Stat(dir)
			if removed := os.IsNotExist(statErr); removed != tc.wantRemoved {
				t.Errorf("removed = %v, want %v", removed, tc.wantRemoved)
			}
			for _, want := range tc.wantStderr {
				if !strings.Contains(stderr.String(), want) {
					t.Errorf("stderr = %q, want %q", stderr.String(), want)
				}
			}
		})
	}
}
