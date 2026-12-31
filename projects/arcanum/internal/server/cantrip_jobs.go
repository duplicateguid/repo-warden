package server

import (
	"context"
	"slices"

	"udit.ca/arcanum/internal/cantrip"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/jobs"
)

// cantripRunResponse is the answer to a request to run a cantrip. A repository
// is in one of the two lists, or in neither when the cantrip does not apply.
type cantripRunResponse struct {
	// Results are those of the runs that are over: each run without the job
	// runtime, and with it those that could not be started.
	Results []cantrip.Result `json:"results"`
	// Jobs are the runs that were started as background jobs.
	Jobs []jobs.Job `json:"jobs"`
}

// findCantrip looks a cantrip up as it is configured now.
func (s *Server) findCantrip(name string) (config.Cantrip, bool) {
	c, ok := s.mergedCantrips()[name]
	return c, ok
}

// runCantrip runs c in repos: as background jobs where it can, and otherwise
// here, returning when that is done.
func (s *Server) runCantrip(ctx context.Context, name string, c config.Cantrip, repos, env []string) cantripRunResponse {
	response := cantripRunResponse{Results: []cantrip.Result{}, Jobs: []jobs.Job{}}
	if !s.cantripRunsAsJobs(c, repos) {
		response.Results = append(response.Results, cantrip.Execute(ctx, name, c, repos, env)...)
		return response
	}
	for _, repo := range repos {
		s.startCantripJob(ctx, name, c, repo, env, &response)
	}
	return response
}

// cantripRunsAsJobs reports whether c can run as jobs in repos, and has the
// queue ready for them if so. A detached cantrip is not waited for anyway, and a
// job is only ever run in a repository that Arcanum manages.
func (s *Server) cantripRunsAsJobs(c config.Cantrip, repos []string) bool {
	untracked := func(repo string) bool { return !s.tracksRepo(repo) }
	if c.Detach || slices.ContainsFunc(repos, untracked) {
		return false
	}
	return s.jobs.Ready(s.changeContext(), jobs.KindCantrip) == nil
}

// startCantripJob makes the job of c in repo, if c applies to it, and adds what
// came of that to response.
func (s *Server) startCantripJob(ctx context.Context, name string, c config.Cantrip, repo string, env []string, response *cantripRunResponse) {
	_, ok, err := cantrip.Prepare(ctx, c, repo, env)
	if err == nil && !ok {
		return
	}
	var job *jobs.Job
	if err == nil {
		job, err = s.jobs.Start(s.changeContext(), jobs.Spec{
			Kind: jobs.KindCantrip, RepoPath: repo, Label: name, Input: jobs.CantripInput{Name: name},
		})
	}
	if err != nil {
		response.Results = append(response.Results, cantrip.Result{Name: name, Repo: repo, ExitCode: -1, Error: err.Error()})
		return
	}
	response.Jobs = append(response.Jobs, *job)
}

// recordCantripJob notes the run of a cantrip that ran as a job.
func (s *Server) recordCantripJob(job jobs.Job) {
	// One that never started ran nothing.
	if job.StartedAt.IsZero() {
		return
	}
	s.usage.Cantrip(job.Label, job.FinishedAt.Sub(job.StartedAt), job.State != jobs.StateDone)
}
