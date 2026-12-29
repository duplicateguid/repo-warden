package cmd

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/platform"
	"udit.ca/arcanum/internal/plugin"
	"udit.ca/arcanum/internal/plugin/plugintest"
	"udit.ca/arcanum/internal/scheduler"
	"udit.ca/arcanum/internal/server"
)

func TestCompleteRuneNamesCoverage(t *testing.T) {
	previous := discoverRunesFn
	t.Cleanup(func() { discoverRunesFn = previous })
	discoverRunesFn = func() ([]*plugin.DiscoveredPlugin, error) {
		return []*plugin.DiscoveredPlugin{
			{Manifest: &plugin.PluginManifest{Name: "alpha", ShortDescription: "first"}},
			{Manifest: &plugin.PluginManifest{Name: "beta", ShortDescription: "second"}},
		}, nil
	}
	got, directive := completeRuneNames(nil, nil, "")
	want := []string{"alpha\tfirst", "beta\tsecond"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("completeRuneNames() = %#v, want %#v", got, want)
	}
	if directive == 0 {
		t.Fatal("completeRuneNames() directive = 0, want no-file directive")
	}

	discoverRunesFn = func() ([]*plugin.DiscoveredPlugin, error) { return nil, errors.New("boom") }
	got, _ = completeRuneNames(nil, nil, "")
	if got != nil {
		t.Fatalf("completeRuneNames() on error = %#v, want nil", got)
	}
}

func TestAmendHelpersCoverage(t *testing.T) {
	repo := makeRepoDir(t, "dirty")
	clean := makeRepoDir(t, "clean")
	missing := makeRepoDir(t, "missing")
	runner := newGitStubRunner()
	seedRepoInfo(runner, repo, "feature", " M file.go", "https://github.com/example/dirty.git")
	seedRepoInfo(runner, clean, "main", "", "https://github.com/example/clean.git")
	runner.set(repo, "", nil, "add", "-A")
	runner.set(repo, "", nil, "commit", "--amend", "--message", "new message")
	runner.set(repo, "", nil, "commit", "--amend", "--no-edit")
	installGitStub(t, runner)

	out := captureStdout(t, func() {
		if err := amendOneRepo(t.Context(), repo, "dirty", "new message", false); err != nil {
			t.Fatalf("amendOneRepo() error: %v", err)
		}
	})
	if !strings.Contains(out, "Amended") {
		t.Fatalf("amendOneRepo() output = %q, want amended", out)
	}

	out = captureStdout(t, func() { amendAllRepos(t.Context(), []string{repo, clean, missing}, "", false) })
	for _, want := range []string{"Amended", "1", "skipped"} {
		if !strings.Contains(out, want) {
			t.Fatalf("amendAllRepos() missing %q in %q", want, out)
		}
	}
}

func TestSyncHelpersCoverage(t *testing.T) {
	repo := makeRepoDir(t, "sync-repo")
	runner := newGitStubRunner()
	seedRepoInfo(runner, repo, "main", "", "https://github.com/example/sync-repo.git")
	seedSyncSuccess(runner, repo)
	installGitStub(t, runner)

	out := captureStdout(t, func() {
		if ok, err := syncOneRepo(t.Context(), repo, "sync-repo", false); err != nil || !ok {
			t.Fatalf("syncOneRepo() error: %v", err)
		}
	})
	if !strings.Contains(out, "fast-forwarded") {
		t.Fatalf("syncOneRepo() output = %q, want fast-forwarded", out)
	}

	out = captureStdout(t, func() {
		if err := dryRunSync(t.Context(), repo, "sync-repo"); err != nil {
			t.Fatalf("dryRunSync() error: %v", err)
		}
	})
	if !strings.Contains(out, "would fast-forward main") {
		t.Fatalf("dryRunSync() output = %q, want fast-forward preview", out)
	}

	out = captureStdout(t, func() { syncAllRepos(t.Context(), []string{repo}, false) })
	if !strings.Contains(out, "synced") {
		t.Fatalf("syncAllRepos() output = %q, want summary", out)
	}
}

func TestDryRunSyncSkipCoverage(t *testing.T) {
	repo := makeRepoDir(t, "skip-repo")
	runner := newGitStubRunner()
	runner.set(repo, ".git", nil, "rev-parse", "--git-dir")
	runner.set(repo, "", errors.New("no upstream"), "rev-parse", "--abbrev-ref", "@{upstream}")
	installGitStub(t, runner)

	out := captureStdout(t, func() {
		if err := dryRunSync(t.Context(), repo, "skip-repo"); err != nil {
			t.Fatalf("dryRunSync() error: %v", err)
		}
	})
	if !strings.Contains(out, "no upstream") {
		t.Fatalf("dryRunSync() output = %q, want no upstream", out)
	}
}

func TestPullAllReposCoverage(t *testing.T) {
	successRepo := makeRepoDir(t, "pull-ok")
	failRepo := makeRepoDir(t, "pull-fail")
	runner := newGitStubRunner()
	seedRepoInfo(runner, successRepo, "main", "", "https://github.com/example/pull-ok.git")
	seedRepoInfo(runner, failRepo, "main", "", "https://github.com/example/pull-fail.git")
	seedPullSuccess(runner, successRepo)
	runner.set(failRepo, "", nil, "fetch", "--all", "--prune")
	runner.set(failRepo, "boom", errors.New("no upstream"), "rev-parse", "--symbolic-full-name", "@{upstream}")
	installGitStub(t, runner)

	out := captureStdout(t, func() { pullAllRepos(t.Context(), []string{successRepo, failRepo}) })
	for _, want := range []string{"OK", "FAILED", "pulled", "failed"} {
		if !strings.Contains(out, want) {
			t.Fatalf("pullAllRepos() missing %q in %q", want, out)
		}
	}
}

func TestSSHRunHelpersCoverage(t *testing.T) {
	repo := makeRepoDir(t, "ssh-repo")
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: repo}}}
	runner := newGitStubRunner()
	seedRepoInfo(runner, repo, "main", "", "https://github.com/example/ssh-repo.git")
	runner.set(repo, "", nil, "remote", "set-url", "origin", "git@github.com:example/ssh-repo.git")
	installGitStub(t, runner)

	out := captureStdout(t, func() {
		if err := runSSHAll(t.Context(), cfg, true); err != nil {
			t.Fatalf("runSSHAll() error: %v", err)
		}
	})
	if !strings.Contains(out, "would switch") || !strings.Contains(out, "git@github.com:example/ssh-repo.git") {
		t.Fatalf("runSSHAll() output = %q, want dry-run conversion", out)
	}

	out = captureStdout(t, func() {
		if err := runSSHSingle(t.Context(), cfg, filepath.Base(repo), false); err != nil {
			t.Fatalf("runSSHSingle() error: %v", err)
		}
	})
	if !strings.Contains(out, "git@github.com:example/ssh-repo.git") {
		t.Fatalf("runSSHSingle() output = %q, want new SSH URL", out)
	}

	if runSSHSingle(t.Context(), cfg, "unknown", true) == nil {
		t.Fatal("runSSHSingle() error = nil, want unknown repo error")
	}
}

func TestRefreshCommandAndReposCoverage(t *testing.T) {
	repo := makeRepoDir(t, "refresh-repo")
	writeTestConfig(t, &config.Config{Repos: []config.RepoEntry{{Path: repo}}})
	runner := newGitStubRunner()
	runner.set(repo, "", nil, "fetch", "--all", "--prune")
	runner.set(repo, "main", nil, "rev-parse", "--abbrev-ref", "HEAD")
	runner.set(repo, "main|origin/main|[behind 1]\nfeature||\ndiverged|origin/diverged|[ahead 1, behind 2]", nil,
		"for-each-ref", "--format=%(refname:short)|%(upstream:short)|%(upstream:track)", "refs/heads/")
	runner.set(repo, "", nil, "merge", "--ff-only", "--no-overwrite-ignore", "@{upstream}")
	installGitStub(t, runner)

	out := captureStdout(t, func() {
		if err := runRefreshCommand(t.Context(), []string{filepath.Base(repo)}, true); err != nil {
			t.Fatalf("runRefreshCommand() error: %v", err)
		}
	})
	for _, want := range []string{"Dry run", "main", "feature", "diverged"} {
		if !strings.Contains(out, want) {
			t.Fatalf("runRefreshCommand() missing %q in %q", want, out)
		}
	}

	if runRefreshCommand(t.Context(), []string{"unknown"}, false) == nil {
		t.Fatal("runRefreshCommand() error = nil, want unknown repo error")
	}
}

func TestRunPRCommandCoverage(t *testing.T) {
	writeTestConfig(t, &config.Config{})
	out := captureStdout(t, func() {
		if err := runPRCommand(context.Background(), nil, false); err != nil {
			t.Fatalf("runPRCommand() no repos error: %v", err)
		}
	})
	if !strings.Contains(out, "No tracked repositories") {
		t.Fatalf("runPRCommand() output = %q, want no repos", out)
	}

	repo := makeRepoDir(t, "pr-repo")
	writeTestConfig(t, &config.Config{Repos: []config.RepoEntry{{Path: repo}}})
	oldPath := os.Getenv("PATH")
	t.Setenv("PATH", t.TempDir())
	if runPRCommand(context.Background(), nil, false) == nil {
		t.Fatal("runPRCommand() error = nil, want missing gh error")
	}
	t.Setenv("PATH", oldPath)
}

func TestRunUpdateCoverage(t *testing.T) {
	cases := []struct {
		name   string
		target string
	}{
		{name: "latest"},
		{name: "target", target: "1.2.3"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := captureStdout(t, func() {
				if err := runUpdate(t.Context(), tc.target); err != nil {
					t.Fatalf("runUpdate() error: %v", err)
				}
			})
			if !strings.Contains(out, "Already up to date") {
				t.Fatalf("runUpdate() output = %q, want already up to date", out)
			}
		})
	}
}

func TestAspectAndRuneCommandConstructorsCoverage(t *testing.T) {
	cmds := []struct {
		name string
		cmd  interface{ UseLine() string }
	}{
		{name: "aspect install", cmd: newAspectInstallCmd()},
		{name: "aspect remove", cmd: newAspectRemoveCmd()},
		{name: "aspect list", cmd: newAspectListCmd()},
		{name: "aspect info", cmd: newAspectInfoCmd()},
		{name: "aspect enable", cmd: newAspectEnableCmd()},
		{name: "aspect disable", cmd: newAspectDisableCmd()},
		{name: "rune install", cmd: newRuneInstallCmd()},
		{name: "rune remove", cmd: newRuneRemoveCmd()},
		{name: "rune list", cmd: newRuneListCmd()},
		{name: "rune info", cmd: newRuneInfoCmd()},
		{name: "rune update", cmd: newRuneUpdateCmd()},
		{name: "rune enable", cmd: newRuneEnableCmd()},
		{name: "rune disable", cmd: newRuneDisableCmd()},
	}
	for _, tc := range cmds {
		t.Run(tc.name, func(t *testing.T) {
			if strings.TrimSpace(tc.cmd.UseLine()) == "" {
				t.Fatalf("%s UseLine() is empty", tc.name)
			}
		})
	}
}

func TestPrintUpdateResultBufferCoverage(t *testing.T) {
	var out bytes.Buffer
	printUpdateResult(&out, &plugin.UpdateResult{Name: "rune", Skipped: true})
	if !strings.Contains(out.String(), "skipped") {
		t.Fatalf("printUpdateResult() = %q, want skipped", out.String())
	}
}

func TestCantripRunCoverage(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("cantrip execution shells out to bash, skipping on Windows")
	}
	repo := makeRepoDir(t, "cantrip-repo")
	writeTestConfig(t, &config.Config{
		Repos: []config.RepoEntry{{Path: repo}},
		Cantrips: map[string]config.Cantrip{
			"hello": {Description: "say hello", Run: "printf hello", Scope: "all"},
			"one":   {Description: "single", Run: "printf one", Scope: "single"},
		},
	})

	cmd := newCantripRunCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"hello"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("cantrip run error: %v", err)
	}
	if !strings.Contains(out.String(), "hello") {
		t.Fatalf("cantrip output = %q, want hello", out.String())
	}

	if runCantrip(newCantripRunCmd(), "missing", "", false) == nil {
		t.Fatal("runCantrip() error = nil, want missing cantrip error")
	}
	if runCantrip(newCantripRunCmd(), "one", "", false) == nil {
		t.Fatal("runCantrip() error = nil, want single-scope repo error")
	}
}

func TestAspectCommandsCoverage(t *testing.T) {
	previous := discoverAspectsFn
	t.Cleanup(func() { discoverAspectsFn = previous })
	discoverAspectsFn = func() ([]*plugin.DiscoveredAspect, error) {
		return []*plugin.DiscoveredAspect{{
			Dir: "/aspects/demo",
			Manifest: &plugin.AspectManifest{
				Name: "demo", Version: "1.0.0", Type: plugin.AspectTypeDashboardWidget,
				ShortDescription: "demo aspect", Entrypoint: "inline",
			},
		}}, nil
	}

	listCmd := newAspectListCmd()
	var listOut bytes.Buffer
	listCmd.SetOut(&listOut)
	if err := listCmd.Execute(); err != nil {
		t.Fatalf("aspect list error: %v", err)
	}
	if !strings.Contains(listOut.String(), "demo aspect") {
		t.Fatalf("aspect list output = %q, want demo", listOut.String())
	}

	infoCmd := newAspectInfoCmd()
	var infoOut bytes.Buffer
	infoCmd.SetOut(&infoOut)
	infoCmd.SetArgs([]string{"demo"})
	if err := infoCmd.Execute(); err != nil {
		t.Fatalf("aspect info error: %v", err)
	}
	if !strings.Contains(infoOut.String(), "Name:") || !strings.Contains(infoOut.String(), "demo") {
		t.Fatalf("aspect info output = %q, want demo", infoOut.String())
	}

	missingCmd := newAspectInfoCmd()
	missingCmd.SetArgs([]string{"missing"})
	if missingCmd.Execute() == nil {
		t.Fatal("aspect info missing error = nil, want error")
	}
}

func TestCodexCommandsCoverage(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	commands := []struct {
		name string
		cmd  func() *cobra.Command
		args []string
		want string
	}{
		{name: "list", cmd: newCodexListCmd, want: "TYPE"},
		{name: "search none", cmd: newCodexSearchCmd, args: []string{"definitely-no-such-codex-entry"}, want: "No matches"},
	}
	for _, tc := range commands {
		t.Run(tc.name, func(t *testing.T) {
			cmd := tc.cmd()
			var out bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetArgs(tc.args)
			if err := cmd.Execute(); err != nil {
				t.Fatalf("%s error: %v", tc.name, err)
			}
			if !strings.Contains(out.String(), tc.want) {
				t.Fatalf("%s output = %q, want %q", tc.name, out.String(), tc.want)
			}
		})
	}

	infoCmd := newCodexInfoCmd()
	var listOut bytes.Buffer
	listCmd := newCodexListCmd()
	listCmd.SetOut(&listOut)
	if err := listCmd.Execute(); err != nil {
		t.Fatalf("codex list for info seed error: %v", err)
	}
	fields := strings.Fields(listOut.String())
	if len(fields) < 7 {
		t.Fatalf("codex list output too short: %q", listOut.String())
	}
	entryName := fields[6]
	var infoOut bytes.Buffer
	infoCmd.SetOut(&infoOut)
	infoCmd.SetArgs([]string{entryName})
	if err := infoCmd.Execute(); err != nil {
		t.Fatalf("codex info error: %v", err)
	}
	if !strings.Contains(infoOut.String(), "Name:") {
		t.Fatalf("codex info output = %q, want Name", infoOut.String())
	}
}

func TestConfiguredCommandBranchesCoverage(t *testing.T) {
	repo := makeRepoDir(t, "configured-repo")
	writeTestConfig(t, &config.Config{Repos: []config.RepoEntry{{Path: repo}}})
	runner := newGitStubRunner()
	seedRepoInfo(runner, repo, "main", " M file.go", "https://github.com/example/configured-repo.git")
	seedSyncSuccess(runner, repo)
	runner.set(repo, "", nil, "add", "-A")
	runner.set(repo, "", nil, "commit", "--amend", "--no-edit")
	seedPullSuccess(runner, repo)
	installGitStub(t, runner)

	cases := []struct {
		name string
		cmd  *cobra.Command
		args []string
		want string
	}{
		{name: "pull single", cmd: pullCmd(), args: []string{filepath.Base(repo)}, want: "OK"},
		{name: "amend single", cmd: amendCmd(), args: []string{filepath.Base(repo), "--no-push"}, want: "Amended"},
		{name: "sync single dry", cmd: syncCmd(), args: []string{filepath.Base(repo), "--dry-run"}, want: "would fast-forward"},
		{name: "ssh single dry", cmd: sshCmd(), args: []string{filepath.Base(repo), "--dry-run"}, want: "git@github.com"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := captureStdout(t, func() {
				tc.cmd.SetArgs(tc.args)
				if err := tc.cmd.Execute(); err != nil {
					t.Fatalf("%s error: %v", tc.name, err)
				}
			})
			if !strings.Contains(out, tc.want) {
				t.Fatalf("%s output = %q, want %q", tc.name, out, tc.want)
			}
		})
	}
}

func TestTLSCommandsCoverage(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, tc := range []struct {
		name string
		cmd  *cobra.Command
		want string
	}{
		{name: "status", cmd: tlsStatusCmd(), want: "CA cert:"},
		{name: "export", cmd: tlsExportCACmd(), want: "ca.pem"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := captureStdout(t, func() {
				if err := tc.cmd.Execute(); err != nil {
					t.Fatalf("%s error: %v", tc.name, err)
				}
			})
			if !strings.Contains(out, tc.want) {
				t.Fatalf("%s output = %q, want %q", tc.name, out, tc.want)
			}
		})
	}
}

func TestRuneCommandsWithTempPluginsCoverage(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	runeDir := filepath.Join(config.RunesDir(), "demo-rune")
	if err := os.MkdirAll(runeDir, 0o755); err != nil {
		t.Fatalf("make rune dir: %v", err)
	}
	manifest := testRuneManifest(func(m *plugin.PluginManifest) {
		m.Source = nil
		m.Platforms = nil
		m.Subcommands = nil
	})
	if err := plugintest.WriteManifest(filepath.Join(runeDir, plugin.ManifestFileName), manifest); err != nil {
		t.Fatalf("write rune manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(runeDir, "demo"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("write rune executable: %v", err)
	}

	listCmd := newRuneListCmd()
	var listOut bytes.Buffer
	listCmd.SetOut(&listOut)
	if err := listCmd.Execute(); err != nil {
		t.Fatalf("rune list error: %v", err)
	}
	if !strings.Contains(listOut.String(), "demo-rune") {
		t.Fatalf("rune list output = %q, want demo-rune", listOut.String())
	}

	updateCmd := newRuneUpdateCmd()
	var updateOut bytes.Buffer
	updateCmd.SetOut(&updateOut)
	updateCmd.SetArgs([]string{"demo-rune"})
	if err := updateCmd.Execute(); err != nil {
		t.Fatalf("rune update error: %v", err)
	}
	if !strings.Contains(updateOut.String(), "skipped") {
		t.Fatalf("rune update output = %q, want skipped", updateOut.String())
	}

	for _, tc := range []struct {
		name string
		cmd  *cobra.Command
		want string
	}{
		{name: "disable", cmd: newRuneDisableCmd(), want: "disabled"},
		{name: "enable", cmd: newRuneEnableCmd(), want: "enabled"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			tc.cmd.SetOut(&out)
			tc.cmd.SetArgs([]string{"demo-rune"})
			if err := tc.cmd.Execute(); err != nil {
				t.Fatalf("%s error: %v", tc.name, err)
			}
			if !strings.Contains(out.String(), tc.want) {
				t.Fatalf("%s output = %q, want %q", tc.name, out.String(), tc.want)
			}
		})
	}

	removeCmd := newRuneRemoveCmd()
	var removeOut bytes.Buffer
	removeCmd.SetOut(&removeOut)
	removeCmd.SetArgs([]string{"demo-rune", "--yes"})
	if err := removeCmd.Execute(); err != nil {
		t.Fatalf("rune remove error: %v", err)
	}
	if !strings.Contains(removeOut.String(), "removed") {
		t.Fatalf("rune remove output = %q, want removed", removeOut.String())
	}
}

func TestAspectEnableDisableRemoveCoverage(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	aspectDir := filepath.Join(config.AspectsDir(), "demo-aspect")
	if err := os.MkdirAll(aspectDir, 0o755); err != nil {
		t.Fatalf("make aspect dir: %v", err)
	}
	manifest := strings.Join([]string{
		"apiVersion: arcanum.dev/v1",
		"name: demo-aspect",
		"version: 1.0.0",
		"shortDescription: Demo aspect",
		"type: dashboard-widget",
		"entrypoint: inline",
		"",
	}, "\n")
	if err := os.WriteFile(filepath.Join(aspectDir, plugin.AspectManifestFileName), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write aspect manifest: %v", err)
	}

	for _, tc := range []struct {
		name string
		cmd  *cobra.Command
		args []string
		want string
	}{
		{name: "disable", cmd: newAspectDisableCmd(), want: "Disabled"},
		{name: "enable", cmd: newAspectEnableCmd(), want: "Enabled"},
		{name: "remove", cmd: newAspectRemoveCmd(), args: []string{"--yes"}, want: "Removed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			tc.cmd.SetOut(&out)
			tc.cmd.SetArgs(append([]string{"demo-aspect"}, tc.args...))
			if err := tc.cmd.Execute(); err != nil {
				t.Fatalf("%s error: %v", tc.name, err)
			}
			if !strings.Contains(out.String(), tc.want) {
				t.Fatalf("%s output = %q, want %q", tc.name, out.String(), tc.want)
			}
		})
		if tc.name == "remove" {
			break
		}
	}
}

func TestForegroundHelperCoverage(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	disabled := false
	cfg := &config.Config{TLS: config.TLSConfig{Enabled: &disabled}, RefreshInterval: 0, ZellijReapIntervalMinutes: 0}
	var out bytes.Buffer
	fgTLS := setupForegroundTLS(cfg, &out)
	if fgTLS.enabled {
		t.Fatal("setupForegroundTLS() enabled = true, want false")
	}

	startForegroundAutoRefresh(context.Background(), cfg, scheduler.New(nil, &out), func(string) bool { return false }, &out)
	if !strings.Contains(out.String(), "Auto-refresh") {
		t.Fatalf("startForegroundAutoRefresh() output = %q, want Auto-refresh", out.String())
	}

	done := startUpdateLoop(context.Background(), &config.Config{AutoUpdate: &disabled}, &lifecycle{
		logWriter: &out, capabilities: platform.For(platform.Linux),
	})
	<-done
	if row := autoUpdateRow(out.String()); !strings.Contains(row, "disabled") {
		t.Fatalf("startUpdateLoop() row = %q, want disabled by the config", row)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	srv := server.New(&config.Config{}, io.Discard, Version)
	startForegroundZellijReaper(ctx, cfg, srv, &out)
	if !strings.Contains(out.String(), "Zellij reaper") {
		t.Fatalf("startForegroundZellijReaper() output = %q, want Zellij reaper", out.String())
	}
	srv.Close()
}

func TestMoreCommandBranchesCoverage(t *testing.T) {
	repo := makeRepoDir(t, "branch-repo")
	writeTestConfig(t, &config.Config{Repos: []config.RepoEntry{{Path: repo}}})
	runner := newGitStubRunner()
	seedRepoInfo(runner, repo, "main", " M file.go", "https://github.com/example/branch-repo.git")
	seedSyncSuccess(runner, repo)
	runner.set(repo, "", nil, "add", "-A")
	runner.set(repo, "", nil, "commit", "--amend", "--no-edit")
	seedPullSuccess(runner, repo)
	installGitStub(t, runner)

	cases := []struct {
		name string
		cmd  *cobra.Command
		args []string
		want string
	}{
		{name: "pull all", cmd: pullCmd(), args: []string{"--all"}, want: "pulled"},
		{name: "amend all", cmd: amendCmd(), args: []string{"--all", "--no-push"}, want: "amended"},
		{name: "sync all dry", cmd: syncCmd(), args: []string{"--all", "--dry-run"}, want: "would fast-forward"},
		{name: "ssh all", cmd: sshCmd(), args: []string{"--all", "--dry-run"}, want: "would switch"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := captureStdout(t, func() {
				tc.cmd.SetArgs(tc.args)
				if err := tc.cmd.Execute(); err != nil {
					t.Fatalf("%s error: %v", tc.name, err)
				}
			})
			if !strings.Contains(out, tc.want) {
				t.Fatalf("%s output = %q, want %q", tc.name, out, tc.want)
			}
		})
	}
}

func TestScanAndStatusCommandsWithReposCoverage(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	scanRoot := t.TempDir()
	repo := filepath.Join(scanRoot, "scan-repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatalf("make scan repo: %v", err)
	}
	runAssignedGit(t, repo, "init", "--quiet")

	scan := scanCmd()
	out := captureStdout(t, func() {
		scan.SetArgs([]string{scanRoot})
		if err := scan.Execute(); err != nil {
			t.Fatalf("scan command error: %v", err)
		}
	})
	if !strings.Contains(out, "Found") || !strings.Contains(out, "scan-repo") {
		t.Fatalf("scan output = %q, want discovered repo", out)
	}

	runner := newGitStubRunner()
	seedRepoInfo(runner, repo, "main", "", "https://github.com/example/scan-repo.git")
	installGitStub(t, runner)
	out = captureStdout(t, func() {
		if err := statusCmd().Execute(); err != nil {
			t.Fatalf("status command error: %v", err)
		}
	})
	if !strings.Contains(out, "repositories") || !strings.Contains(out, "scan-repo") {
		t.Fatalf("status output = %q, want tracked repo", out)
	}
}

func TestUpdateHelpersCoverage(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	previous := discoverAspectsFn
	t.Cleanup(func() { discoverAspectsFn = previous })
	discoverAspectsFn = func() ([]*plugin.DiscoveredAspect, error) { return nil, nil }
	var out bytes.Buffer
	if err := updateAllAspects(commandWithOutput(&out)); err != nil {
		t.Fatalf("updateAllAspects() empty error: %v", err)
	}
	if !strings.Contains(out.String(), "No aspects") {
		t.Fatalf("updateAllAspects() output = %q, want no aspects", out.String())
	}

	out.Reset()
	if err := runUpdateAll(commandWithOutput(&out)); err != nil {
		t.Fatalf("runUpdateAll() empty error: %v", err)
	}
	if !strings.Contains(out.String(), "No runes") {
		t.Fatalf("runUpdateAll() output = %q, want no runes", out.String())
	}

	if updateSingleAspect(commandWithOutput(&out), "missing") == nil {
		t.Fatal("updateSingleAspect() error = nil, want missing aspect error")
	}
}

func commandWithOutput(out *bytes.Buffer) *cobra.Command {
	cmd := &cobra.Command{Use: "test"}
	cmd.SetOut(out)
	cmd.SetErr(out)
	return cmd
}

func TestRunPRCommandWithGHCoverage(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test stubs gh with a /bin/sh script, skipping on Windows")
	}
	repo := initGitHubRepo(t)
	writeTestConfig(t, &config.Config{Repos: []config.RepoEntry{{Path: repo}}})
	gh := fakeGH(t, `{"number":777,"title":"Run command PR","state":"OPEN","reviewDecision":"","statusCheckRollup":[]}`+"\n", "", 0)
	pathDir := filepath.Dir(gh)
	oldPath := os.Getenv("PATH")
	t.Setenv("PATH", pathDir+string(os.PathListSeparator)+oldPath)

	out := captureStdout(t, func() {
		if err := runPRCommand(context.Background(), []string{filepath.Base(repo)}, false); err != nil {
			t.Fatalf("runPRCommand() named error: %v", err)
		}
	})
	if !strings.Contains(out, "#777") {
		t.Fatalf("runPRCommand() output = %q, want PR", out)
	}
}
