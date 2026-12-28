package cmd

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/codex"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/plugin"
)

func TestContainsCoverage(t *testing.T) {
	tests := []struct {
		name  string
		items []string
		find  string
		want  bool
	}{
		{name: "present", items: []string{"alpha", "beta"}, find: "beta", want: true},
		{name: "missing", items: []string{"alpha"}, find: "gamma", want: false},
		{name: "empty", items: nil, find: "alpha", want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := contains(tc.items, tc.find); got != tc.want {
				t.Fatalf("contains() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRenderScanResultsCoverage(t *testing.T) {
	out := captureStdout(t, func() {
		renderScanResults([]string{"/repos/new", "/repos/old"}, []string{"/repos/gone"}, []string{"/repos/new"})
	})
	for _, want := range []string{"/repos/new", "NEW", "/repos/old", "/repos/gone", "GONE"} {
		if !strings.Contains(out, want) {
			t.Fatalf("renderScanResults() missing %q in %q", want, out)
		}
	}
}

func TestStatusHelpersCoverage(t *testing.T) {
	repo := makeRepoDir(t, "clean-repo")
	missing := makeRepoDir(t, "missing-repo")
	runner := newGitStubRunner()
	seedRepoInfo(runner, repo, "main", "", "https://github.com/example/clean-repo.git")
	installGitStub(t, runner)

	rows, counts := collectRepoRows(t.Context(), []string{repo, missing})
	if len(rows) != 2 {
		t.Fatalf("collectRepoRows() len = %d, want 2", len(rows))
	}
	if counts["clean"] != 1 {
		t.Fatalf("collectRepoRows() clean count = %d, want 1", counts["clean"])
	}
	if rows[1].err == nil {
		t.Fatal("collectRepoRows() second row err = nil, want error")
	}

	badges := renderSummaryBadges(map[string]int{"clean": 1, "uncommitted": 2, "ahead": 3, "behind": 4, "diverged": 5, "conflict": 6})
	for _, want := range []string{"clean", "uncommitted", "ahead", "behind", "diverged", "conflict"} {
		if !strings.Contains(badges, want) {
			t.Fatalf("renderSummaryBadges() missing %q in %q", want, badges)
		}
	}

	tableOut := buildStatusTable(rows).Render()
	for _, want := range []string{"clean-repo", "main", "clean", "missing-repo", "error"} {
		if !strings.Contains(tableOut, want) {
			t.Fatalf("buildStatusTable() missing %q in %q", want, tableOut)
		}
	}
}

func TestStatusCmdCoverage(t *testing.T) {
	writeTestConfig(t, &config.Config{})
	out := captureStdout(t, func() {
		if err := statusCmd().Execute(); err != nil {
			t.Fatalf("statusCmd() error: %v", err)
		}
	})
	if !strings.Contains(out, "No tracked repositories") {
		t.Fatalf("statusCmd() output = %q, want no repos", out)
	}
}

func TestAspectPrintHelpersCoverage(t *testing.T) {
	disabled := false
	aspect := &plugin.DiscoveredAspect{
		Dir: "/aspects/demo",
		Manifest: &plugin.AspectManifest{
			Name: "demo", Version: "1.2.3", Type: plugin.AspectTypeDetailPane,
			ShortDescription: "short", LongDescription: "long details", Author: "Ada",
			Homepage: "https://example.test", Entrypoint: "index.js", Enabled: &disabled,
			Tabs:     []plugin.AspectTab{{ID: "summary", Label: "Summary", Icon: "✨"}},
			Source:   &plugin.SourceInfo{Type: "git", URL: "https://example.test/aspect.git"},
			Examples: []string{"arc aspect info demo"},
		},
	}
	var out bytes.Buffer
	if err := printAspectInfo(&out, aspect); err != nil {
		t.Fatalf("printAspectInfo() error: %v", err)
	}
	for _, want := range []string{"Name:", "demo", "long details", "Author:", "Tabs:", "summary", "Source: git", "Examples:"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("printAspectInfo() missing %q in %q", want, out.String())
		}
	}

	cases := []struct {
		name string
		res  *plugin.UpdateResult
		want string
	}{
		{name: "skipped", res: &plugin.UpdateResult{Name: "demo", Skipped: true}, want: "skipped"},
		{name: "up to date", res: &plugin.UpdateResult{Name: "demo", OldVersion: "1.0.0", UpToDate: true}, want: "already up to date"},
		{name: "updated", res: &plugin.UpdateResult{Name: "demo", OldVersion: "1.0.0", NewVersion: "1.1.0"}, want: "updated v1.0.0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			printAspectUpdateResult(&buf, tc.res)
			if !strings.Contains(buf.String(), tc.want) {
				t.Fatalf("printAspectUpdateResult() = %q, want %q", buf.String(), tc.want)
			}
		})
	}
}

func TestCompleteAspectNamesCoverage(t *testing.T) {
	previous := discoverAspectsFn
	t.Cleanup(func() { discoverAspectsFn = previous })
	discoverAspectsFn = func() ([]*plugin.DiscoveredAspect, error) {
		return []*plugin.DiscoveredAspect{{Manifest: &plugin.AspectManifest{Name: "one"}}, {Manifest: &plugin.AspectManifest{Name: "two"}}}, nil
	}
	if got := completeAspectNames(); !reflect.DeepEqual(got, []string{"one", "two"}) {
		t.Fatalf("completeAspectNames() = %#v", got)
	}
	discoverAspectsFn = func() ([]*plugin.DiscoveredAspect, error) { return nil, errors.New("boom") }
	if got := completeAspectNames(); got != nil {
		t.Fatalf("completeAspectNames() on error = %#v, want nil", got)
	}
}

func TestCodexHelpersCoverage(t *testing.T) {
	idx := &codex.CodexIndex{
		Runes:    []codex.CodexEntry{{Name: "rune-one"}},
		Aspects:  []codex.CodexEntry{{Name: "aspect-one"}},
		Cantrips: []codex.CodexEntry{{Name: "cantrip-one"}},
	}
	cases := []struct {
		name  string
		entry codex.CodexEntry
		want  string
	}{
		{name: "rune", entry: idx.Runes[0], want: "rune"},
		{name: "aspect", entry: idx.Aspects[0], want: "aspect"},
		{name: "cantrip", entry: idx.Cantrips[0], want: "cantrip"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := codexEntryType(tc.entry, idx); got != tc.want {
				t.Fatalf("codexEntryType() = %q, want %q", got, tc.want)
			}
		})
	}

	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	loaded, err := loadCodexIndex()
	if err != nil {
		t.Fatalf("loadCodexIndex() error: %v", err)
	}
	if loaded == nil {
		t.Fatal("loadCodexIndex() = nil, want index")
	}
}
