package proposal

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"udit.ca/arcanum/internal/instructions"
)

// The limits of rule W-7.
const (
	// MaxFileBytes is the largest text of one file, proposed or replaced. It is
	// what instructions.File.Read serves without cutting.
	MaxFileBytes = instructions.MaxReadBytes
	// MaxChanges is how many files one proposal changes.
	MaxChanges = 8
	// MaxStored is how many proposals are kept.
	MaxStored = 200

	maxReasonBytes = 2000
	maxLabelBytes  = 64
	maxPathBytes   = 4096
)

// Absent is the Change.OldHash of a file that is not there yet.
const Absent = "absent"

var (
	// ErrNotFound reports an ID with no proposal.
	ErrNotFound = errors.New("proposal not found")
	// ErrInvalid reports a draft that is not well formed.
	ErrInvalid = errors.New("invalid proposal")
	// ErrRefused reports a file that a proposal may not write (W-1, W-2, W-7).
	ErrRefused = errors.New("not allowed to be changed")
	// ErrStale reports a file that no longer holds the text it has to (W-3).
	ErrStale = errors.New("changed since then")
	// ErrStatus reports a step that the proposal's status does not allow.
	ErrStatus = errors.New("not possible for this proposal")
	// ErrDamaged reports a stored proposal, or a copy of an old text, that is not
	// what was stored.
	ErrDamaged = errors.New("the stored proposal is damaged")
)

// Status is how far a proposal has come.
type Status string

// The statuses of a proposal.
const (
	// StatusOpen waits for the user.
	StatusOpen Status = "open"
	// StatusApplied was written, and can be undone.
	StatusApplied Status = "applied"
	// StatusUndone was written and taken back.
	StatusUndone Status = "undone"
	// StatusDiscarded was given up while unfinished. An open one that is turned down
	// is deleted.
	StatusDiscarded Status = "discarded"
	// StatusUnfinished is being written or undone, or was when Arcanum stopped or
	// a write could not be taken back. Undo puts back whichever of its files hold
	// the new text, and leaves it unfinished while one holds neither text.
	StatusUnfinished Status = "unfinished"
)

// Place is where a proposal may create a file (W-1).
type Place string

// The places of new files.
const (
	// PlaceRepoAgents is AGENTS.md at the root of the proposal's repository.
	PlaceRepoAgents Place = "repo_agents"
	// PlaceClaudeMemory is CLAUDE.md in the user's Claude directory.
	PlaceClaudeMemory Place = "claude_memory"
	// PlaceClaudeRule is rules/<RuleName>.md in the user's Claude directory.
	PlaceClaudeRule Place = "claude_rule"
	// PlaceCopilotInstructions is copilot-instructions.md in the user's Copilot
	// directory.
	PlaceCopilotInstructions Place = "copilot_instructions"
)

// Draft is what a proposal is made from.
type Draft struct {
	// FindingID is the finding it answers, or empty.
	FindingID string `json:"findingId"`
	// FileID is the file it was made for, or empty for a whole repository.
	FileID string `json:"fileId"`
	// RepoID is the repository all the files belong to, or empty for the user's
	// own files. The two are never mixed in one proposal.
	RepoID string `json:"repoId"`
	// Reason says to the user why, in a sentence or two.
	Reason string `json:"reason"`
	// Pass names what made it, such as "tighten".
	Pass string `json:"pass"`
	// Tool is the agent that made it, or empty when none did.
	Tool    instructions.Tool `json:"tool"`
	Changes []Change          `json:"changes"`
}

// Change is what happens to one file. It has either a FileID, for a file that is
// there, or a Place, for a new one.
type Change struct {
	FileID string `json:"fileId,omitempty"`
	Place  Place  `json:"place,omitempty"`
	// RuleName is the name for PlaceClaudeRule, without ".md": letters, digits,
	// "-" and "_".
	RuleName string `json:"ruleName,omitempty"`
	// Remove takes the file away. It is refused where the file's own name is a
	// symlink: a proposal never removes one.
	Remove bool `json:"remove,omitempty"`
	// Text is the whole new text; empty with Remove.
	Text string `json:"text,omitempty"`
	// OldHash is HashOf the whole text that is replaced or removed, or Absent.
	OldHash string `json:"oldHash"`

	// Path is where the file is named. Create sets it.
	Path string `json:"path"`
	// Real is the file that is changed, with links followed, and Root the repository or tool's directory it is in. Create sets
	// both: the user approves that file, and Apply and Undo refuse another one.
	Real string `json:"real,omitempty"`
	Root string `json:"root,omitempty"`
	// Old is set by Apply, and is empty for a new file.
	Old *Copy `json:"old,omitempty"`
}

// Copy is the text that a write replaced (W-4).
type Copy struct {
	// Name is the file in the store's directory of copies.
	Name string `json:"name"`
	// Mode holds the permissions of the file.
	Mode uint32 `json:"mode"`
}

// Proposal is a stored draft.
type Proposal struct {
	ID        string    `json:"id"`
	Status    Status    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
	// ChangedAt is when the status was last set.
	ChangedAt time.Time `json:"changedAt"`
	Draft
}

// HashOf is the hash of a file's whole text, for Change.OldHash.
func HashOf(text []byte) string {
	sum := sha256.Sum256(text)
	return hex.EncodeToString(sum[:])
}

var (
	idPattern   = regexp.MustCompile(`^[0-9a-f]{32}$`)
	hashPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
	rulePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
)

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

// check reports what is not well formed. It is made of every draft, and again of
// every proposal that is read back.
func (d *Draft) check() error {
	switch {
	case len(d.Changes) == 0:
		return invalid("it changes no file")
	case len(d.Changes) > MaxChanges:
		return invalid("it changes %d files, and at most %d are allowed", len(d.Changes), MaxChanges)
	case len(d.Reason) > maxReasonBytes:
		return invalid("the reason is over %d bytes", maxReasonBytes)
	case max(len(d.Pass), len(d.FindingID), len(d.FileID)) > maxLabelBytes, len(d.RepoID) > maxPathBytes:
		return invalid("a name in it is too long")
	}
	switch d.Tool {
	case "", instructions.ToolClaude, instructions.ToolCopilot:
	default:
		return invalid("unknown tool %q", d.Tool)
	}
	for i := range d.Changes {
		if err := d.Changes[i].check(d.RepoID); err != nil {
			return err
		}
	}
	return nil
}

func (c *Change) check(repoID string) error {
	if c.Place != "" {
		if c.FileID != "" || c.Remove || c.OldHash != Absent {
			return invalid("a new file has no id, is not removed and replaces nothing")
		}
		if err := c.checkPlace(repoID); err != nil {
			return err
		}
	} else if !idPattern.MatchString(c.FileID) || c.RuleName != "" || !hashPattern.MatchString(c.OldHash) {
		return invalid("a file that is there needs its id and the hash of its text")
	}
	if c.Remove {
		if c.Text != "" {
			return invalid("a file that is removed has no text")
		}
		return nil
	}
	return checkText(c.Text)
}

func (c *Change) checkPlace(repoID string) error {
	named := false
	switch c.Place {
	case PlaceRepoAgents:
		if repoID == "" {
			return invalid("%s needs a repository", c.Place)
		}
		return c.checkRuleName(named)
	case PlaceClaudeRule:
		named = true
	case PlaceClaudeMemory, PlaceCopilotInstructions:
	default:
		return invalid("unknown place %q", c.Place)
	}
	if repoID != "" {
		return invalid("%s is not in a repository", c.Place)
	}
	return c.checkRuleName(named)
}

func (c *Change) checkRuleName(named bool) error {
	if named != (c.RuleName != "") || named && !rulePattern.MatchString(c.RuleName) {
		return invalid("%q is not a name for %s", c.RuleName, c.Place)
	}
	return nil
}

func checkText(text string) error {
	switch {
	case len(text) > MaxFileBytes:
		return invalid("a text is over %d KB", MaxFileBytes>>10)
	case !utf8.ValidString(text) || strings.ContainsRune(text, 0):
		return invalid("a text is not UTF-8")
	case strings.TrimSpace(text) == "":
		return invalid("a text is empty: remove the file instead")
	}
	return nil
}

// checkStored reports what is wrong with a proposal that was read back under id.
// What it says about paths is checked against the disk when it is used.
func (p *Proposal) checkStored(id string) error {
	if p.ID != id {
		return invalid("it has the id of another one")
	}
	switch p.Status {
	case StatusOpen, StatusApplied, StatusUndone, StatusDiscarded, StatusUnfinished:
	default:
		return invalid("unknown status %q", p.Status)
	}
	if err := p.check(); err != nil {
		return err
	}
	for i := range p.Changes {
		if err := p.Changes[i].checkStored(id); err != nil {
			return err
		}
	}
	return nil
}

func (c *Change) checkStored(id string) error {
	if !filepath.IsAbs(c.Path) || filepath.Clean(c.Path) != c.Path || len(c.Path) > maxPathBytes {
		return invalid("a path in it is not one")
	}
	for _, path := range []string{c.Real, c.Root} {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path {
			return invalid("a file it changes is not named")
		}
	}
	if c.FileID != "" && instructions.FileIDOf(c.Path) != c.FileID {
		return invalid("a path in it is not that of its file")
	}
	if c.Old != nil && !isCopyOf(c.Old.Name, id) {
		return invalid("a copy in it is not its own")
	}
	return nil
}
