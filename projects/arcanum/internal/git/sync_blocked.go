package git

import "time"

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
	// SyncBlockHidden is for files marked assume-unchanged.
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
