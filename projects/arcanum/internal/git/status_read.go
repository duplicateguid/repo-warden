package git

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// The headers of `git status --porcelain=v2 --branch`, and what stands in them
// for no commit and for no branch.
const (
	headerOID      = "# branch.oid "
	headerBranch   = "# branch.head "
	headerUpstream = "# branch.upstream "
	headerDistance = "# branch.ab "
	headerPrefix   = "#"

	statusInitial  = "(initial)"
	statusDetached = "(detached)"
	// unmergedPrefix starts the line of a file with a conflict.
	unmergedPrefix = "u "
)

var errNoCommits = errors.New("the branch has no commits yet")

// treeStatus is what one git status says about a checkout.
type treeStatus struct {
	// head is the full id of the commit at HEAD, "" before the first one.
	head string
	// branch is "" when HEAD is detached.
	branch string
	// upstream is the short name of the branch's upstream, "" without one. It
	// is set when the upstream branch is gone too.
	upstream string
	// compared reports that ahead and behind were counted, which needs an
	// upstream that exists.
	compared      bool
	ahead, behind int
	changes       int
	conflict      bool
}

// readStatus reads the status of the checkout at dir. flags are added to the
// command.
func readStatus(ctx context.Context, dir string, flags ...string) (treeStatus, error) {
	args := append([]string{"status", "--porcelain=v2", "--branch"}, flags...)
	out, err := answer(ctx, dir, args...)
	if err != nil {
		return treeStatus{}, fmt.Errorf("getting status: %w", err)
	}
	return parseStatus(out), nil
}

func parseStatus(out string) treeStatus {
	var st treeStatus
	for line := range strings.Lines(out) {
		line = strings.TrimRight(line, "\r\n")
		switch {
		case line == "":
		case strings.HasPrefix(line, headerPrefix):
			st.applyHeader(line)
		default:
			st.changes++
			st.conflict = st.conflict || strings.HasPrefix(line, unmergedPrefix)
		}
	}
	if st.branch == "" {
		// While HEAD is detached, git may name the upstream of the branch it was
		// detached from.
		st.upstream, st.compared, st.ahead, st.behind = "", false, 0, 0
	}
	return st
}

// applyHeader reads one header line. Git may add headers, which are skipped.
func (st *treeStatus) applyHeader(line string) {
	if oid, ok := strings.CutPrefix(line, headerOID); ok && oid != statusInitial {
		st.head = oid
	}
	if branch, ok := strings.CutPrefix(line, headerBranch); ok && branch != statusDetached {
		st.branch = branch
	}
	if upstream, ok := strings.CutPrefix(line, headerUpstream); ok {
		st.upstream = upstream
	}
	if distance, ok := strings.CutPrefix(line, headerDistance); ok {
		var ahead, behind int
		if _, err := fmt.Sscanf(distance, "+%d -%d", &ahead, &behind); err == nil {
			st.ahead, st.behind, st.compared = ahead, behind, true
		}
	}
}

// branchName is the branch as RepoInfo has it: HEAD when it is detached.
func (st treeStatus) branchName() string {
	if st.branch == "" {
		return gitRefHead
	}
	return st.branch
}

// upstreamGone reports whether the branch tracks an upstream whose ref no longer
// exists, as after a pruning fetch of a deleted remote branch.
func (st treeStatus) upstreamGone() bool {
	return st.head != "" && st.upstream != "" && !st.compared
}

func (st treeStatus) status() RepoStatus {
	if st.conflict {
		return StatusConflict
	}
	return determineStatus(st.changes, st.ahead, st.behind)
}
