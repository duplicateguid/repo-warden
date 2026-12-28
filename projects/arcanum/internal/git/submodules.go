package git

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"udit.ca/arcanum/internal/boundedexec"
)

const (
	gitSubcmdSubmodule = "submodule"
	submoduleStatus    = "status"
	submoduleUpdate    = "update"
	// flagNoFetch has a submodule update use only what is already here.
	flagNoFetch = "--no-fetch"
	// flagNoRecurse keeps submodule.recurse from extending a command to the
	// submodules. There git overwrites uncommitted edits, not only in a hard
	// reset but in a plain checkout too.
	flagNoRecurse = "--no-recurse-submodules"
	recurseOption = "submodule.recurse"

	submoduleMoved  = '+'
	submoduleAbsent = '-'
)

// Submodules brings the submodules of a repository along with an update of its
// checked-out commit when submodule.recurse is on. `git pull` does so by itself,
// but the merge or rebase that runs here in its place does not, and the next
// `git add -A` would then commit the old submodule commits.
//
// A submodule that was at another commit than the repository records, or not
// checked out, before the update is left as it is: that is the user's doing. So
// is one whose commit the user has staged, which a sync takes out of the index
// until it is done. One that the update adds is not cloned, which a pull does not do either.
// Uncommitted edits in a submodule stay, and stop its update when they are in
// the way.
type Submodules struct {
	runner   Runner
	repoPath string
	follow   bool
	// kept are the submodules to leave alone.
	kept []string
	// staged are those of them whose commit in the index is not that of HEAD.
	staged []string
	// behind are those of them that are still at another commit than the
	// repository records after the update.
	behind []string
	// err is why it is not known which those are.
	err error
}

// ReadSubmodules notes the state of the submodules, before the update.
func ReadSubmodules(ctx context.Context, r Runner, repoPath string) *Submodules {
	s := &Submodules{runner: r, repoPath: repoPath}
	follow, err := configOn(ctx, r, repoPath, recurseOption)
	s.follow, s.err = follow || err != nil, err
	if !follow {
		return s
	}
	states, err := s.states(ctx)
	if err == nil {
		s.staged, err = s.stagedAmong(ctx, states)
	}
	s.err = err
	s.kept = slices.Clone(s.staged)
	for _, state := range states {
		// A nested one that is not checked out is no reason to keep the
		// submodule it is in from moving.
		if state.mark == submoduleMoved || (state.mark == submoduleAbsent && state.path == state.top) {
			s.kept = append(s.kept, state.top)
		}
	}
	return s
}

// stagedAmong returns the submodules whose commit in the index is not that of
// HEAD. `git submodule status` has nothing to say of them, since it compares
// with the index.
func (s *Submodules) stagedAmong(ctx context.Context, states []submoduleState) ([]string, error) {
	out, err := s.runner.Run(context.WithValue(ctx, answerOnlyKey{}, true), s.repoPath,
		"diff", "--cached", "--name-only", flagNul, "--no-renames", "--ignore-submodules=none")
	if err != nil {
		return nil, fmt.Errorf(gitOutputErrorFormat, err, out)
	}
	changed := nulSeparated(out)
	var staged []string
	for _, state := range states {
		if state.path == state.top && slices.Contains(changed, state.path) {
			staged = append(staged, state.path)
		}
	}
	return staged, nil
}

// Update checks out the commits the repository now records. It does nothing
// when submodule.recurse is off.
func (s *Submodules) Update(ctx context.Context) error {
	if !s.follow {
		return nil
	}
	err := s.err
	if err == nil {
		err = s.update(ctx)
	}
	if err != nil {
		return fmt.Errorf("the submodules were not updated: %w", err)
	}
	return nil
}

func (s *Submodules) update(ctx context.Context) error {
	if err := s.checkOutFetched(ctx); err != nil {
		return err
	}
	// What is left needs the remote: a commit that the fetch of the repository did
	// not bring.
	args := []string{gitSubcmdSubmodule, submoduleUpdate, "--recursive", endOfOptions}
	for _, path := range s.kept {
		args = append(args, ":(top,exclude,literal)"+path)
	}
	return s.run(ctx, args...)
}

// checkOutFetched moves the submodules whose commits are already here. The fetch
// of the repository brings them, so this is most of the work, and as a local
// write it is not cut short when ctx ends.
func (s *Submodules) checkOutFetched(ctx context.Context) error {
	states, err := s.states(ctx)
	if err != nil {
		return err
	}
	args := []string{gitSubcmdSubmodule, submoduleUpdate, flagNoFetch, "--recursive", endOfOptions}
	options := len(args)
	for _, state := range states {
		switch {
		case state.mark != submoduleMoved:
		case slices.Contains(s.staged, state.top):
			// It is at the staged commit again once the index is restored.
		case slices.Contains(s.kept, state.top):
			s.behind = append(s.behind, state.path)
		default:
			args = append(args, ":(top,literal)"+state.top)
		}
	}
	if len(args) == options {
		return nil
	}
	// A commit that is not here fails it, and the next update fetches that.
	return onlyInterrupted(s.run(ctx, args...))
}

// run runs git with submodule.recurse off, which it hands down to the commands
// it runs in each submodule.
func (s *Submodules) run(ctx context.Context, args ...string) error {
	out, err := s.runner.Run(ctx, s.repoPath, append([]string{"-c", recurseOption + "=false"}, args...)...)
	if err != nil {
		return fmt.Errorf(gitOutputErrorFormat, err, out)
	}
	return nil
}

type submoduleState struct {
	mark byte
	path string
	// top is path, or for a nested submodule the outermost one it is in.
	top string
}

// states lists the submodules, each before those nested in it.
func (s *Submodules) states(ctx context.Context) ([]submoduleState, error) {
	out, err := s.runner.Run(ctx, s.repoPath, gitSubcmdSubmodule, submoduleStatus, "--recursive")
	if err != nil {
		return nil, fmt.Errorf(gitOutputErrorFormat, err, out)
	}
	var states []submoduleState
	top := ""
	for line := range strings.Lines(out) {
		state, ok := parseSubmoduleStatus(strings.TrimRight(line, "\r\n"))
		if !ok {
			continue
		}
		if top == "" || !strings.HasPrefix(state.path, top+"/") {
			top = state.path
		}
		state.top = top
		states = append(states, state)
	}
	return states, nil
}

// parseSubmoduleStatus reads a line such as "+<sha> path (v1.0)", whose first
// character is a space when nothing is to be said, and may have been trimmed.
func parseSubmoduleStatus(line string) (submoduleState, bool) {
	head, path, found := strings.Cut(strings.TrimSpace(line), " ")
	if !found || head == "" {
		return submoduleState{}, false
	}
	if at := strings.LastIndex(path, " ("); at >= 0 && strings.HasSuffix(path, ")") {
		path = path[:at]
	}
	return submoduleState{mark: head[0], path: path}, true
}

// submodulesResult is the result of a sync after it brought the submodules
// along.
func submodulesResult(ctx context.Context, submodules *Submodules, result *SyncResult) (*SyncResult, error) {
	err := submodules.Update(ctx)
	if err == nil {
		// Said each time, since an update that failed once leaves the submodule
		// looking like one the user moved.
		if len(submodules.behind) > 0 {
			result.Detail += "; not at the recorded commit, left as is: " + strings.Join(submodules.behind, ", ")
		}
		return result, nil
	}
	if ctx.Err() != nil && boundedexec.Interrupted(err) {
		return nil, err
	}
	return &SyncResult{Status: SyncStatusFailed, Detail: fmt.Sprintf("%s, but %s", result.Detail, err)}, nil
}
