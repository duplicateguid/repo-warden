package server

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
)

func writeSubagentRecord(t *testing.T, dirs familiar.LineageDirs, session, agent string) {
	t.Helper()
	dir := filepath.Join(dirs.Projects, "project", session, "subagents")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, agent+".meta.json"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

func newLineageServer(t *testing.T, g GitService, source familiar.Source, dirs familiar.LineageDirs) *Server {
	t.Helper()
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: famRepo}}}
	s := NewWithDeps(cfg, g, &mockScanner{}, func(*config.Config) error { return nil },
		WithSessionDir(t.TempDir()), WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()),
		WithTestSessionSource(source), WithTestLineageDirs(dirs))
	s.logWriter = io.Discard
	t.Cleanup(s.Close)
	return s
}

func TestFamiliarsCarryParents(t *testing.T) {
	const agentTree = famRepo + "/.claude/worktrees/agent-a1"
	g := newFamGit()
	list := famWorktrees()
	list[1].Path = agentTree
	g.listWorktrees = func(string) ([]git.WorktreeInfo, error) { return list, nil }
	source := &fakeSource{}
	source.set(famSession("one", famOutside, familiar.StatusBusy))
	dirs := familiar.LineageDirs{Projects: t.TempDir()}
	writeSubagentRecord(t, dirs, "one", "agent-a1")
	s := newLineageServer(t, g, source, dirs)

	var resp familiar.ListResponse
	if status := serve(t, s, http.MethodGet, "/api/familiars", "", &resp); status != http.StatusOK {
		t.Fatalf("status %d", status)
	}
	if len(resp.Rows) != 1 || resp.Rows[0].Parent != "one" {
		t.Fatalf("rows = %+v", resp.Rows)
	}
}

func TestReloadLineage(t *testing.T) {
	dirs := familiar.LineageDirs{Projects: t.TempDir()}
	s := newLineageServer(t, newFamGit(), &fakeSource{}, dirs)
	changes := make(chan notification.Event, 4)
	unsubscribe := s.eventBus.Subscribe(
		notification.SubscribeFilter{EventTypes: []notification.EventType{familiar.EventFamiliarChanged}},
		func(e notification.Event) { changes <- e })
	t.Cleanup(unsubscribe)

	s.reloadLineage() // the first read announces nothing
	writeSubagentRecord(t, dirs, "one", "agent-a1")
	cached := s.currentLineage()
	if !cached.Equal(familiar.ReadLineage(familiar.LineageDirs{})) {
		t.Error("the records were read again without being asked")
	}
	s.reloadLineage()
	receive(t, changes)
	if s.currentLineage().Equal(cached) {
		t.Error("the new record was not read")
	}
}

func TestReloadLineageWhileDisabled(t *testing.T) {
	s, aspects := newToggleServer(t, newFamGit(), &fakeSource{})
	disableOnDisk(t, aspects, false)
	if got := s.currentLineage(); !got.Equal(familiar.Lineage{}) || s.familiars.lineage.Load() != nil {
		t.Errorf("read while disabled: %+v", got)
	}
}

func TestRefreshReadsLineageAgain(t *testing.T) {
	dirs := familiar.LineageDirs{Projects: t.TempDir()}
	s := newLineageServer(t, newFamGit(), &fakeSource{}, dirs)
	before := s.currentLineage()
	writeSubagentRecord(t, dirs, "one", "agent-a1")

	if status := serve(t, s, http.MethodPost, routeRefreshFamiliars, "", nil); status != http.StatusNoContent {
		t.Fatalf("status %d", status)
	}
	if s.currentLineage().Equal(before) {
		t.Error("the new record was not read")
	}
}
