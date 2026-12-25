package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/cantrip"
	"udit.ca/arcanum/internal/config"
)

func TestResolveCantripAssigned(t *testing.T) {
	t.Parallel()

	cfg := &config.Config{
		Cantrips: map[string]config.Cantrip{
			"user-demo": {Description: "user cantrip", Run: "echo user", Scope: "single"},
		},
	}

	tests := []struct {
		name    string
		lookup  string
		wantRun string
		wantErr bool
	}{
		{name: "user cantrip", lookup: "user-demo", wantRun: "echo user"},
		{name: "core cantrip", lookup: "open-remote", wantErr: false},
		{name: "missing", lookup: "missing", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := resolveCantrip(cfg, tc.lookup)
			if tc.wantErr {
				if err == nil {
					t.Fatal("resolveCantrip() error = nil, want error")
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveCantrip() error: %v", err)
			}
			if tc.wantRun != "" && got.Run != tc.wantRun {
				t.Fatalf("resolveCantrip().Run = %q, want %q", got.Run, tc.wantRun)
			}
			if got.Run == "" {
				t.Fatal("resolveCantrip().Run is empty")
			}
		})
	}
}

func TestTargetReposForCantripAssigned(t *testing.T) {
	t.Parallel()

	cfg := &config.Config{Repos: []config.RepoEntry{
		{Path: "/workspace/alpha"},
		{Path: "/workspace/beta"},
	}}

	tests := []struct {
		name       string
		cantrip    config.Cantrip
		repo       string
		want       []string
		wantAbs    bool
		wantErrSub string
	}{
		{
			name:    "explicit repo wins",
			cantrip: config.Cantrip{Scope: "single"},
			repo:    "relative/repo",
			wantAbs: true,
		},
		{
			name:    "all scope uses config repos",
			cantrip: config.Cantrip{Scope: "all"},
			want:    []string{"/workspace/alpha", "/workspace/beta"},
		},
		{
			name:       "single scope requires repo",
			cantrip:    config.Cantrip{Scope: "single"},
			wantErrSub: "use --repo",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := targetReposForCantrip(cfg, tc.cantrip, "demo", tc.repo)
			if tc.wantErrSub != "" {
				if err == nil {
					t.Fatal("targetReposForCantrip() error = nil, want error")
				}
				if !strings.Contains(err.Error(), tc.wantErrSub) {
					t.Fatalf("targetReposForCantrip() error = %q, want substring %q", err, tc.wantErrSub)
				}
				return
			}
			if err != nil {
				t.Fatalf("targetReposForCantrip() error: %v", err)
			}
			if tc.wantAbs {
				if len(got) != 1 || !filepath.IsAbs(got[0]) || filepath.Base(got[0]) != "repo" {
					t.Fatalf("targetReposForCantrip() = %#v, want one absolute repo path ending in repo", got)
				}
				return
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("targetReposForCantrip() = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestPrintCantripResultsAssigned(t *testing.T) {
	var stdout bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&stdout)

	printCantripResults(cmd, []cantrip.Result{
		{Repo: "/repos/alpha", Output: "ok\n", ExitCode: 0},
		{Repo: "/repos/beta", Output: "boom\n", ExitCode: 2},
		{Repo: "/repos/gamma", Error: "refused", ExitCode: -1},
	})

	if !strings.Contains(stdout.String(), "✓ alpha — ok") {
		t.Fatalf("stdout missing success result: %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "✗ beta (exit 2) — boom") {
		t.Fatalf("stdout missing failure result: %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "✗ gamma (exit -1) — refused") {
		t.Fatalf("stdout missing refusal reason: %q", stdout.String())
	}
}

func TestShowCantripInfoAssigned(t *testing.T) {
	writeAssignedConfig(t, &config.Config{
		Cantrips: map[string]config.Cantrip{
			"info-demo": {
				Description: "Info demo",
				Run:         "echo info",
				Scope:       "all",
				Group:       "assigned",
			},
		},
	})

	var out bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&out)
	if err := showCantripInfo(cmd, "info-demo"); err != nil {
		t.Fatalf("showCantripInfo() error: %v", err)
	}

	for _, want := range []string{"Name:        info-demo", "Description: Info demo", "Group:       assigned", "Source:      user"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("showCantripInfo() missing %q in %q", want, out.String())
		}
	}
}

func TestShowCantripInfoAssignedMissing(t *testing.T) {
	writeAssignedConfig(t, &config.Config{})

	cmd := &cobra.Command{}
	if showCantripInfo(cmd, "missing-demo") == nil {
		t.Fatal("showCantripInfo() error = nil, want error")
	}
}

func TestCompleteCantripNamesAssigned(t *testing.T) {
	writeAssignedConfig(t, &config.Config{
		Cantrips: map[string]config.Cantrip{
			"zzz-user-cantrip": {Run: "echo zzz", Scope: "single"},
		},
	})

	names := completeCantripNames()
	if !sort.StringsAreSorted(names) {
		t.Fatalf("completeCantripNames() = %#v, want sorted", names)
	}
	if !containsAssignedString(names, "zzz-user-cantrip") {
		t.Fatalf("completeCantripNames() = %#v, want user cantrip", names)
	}
}

func writeAssignedConfig(t *testing.T, cfg *config.Config) {
	t.Helper()

	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	if err := config.Save(cfg); err != nil {
		t.Fatalf("saving config: %v", err)
	}
}

func containsAssignedString(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

func TestCompleteCantripNamesAssignedLoadError(t *testing.T) {
	configHome := t.TempDir()
	if err := os.WriteFile(filepath.Join(configHome, "arcanum"), []byte("not a directory"), 0o644); err != nil {
		t.Fatalf("writing config blocker: %v", err)
	}
	t.Setenv("XDG_CONFIG_HOME", configHome)

	if got := completeCantripNames(); got != nil {
		t.Fatalf("completeCantripNames() = %#v, want nil on load error", got)
	}
}

func TestCantripAddCommandAssignedSuccess(t *testing.T) {
	writeAssignedConfig(t, &config.Config{})

	cmd := newCantripAddCmd()
	err := executeCantripCommandAssigned(cmd,
		"demo-add",
		"--description", "added from test",
		"--run", "echo added",
		"--scope", "all",
		"--group", "tests",
		"--output", "terminal",
		"--condition", "test -f go.mod",
		"--confirm",
		"--repos", "api-*",
	)
	if err != nil {
		t.Fatalf("add command error: %v", err)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("loading config: %v", err)
	}
	got, ok := cfg.Cantrips["demo-add"]
	if !ok {
		t.Fatalf("added cantrip missing from config: %#v", cfg.Cantrips)
	}
	if got.Description != "added from test" || got.Run != "echo added" || got.Scope != "all" {
		t.Fatalf("added cantrip core fields = %#v", got)
	}
	if got.Group != "tests" || got.Output != "terminal" || got.Condition != "test -f go.mod" || !got.Confirm || got.Repos != "api-*" {
		t.Fatalf("added cantrip optional fields = %#v", got)
	}
}

func TestCantripListCommandAssigned(t *testing.T) {
	writeAssignedConfig(t, &config.Config{
		Cantrips: map[string]config.Cantrip{
			"aaa-no-group": {Description: "no group", Run: "echo aaa", Scope: "single"},
			"zzz-grouped":  {Description: "has group", Run: "echo zzz", Scope: "all", Group: "custom"},
		},
	})

	var out bytes.Buffer
	cmd := newCantripListCmd()
	cmd.SetOut(&out)
	if err := executeCantripCommandAssigned(cmd); err != nil {
		t.Fatalf("list command error: %v", err)
	}

	for _, want := range []string{"NAME", "aaa-no-group", "single", "-", "user", "zzz-grouped", "custom"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("list output missing %q in %q", want, out.String())
		}
	}
}

func TestCantripAddCommandAssignedValidationErrors(t *testing.T) {
	tests := []struct {
		name       string
		seed       map[string]config.Cantrip
		args       []string
		wantErrSub string
	}{
		{
			name:       "duplicate name",
			seed:       map[string]config.Cantrip{"dupe": {Run: "echo old", Scope: "single"}},
			args:       []string{"dupe", "--run", "echo new"},
			wantErrSub: "already exists",
		},
		{
			name:       "missing run flag",
			args:       []string{"missing-run"},
			wantErrSub: "--run is required",
		},
		{
			name:       "invalid spaced name",
			args:       []string{"bad name", "--run", "echo bad"},
			wantErrSub: "must not contain spaces",
		},
		{
			name:       "quoted placeholder in run",
			args:       []string{"quoted", "--run", "echo '{repo.name}'"},
			wantErrSub: "run: {repo.name} is inside quotes",
		},
		{
			name:       "quoted placeholder in condition",
			args:       []string{"quoted", "--run", "echo", "--condition", `test "{repo}"`},
			wantErrSub: "condition: {repo} is inside quotes",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			writeAssignedConfig(t, &config.Config{Cantrips: tc.seed})

			err := executeCantripCommandAssigned(newCantripAddCmd(), tc.args...)
			if err == nil {
				t.Fatal("add command error = nil, want error")
			}
			if !strings.Contains(err.Error(), tc.wantErrSub) {
				t.Fatalf("add command error = %q, want substring %q", err, tc.wantErrSub)
			}
		})
	}
}

func TestCantripAddCommandAssignedDefaultScope(t *testing.T) {
	writeAssignedConfig(t, &config.Config{})

	cmd := newCantripAddCmd()
	if err := cmd.Flags().Set("run", "echo default"); err != nil {
		t.Fatalf("setting run flag: %v", err)
	}
	if err := cmd.Flags().Set("scope", ""); err != nil {
		t.Fatalf("setting scope flag: %v", err)
	}
	if err := cmd.RunE(cmd, []string{"default-scope"}); err != nil {
		t.Fatalf("add command RunE error: %v", err)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("loading config: %v", err)
	}
	if got := cfg.Cantrips["default-scope"].Scope; got != "single" {
		t.Fatalf("default scope = %q, want single", got)
	}
}

func TestCantripAddCommandAssignedLoadError(t *testing.T) {
	configHome := t.TempDir()
	if err := os.WriteFile(filepath.Join(configHome, "arcanum"), []byte("not a directory"), 0o644); err != nil {
		t.Fatalf("writing config blocker: %v", err)
	}
	t.Setenv("XDG_CONFIG_HOME", configHome)

	err := executeCantripCommandAssigned(newCantripAddCmd(), "load-error", "--run", "echo fail")
	if err == nil {
		t.Fatal("add command error = nil, want load error")
	}
	if !strings.Contains(err.Error(), "loading config") {
		t.Fatalf("add command error = %q, want loading config", err)
	}
}

func TestCantripRemoveCommandAssignedSuccess(t *testing.T) {
	writeAssignedConfig(t, &config.Config{
		Cantrips: map[string]config.Cantrip{
			"delete-me": {Run: "echo delete", Scope: "single"},
			"keep-me":   {Run: "echo keep", Scope: "single"},
		},
	})

	if err := executeCantripCommandAssigned(newCantripRemoveCmd(), "delete-me"); err != nil {
		t.Fatalf("remove command error: %v", err)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("loading config: %v", err)
	}
	if _, ok := cfg.Cantrips["delete-me"]; ok {
		t.Fatalf("removed cantrip still present: %#v", cfg.Cantrips)
	}
	if _, ok := cfg.Cantrips["keep-me"]; !ok {
		t.Fatalf("unrelated cantrip removed: %#v", cfg.Cantrips)
	}
}

func TestCantripRemoveCommandAssignedErrors(t *testing.T) {
	tests := []struct {
		name       string
		seed       map[string]config.Cantrip
		removeName string
		wantErrSub string
	}{
		{
			name:       "nil cantrips",
			removeName: "missing",
			wantErrSub: "not found",
		},
		{
			name:       "missing from non nil map",
			seed:       map[string]config.Cantrip{"other": {Run: "echo other", Scope: "single"}},
			removeName: "missing",
			wantErrSub: "not found",
		},
		{
			name:       "core cantrip",
			removeName: "open-remote",
			wantErrSub: "core cantrip",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			writeAssignedConfig(t, &config.Config{Cantrips: tc.seed})

			err := executeCantripCommandAssigned(newCantripRemoveCmd(), tc.removeName)
			if err == nil {
				t.Fatal("remove command error = nil, want error")
			}
			if !strings.Contains(err.Error(), tc.wantErrSub) {
				t.Fatalf("remove command error = %q, want substring %q", err, tc.wantErrSub)
			}
		})
	}
}

func TestCantripInfoCommandAssigned(t *testing.T) {
	writeAssignedConfig(t, &config.Config{
		Cantrips: map[string]config.Cantrip{
			"cmd-info": {Description: "info via command", Run: "echo info", Scope: "single"},
		},
	})

	var out bytes.Buffer
	cmd := newCantripInfoCmd()
	cmd.SetOut(&out)
	if err := executeCantripCommandAssigned(cmd, "cmd-info"); err != nil {
		t.Fatalf("info command error: %v", err)
	}
	if !strings.Contains(out.String(), "info via command") {
		t.Fatalf("info output missing description: %q", out.String())
	}
}

func TestCantripCompletionCommandsAssigned(t *testing.T) {
	writeAssignedConfig(t, &config.Config{
		Cantrips: map[string]config.Cantrip{
			"completion-demo": {Run: "echo complete", Scope: "single"},
		},
	})

	tests := []struct {
		name string
		cmd  *cobra.Command
	}{
		{name: "run", cmd: newCantripRunCmd()},
		{name: "remove", cmd: newCantripRemoveCmd()},
		{name: "info", cmd: newCantripInfoCmd()},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			names, directive := tc.cmd.ValidArgsFunction(tc.cmd, nil, "")
			if directive != cobra.ShellCompDirectiveNoFileComp {
				t.Fatalf("completion directive = %v, want no file comp", directive)
			}
			if !containsAssignedString(names, "completion-demo") {
				t.Fatalf("completion names = %#v, want completion-demo", names)
			}
		})
	}
}

func TestCantripRemoveCommandAssignedLoadError(t *testing.T) {
	configHome := t.TempDir()
	if err := os.WriteFile(filepath.Join(configHome, "arcanum"), []byte("not a directory"), 0o644); err != nil {
		t.Fatalf("writing config blocker: %v", err)
	}
	t.Setenv("XDG_CONFIG_HOME", configHome)

	err := executeCantripCommandAssigned(newCantripRemoveCmd(), "load-error")
	if err == nil {
		t.Fatal("remove command error = nil, want load error")
	}
	if !strings.Contains(err.Error(), "loading config") {
		t.Fatalf("remove command error = %q, want loading config", err)
	}
}

func TestShowCantripInfoAssignedLoadError(t *testing.T) {
	configHome := t.TempDir()
	if err := os.WriteFile(filepath.Join(configHome, "arcanum"), []byte("not a directory"), 0o644); err != nil {
		t.Fatalf("writing config blocker: %v", err)
	}
	t.Setenv("XDG_CONFIG_HOME", configHome)

	if showCantripInfo(&cobra.Command{}, "anything") == nil {
		t.Fatal("showCantripInfo() error = nil, want load error")
	}
}

func executeCantripCommandAssigned(cmd *cobra.Command, args ...string) error {
	cmd.SetArgs(args)
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	return cmd.Execute()
}
