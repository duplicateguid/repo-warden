package proposal

import (
	"errors"
	"fmt"
	"time"

	"udit.ca/arcanum/internal/instructions"
)

// Action is what a change does to its file.
type Action string

// The actions of changes.
const (
	ActionCreate Action = "create"
	ActionChange Action = "change"
	ActionRemove Action = "remove"
)

func (c *Change) action() Action {
	switch {
	case c.Remove:
		return ActionRemove
	case c.Place != "":
		return ActionCreate
	}
	return ActionChange
}

// Summary is a proposal without its texts.
type Summary struct {
	ID        string    `json:"id"`
	Status    Status    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
	// ChangedAt is when the status was last set.
	ChangedAt time.Time `json:"changedAt"`
	// FindingID and FileID are what it answers and was made for; either can be
	// empty.
	FindingID string `json:"findingId"`
	FileID    string `json:"fileId"`
	// RepoID is the repository of its files, and empty for the user's own.
	RepoID string `json:"repoId"`
	// RealRepoID is the repository whose checkout its files are in. A proposal for
	// a file of the user's own has one when that is linked into a repository.
	RealRepoID string `json:"realRepoId"`
	Reason     string `json:"reason"`
	// Pass names what made it.
	Pass string `json:"pass"`
	// Tool is the agent that made it, "claude" or "copilot", or empty for none.
	Tool  string        `json:"tool"`
	Files []SummaryFile `json:"files"`
	// Undoable reports that it is applied and can be undone: its files hold what it
	// wrote, and no later one wrote to them.
	Undoable bool `json:"undoable"`
}

// SummaryFile is one file of a proposal.
type SummaryFile struct {
	// Path is shown to the user, with "~" for the home.
	Path   string `json:"path"`
	Action Action `json:"action"`
}

// Detail is a proposal with what the user has to see before approving it, as the
// files are now.
type Detail struct {
	Summary
	// Stale reports that a file no longer holds the text it has to for the next
	// step: applying an open proposal, or undoing an applied one.
	Stale bool `json:"stale"`
	// Problem says why the next step would be refused, and is empty if it would
	// not.
	Problem string         `json:"problem"`
	Changes []ChangeDetail `json:"changes"`
}

// ChangeDetail is one file of a proposal, with its diff.
type ChangeDetail struct {
	Path   string `json:"path"`
	Action Action `json:"action"`
	// RealPath is the file that really changes, where a link on the way, be it the
	// file, a directory or the repository, makes that another one than Path, and is
	// empty otherwise.
	RealPath string `json:"realPath"`
	// RealRepoID is the repository whose checkout is written to. A file of the
	// user's has one when it is linked into a repository.
	RealRepoID string `json:"realRepoId"`
	// Diff is a unified diff: of the text there now and the proposed one while the
	// proposal is open, or was discarded before anything was written, and else of
	// the replaced one and the written one. It is empty where the text may not be
	// shown or is gone.
	Diff string `json:"diff"`
	// Risks are lines of the proposed text that seem to hold a credential.
	Risks []instructions.Risk `json:"risks"`
	// RisksCut reports that there are more such lines than Risks lists.
	RisksCut bool `json:"risksCut"`
	// CopyPath is where the replaced text is kept, once it was replaced.
	CopyPath string `json:"copyPath"`
	// Problem says why this file cannot be changed or put back, or is empty.
	Problem string `json:"problem"`
}

// List tidies the store, and returns the proposals for the user to see, newest
// first: the drafts, what was applied, and what stopped half-way, also once it was
// given up. Previews and what was undone are left out. The error joins those of the
// ones that cannot be read, which are left out too.
func (s *Store) List(env Env) ([]Summary, error) {
	tidyErr := s.Tidy(env)
	stored, damaged, err := s.all()
	err = errors.Join(tidyErr, err)
	list := make([]Summary, 0, len(stored))
	a := env.area()
	for i := range stored {
		if !stored[i].isListed() {
			continue
		}
		summary := stored[i].summary(a)
		summary.Undoable = s.undoable(a, &stored[i], stored)
		list = append(list, summary)
	}
	for id, damage := range damaged {
		err = errors.Join(err, errors.New(id+": "+damage.Error()))
	}
	return list, err
}

// files are those of the proposal, with their paths as they are.
func (p *Proposal) files() []SummaryFile {
	files := make([]SummaryFile, 0, len(p.Changes))
	for i := range p.Changes {
		files = append(files, SummaryFile{p.Changes[i].Path, p.Changes[i].action()})
	}
	return files
}

func (p *Proposal) summary(a *area) Summary {
	files := p.files()
	a.env.displayAll(files)
	return Summary{
		ID: p.ID, Status: p.Status, CreatedAt: p.CreatedAt, ChangedAt: p.ChangedAt,
		FindingID: p.FindingID, FileID: p.FileID, RepoID: p.RepoID, RealRepoID: a.realRepoID(p),
		Reason: p.Reason, Pass: p.Pass, Tool: string(p.Tool), Files: files,
	}
}

// realRepoID is the repository whose checkout the proposal's files are in, which is
// one for all of them, or empty.
func (a *area) realRepoID(p *Proposal) string {
	for i := range p.Changes {
		if in, ok := a.checkoutOf(p.Changes[i].Real); ok {
			return in.id
		}
	}
	return ""
}

// Detail returns the proposal with a diff and the risks of each file. It looks at
// the files each time, and holds nothing.
func (s *Store) Detail(id string, env Env) (Detail, error) {
	p, err := s.Get(id)
	if err != nil {
		return Detail{}, err
	}
	a := env.area()
	d := Detail{Summary: p.summary(a), Changes: make([]ChangeDetail, 0, len(p.Changes))}
	for i := range p.Changes {
		var c ChangeDetail
		if p.Status == StatusOpen || p.Status == StatusDiscarded && !p.holdsCopies() {
			c = a.describeOpen(&p, &p.Changes[i])
		} else {
			c = a.describeWritten(&p, &p.Changes[i], s.copies)
		}
		d.Changes = append(d.Changes, c)
	}
	err = s.next(a, &p)
	if err == nil && p.Status == StatusApplied {
		err = s.checkLatest(&p)
	}
	if err != nil {
		d.Stale, d.Problem = errors.Is(err, ErrStale), err.Error()
	}
	d.Undoable = p.Status == StatusApplied && err == nil
	return d, nil
}

// checkLatest fails with ErrStale when a later proposal wrote to a file of the
// applied one.
func (s *Store) checkLatest(p *Proposal) error {
	stored, _, err := s.all()
	if err == nil && laterApplied(p, stored) {
		err = fmt.Errorf("%w: a later change was made to the same file", ErrStale)
	}
	return err
}

// next tries the plan of what can be done with the proposal next.
func (s *Store) next(a *area, p *Proposal) error {
	var plan *plan
	var err error
	switch p.Status {
	case StatusOpen:
		plan, err = a.planApply(p)
	case StatusApplied, StatusUnfinished:
		plan, err = a.planUndo(p, s.copies)
	case StatusDiscarded, StatusUndone:
		return nil
	}
	if err == nil {
		plan.close()
	}
	return err
}

// describe is what does not depend on the disk.
func (a *area) describe(c *Change) ChangeDetail {
	risks, cut := instructions.RisksIn(c.Text)
	return ChangeDetail{Path: a.env.Display(c.Path), Action: c.action(), Risks: risks, RisksCut: cut}
}

func (a *area) describeOpen(p *Proposal, c *Change) ChangeDetail {
	d := a.describe(c)
	step, err := a.examine(p.RepoID, c)
	if err != nil {
		d.Problem = err.Error()
	}
	if step == nil {
		return d
	}
	step.op.spot.close()
	a.describeReal(&d, c, step.real)
	d.Diff = c.diff(d.Path, step.old)
	return d
}

func (a *area) describeWritten(p *Proposal, c *Change, copies copies) ChangeDetail {
	d := a.describe(c)
	a.describeReal(&d, c, c.Real)
	if c.OldHash == Absent {
		d.Diff = c.diff(d.Path, state{})
		if p.Status == StatusUnfinished {
			d.Problem = a.cannotUndo(p, c, copies)
		}
		return d
	}
	data, err := copies.read(c)
	if err != nil {
		d.Problem = err.Error()
		return d
	}
	if p.Status == StatusUnfinished {
		d.Problem = a.cannotUndo(p, c, copies)
	}
	d.CopyPath = a.env.Display(copies.path(c.Old.Name))
	d.Diff = c.diff(d.Path, fileState(data, 0))
	return d
}

// cannotUndo says why Undo leaves the file of an unfinished proposal as it is, or
// nothing when it puts it back or finds it put back.
func (a *area) cannotUndo(p *Proposal, c *Change, copies copies) string {
	step, err := a.undoOf(p, c, copies)
	if step != nil {
		step.op.spot.close()
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

// describeReal says where the change is made.
func (a *area) describeReal(d *ChangeDetail, c *Change, real string) {
	if repo, ok := a.checkoutOf(real); ok {
		d.RealRepoID = repo.id
	}
	if _, same := respelled(c.Path, real); !same {
		d.RealPath = a.env.Display(real)
	}
}

// diff is the change as a unified diff of the old text.
func (c *Change) diff(name string, old state) string {
	return unified(name, string(old.data), c.Text, old.kind == kindAbsent, c.Remove)
}
