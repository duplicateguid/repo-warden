package familiar

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"sync"
	"time"
)

// WatcherOptions is what a Watcher reads and whom it tells. Repos, StaleAfter
// and Interval are required; a nil callback is not called. Now defaults to
// time.Now.
type WatcherOptions struct {
	// Repos returns the tracked repositories. It is called on every poll, so it
	// must not run git.
	Repos      func() []Repo
	StaleAfter func() time.Duration
	Interval   func() time.Duration
	Now        func() time.Time
	// Changed is called when sessions or worktree states differ from the last
	// poll.
	Changed func()
	// Waiting is called with the row of each session that started waiting, or
	// started waiting again since the last poll.
	Waiting func(Familiar)
	// Moved is called when a session appeared in, or left, a directory.
	Moved func()
}

// Watcher polls a Source and reports what changed. It is itself a Source, and
// is safe for concurrent use.
//
// A registry file that is read while it is being written makes its session
// disappear for one read, so a session is only taken to have ended when two
// polls in a row do not find it. One found in another directory has moved, and
// its old entry is dropped at once.
type Watcher struct {
	source Source
	opts   WatcherOptions

	// poll serialises Poll, so that callbacks are made in order.
	poll sync.Mutex

	// mu guards the fields below, which Sessions reads while Poll runs.
	mu sync.RWMutex
	// held are the sessions of the last successful poll, including those it
	// did not find for the first time.
	held []Session
	// absent marks the held sessions that the last poll did not find.
	absent map[sessionKey]bool

	// last and primed are only used by Poll.
	last   []byte
	primed bool
}

// sessionKey identifies a registry entry: ids alone are not unique.
type sessionKey struct {
	id, cwd string
}

var _ Source = (*Watcher)(nil)

// NewWatcher watches source.
func NewWatcher(source Source, opts WatcherOptions) *Watcher {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Watcher{source: source, opts: opts}
}

// Run polls until ctx is done.
func (w *Watcher) Run(ctx context.Context) {
	for ctx.Err() == nil {
		w.Poll()
		timer := time.NewTimer(w.opts.Interval())
		select {
		case <-ctx.Done():
			timer.Stop()
		case <-timer.C:
		}
	}
}

// Sessions reads the source now, adding the sessions of the last poll that the
// read did not find. On an error the sessions are those of the last successful
// poll, which may be none.
func (w *Watcher) Sessions() (Snapshot, error) {
	snap, err := w.source.Sessions()
	w.mu.RLock()
	defer w.mu.RUnlock()
	fresh := snap.Sessions
	snap.Sessions = append([]Session{}, fresh...)
	found := keysOf(fresh)
	for _, s := range w.held {
		if !found[keyOf(s)] && !movedIn(fresh, s) {
			snap.Sessions = append(snap.Sessions, s)
		}
	}
	return snap, err
}

// Poll reads the source once and calls back for what changed since the last
// successful poll. The first one only records what it finds. A failed read
// changes nothing: the sessions are unknown, not ended.
func (w *Watcher) Poll() {
	w.poll.Lock()
	defer w.poll.Unlock()

	snap, err := w.source.Sessions()
	if err != nil {
		return
	}
	previous, sessions := w.settle(snap.Sessions)

	resp := Join(w.opts.Repos(), sessions, w.opts.Now(), w.opts.StaleAfter())
	resp.Available = snap.Available
	// A ListResponse holds only values that marshal.
	fingerprint, _ := json.Marshal(resp)

	changed := !bytes.Equal(fingerprint, w.last)
	primed := w.primed
	w.last, w.primed = fingerprint, true
	if !primed {
		return
	}
	w.notify(previous, sessions, resp)
	if changed && w.opts.Changed != nil {
		w.opts.Changed()
	}
}

// settle replaces the held sessions with fresh, keeping for one more poll those
// that fresh lacks, and returns what was held before and what is held now.
func (w *Watcher) settle(fresh []Session) (previous, current []Session) {
	w.mu.Lock()
	defer w.mu.Unlock()
	previous = w.held
	current = slices.Clone(fresh)
	found := keysOf(fresh)
	absent := map[sessionKey]bool{}
	for _, s := range previous {
		key := keyOf(s)
		if !found[key] && !w.absent[key] && !movedIn(fresh, s) {
			current = append(current, s)
			absent[key] = true
		}
	}
	w.held, w.absent = current, absent
	return previous, current
}

// notify reports the sessions that started waiting and the movements between
// directories.
func (w *Watcher) notify(previous, current []Session, resp ListResponse) {
	if w.opts.Moved != nil && !sameKeys(keysOf(previous), keysOf(current)) {
		w.opts.Moved()
	}
	if w.opts.Waiting == nil {
		return
	}
	before := waitingSince(previous)
	reported := map[string]bool{}
	for _, rows := range [][]Familiar{resp.Rows, resp.Unattached} {
		for _, row := range rows {
			s := row.Session
			if s == nil || reported[s.ID] || !startedWaiting(*s, before) {
				continue
			}
			reported[s.ID] = true
			w.opts.Waiting(row)
		}
	}
}

func keyOf(s Session) sessionKey {
	return sessionKey{id: s.ID, cwd: s.Cwd}
}

func keysOf(sessions []Session) map[sessionKey]bool {
	keys := make(map[sessionKey]bool, len(sessions))
	for _, s := range sessions {
		keys[keyOf(s)] = true
	}
	return keys
}

func sameKeys(a, b map[sessionKey]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for key := range a {
		if !b[key] {
			return false
		}
	}
	return true
}

// movedIn reports whether fresh holds s under another directory: the same id,
// started at the same time.
func movedIn(fresh []Session, s Session) bool {
	return !s.StartedAt.IsZero() && slices.ContainsFunc(fresh, func(f Session) bool {
		return f.ID == s.ID && f.StartedAt.Equal(s.StartedAt)
	})
}

// waitingSince is, for each id with a waiting session, the latest time one of
// them started waiting.
func waitingSince(sessions []Session) map[string]time.Time {
	since := map[string]time.Time{}
	for _, s := range sessions {
		if s.Status != StatusWaiting {
			continue
		}
		if latest, seen := since[s.ID]; !seen || s.StatusSince.After(latest) {
			since[s.ID] = s.StatusSince
		}
	}
	return since
}

// startedWaiting reports whether s waits for something it did not wait for at
// the last poll. A later StatusSince is a new wait: the last one was answered
// and another began between the polls.
func startedWaiting(s Session, before map[string]time.Time) bool {
	if s.Status != StatusWaiting {
		return false
	}
	since, was := before[s.ID]
	return !was || s.StatusSince.After(since)
}
