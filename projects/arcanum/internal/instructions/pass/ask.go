package pass

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"udit.ca/arcanum/internal/agentcli"
	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/instructions/proposal"
)

// maxAnswerBytes is the most that is read of an answer: the largest text that a
// proposal takes, and what an agent may say around it.
const maxAnswerBytes = proposal.MaxFileBytes + 64<<10

var errAnswerTooLong = errors.New("the agent's answer is too long")

// answer collects what the agent writes to its standard output, up to
// maxAnswerBytes, and then calls full.
type answer struct {
	text strings.Builder
	over bool
	full func()
}

func (a *answer) Write(p []byte) (int, error) {
	if a.over {
		return len(p), nil
	}
	if a.text.Len()+len(p) > maxAnswerBytes {
		a.over = true
		a.full()
		return len(p), nil
	}
	return a.text.Write(p)
}

// ask gives the prompt to the CLI, without any tool, and returns its answer.
func (r *Runner) ask(j *job, program, prompt string) (string, error) {
	dir, err := newWorkdir()
	if err != nil {
		return "", err
	}
	defer dir.remove()
	cli := agentcli.CLI(j.pass.Tool)
	if cli == agentcli.Copilot {
		if err := dir.signIn(r.opts.CopilotDir()); err != nil {
			return "", err
		}
	}

	timed, cancel := context.WithTimeout(j.stop, r.timeout)
	defer cancel()
	limited, stop := context.WithCancel(timed)
	defer stop()
	argv := cli.ToollessArgv(r.opts.Model(cli))
	cmd := boundedexec.Command(limited, program, argv[1:]...).EndGroup()
	cmd.WaitDelay = r.waitDelay
	cmd.Dir = dir.cwd
	cmd.Env = append(cli.ToollessEnv(os.Environ(), dir.home), "PATH="+r.opts.SearchPath(), "PWD="+dir.cwd)
	cmd.Stdin = strings.NewReader(prompt)

	said := &answer{full: stop}
	shown, complaints := r.outputOf(j), r.outputOf(j)
	cmd.Stdout = writers{said, shown}
	cmd.Stderr = complaints
	err = cmd.Run()
	shown.Flush()
	complaints.Flush()
	if said.over {
		return "", errAnswerTooLong
	}
	if err != nil {
		return "", fmt.Errorf("running the %s CLI: %w", cli.Label(), boundedexec.StoppedAfter(j.stop, r.timeout, err))
	}
	return said.text.String(), nil
}

// writers gives what is written to both. Neither fails.
type writers struct {
	said  *answer
	shown *boundedexec.LineWriter
}

func (w writers) Write(p []byte) (int, error) {
	_, _ = w.said.Write(p)
	return w.shown.Write(p)
}

func (r *Runner) outputOf(j *job) *boundedexec.LineWriter {
	return boundedexec.NewLineWriter(maxOutputLine, func(line string) {
		r.mu.Lock()
		defer r.mu.Unlock()
		// A chunk with one long line can be far over the limit that flushes it.
		j.appendOutput(line[max(0, len(line)-maxOutputBytes):])
	})
}
