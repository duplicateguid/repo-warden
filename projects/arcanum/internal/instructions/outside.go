package instructions

import (
	"slices"
	"time"
)

// outsideShare is the share of a scope's budget that is spent, on top of it, in
// the directories of rules that links lead to outside the repositories that hold
// the links.
const outsideShare = 4

// lookups is a meter with the walker that spends from it, and what was found on
// the way. gitRoots, repos and holders remember what gitRoot, repoOf and holder
// found, by directory. What a meter that ran out made them remember may be wrong,
// so each meter has its own.
type lookups struct {
	m        *meter
	w        *walker
	gitRoots map[string]string
	repos    map[string]string
	holders  map[string]string
}

func (c *collector) newLookups(budget int) lookups {
	m := newMeter(budget)
	if c.clock != nil {
		m.clock = c.clock
	}
	w := newWalker(m)
	w.note = c.noteLink
	return lookups{m: m, w: w, gitRoots: map[string]string{}, repos: map[string]string{}, holders: map[string]string{}}
}

// outside is what a scope spends in the directories of rules that lie outside it.
// It is kept apart, since how many entries such a directory has, or whether it has
// a directory in it, is not to be told by what is left for the scope's own.
type outside struct {
	lookups
	// entries counts what was visited there, as scope.entries does.
	entries int
	// left is when its lookups were last put away.
	left time.Time
}

// apart does work with the scope's lookups for the outside in place of its own.
// The time of each meter stands still while the other is used, so that the one
// does not run out by what the other finds.
func (c *collector) apart(s *scope, work func()) {
	own, since := c.lookups, c.m.clock()
	s.outside.m.shift(since.Sub(s.outside.left))
	c.lookups = s.outside.lookups
	work()
	s.outside.left = c.m.clock()
	c.lookups = own
	c.m.shift(s.outside.left.Sub(since))
}

// shift puts off the end of the budget's time, if that has begun.
func (m *meter) shift(by time.Duration) {
	if !m.until.IsZero() {
		m.until = m.until.Add(by)
	}
}

// leadsOut reports whether resolved is outside one of the roots: that of the
// scope's repository, or of one that holds a link on the way there.
func leadsOut(roots []string, resolved string) bool {
	return slices.ContainsFunc(roots, func(root string) bool {
		_, inside := within(root, resolved)
		return !inside
	})
}
