package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/jobs"
	"udit.ca/arcanum/internal/session"
)

const (
	// noRepoPath is what the dashboard sends as the repository of a command that
	// has none. The history of such commands is kept under it.
	noRepoPath = "/tmp"

	// sseJob is the first event of a command that runs as a job. It has the job.
	sseJob = "job"

	// outputRetry is how long after a job ended its history entry waits for
	// output that cannot be read, as before pueue is back after a reboot.
	outputRetry = 10 * time.Minute

	// The lines of a history entry that say its output is not whole.
	earlierOutputNote = "Earlier output was left out of the history: the job keeps it"
	lostOutputNote    = "The output could not be read for the history: %v"
)

// commandJobRepo returns the repository of the job that runs a command for the
// path of a request, empty for none. It reports false for any other path, whose
// commands do not run as jobs.
func (s *Server) commandJobRepo(path string) (string, bool) {
	switch {
	case s.tracksRepo(path):
		return path, true
	case path == noRepoPath:
		return "", true
	}
	return "", false
}

// runCommandAsJob runs a command as a job and streams its output until it ends or
// the client leaves, which the job does not notice. It reports false, with
// nothing written and nothing started, for a command that has to run under its
// request instead.
func (s *Server) runCommandAsJob(w http.ResponseWriter, r *http.Request, body commandRunRequest) bool {
	repo, ok := s.commandJobRepo(body.Repo)
	if !ok {
		return false
	}
	job, err := s.jobs.Start(s.changeContext(), jobs.Spec{
		Kind:     jobs.KindCommand,
		RepoPath: repo,
		Label:    body.Command,
		Input:    jobs.CommandInput{Command: body.Command, Tab: body.Tab, Source: body.Source},
	})
	switch {
	case errors.Is(err, jobs.ErrUnavailable), errors.Is(err, jobs.ErrNotAllowed):
		// The command itself is allowed, so the latter is a repository that is
		// gone from the disk. Running it says so, as it does without jobs.
		return false
	case errors.Is(err, jobs.ErrTooMany):
		writeJSON(w, http.StatusTooManyRequests, errorBody(errTooManyCommands))
	case err != nil:
		writeJobError(w, err)
	default:
		s.relayCommandJob(w, r, job)
	}
	return true
}

// relayCommandJob streams the output of a job in the events of a command. A
// client whose stream is cut off can go on with that of the job, from the last
// offset it has.
func (s *Server) relayCommandJob(w http.ResponseWriter, r *http.Request, job *jobs.Job) {
	flusher, ok := setupCommandSSE(w)
	if !ok {
		return
	}
	sendSSEEvent(w, flusher, sseJob, job)
	output, err := s.jobs.Output(r.Context(), job.ID, 0)
	if err != nil {
		// Without a last event the client asks for the output again.
		return
	}
	defer output.Close()
	streamJobOutput(r.Context(), w, flusher, output, jobEvents{output: commandJobLine, done: commandJobDone})
}

// commandJobLine is the data of an output event. A job has one stream for both
// outputs of its program.
func commandJobLine(line jobs.OutputLine) any {
	return map[string]any{jsonKeyLine: line.Line, jsonKeyStream: streamStdout, "offset": line.Offset}
}

func commandJobDone(job *jobs.Job) any {
	if job.StartedAt.IsZero() { // it ran nothing, and is not in the history
		return commandDone("", jobExitCode(job), 0)
	}
	return commandDone(job.ID, jobExitCode(job), job.FinishedAt.Sub(job.StartedAt))
}

// jobExitCode is the exit code that is reported for a job that has ended.
func jobExitCode(job *jobs.Job) int {
	if job.ExitCode == nil {
		return exitCodeStopped
	}
	return *job.ExitCode
}

// saveCommandJob adds a command that ran as a job to the history, for the job
// manager, whether or not a client was there to see it end. The entry has the id
// of the job, so that it is added once however often this is called. A command
// that never started has none. One whose output cannot be read is added without
// it, once that has lasted outputRetry or the job is about to be removed.
func (s *Server) saveCommandJob(ctx context.Context, rec *jobs.Record) error {
	if rec.Kind != jobs.KindCommand || rec.StartedAt.IsZero() {
		return nil
	}
	var input jobs.CommandInput
	if json.Unmarshal(rec.Input, &input) != nil {
		return nil // its runner could not read it either, and ran nothing
	}
	limit := s.sessions.OutputLimit()
	if limit == 0 {
		return nil // no history is kept
	}
	output, err := s.historyOutput(ctx, rec, limit)
	if err != nil {
		return err
	}
	repoID, repoPath := rec.RepoID, rec.RepoPath
	if repoPath == "" {
		repoID, repoPath = git.PathToID(noRepoPath), noRepoPath
	}
	body := commandRunRequest{Command: input.Command, Tab: input.Tab, Source: input.Source}
	entry := newHistoryEntry(rec.ID, body, rec.StartedAt, rec.FinishedAt.Sub(rec.StartedAt), jobExitCode(&rec.Job), output)
	return s.sessions.Append(repoID, repoPath, entry)
}

// historyOutput is the output of a job as its history entry has it: its end, or
// why it cannot be read. It fails, so that the job is saved later, if ctx ends,
// and if the output cannot be read of a job that stays and ended lately.
func (s *Server) historyOutput(ctx context.Context, rec *jobs.Record, limit int64) ([]session.OutputLine, error) {
	printed, cut, err := s.jobs.ReadTail(ctx, rec.ID, limit)
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case err != nil && !rec.Removing && time.Since(rec.FinishedAt) < outputRetry:
		return nil, err
	case err != nil:
		return []session.OutputLine{{Text: fmt.Sprintf(lostOutputNote, err), Stream: streamStderr}}, nil
	}
	output := make([]session.OutputLine, 0, len(printed)+1)
	if cut {
		output = append(output, session.OutputLine{Text: earlierOutputNote, Stream: streamStderr})
	}
	for _, line := range printed {
		output = append(output, session.OutputLine{Text: line, Stream: streamStdout})
	}
	return output, nil
}
