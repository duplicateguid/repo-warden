package proposal

import (
	"cmp"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// step is what one change comes to on the disk.
type step struct {
	change *Change
	op     *op
	// old is the text that the change replaces or removes.
	old state
	// real is where the change is made, and repo where the repository is tracked
	// whose checkout that is in, or empty.
	real, repo string
}

// plan is what a proposal comes to. It holds directories open until it is closed.
type plan struct {
	steps []*step
	// repo is where the one repository is tracked that the plan writes in, or
	// empty.
	repo string
	// left counts the files of an undo that cannot be put back.
	left int
}

func (p *plan) close() {
	for _, s := range p.steps {
		s.op.spot.close()
	}
}

// add takes in one more step. All of a plan is in one repository's checkout, since
// two of them that are worktrees of one cannot be held at once.
func (p *plan) add(s *step) error {
	for _, other := range p.steps {
		if sameFile(other, s) {
			return refused("two of the changes are to %s", s.real)
		}
		if other.repo != s.repo {
			return refused("the files are not all in one repository")
		}
	}
	p.steps, p.repo = append(p.steps, s), s.repo
	return nil
}

// sameFile reports whether two steps change one file.
func sameFile(a, b *step) bool {
	// Some file systems ignore case, also of a file that is not there yet.
	if strings.EqualFold(a.real, b.real) {
		return true
	}
	// Some also take two Unicode spellings of a name for one, which only the file
	// system can tell.
	first, ok := a.op.spot.info()
	second, found := b.op.spot.info()
	return ok && found && os.SameFile(first, second)
}

// planOf plans each change with the function, in the order of the changes.
func planOf(id string, changes []Change, one func(c *Change) (*step, error)) (*plan, error) {
	p := &plan{}
	for i := range changes {
		s, err := one(&changes[i])
		if err == nil && s != nil {
			s.op.temp = tempName(id, i)
			if err = p.add(s); err != nil {
				s.op.spot.close()
			}
		}
		if err != nil {
			p.close()
			return nil, err
		}
	}
	return p, nil
}

// planApply is what applying the proposal does now. It fails unless every file may
// be changed and holds the text it has to.
func (a *area) planApply(p *Proposal) (*plan, error) {
	return planOf(p.ID, p.Changes, func(c *Change) (*step, error) {
		s, err := a.examine(p.RepoID, c)
		if err != nil {
			if s != nil {
				s.op.spot.close()
			}
			return nil, err
		}
		return s, nil
	})
}

// Writable reports whether a proposal could change the text of the file with the
// ID, which is in the repository repoID, or is the user's own when that is empty.
// It fails with ErrRefused for a file that W-1 or W-2 keeps from being written,
// and with ErrStale for one that is being replaced. It writes nothing.
func Writable(env Env, repoID, fileID string) error {
	a := env.area()
	c := Change{FileID: fileID}
	path, err := a.pathOf(repoID, &c)
	if err != nil {
		return err
	}
	c.Path = path
	s, err := a.target(repoID, &c)
	if err != nil {
		return err
	}
	s.op.spot.close()
	return nil
}

// examine is one change of planApply. When the file may be changed and only holds
// another text than it has to, it returns the step together with ErrStale.
func (a *area) examine(repoID string, c *Change) (*step, error) {
	s, err := a.target(repoID, c)
	if err != nil {
		return nil, err
	}
	if err := s.checkPinned(); err != nil {
		return s, err
	}
	return s, s.checkOld()
}

// target is the step of a change to a file that may be changed (W-1, W-2),
// whatever it holds. The caller closes its spot.
func (a *area) target(repoID string, c *Change) (*step, error) {
	path, err := a.pathOf(repoID, c)
	if err != nil {
		return nil, err
	}
	if path != c.Path {
		return nil, refused("%s is now %s", a.env.Display(c.Path), a.env.Display(path))
	}
	file, entry, err := a.locate(repoID, path)
	if err != nil {
		return nil, err
	}
	// A new file is not made by way of a link, and a link is never removed (W-4).
	if (c.Place != "" || c.Remove) && file != entry {
		return nil, refused("%s is a link", a.env.Display(path))
	}
	at, err := openSpot(file)
	if err != nil {
		return nil, err
	}
	old, err := at.look()
	if err == nil && old.kind == kindLink {
		err = moved(file.path())
	}
	if err != nil {
		at.close()
		return nil, err
	}
	s := &step{change: c, old: old, real: file.path(), repo: file.repo}
	s.op = &op{spot: at, from: old, to: fileState([]byte(c.Text), old.mode)}
	if c.Remove {
		s.op.to = state{}
	}
	if err := s.checkRecordable(repoID); err != nil {
		s.op.spot.close()
		return nil, err
	}
	return s, nil
}

// checkRecordable refuses a change that the record could not keep as it is (W-4).
// The record is JSON, which replaces each byte that is not UTF-8, so Apply would
// name another file than the one that was approved. The other strings of a record that are used on
// the disk are of fixed characters: its ID, the names of its copies and of its
// temporary files, and the name of a new rule.
func (s *step) checkRecordable(repoID string) error {
	for _, text := range []string{repoID, s.change.Path, s.real, s.op.spot.at.base} {
		if !utf8.ValidString(text) {
			return refused("%q is not UTF-8", text)
		}
	}
	return nil
}

// checkPinned checks that the change is made to the file that the user was shown
// (W-2, W-3). Create has not named it yet.
func (s *step) checkPinned() error {
	c := s.change
	if c.Real != "" && (s.op.spot.at.base != c.Root || s.real != c.Real) {
		return moved(c.Real)
	}
	return nil
}

// checkOld is W-3 for one file.
func (s *step) checkOld() error {
	held := Absent
	if s.old.kind == kindFile {
		held = HashOf(s.old.data)
	}
	if held != s.change.OldHash {
		return stale(s.real)
	}
	if s.op.to.kind == kindFile && s.op.to.equals(s.op.from) {
		return refused("%s already holds that text", s.real)
	}
	return nil
}

// planUndo is what taking the proposal back does now: the reverse of what was
// written, from the last file to the first. Every file of an applied proposal has
// to hold what was written to it. The files of an unfinished one stand each for
// itself: one that holds its old text is left as it is, and one that cannot be put
// back is counted and left, unless that is all that there is to do.
func (a *area) planUndo(p *Proposal, copies copies) (*plan, error) {
	var left []error
	plan, err := planOf(p.ID, p.Changes, func(c *Change) (*step, error) {
		s, err := a.undoOf(p, c, copies)
		if err != nil && p.Status == StatusUnfinished {
			left = append(left, err)
			return nil, nil
		}
		return s, err
	})
	if err != nil {
		return nil, err
	}
	if len(left) > 0 && len(plan.steps) == 0 {
		return nil, left[0]
	}
	plan.left = len(left)
	for i, j := 0, len(plan.steps)-1; i < j; i, j = i+1, j-1 {
		plan.steps[i], plan.steps[j] = plan.steps[j], plan.steps[i]
	}
	return plan, nil
}

func (a *area) undoOf(p *Proposal, c *Change, copies copies) (*step, error) {
	if c.Place != "" {
		if path, err := a.placePath(p.RepoID, c); err != nil || path != c.Path {
			return nil, refused("%s is not where such a file is made", a.env.Display(c.Path))
		}
	}
	before, err := a.before(c, copies)
	if err != nil {
		return nil, err
	}
	path := c.Path
	if c.Remove {
		// Nothing is there to tell how the disk spelled the name, which was no link.
		path = filepath.Join(filepath.Dir(path), filepath.Base(c.Real))
	}
	file, _, err := a.locate(p.RepoID, path)
	if err != nil {
		return nil, err
	}
	if file.path() != c.Real || file.base != c.Root {
		if file, err = a.asRecorded(p.RepoID, c, path, file); err != nil {
			return nil, err
		}
	}
	at, err := openSpot(file)
	if err != nil {
		return nil, err
	}
	now, err := at.look()
	if err != nil {
		at.close()
		return nil, err
	}
	written := state{}
	if !c.Remove {
		written = fileState([]byte(c.Text), 0)
	}
	switch {
	case now.equals(written):
		// The permissions are those the file has now: the user may have set them.
		if now.kind == kindFile && before.kind == kindFile {
			before.mode = now.mode
		}
		s := &step{change: c, op: &op{spot: at, from: now, to: before}, old: before, real: c.Real, repo: file.repo}
		return s, nil
	case p.Status == StatusUnfinished && now.equals(before):
		at.close()
		return nil, nil
	}
	at.close()
	return nil, stale(a.env.Display(c.Path))
}

// asRecorded is where Undo writes when path leads to found, which is not spelled
// as the change has it. That has to be another spelling of the same, as after a
// rename that only changes the case on a file system that ignores it. The place
// returned has the names that the disk has now, and for what is gone those of the
// record, so that it comes back as it was. It is checked like any other (W-1, W-2).
func (a *area) asRecorded(repoID string, c *Change, path string, found location) (location, error) {
	changed := moved(a.env.Display(c.Path))
	rel, ok := below(c.Root, c.Real)
	if !ok || !respelled(c.Root, found.base) || !respelled(c.Real, found.path()) {
		return location{}, changed
	}
	// The links are those on the way that path names, as for any write to it.
	check, base, named, err := a.start(repoID, path)
	var links, more []string
	var real string
	if err == nil {
		_, links, err = follow(base, named)
	}
	if err == nil {
		real, more, err = follow(found.base, rel)
	}
	if err != nil || len(more) > 0 {
		return location{}, cmp.Or(err, changed)
	}
	return check(real, links)
}

// before is what the change's name held before it was applied.
func (a *area) before(c *Change, copies copies) (state, error) {
	if c.OldHash == Absent {
		return state{}, nil
	}
	data, err := copies.read(c)
	if err != nil {
		return state{}, err
	}
	return fileState(data, fs.FileMode(c.Old.Mode)), nil
}
