package server

// An agent session in the browser terminal: the user's own agent CLI, started in
// a repository with a first prompt, for work on its instruction files that needs
// judgement. The rules it keeps:
//
//   - T-1: the server chooses the program. A request names a tracked repository
//     and a kind, never a command.
//   - T-2: the first prompt is fixed text for the kind. Nothing from the request
//     or the repository is put in it. Nor is it a command that the repository
//     can define: both CLIs were seen to take a command or skill of a repository
//     over a plugin's of the same name, so no plugin command is used.
//   - T-3: the user drives. No permission is added and no prompt skipped, and
//     Arcanum makes no proposal and keeps no copy of what the agent changes.
//   - T-4: it ends when its program does or the user ends it, never because a
//     page goes. It runs in a job (ADR 036), for which see agent_sessions.go.
//     Where jobs cannot be run it is started below, and ends with the page, as the
//     shell of the browser terminal does.

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"udit.ca/arcanum/internal/agentcli"
	"udit.ca/arcanum/internal/background"
	"udit.ca/arcanum/internal/instructions"
	"udit.ca/arcanum/internal/shellenv"
	"udit.ca/arcanum/internal/terminal"
)

// agentSessionKind is what an agent session is started for.
type agentSessionKind string

const (
	// agentSessionDraft writes instructions where there are none.
	agentSessionDraft agentSessionKind = "draft"
	// agentSessionSharedSource brings more than one main file into one.
	agentSessionSharedSource agentSessionKind = "shared_source"
	// agentSessionWork is any other work on the instruction files.
	agentSessionWork agentSessionKind = "work"
)

const (
	paramAgentRepoID = "repoId"
	paramAgentKind   = "kind"
	paramAgentJob    = "job"

	errAgentSessionKind = "unknown kind of agent session"
	errAgentCLIFmt      = "%s was not found: install its CLI, or choose another AI CLI in Settings"

	// agentEndGrace is how long an agent whose terminal was closed is waited for
	// before the instruction files are read again. One that takes longer has
	// them read once more when it ends.
	agentEndGrace = 3 * time.Second
)

// newFileRule ends every prompt. The user's choice: a new file is one that both
// tools read.
const newFileRule = `

If a new instruction file is needed, it is an AGENTS.md at the root of the repository. Never create a CLAUDE.md or a Copilot instruction file; an existing one may be changed. Ask me before you remove a file.

Work on a new branch, never on the default one. When you are done, show me a summary and ask me once whether to commit it and open a pull request that is ready for review, not a draft.`

// What more than one of the first prompts asks for.
const (
	// onePass has the agent say what it will do rather than wait for a choice.
	onePass = ` Tell me in a few lines what you will change, then do it in one pass. Until it is done, stop only before you remove a file.`

	// pointerRule describes a file that raises no Drift finding.
	pointerRule = `A file that only points to AGENTS.md is one short paragraph with a Markdown link to it, and holds no rules of its own.`

	// oldRuleRule keeps other documents in step.
	oldRuleRule = `After you change a rule, search the repository for other documents that state the old one, and update them or list them for me.`

	// reviewOnlyRule keeps the files for code review, which the findings leave out too.
	reviewOnlyRule = `Leave files whose front matter has excludeAgent: "cloud-agent" as they are: only Copilot code review reads them.`
)

// The first prompts. Claude Code expands an at sign and a path into the file's
// content, so they hold none.
const (
	draftPrompt = `Arcanum, which checks the instruction files of coding agents, found none in this repository. Help me write them.

Check first that there are none. Then look at how the project is built, tested and laid out, and draft what an agent would not quickly find out by itself: the commands to use, the structure, and the conventions and pitfalls that matter. Keep it short, since every session starts with it, and leave out what you have not verified.` + onePass + newFileRule

	sharedSourcePrompt = `Arcanum, which checks the instruction files of coding agents, found that this repository has more than one main instruction file. Help me give them one shared source: an AGENTS.md at the root of the repository.

The main files are CLAUDE.md and AGENTS.md, each at the root or in .claude, and .github/copilot-instructions.md. Read those that are there, and work out what they share, where they differ and where they contradict each other. Then bring their text into the one AGENTS.md, and settle what becomes of the others.` + onePass + `

` + pointerRule + ` ` + oldRuleRule + ` ` + reviewOnlyRule + `

Do not settle on an AGENTS.md plus a CLAUDE.md that imports it: GitHub Copilot CLI reads CLAUDE.md too and expands its imports, so it would load the text twice. Claude Code reads AGENTS.md by itself only where no CLAUDE.md or CLAUDE.local.md is in the same directory or above it, so tell me if one would remain.` + newFileRule

	workPrompt = `Help me improve the instruction files that coding agents read in this repository, such as AGENTS.md, CLAUDE.md, .claude/rules and .github/copilot-instructions.md. Arcanum, which checks such files, sent me here.

Read those that are there. Look for references to files or commands that do not exist, text that is out of date or contradicts other text, text that only some of the agents read, and text that every session loads without needing it.` + onePass + `

Check that each command the files require works here. If one already fails before your changes, have the file say what to do about it.

Before you propose to remove a file, quote anything in the repository or its history that says why it was kept, and list the rules that would be lost with it.

` + pointerRule + ` ` + oldRuleRule + ` ` + reviewOnlyRule + newFileRule
)

// agentPrompts has the first prompt of every kind, and is what makes a kind known.
var agentPrompts = map[agentSessionKind]string{
	agentSessionDraft:        draftPrompt,
	agentSessionSharedSource: sharedSourcePrompt,
	agentSessionWork:         workPrompt,
}

// handleAgentTerminalWS attaches a page to the session of the job that it names.
// Without one it starts a session that ends with the page, for a server that
// cannot run jobs. Once that is over, the instruction files are read again: the
// agent may have changed them.
func (s *Server) handleAgentTerminalWS(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	if query.Has(paramAgentJob) {
		s.attachAgentSession(w, r, query.Get(paramAgentJob))
		return
	}
	if s.terminals == nil {
		http.Error(w, errNoTerminals, http.StatusServiceUnavailable)
		return
	}
	kind := agentSessionKind(query.Get(paramAgentKind))
	if _, known := agentPrompts[kind]; !known {
		http.Error(w, errAgentSessionKind, http.StatusBadRequest)
		return
	}
	repo := s.findRepoByID(query.Get(paramAgentRepoID))
	if repo == "" {
		http.Error(w, errRepoNotFound, http.StatusNotFound)
		return
	}

	ended, err := s.agentSessionStarted(repo)
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	defer ended()
	sess := s.serveTerminal(w, r, func() (*terminal.Session, error) {
		command, err := s.agentCommand(kind)
		if err != nil {
			return nil, err
		}
		return s.terminals.CreateCommand(command, repo, terminalCols, terminalRows)
	})
	if sess == nil {
		return
	}
	s.readInstructionsAfter(sess.Ended(), agentEndGrace)
}

// readInstructionsAfter reads the instruction files again once the agent, whose
// terminal is closed, has ended. One that outlives the grace, by ignoring the
// hangup, may still change them: they are then read now and again when it ends,
// if the server still runs.
func (s *Server) readInstructionsAfter(ended <-chan struct{}, grace time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()
	over := background.Wait(ctx, ended)
	s.requestInstructions(s.RepoPaths())
	if over {
		return
	}
	s.startBG(func(ctx context.Context) {
		if background.Wait(ctx, ended) {
			s.requestInstructions(s.RepoPaths())
		}
	})
}

// activeAgentCLI is the AI CLI of the tool that the report names as active: the
// one that is set, or the other one where only that one has a user directory.
func (s *Server) activeAgentCLI() (agentcli.CLI, error) {
	opts, err := s.instructions.options()
	if err != nil {
		return "", err
	}
	opts.AgentTool = s.agentTool()
	return agentcli.CLI(instructions.ActiveTool(opts)), nil
}

// agentCommand is the command of a session of the kind, for the active AI CLI.
// kind must be known.
func (s *Server) agentCommand(kind agentSessionKind) (terminal.Command, error) {
	cli, err := s.activeAgentCLI()
	if err != nil {
		return terminal.Command{}, err
	}
	return agentProgram(cli, cli.SessionArgv(agentPrompts[kind], ""))
}

// agentProgram is the command that runs argv, a command line of cli.
func agentProgram(cli agentcli.CLI, argv []string) (terminal.Command, error) {
	// The program, and what it starts, run in the repository.
	searchPath := absoluteDirs(shellenv.ExpandedPath())
	program, err := lookPathFn(argv[0], searchPath)
	if err != nil {
		return terminal.Command{}, fmt.Errorf(errAgentCLIFmt, cli.Label())
	}
	return terminal.Command{Path: program, Args: argv[1:], Env: shellenv.CommandEnv(searchPath)}, nil
}

// absoluteDirs is the search path without its empty and relative entries, which
// are looked up from the working directory. In a repository they would find the
// repository's programs, for a CLI that is a script as `#!/usr/bin/env node` is.
func absoluteDirs(searchPath string) string {
	dirs := slices.DeleteFunc(filepath.SplitList(searchPath), func(dir string) bool { return !filepath.IsAbs(dir) })
	return strings.Join(dirs, string(os.PathListSeparator))
}
