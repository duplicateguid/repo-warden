package cmd

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"udit.ca/arcanum/internal/platform"
)

// stubStartProcess records the command lines that would have been started.
func stubStartProcess(t *testing.T, err error) *[][]string {
	t.Helper()
	saved := startProcess
	t.Cleanup(func() { startProcess = saved })
	started := &[][]string{}
	startProcess = func(name string, args ...string) error {
		*started = append(*started, append([]string{name}, args...))
		return err
	}
	return started
}

func TestOpenDashboard(t *testing.T) {
	const url = "https://arcanum"
	tests := []struct {
		name      string
		goos      string
		asService bool
		startErr  error
		want      []string
	}{
		{name: "darwin uses open", goos: platform.Darwin, want: []string{"open", url}},
		{name: "linux uses xdg-open", goos: platform.Linux, want: []string{"xdg-open", url}},
		{name: "a failed start is ignored", goos: platform.Linux, startErr: errors.New("no opener"), want: []string{"xdg-open", url}},
		{name: "darwin as a service opens nothing", goos: platform.Darwin, asService: true},
		{name: "linux as a service opens nothing", goos: platform.Linux, asService: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			started := stubStartProcess(t, tc.startErr)

			openDashboard(tc.goos, url, tc.asService)

			var want [][]string
			if tc.want != nil {
				want = [][]string{tc.want}
			}
			if !slices.EqualFunc(*started, want, slices.Equal) {
				t.Errorf("started %q, want %q", *started, want)
			}
		})
	}
}

func TestStartProcessReportsAMissingProgram(t *testing.T) {
	if err := startProcess(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("startProcess() = nil, want an error")
	}
}
