package notification

import (
	"strconv"
	"strings"
)

// titleFiles is how many files the title of a Blocked notification names.
const titleFiles = 3

// PublishIfBus publishes an event to the bus if it is non-nil. This is a
// convenience for event sources that may not have a bus configured.
func PublishIfBus(bus *EventBus, n Notification) {
	if bus != nil {
		bus.Publish(Event{Notification: n})
	}
}

// Unrestored says that a sync could not give all uncommitted changes back to a
// repository. detail names the stash that has them. It is an error, though the
// sync may have gone well: only the user can put things right.
func Unrestored(repoID, repoName, detail string) Notification {
	return New(EventRefreshUnrestored, SeverityError,
		"Uncommitted changes of "+repoName+" are in a stash",
		WithDetail(detail),
		WithRepoID(repoID),
	)
}

// Blocked says that a repository cannot be synced until the user deals with
// files in its working tree. files are the first of fileCount of them.
func Blocked(repoID, repoName, detail string, files []string, fileCount int) Notification {
	title := repoName + " cannot be synced"
	lines := []string{detail}
	if len(files) > 0 {
		title += ": " + listFiles(files[:min(len(files), titleFiles)], fileCount)
		lines = append(lines, "Files in "+repoName+": "+listFiles(files, fileCount))
	}
	return New(EventRefreshBlocked, SeverityError, title,
		WithDetail(strings.TrimSpace(strings.Join(lines, "\n"))),
		WithRepoID(repoID),
	)
}

// listFiles names files and says how many of fileCount it leaves out.
func listFiles(files []string, fileCount int) string {
	list := strings.Join(files, ", ")
	if more := fileCount - len(files); more > 0 {
		list += " and " + strconv.Itoa(more) + " more"
	}
	return list
}
