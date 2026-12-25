package cmd

import (
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/hostsetup"
	"udit.ca/arcanum/internal/plugin"
)

func TestCantripExists(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		cantrips map[string]config.Cantrip
		want     bool
	}{
		{name: "present", cantrips: map[string]config.Cantrip{"present": {}}, want: true},
		{name: "missing", cantrips: map[string]config.Cantrip{"other": {}}, want: false},
		{name: "nil map", cantrips: nil, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := cantripExists(tc.cantrips, tc.name); got != tc.want {
				t.Fatalf("cantripExists() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestForegroundHelpers(t *testing.T) {
	t.Parallel()

	portTests := []struct {
		name string
		port int
		cfg  *config.Config
		want int
	}{
		{name: "explicit port", port: 9000, cfg: &config.Config{ServerPort: 8420}, want: 9000},
		{name: "config port", port: 0, cfg: &config.Config{ServerPort: 8420}, want: 8420},
	}
	for _, tc := range portTests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := foregroundPort(tc.port, tc.cfg); got != tc.want {
				t.Fatalf("foregroundPort() = %d, want %d", got, tc.want)
			}
		})
	}

	if got := foregroundListenAddress(&config.Config{}); got != "127.0.0.1" {
		t.Fatalf("foregroundListenAddress() = %q, want loopback", got)
	}
	if got := foregroundListenAddress(&config.Config{ListenAddress: "0.0.0.0"}); got != "0.0.0.0" {
		t.Fatalf("foregroundListenAddress() = %q, want configured address", got)
	}
}

func TestForegroundURLHelpers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		tlsEnabled bool
		setupOK    bool
		want       string
	}{
		{name: "http host alias", tlsEnabled: false, setupOK: true, want: "http://arcanum"},
		{name: "https host alias", tlsEnabled: true, setupOK: true, want: "https://arcanum"},
		{name: "http address fallback", tlsEnabled: false, setupOK: false, want: "http://127.0.0.1:8420"},
		{name: "https address fallback", tlsEnabled: true, setupOK: false, want: "https://127.0.0.1:8420"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			host := hostsetup.Result{
				HostsEntryPresent: tc.setupOK,
				CanBindPrivileged: tc.setupOK,
			}
			got := foregroundDashboardURL(foregroundScheme(tc.tlsEnabled), "127.0.0.1", 8420, host)
			if got != tc.want {
				t.Fatalf("foregroundDashboardURL() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestWriteCantripInfo(t *testing.T) {
	t.Parallel()

	var out strings.Builder
	writeCantripInfo(&out, "demo", config.Cantrip{
		Description: "Demo cantrip",
		Run:         "echo demo",
		Scope:       "all",
		Group:       "tools",
		Output:      "terminal",
		Trigger:     "manual",
		Ecosystem:   "go",
		Condition:   "test -f go.mod",
		Confirm:     true,
		Repos:       "api-*",
		Core:        true,
	})

	for _, want := range []string{
		"Name:        demo\n",
		"Group:       tools\n",
		"Confirm:     yes\n",
		"Source:      core\n",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("writeCantripInfo() missing %q in %q", want, out.String())
		}
	}
}

func TestRuneSubcommandMarker(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		sub  plugin.Subcommand
		want string
	}{
		{name: "default", sub: plugin.Subcommand{Default: true}, want: "* "},
		{name: "regular", sub: plugin.Subcommand{}, want: "  "},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := runeSubcommandMarker(tc.sub); got != tc.want {
				t.Fatalf("runeSubcommandMarker() = %q, want %q", got, tc.want)
			}
		})
	}
}
