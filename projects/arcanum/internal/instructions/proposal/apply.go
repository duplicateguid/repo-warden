package proposal

import (
	"errors"
	"fmt"
	"slices"
)

// Apply writes the files of an open proposal, all or none, and asks for a new
// report. The user has approved it: nothing else may call this.
//
// It fails with ErrRefused or ErrStale when a file may not be changed or no longer
// holds the text the proposal is for (W-1 to W-3), and with the error of Env.Hold
// when the repository is not to be had. The proposal is then still open, though a
// directory made for a new file stays. When a
// write failed and one made before it could not be taken back, it is left as
// StatusUnfinished, which Undo can be tried on. What else waits for one of the
// files is deleted, as it is by Undo.
func (s *Store) Apply(id string, env Env) (Proposal, error) {
	return s.change(id, env, transition{
		from: []Status{StatusOpen}, to: StatusApplied, keep: true,
		plan: func(a *area, p *Proposal) (*plan, error) { return a.planApply(p) },
	})
}

// Undo puts back what the files of an applied proposal held, all or none, and asks
// for a new report. It fails with ErrStale when one of them no longer holds the
// text that was written, or is another file than it was; a rename that only
// changes the case, on a file system that ignores it, leaves it the same file. A
// file that was removed comes back, and one that was created goes; a directory
// made for it stays.
//
// Of an unfinished proposal it puts back the files that can be, and leaves the
// others, which Detail names: the proposal then stays unfinished. It fails only
// when none can be put back and not all hold their old texts.
func (s *Store) Undo(id string, env Env) (Proposal, error) {
	return s.change(id, env, transition{
		from: []Status{StatusApplied, StatusUnfinished}, to: StatusUndone,
		plan: func(a *area, p *Proposal) (*plan, error) { return a.planUndo(p, s.copies) },
	})
}

// transition is one of the two ways the files of a proposal are written.
type transition struct {
	from []Status
	to   Status
	plan func(a *area, p *Proposal) (*plan, error)
	// keep reports that what is replaced has to be copied first.
	keep bool
}

// change runs the transition, with the repository held that it writes in.
func (s *Store) change(id string, env Env, t transition) (Proposal, error) {
	p, err := s.Get(id)
	if err != nil {
		return Proposal{}, err
	}
	if err := p.allows(t.from...); err != nil {
		return Proposal{}, err
	}
	// Only to know which repository to hold. All is looked at again once it is.
	first, err := t.plan(env.area(), &p)
	if err != nil {
		return Proposal{}, err
	}
	repo := first.repo
	first.close()
	if repo == "" {
		return s.changeHeld(id, env, t, repo)
	}
	err = env.Hold(repo, func() (err error) {
		p, err = s.changeHeld(id, env, t, repo)
		return err
	})
	return p, err
}

// changeHeld is change with the repository at repo held, or none if it is empty.
func (s *Store) changeHeld(id string, env Env, t transition, repo string) (Proposal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.Get(id)
	if err != nil {
		return Proposal{}, err
	}
	if err := p.allows(t.from...); err != nil {
		return Proposal{}, err
	}
	// What a crash left of an earlier write goes first, as it is in the way.
	removeTemps(&p)
	plan, err := t.plan(env.area(), &p)
	if err != nil {
		return Proposal{}, err
	}
	defer plan.close()
	if plan.repo != repo && len(plan.steps) > 0 {
		return Proposal{}, fmt.Errorf("%w: its files are in another repository now", ErrStale)
	}
	if err := s.write(&p, plan, env, t); err != nil {
		return p, err
	}
	// The files are written. What could not be deleted here goes with the next Tidy.
	_ = s.dropTouching(&p)
	return p, nil
}

// write carries the plan out. The record says that the proposal is unfinished, and
// where the copies are, before the first file is touched, so that whatever happens
// then can be undone.
func (s *Store) write(p *Proposal, plan *plan, env Env, t transition) error {
	before := p.Status
	if t.keep {
		if err := s.keepOld(p, plan); err != nil {
			return errors.Join(err, s.copies.drop(p.ID))
		}
	}
	if err := s.setStatus(p, StatusUnfinished); err != nil {
		return errors.Join(err, s.takeBack(p, before, t))
	}
	defer env.rebuild()
	done, err := s.runAll(plan.steps)
	if err == nil {
		to := t.to
		if plan.left > 0 {
			to = StatusUnfinished
		}
		if err := s.setStatus(p, to); err != nil {
			return fmt.Errorf("the files were written, but not the proposal's record: %w", err)
		}
		return nil
	}
	if backErr := runBack(plan.steps[:done]); backErr != nil {
		return errors.Join(err, backErr)
	}
	return errors.Join(err, s.takeBack(p, before, t))
}

// keepOld copies what the plan replaces (W-4), and notes in the changes where each
// is made.
func (s *Store) keepOld(p *Proposal, plan *plan) error {
	for i, step := range plan.steps {
		if err := s.copies.save(step, p.ID, i, s.now()); err != nil {
			return fmt.Errorf("keeping the old text: %w", err)
		}
	}
	return nil
}

// takeBack makes the record say again what it said before the transition, none of
// whose writes stand. The copies go after the record that names them.
func (s *Store) takeBack(p *Proposal, before Status, t transition) error {
	if !t.keep {
		return s.setStatus(p, before)
	}
	stored := *p
	stored.Changes = slices.Clone(p.Changes)
	for i := range stored.Changes {
		stored.Changes[i].Old = nil
	}
	if err := s.setStatus(&stored, before); err != nil {
		return err
	}
	*p = stored
	return s.copies.drop(p.ID)
}

// runBack takes back the steps that were made, from the last to the first. One that
// cannot be, since its file was changed in between, does not stop the others.
func runBack(steps []*step) error {
	var failed error
	for _, step := range slices.Backward(steps) {
		if err := step.op.back().run(); err != nil {
			failed = errors.Join(failed, fmt.Errorf("%s could not be put back: %w", step.real, err))
		}
	}
	return failed
}

// runAll makes the changes in order until one fails, and returns how many it made.
func (s *Store) runAll(steps []*step) (done int, err error) {
	for i, step := range steps {
		if s.beforeWrite != nil {
			s.beforeWrite(i)
		}
		if err := step.op.run(); err != nil {
			return i, err
		}
	}
	return len(steps), nil
}

// removeTemps removes the temporary files that writes of the proposal can have
// left, each of which holds a whole text. Only the names that are its own are
// removed, in directories that are reached by no link, and never what a link of
// such a name leads to. Failing to is not an error: a write that finds the name
// taken fails.
func removeTemps(p *Proposal) {
	for i := range p.Changes {
		removeTemp(p.Changes[i].Root, p.Changes[i].Real, tempName(p.ID, i))
	}
}

// removeTemp removes name from the directory of the file real in root.
func removeTemp(root, real, name string) {
	rel, ok := below(root, real)
	if !ok {
		return
	}
	at, err := openSpot(location{base: root, rel: rel})
	if err != nil {
		return
	}
	defer at.close()
	if len(at.absent) > 0 {
		return
	}
	if info, err := at.dir.Lstat(name); err == nil && !info.IsDir() {
		_ = at.dir.Remove(name)
	}
}
