package familiar

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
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
	// Moved is called with the directories, each once, that a session appeared
	// in or left.
	Moved func(dirs []string)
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
	// ended are the sessions that were live at an earlier poll and are no
	// longer, oldest first, at most maxEnded of them.
	ended []endedSession

	// checked is when the source was last read without an error.
	checked atomic.Pointer[time.Time]

	// last and primed are only used by Poll.
	last   []byte
	primed bool
}

// maxEnded bounds the ended sessions a Watcher remembers.
const maxEnded = 256

// restartHold is how long a session from TakeEnded is not handed out again: the
// time its new process has to register. After that it is taken to have failed
// to start.
const restartHold = 30 * time.Second

// endedSession is a session that has ended. takenAt is when TakeEnded last
// handed it out, or zero.
type endedSession struct {
	Session
	takenAt time.Time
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
		// A failed read changes nothing; the next poll tries again.
		_ = w.Poll()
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
	snap, err := w.read()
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

// read reads the source, noting when that succeeded.
func (w *Watcher) read() (Snapshot, error) {
	snap, err := w.source.Sessions()
	if err == nil {
		now := w.opts.Now()
		w.checked.Store(&now)
	}
	return snap, err
}

// CheckedAt returns when the source was last read without an error, and false
// when it never was.
func (w *Watcher) CheckedAt() (time.Time, bool) {
	at := w.checked.Load()
	if at == nil {
		return time.Time{}, false
	}
	return *at, true
}

// Poll reads the source once and calls back for what changed since the last
// successful poll. The first one only records what it finds. A failed read
// changes nothing: the sessions are unknown, not ended. Its error is returned.
func (w *Watcher) Poll() error {
	w.poll.Lock()
	defer w.poll.Unlock()

	snap, err := w.read()
	if err != nil {
		return err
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
		return nil
	}
	w.notify(previous, sessions, resp)
	if changed && w.opts.Changed != nil {
		w.opts.Changed()
	}
	return nil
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
	w.rememberEnded(previous, current)
	return previous, current
}

// rememberEnded adds to ended the sessions of previous whose id is no longer in
// current, and drops those that are live again. The caller holds mu.
func (w *Watcher) rememberEnded(previous, current []Session) {
	for _, s := range previous {
		w.addEnded(s)
	}
	w.ended = slices.DeleteFunc(w.ended, func(e endedSession) bool { return containsID(current, e.ID) })
}

// addEnded remembers s as the last ended session of its id. The caller holds mu.
func (w *Watcher) addEnded(s Session) {
	w.ended = append(slices.DeleteFunc(w.ended, func(e endedSession) bool { return e.ID == s.ID }), endedSession{Session: s})
	if excess := len(w.ended) - maxEnded; excess > 0 {
		w.ended = slices.Delete(w.ended, 0, excess)
	}
}

// TakeEnded returns the session with this id that has ended, and holds it for
// restartHold, so that only one caller can start it again. starting is true
// when another caller holds it: it must not be started. It does not look for a
// live session: the caller does that first. ReturnEnded releases it.
func (w *Watcher) TakeEnded(id string) (s Session, found, starting bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	i := slices.IndexFunc(w.ended, func(e endedSession) bool { return e.ID == id })
	if i < 0 {
		return Session{}, false, false
	}
	entry := &w.ended[i]
	now := w.opts.Now()
	if !entry.takenAt.IsZero() && now.Sub(entry.takenAt) < restartHold {
		return entry.Session, true, true
	}
	entry.takenAt = now
	return entry.Session, true, false
}

// ReturnEnded releases a session from TakeEnded that was not started.
func (w *Watcher) ReturnEnded(s Session) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !containsID(w.held, s.ID) {
		w.addEnded(s)
	}
}

// NameOf is the name of a session this watcher has seen, live or ended, and ""
// when it has seen none by that id.
func (w *Watcher) NameOf(id string) string {
	w.mu.RLock()
	defer w.mu.RUnlock()
	for _, s := range w.held {
		if s.ID == id && s.Name != "" {
			return s.Name
		}
	}
	for _, e := range w.ended {
		if e.ID == id {
			return e.Name
		}
	}
	return ""
}

func containsID(sessions []Session, id string) bool {
	return slices.ContainsFunc(sessions, func(s Session) bool { return s.ID == id })
}

// notify reports the sessions that started waiting and the movements between
// directories.
func (w *Watcher) notify(previous, current []Session, resp ListResponse) {
	if dirs := movedDirs(keysOf(previous), keysOf(current)); w.opts.Moved != nil && len(dirs) > 0 {
		w.opts.Moved(dirs)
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

// movedDirs returns the directories of the keys that only one of a and b has,
// sorted.
func movedDirs(a, b map[sessionKey]bool) []string {
	dirs := map[string]bool{}
	for _, pair := range [][2]map[sessionKey]bool{{a, b}, {b, a}} {
		for key := range pair[0] {
			if !pair[1][key] {
				dirs[key.cwd] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(dirs))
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
