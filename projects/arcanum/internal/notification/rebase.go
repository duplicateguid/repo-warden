package notification

import (
	"fmt"
	"strings"
)

// rebaseFiles is how many files a notification of a rebase names.
const rebaseFiles = 20

// RebaseOutcome is how a rebase that an agent had ended without a push. It
// completes the title of RebaseRolledBack.
type RebaseOutcome string

const (
	// RebaseNotResolved is a rebase that was not accepted, and was rolled back
	// or left where the user had pushed it.
	RebaseNotResolved RebaseOutcome = "was not resolved"
	// RebaseNotPushed is a rebase that was accepted and could not be pushed.
	RebaseNotPushed RebaseOutcome = "was resolved and could not be pushed"
	// RebaseStuck is a rebase that could not be rolled back, so no sync touches
	// the branch until the user deals with it.
	RebaseStuck RebaseOutcome = "could not be rolled back"
)

// RebaseHandedOver says that a rebase of branch in repoName stopped on a
// conflict in files, and that an agent has it.
func RebaseHandedOver(repoID, repoName, branch string, files []string) Notification {
	return rebaseEvent(EventRebaseHandedOver, SeverityInfo,
		fmt.Sprintf("%s: an agent has the conflicts of %s", repoName, branch),
		repoID, branch, "Conflicts in "+namedFiles(files))
}

// RebaseResolved says that the agent's rebase of branch was accepted and
// pushed. files are those that were in conflict when it was handed over, and
// result is what came of the push.
func RebaseResolved(repoID, repoName, branch string, files []string, severity Severity, result string) Notification {
	return rebaseEvent(EventRebaseResolved, severity,
		fmt.Sprintf("%s: an agent resolved the rebase of %s", repoName, branch),
		repoID, branch, "Conflicts were in "+namedFiles(files), result)
}

// RebaseRolledBack says that the rebase of branch ended without a push, as
// outcome says. reasons are why, and what is left of the branch.
func RebaseRolledBack(repoID, repoName, branch string, outcome RebaseOutcome, severity Severity, reasons ...string) Notification {
	return rebaseEvent(EventRebaseRolledBack, severity,
		fmt.Sprintf("%s: the rebase of %s %s", repoName, branch, outcome),
		repoID, branch, reasons...)
}

func rebaseEvent(eventType EventType, severity Severity, title, repoID, branch string, detail ...string) Notification {
	lines := make([]string, 0, len(detail))
	for _, line := range detail {
		if line != "" {
			lines = append(lines, line)
		}
	}
	return New(eventType, severity, title,
		WithDetail(strings.Join(lines, "\n")),
		WithRepoID(repoID),
		WithMetadata("branch", branch),
	)
}

// namedFiles is listFiles of the first of files.
func namedFiles(files []string) string {
	return listFiles(files[:min(len(files), rebaseFiles)], len(files))
}
