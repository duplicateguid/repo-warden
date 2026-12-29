package git

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// SyncStatusBlocked means that the repository has something to sync, and files in
// the working tree stop it until the user deals with them. SyncResult.Blocked
// says which and why.
const SyncStatusBlocked = "blocked"

// MaxBlockedFiles is how many paths SyncBlock.Files holds at most.
const MaxBlockedFiles = 10

// SyncBlockReason says why a repository cannot be synced.
type SyncBlockReason string

const (
	// SyncBlockUncommitted is for changes to tracked files.
	SyncBlockUncommitted SyncBlockReason = "uncommitted"
	// SyncBlockInTheWay is for untracked or ignored files where the update writes.
	SyncBlockInTheWay SyncBlockReason = "in-the-way"
	// SyncBlockHidden is for files marked assume-unchanged, and for ones marked
	// skip-worktree when git refuses an update because of them.
	SyncBlockHidden SyncBlockReason = "hidden"
	// SyncBlockPartial is for an update that stopped part-way.
	SyncBlockPartial SyncBlockReason = "partial"
)

// SyncBlock is why a repository cannot be synced.
type SyncBlock struct {
	Reason SyncBlockReason `json:"reason"`
	// Branch is the branch that was checked out.
	Branch string `json:"branch"`
	Detail string `json:"detail"`
	// Files holds at most MaxBlockedFiles paths from the top of the repository.
	Files []string `json:"files"`
	// FileCount is the number of files, also of those that Files leaves out.
	FileCount int `json:"fileCount"`
	// Since is when the repository became blocked. The store of the records sets
	// it.
	Since time.Time `json:"since"`
}

// NewSyncBlock returns a SyncBlock that names the first of files and counts all
// of them.
func NewSyncBlock(reason SyncBlockReason, branch, detail string, files []string) *SyncBlock {
	listed := append([]string{}, files[:min(len(files), MaxBlockedFiles)]...)
	return &SyncBlock{Reason: reason, Branch: branch, Detail: detail, Files: listed, FileCount: len(files)}
}

// BlockedError says that files in the working tree keep a branch from being
// moved. The branch and the files are as they were, unless the reason is
// SyncBlockPartial.
type BlockedError struct{ Block *SyncBlock }

func (e *BlockedError) Error() string {
	return e.Block.Detail + ": " + listFiles(e.Block.Files, e.Block.FileCount)
}

func blocked(reason SyncBlockReason, branch, detail string, files []string) error {
	return &BlockedError{Block: NewSyncBlock(reason, branch, detail, files)}
}

// listFiles names files and says how many of count it leaves out.
func listFiles(files []string, count int) string {
	list := strings.Join(files, ", ")
	if more := count - len(files); more > 0 {
		list += fmt.Sprintf(" and %d more", more)
	}
	return list
}

// notMovedError says why a branch was not moved, when that is an outcome of the
// sync and not a question to git that failed. status is that of the result.
type notMovedError struct{ status, detail string }

func (e *notMovedError) Error() string { return e.detail }

// resultOf returns the result of a sync that stopped with err, or err when there
// is none.
func resultOf(err error) (*SyncResult, error) {
	if stopped := (*BlockedError)(nil); errors.As(err, &stopped) {
		return &SyncResult{Status: SyncStatusBlocked, Detail: stopped.Block.Detail, Blocked: stopped.Block}, nil
	}
	if stopped := (*notMovedError)(nil); errors.As(err, &stopped) {
		return &SyncResult{Status: stopped.status, Detail: stopped.detail}, nil
	}
	return nil, err
}
