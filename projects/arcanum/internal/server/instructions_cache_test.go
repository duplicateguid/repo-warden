package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/instructions"
)

// gatedOptions makes every build of s wait for a value in the returned channel,
// after it sent one to started.
func gatedOptions(t *testing.T, s *Server) (started chan struct{}, release chan error) {
	t.Helper()
	started, release = make(chan struct{}, 8), make(chan error, 8)
	inner := s.instructions.options
	s.instructions.options = func() (instructions.Options, error) {
		started <- struct{}{}
		if err := <-release; err != nil {
			return instructions.Options{}, err
		}
		return inner()
	}
	return started, release
}

func waitBuild(t *testing.T, build *instructionsBuild) (instructions.Report, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), famWait)
	defer cancel()
	return build.wait(ctx)
}

func repoIDs(report instructions.Report) []string {
	ids := []string{}
	for _, repo := range report.Repos {
		ids = append(ids, repo.RepoID)
	}
	return ids
}

func TestRequestInstructionsQueuesOneBuild(t *testing.T) {
	f := newInstructionsFixture(t)
	other := t.TempDir()
	started, release := gatedOptions(t, f.server)

	first := f.server.requestInstructions([]string{f.repo})
	receive(t, started)
	second := f.server.requestInstructions([]string{f.repo})
	third := f.server.requestInstructions([]string{f.repo, other})
	if second == first {
		t.Error("a request made during a build must get a later one")
	}
	if third != second {
		t.Error("requests made during a build must share the next one")
	}
	if got := f.server.instructions.covering([]string{f.repo}); got != first {
		t.Error("the running build covers its repositories")
	}
	if got := f.server.instructions.covering([]string{f.repo, other}); got != second {
		t.Error("the waiting build covers the repositories asked for last")
	}

	release <- nil
	release <- nil
	if _, err := waitBuild(t, first); err != nil {
		t.Fatal(err)
	}
	report, err := waitBuild(t, second)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{git.PathToID(f.repo), git.PathToID(other)}; !slices.Equal(repoIDs(report), want) {
		t.Errorf("repositories = %q, want %q", repoIDs(report), want)
	}
	if len(started) != 1 {
		t.Errorf("%d more builds started, want 1", len(started))
	}
}

func TestFailedBuildKeepsTheLastReport(t *testing.T) {
	f := newInstructionsFixture(t)
	paths := []string{f.repo}
	good := f.server.requestInstructions(paths)
	if _, err := waitBuild(t, good); err != nil {
		t.Fatal(err)
	}
	_, release := gatedOptions(t, f.server)
	want := errors.New("no home")
	release <- want
	if _, err := waitBuild(t, f.server.requestInstructions(paths)); !errors.Is(err, want) {
		t.Errorf("err = %v, want %v", err, want)
	}
	if got := f.server.instructions.covering(paths); got != good {
		t.Error("a failed build must leave the last report in place")
	}
}

func TestInstructionsBuildEndsWithTheServer(t *testing.T) {
	f := newInstructionsFixture(t)
	paths := []string{f.repo}
	started, release := gatedOptions(t, f.server)
	running := f.server.requestInstructions(paths)
	receive(t, started)
	waiting := f.server.requestInstructions(paths)

	f.server.work.Stop(errStopping)
	release <- nil
	release <- nil
	for name, build := range map[string]*instructionsBuild{"running": running, "waiting": waiting} {
		if _, err := waitBuild(t, build); !errors.Is(err, errStopping) {
			t.Errorf("%s: err = %v, want %v", name, err, errStopping)
		}
	}
	f.server.Close()
	if _, err := waitBuild(t, f.server.requestInstructions(paths)); !errors.Is(err, errStopping) {
		t.Errorf("after Close: err = %v, want %v", err, errStopping)
	}
}

func TestInstructionsWaitEndsWithTheRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := newInstructionsBuild(nil).wait(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want %v", err, context.Canceled)
	}
}

func TestCurrentInstructionsFollowsTheTrackedRepositories(t *testing.T) {
	f := newInstructionsFixture(t)
	first, err := f.server.currentInstructions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	again, err := f.server.currentInstructions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !again.CheckedAt.Equal(first.CheckedAt) {
		t.Error("a second request must get the same report")
	}

	gone := filepath.Join(t.TempDir(), "gone")
	other := t.TempDir()
	if err := f.server.updateConfig(func() {
		f.server.cfg.Repos = []config.RepoEntry{{Path: gone}, {Path: other}}
	}); err != nil {
		t.Fatal(err)
	}
	changed, err := f.server.currentInstructions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{git.PathToID(other)}; !slices.Equal(repoIDs(changed), want) {
		t.Errorf("repositories = %q, want %q", repoIDs(changed), want)
	}
}

func TestScanRebuildsTheInstructions(t *testing.T) {
	root := t.TempDir()
	s := scanServer(t, &config.Config{ScanRoots: []string{root}}, map[string][]string{root: {root}})
	started, release := gatedOptions(t, s)
	if status, _ := postScan(t, s, ""); status != http.StatusOK {
		t.Fatalf("status %d", status)
	}
	receive(t, started)
	build := s.instructions.covering([]string{root})
	release <- nil
	if build == nil {
		t.Fatal("no build for the scanned repositories")
	}
	if _, err := waitBuild(t, build); err != nil {
		t.Error(err)
	}
}

func TestInstructionsConcurrentUse(t *testing.T) {
	f := newInstructionsFixture(t)
	var wg sync.WaitGroup
	for i := range 24 {
		wg.Go(func() {
			target, method := instructionsPath, http.MethodGet
			switch i % 3 {
			case 0:
				target, method = instructionsPath+"/refresh", http.MethodPost
			case 1:
				target = instructionFilePath(f.file(t, "AGENTS.md").ID)
			}
			if rr := serveRecorder(f.server, method, target, ""); rr.Code != http.StatusOK {
				t.Errorf("%s %s: status %d: %s", method, target, rr.Code, rr.Body)
			}
		})
	}
	wg.Wait()
}

// TestABuildOutOfTimeReturnsWhatItHas: a build whose time is over does not
// fail, which would leave every repository without a report. It marks what it
// did not look through.
func TestABuildOutOfTimeReturnsWhatItHas(t *testing.T) {
	f := newInstructionsFixture(t)
	var log bytes.Buffer
	f.server.logWriter = &log
	f.server.instructions.timeout = -1
	paths := []string{f.repo}
	report, err := waitBuild(t, f.server.requestInstructions(paths))
	if err != nil {
		t.Fatal(err)
	}
	if !report.UserPartial || len(report.Repos) != 1 || !report.Repos[0].Partial {
		t.Errorf("user partial %v, repositories %+v", report.UserPartial, report.Repos)
	}
	if len(report.Findings) != 0 {
		t.Errorf("findings %v for what was not looked at", report.Findings)
	}
	if !strings.Contains(log.String(), usersFilesName) || !strings.Contains(log.String(), git.PathToID(f.repo)) {
		t.Errorf("log = %q", log.String())
	}
	if f.server.instructions.covering(paths) == nil {
		t.Error("the report is not kept")
	}
}

func TestCloseDuringAnInstructionsBuild(t *testing.T) {
	f := newInstructionsFixture(t)
	started, release := gatedOptions(t, f.server)
	build := f.server.requestInstructions([]string{f.repo})
	receive(t, started)

	closed := make(chan struct{})
	go func() {
		defer close(closed)
		f.server.Close()
	}()
	receive(t, f.server.work.Context().Done())
	release <- nil
	receive(t, closed)
	report, err := waitBuild(t, build)
	if !errors.Is(err, errStopping) || len(report.Files) != 0 {
		t.Errorf("files %d, err = %v", len(report.Files), err)
	}
}

// TestABuildLogsWhatItDidNotCover: a repository with more findings than the
// report takes for one file is named in the log, since the report itself does
// not say that some were left out.
func TestABuildLogsWhatItDidNotCover(t *testing.T) {
	f := newInstructionsFixture(t)
	var log bytes.Buffer
	f.server.logWriter = &log
	paths := []string{f.repo}
	if _, err := waitBuild(t, f.server.requestInstructions(paths)); err != nil {
		t.Fatal(err)
	}
	if log.Len() != 0 {
		t.Errorf("log = %q for a repository that was covered", log.String())
	}
	var imports strings.Builder
	for i := range 200 {
		_, _ = fmt.Fprintf(&imports, "@gone%d.md\n", i)
	}
	writeInstruction(t, filepath.Join(f.repo, "CLAUDE.md"), imports.String())
	report, err := waitBuild(t, f.server.requestInstructions(paths))
	if err != nil {
		t.Fatal(err)
	}
	id := git.PathToID(f.repo)
	if len(report.Findings) == 0 || len(report.Findings) >= 200 || !strings.Contains(log.String(), id) {
		t.Errorf("%d findings, log = %q", len(report.Findings), log.String())
	}
}

func TestCutShortNamesWhatIsPartial(t *testing.T) {
	report := instructions.Report{UserPartial: true, Repos: []instructions.Repo{{RepoID: "a"}, {RepoID: "b", Partial: true}}}
	if got, want := cutShort(report), []string{usersFilesName, "b"}; !slices.Equal(got, want) {
		t.Errorf("cut short = %v, want %v", got, want)
	}
}
