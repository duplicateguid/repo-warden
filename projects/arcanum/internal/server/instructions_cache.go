package server

// The instruction files that the coding agents read are listed in the
// background, and requests are answered from the last report. A report is built
// when one is first asked for, after a repository scan, after an install, on a
// refresh, after an agent session in the terminal, and when the tracked
// repositories are no longer those it covers.

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/instructions"
)

// instructionsBuildTimeout bounds one build, so that no tree of files can keep
// the requests for the report waiting.
const instructionsBuildTimeout = time.Minute

// instructionsBuild is one build of the report, waiting or under way. report and
// err are set before done is closed.
type instructionsBuild struct {
	paths  []string
	done   chan struct{}
	report instructions.Report
	err    error
}

func newInstructionsBuild(paths []string) *instructionsBuild {
	return &instructionsBuild{paths: paths, done: make(chan struct{})}
}

// wait returns the outcome of the build, or the reason ctx ended before it.
func (b *instructionsBuild) wait(ctx context.Context) (instructions.Report, error) {
	select {
	case <-b.done:
		return b.report, b.err
	case <-ctx.Done():
		return instructions.Report{}, context.Cause(ctx)
	}
}

// instructionsCache holds the last report and the builds of the next. A report
// is shared by its readers, so nothing may change one once it is built.
type instructionsCache struct {
	// options says where the user's own files are. The repositories are added
	// for each build.
	options func() (instructions.Options, error)
	// setupOptions says where the setup is looked for.
	setupOptions func() (instructions.SetupOptions, error)
	// installer installs the parts of the setup that Arcanum can.
	installer *instructions.SetupInstaller
	// timeout bounds each build.
	timeout time.Duration

	mu sync.Mutex
	// built is the last build that succeeded, nil before there is one.
	built *instructionsBuild
	// running is under way, and next starts once it has ended.
	running *instructionsBuild
	next    *instructionsBuild
}

func newInstructionsCache() *instructionsCache {
	return &instructionsCache{
		options: instructions.DefaultOptions, setupOptions: instructions.DefaultSetupOptions,
		installer: instructions.NewSetupInstaller(), timeout: instructionsBuildTimeout,
	}
}

// covering returns the build whose report covers exactly the repositories at
// paths: the last one, or else one that is still to end. Nil if there is none.
func (c *instructionsCache) covering(paths []string) *instructionsBuild {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, build := range []*instructionsBuild{c.built, c.next, c.running} {
		if build != nil && slices.Equal(build.paths, paths) {
			return build
		}
	}
	return nil
}

func (c *instructionsCache) current() *instructionsBuild {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.running
}

// finish ends the running build, releasing those who wait for it, and returns
// the one to run next, if any. A failed build leaves the last report in place.
func (c *instructionsCache) finish(report instructions.Report, err error) *instructionsBuild {
	c.mu.Lock()
	defer c.mu.Unlock()
	ended := c.running
	ended.report, ended.err = report, err
	if err == nil {
		c.built = ended
	}
	close(ended.done)
	c.running, c.next = c.next, nil
	return c.running
}

// requestInstructions has the report built for the repositories at paths, by a
// build that begins after this call, so that it sees every change made before.
// It does not block. Calls made while a build runs share the one after it.
func (s *Server) requestInstructions(paths []string) *instructionsBuild {
	c := s.instructions
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.running != nil {
		if c.next == nil {
			c.next = newInstructionsBuild(paths)
		}
		c.next.paths = paths
		return c.next
	}
	build := newInstructionsBuild(paths)
	if !s.startBG(s.runInstructionsBuilds) {
		build.err = errStopping
		close(build.done)
		return build
	}
	c.running = build
	return build
}

// runInstructionsBuilds builds until no build is waiting. Once ctx has ended,
// those that are fail at once.
func (s *Server) runInstructionsBuilds(ctx context.Context) {
	for build := s.instructions.current(); build != nil; {
		report, err := s.buildInstructions(ctx, build.paths)
		if err != nil && ctx.Err() == nil {
			s.logf("instructions: %v\n", err)
		}
		build = s.instructions.finish(report, err)
	}
}

// buildInstructions lists the user's files and those of the repositories at
// paths, and evaluates them. A repository whose directory is gone is left out:
// it would be reported as one without instructions. A build that takes too
// long returns what it has, with every repository and the user's files marked
// partial; it fails only once ctx is done.
func (s *Server) buildInstructions(ctx context.Context, paths []string) (instructions.Report, error) {
	opts, err := s.instructions.options()
	if err != nil {
		return instructions.Report{}, err
	}
	s.readConfig(func() { opts.WeightBudgetTokens = s.cfg.Instructions.WeightBudgetTokens })
	opts.AgentTool = s.agentTool()
	for _, path := range paths {
		if isExistingDir(path) {
			opts.Repos = append(opts.Repos, instructions.RepoInput{ID: git.PathToID(path), Path: path})
		}
	}
	limited, cancel := context.WithTimeout(ctx, s.instructions.timeout)
	defer cancel()
	report := instructions.Build(limited, opts)
	if ctx.Err() != nil {
		// Stopped from outside, and not by its own time: nobody waits for it.
		return instructions.Report{}, context.Cause(ctx)
	}
	if cut := cutShort(report); len(cut) > 0 {
		s.logf("instructions: %d not looked through in full, and may lack files or findings: %s\n",
			len(cut), strings.Join(cut[:min(len(cut), maxCutShortNamed)], ", "))
	}
	s.tidyProposals(report, opts)
	return report, nil
}

// agentTool is the tool whose instruction files the configured agent reads. The
// two packages name the tools alike.
func (s *Server) agentTool() (tool instructions.Tool) {
	s.readConfig(func() { tool = instructions.Tool(s.cfg.GetAgentCLI()) })
	return tool
}

const (
	// maxCutShortNamed is how many repositories one line of the log names.
	maxCutShortNamed = 10
	// usersFilesName stands in the log for the user's own files, which belong
	// to no repository.
	usersFilesName = "the user's files"
)

// cutShort names what the report marks as not looked through in full.
func cutShort(report instructions.Report) []string {
	var names []string
	if report.UserPartial {
		names = append(names, usersFilesName)
	}
	for _, repo := range report.Repos {
		if repo.Partial {
			names = append(names, repo.RepoID)
		}
	}
	return names
}

// currentInstructions is the last report, or a new one, which it waits for, when
// there is none for the repositories that are tracked now.
func (s *Server) currentInstructions(ctx context.Context) (instructions.Report, error) {
	s.reloadConfigIfChanged()
	paths := s.RepoPaths()
	build := s.instructions.covering(paths)
	if build == nil {
		build = s.requestInstructions(paths)
	}
	return build.wait(ctx)
}
