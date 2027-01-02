package server

// An agent session changes the instruction files of its repository itself, so
// while one is open nothing else proposes or writes there. What waits stays, and can
// be approved once it ends if its files are unchanged. An Approve or Undo that is
// writing there when a session starts is waited for first. The functions below say
// when a session starts, whether it is still open, and when something is written.
//
// A session that ends with its page is marked here for as long as it is open. One
// that runs in a job outlives this process, so it is marked only while it starts:
// from then on the record of its job says whether it has ended.
//
// A checkout can be tracked under more than one path, such as its own and one through
// a link, and has an ID for each. The lock of a repository is for the checkout, and so
// is all of this: see checkoutIDs.

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"

	"udit.ca/arcanum/internal/background"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/instructions"
	"udit.ca/arcanum/internal/instructions/pass"
	"udit.ca/arcanum/internal/repolock"
)

var (
	// errAgentSession is why nothing is proposed, applied or undone in a repository.
	errAgentSession = errors.New(agentSessionText)
	// errShortening is why no agent session starts in a repository.
	errShortening = errors.New("a file of this repository is being shortened: wait until that ends, or cancel it")
)

// agentSessionText is shown to the user as it is.
const agentSessionText = "An agent is working in this repository"

// agentSessions are the repositories marked as having an agent session. The zero
// value has none. Server.agentRepoIDs also knows the sessions that run in jobs.
type agentSessions struct {
	// starting is held while a session or a pass starts, so that neither misses
	// the other. It may be held for as long as a report takes.
	starting sync.Mutex

	mu sync.Mutex
	// open counts the sessions of each repository, by its ID.
	open map[string]int
	// writes has, for each checkout that a proposal is being written in, by its
	// git.CanonicalPath, what is closed when that has ended. There is one at a time,
	// which holds the repository.
	writes map[string]chan struct{}
}

// mark counts one more session, until the function that it returns is called.
func (a *agentSessions) mark(repoID string) (ended func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.open == nil {
		a.open = map[string]int{}
	}
	a.open[repoID]++
	return sync.OnceFunc(func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.open[repoID]--; a.open[repoID] == 0 {
			delete(a.open, repoID)
		}
	})
}

// writing notes that a proposal is being written in the repository, until the
// function that it returns is called.
func (a *agentSessions) writing(repoPath string) (ended func()) {
	checkout := git.CanonicalPath(repoPath)
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.writes == nil {
		a.writes = map[string]chan struct{}{}
	}
	done := make(chan struct{})
	a.writes[checkout] = done
	return func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		delete(a.writes, checkout)
		close(done)
	}
}

// waitForWrite returns once nothing that was being written in the repository when it
// was called still is, or reports false if ctx ends first.
func (a *agentSessions) waitForWrite(ctx context.Context, repoPath string) bool {
	checkout := git.CanonicalPath(repoPath)
	a.mu.Lock()
	done, found := a.writes[checkout]
	a.mu.Unlock()
	return !found || background.Wait(ctx, done)
}

func (a *agentSessions) repoIDs() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Collect(maps.Keys(a.open))
}

// checkoutIDs are the IDs of the checkout at repoPath: that of the path, and those of
// every tracked path that leads to the same one.
func (s *Server) checkoutIDs(repoPath string) []string {
	ids := []string{git.PathToID(repoPath)}
	checkout := git.CanonicalPath(repoPath)
	for _, tracked := range s.RepoPaths() {
		if git.CanonicalPath(tracked) == checkout {
			ids = append(ids, git.PathToID(tracked))
		}
	}
	return ids
}

// agentRepoIDs are the repositories that an agent session works in, in order, with
// every ID that their checkouts have. It is never nil.
func (s *Server) agentRepoIDs() []string {
	// The marks first: one is taken off only once the job of its session is on file,
	// so a session that is starting is in one of the two.
	ids := s.agents.repoIDs()
	inJobs, err := s.jobs.SessionRepos()
	if err != nil {
		s.logf("instructions: looking for agent sessions: %v\n", err)
	}
	ids = append(ids, inJobs...)
	for _, id := range slices.Clone(ids) {
		// Of one that is not tracked any more, only the ID is known.
		if path := s.findRepoByID(id); path != "" {
			ids = append(ids, s.checkoutIDs(path)...)
		}
	}
	slices.Sort(ids)
	return append([]string{}, slices.Compact(ids)...)
}

// agentAtWorkIn reports whether an agent session is open in the repository with the
// ID.
func (s *Server) agentAtWorkIn(repoID string) bool {
	return slices.Contains(s.agentRepoIDs(), repoID)
}

// agentSessionStarted is called before an agent session starts in the repository
// tracked at repoPath. It fails while a file of the repository is being shortened.
// Otherwise agentAtWork reports true until ended is called, which may be more than
// once, and for a session in a job until the job has ended. It returns only when no
// proposal is being written in the repository any more. That fails with
// repolock.ErrClosed if the server is stopped.
func (s *Server) agentSessionStarted(repoPath string) (ended func(), err error) {
	report, err := s.currentInstructions(s.changeContext())
	if err != nil {
		return nil, err
	}
	ended, err = s.markAgentSession(report, repoPath)
	if err != nil {
		return nil, err
	}
	// Marked first: a write that starts from now on sees that, and does not run.
	if !s.agents.waitForWrite(s.changeContext(), repoPath) {
		ended()
		return nil, repolock.ErrClosed
	}
	return ended, nil
}

// markAgentSession marks the repository, unless a file of it is being shortened.
func (s *Server) markAgentSession(report instructions.Report, repoPath string) (ended func(), err error) {
	s.agents.starting.Lock()
	defer s.agents.starting.Unlock()
	if s.isShorteningIn(report, repoPath) {
		return nil, errShortening
	}
	return s.agents.mark(git.PathToID(repoPath)), nil
}

// whileNoAgent runs write, which writes the files of a proposal in the repository
// tracked at repoPath, unless an agent session is open there. One that starts
// meanwhile waits for it. The caller holds the repository.
func (s *Server) whileNoAgent(repoPath string, write func() error) error {
	// Noted first, and only then looked for a session: see agentSessionStarted.
	defer s.agents.writing(repoPath)()
	if s.agentAtWork(repoPath) {
		return errAgentSession
	}
	return write()
}

// agentAtWork reports whether an agent session is open in the repository tracked at
// repoPath, under whichever of its paths.
func (s *Server) agentAtWork(repoPath string) bool {
	return slices.ContainsFunc(s.checkoutIDs(repoPath), s.agentAtWorkIn)
}

// isShorteningIn reports whether the pass that runs works on a file of the
// repository tracked at repoPath, or on one of the user's own that is linked into it.
func (s *Server) isShorteningIn(report instructions.Report, repoPath string) bool {
	current, ok := s.passes.Current()
	if !ok || current.Status != pass.StatusRunning {
		return false
	}
	file, _ := report.File(current.FileID)
	ids := s.checkoutIDs(repoPath)
	return slices.Contains(ids, current.RepoID) || slices.Contains(ids, file.RealRepoID)
}

// agentAtWorkOnFinding reports whether an agent session is open in the repository
// of the finding.
func (s *Server) agentAtWorkOnFinding(report instructions.Report, id string) bool {
	return slices.ContainsFunc(report.Findings, func(f instructions.Finding) bool {
		return f.ID == id && s.agentAtWorkIn(f.RepoID)
	})
}

// startPass starts a pass, unless an agent session is open in the repository of the
// file, or in the one that the file is linked into.
func (s *Server) startPass(ctx context.Context, kind pass.Kind, file instructions.File, active instructions.Tool) (pass.Pass, error) {
	s.agents.starting.Lock()
	defer s.agents.starting.Unlock()
	if s.agentAtWorkIn(file.RepoID) || s.agentAtWorkIn(file.RealRepoID) {
		return pass.Pass{}, errAgentSession
	}
	return s.passes.Start(ctx, kind, file, active)
}
