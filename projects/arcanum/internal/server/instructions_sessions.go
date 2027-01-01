package server

// An agent session changes the instruction files of its repository itself, so
// while one is open nothing else proposes or writes there: what waits is deleted
// when it starts, and the two functions below say when it starts and whether it is
// still open.

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/instructions"
	"udit.ca/arcanum/internal/instructions/pass"
)

var (
	// errAgentSession is why nothing is proposed, applied or undone in a repository.
	errAgentSession = errors.New(agentSessionText)
	// errShortening is why no agent session starts in a repository.
	errShortening = errors.New("a file of this repository is being shortened: wait until that ends, or cancel it")
)

// agentSessionText is shown to the user as it is.
const agentSessionText = "An agent is working in this repository"

// agentSessions are the repositories that an agent session works in. The zero
// value has none.
type agentSessions struct {
	// starting is held while a session or a pass starts, so that neither misses
	// the other. It may be held for as long as a report takes.
	starting sync.Mutex

	mu sync.Mutex
	// open counts the sessions of each repository, by its ID.
	open map[string]int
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

func (a *agentSessions) has(repoID string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.open[repoID] > 0
}

// repoIDs are the repositories with a session, in order. It is never nil.
func (a *agentSessions) repoIDs() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string{}, slices.Sorted(maps.Keys(a.open))...)
}

// agentSessionStarted is called before an agent session starts in the repository
// tracked at repoPath. It fails while a file of the repository is being shortened.
// Otherwise it deletes the drafts that wait there, and agentAtWork reports true
// until ended is called, which may be more than once.
func (s *Server) agentSessionStarted(repoPath string) (ended func(), err error) {
	env, err := s.proposalFiles(s.changeContext())
	if err != nil {
		return nil, err
	}
	repoID := git.PathToID(repoPath)
	s.agents.starting.Lock()
	defer s.agents.starting.Unlock()
	if s.isShorteningIn(env.Report, repoID) {
		return nil, errShortening
	}
	ended = s.agents.mark(repoID)
	if _, err := s.proposals.DropWaiting(repoID, env); err != nil {
		ended()
		return nil, err
	}
	return ended, nil
}

// agentAtWork reports whether an agent session is open in the repository tracked at
// repoPath.
func (s *Server) agentAtWork(repoPath string) bool { return s.agents.has(git.PathToID(repoPath)) }

// isShorteningIn reports whether the pass that runs works on a file of the
// repository, or on one of the user's own that is linked into it.
func (s *Server) isShorteningIn(report instructions.Report, repoID string) bool {
	current, ok := s.passes.Current()
	if !ok || current.Status != pass.StatusRunning {
		return false
	}
	file, _ := report.File(current.FileID)
	return current.RepoID == repoID || file.RealRepoID == repoID
}

// agentAtWorkOnFinding reports whether an agent session is open in the repository
// of the finding.
func (s *Server) agentAtWorkOnFinding(report instructions.Report, id string) bool {
	return slices.ContainsFunc(report.Findings, func(f instructions.Finding) bool {
		return f.ID == id && s.agents.has(f.RepoID)
	})
}

// startPass starts a pass, unless an agent session is open in the repository of the
// file, or in the one that the file is linked into.
func (s *Server) startPass(ctx context.Context, kind pass.Kind, file instructions.File, active instructions.Tool) (pass.Pass, error) {
	s.agents.starting.Lock()
	defer s.agents.starting.Unlock()
	if s.agents.has(file.RepoID) || s.agents.has(file.RealRepoID) {
		return pass.Pass{}, errAgentSession
	}
	return s.passes.Start(ctx, kind, file, active)
}
