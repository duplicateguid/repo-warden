package familiar

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"udit.ca/arcanum/internal/git"
)

const (
	watchRepo = "/srv/demo/app"
	watchTree = "/srv/demo/app-feature"
	otherDir  = "/srv/demo/notes"
)

var errRead = errors.New("unreadable")

// stubSource returns whatever the test last set.
type stubSource struct {
	mu       sync.Mutex
	sessions []Session
	err      error
	reads    chan struct{}
}

func (s *stubSource) Sessions() (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.reads != nil {
		select {
		case s.reads <- struct{}{}:
		default:
		}
	}
	return Snapshot{Available: true, Sessions: slices.Clone(s.sessions)}, s.err
}

func (s *stubSource) set(sessions ...Session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions, s.err = sessions, nil
}

func (s *stubSource) fail() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions, s.err = nil, errRead
}

// recorder collects what a Watcher reports.
type recorder struct {
	source  *stubSource
	watcher *Watcher
	repos   []Repo
	now     time.Time

	changed, moved int
	movedDirs      []string
	waiting        []string
}

func newRecorder() *recorder {
	r := &recorder{
		source: &stubSource{},
		now:    time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC),
		repos: []Repo{NewRepo(watchRepo, []git.WorktreeInfo{
			{Path: watchRepo, IsMain: true},
			{Path: watchTree, Ahead: 1, LastCommitAt: time.Date(2026, 1, 9, 12, 0, 0, 0, time.UTC)},
		})},
	}
	r.watcher = NewWatcher(r.source, WatcherOptions{
		Repos:      func() []Repo { return r.repos },
		StaleAfter: func() time.Duration { return 48 * time.Hour },
		Interval:   func() time.Duration { return time.Millisecond },
		Now:        func() time.Time { return r.now },
		Changed:    func() { r.changed++ },
		Waiting:    func(row Familiar) { r.waiting = append(r.waiting, row.Session.ID) },
		Moved:      func(dirs []string) { r.moved++; r.movedDirs = dirs },
	})
	return r
}

func busy(id string) Session {
	return Session{ID: id, Cwd: watchTree, Status: StatusBusy}
}

func waiting(id string) Session {
	return Session{ID: id, Cwd: watchTree, Status: StatusWaiting}
}

func TestWatcherReportsWaitingSessions(t *testing.T) {
	const gone = "gone"
	tests := []struct {
		name string
		// polls are the sessions of successive reads, after an empty baseline.
		polls [][]Session
		want  []string
	}{
		{"enters waiting", [][]Session{{busy("a")}, {waiting("a")}}, []string{"a"}},
		{"keeps waiting", [][]Session{{waiting("a")}, {waiting("a")}, {waiting("a")}}, []string{"a"}},
		{"vanishes for one poll", [][]Session{{waiting("a")}, {}, {waiting("a")}}, []string{"a"}},
		{"ends and comes back", [][]Session{{waiting("a")}, {}, {}, {waiting("a")}}, []string{"a", "a"}},
		{"waits twice", [][]Session{{waiting("a")}, {busy("a")}, {waiting("a")}}, []string{"a", "a"}},
		{"outside every repo", [][]Session{{{ID: gone, Cwd: otherDir, Status: StatusWaiting}}}, []string{gone}},
		{"one id in two directories", [][]Session{{waiting("a"), {ID: "a", Cwd: otherDir, Status: StatusWaiting}}}, []string{"a"}},
		{"two sessions", [][]Session{{waiting("a"), waiting("b")}}, []string{"a", "b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRecorder()
			r.watcher.Poll()
			for _, sessions := range tt.polls {
				r.source.set(sessions...)
				r.watcher.Poll()
			}
			if !slices.Equal(r.waiting, tt.want) {
				t.Errorf("waiting = %v, want %v", r.waiting, tt.want)
			}
		})
	}
}

// at is s having had its status since the given second.
func at(s Session, second int64) Session {
	s.StatusSince = time.Unix(second, 0)
	return s
}

// startedIn is a session in cwd whose process started at the given second.
func startedIn(cwd string, second int64) Session {
	return Session{ID: "a", Cwd: cwd, Status: StatusWaiting, StartedAt: time.Unix(second, 0)}
}

func TestWatcherReportsANewWait(t *testing.T) {
	elsewhere := func(second int64) Session {
		s := at(waiting("a"), second)
		s.Cwd = otherDir
		return s
	}
	tests := []struct {
		name  string
		polls [][]Session
		want  int
	}{
		{"a second prompt between polls", [][]Session{{at(waiting("a"), 1)}, {at(waiting("a"), 2)}}, 2},
		{"the same prompt", [][]Session{{at(waiting("a"), 1)}, {at(waiting("a"), 1)}}, 1},
		{"an earlier time", [][]Session{{at(waiting("a"), 2)}, {at(waiting("a"), 1)}}, 1},
		{"new in two directories", [][]Session{{at(waiting("a"), 1), elsewhere(2)}}, 1},
		{"later in one of two directories", [][]Session{
			{at(waiting("a"), 1), elsewhere(2)},
			{at(waiting("a"), 1), elsewhere(3)},
		}, 2},
		{"moved while waiting", [][]Session{{startedIn(watchTree, 1)}, {startedIn(otherDir, 1)}}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRecorder()
			r.watcher.Poll()
			for _, sessions := range tt.polls {
				r.source.set(sessions...)
				r.watcher.Poll()
			}
			if len(r.waiting) != tt.want {
				t.Errorf("reported %d times, want %d", len(r.waiting), tt.want)
			}
		})
	}
}

func TestWatcherListsAMovedSessionOnce(t *testing.T) {
	tests := []struct {
		name          string
		before, after Session
		want          int
	}{
		{"moved", startedIn(watchTree, 1), startedIn(otherDir, 1), 1},
		{"another process of the session", startedIn(watchTree, 1), startedIn(otherDir, 2), 2},
		{"no start time", waiting("a"), Session{ID: "a", Cwd: otherDir}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRecorder()
			r.source.set(tt.before)
			r.watcher.Poll()
			r.source.set(tt.after)
			// Before the next poll, and after it.
			for range 2 {
				snap, err := r.watcher.Sessions()
				if err != nil || len(snap.Sessions) != tt.want {
					t.Fatalf("Sessions = %+v, %v, want %d", snap.Sessions, err, tt.want)
				}
				r.watcher.Poll()
			}
		})
	}
}

func TestWatcherFirstPollOnlyRecords(t *testing.T) {
	r := newRecorder()
	r.source.set(waiting("a"))
	r.watcher.Poll()
	r.watcher.Poll()
	if r.changed != 0 || r.moved != 0 || len(r.waiting) != 0 {
		t.Errorf("changed=%d moved=%d waiting=%v after the baseline", r.changed, r.moved, r.waiting)
	}
}

func TestWatcherReportsChanges(t *testing.T) {
	tests := []struct {
		name        string
		change      func(r *recorder)
		wantChanged bool
		wantMoved   bool
	}{
		{"nothing", func(*recorder) {}, false, false},
		{"status", func(r *recorder) { r.source.set(waiting("a")) }, true, false},
		{"new session", func(r *recorder) { r.source.set(busy("a"), busy("b")) }, true, true},
		{"worktree list", func(r *recorder) {
			r.repos = []Repo{NewRepo(watchRepo, []git.WorktreeInfo{{Path: watchRepo, IsMain: true}})}
		}, true, false},
		{"time passing", func(r *recorder) {
			r.source.set(busy("a"))
			r.repos[0].Worktrees = append(r.repos[0].Worktrees,
				git.WorktreeInfo{Path: "/srv/demo/app-old", Ahead: 1, LastCommitAt: r.now})
			r.watcher.Poll()
			r.changed = 0
			r.now = r.now.Add(72 * time.Hour)
		}, true, false},
		{"failed read", func(r *recorder) { r.source.fail() }, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRecorder()
			r.source.set(busy("a"))
			r.watcher.Poll()
			tt.change(r)
			r.watcher.Poll()
			if got := r.changed == 1; got != tt.wantChanged {
				t.Errorf("changed = %d, want changed %v", r.changed, tt.wantChanged)
			}
			if got := r.moved == 1; got != tt.wantMoved {
				t.Errorf("moved = %d, want moved %v", r.moved, tt.wantMoved)
			}
		})
	}
}

func TestWatcherReportsAnEndedSessionOnTheSecondPoll(t *testing.T) {
	r := newRecorder()
	r.source.set(busy("a"))
	r.watcher.Poll()
	r.source.set()
	r.watcher.Poll()
	if r.changed != 0 || r.moved != 0 {
		t.Fatalf("changed=%d moved=%d after one missed read", r.changed, r.moved)
	}
	r.watcher.Poll()
	if r.changed != 1 || r.moved != 1 {
		t.Errorf("changed=%d moved=%d after two missed reads", r.changed, r.moved)
	}
}

func TestWatcherSessions(t *testing.T) {
	r := newRecorder()
	if snap, err := r.watcher.Sessions(); err != nil || len(snap.Sessions) != 0 {
		t.Fatalf("Sessions before a poll = %+v, %v", snap, err)
	}
	r.source.set(busy("a"), busy("b"))
	r.watcher.Poll()

	tests := []struct {
		name    string
		change  func()
		wantIDs []string
		wantErr error
	}{
		{"reads the source now", func() { r.source.set(waiting("a"), busy("b"), busy("c")) }, []string{"a", "b", "c"}, nil},
		{"adds a session the read missed", func() { r.source.set(busy("b")) }, []string{"b", "a"}, nil},
		{"keeps the last poll on an error", r.source.fail, []string{"a", "b"}, errRead},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.change()
			snap, err := r.watcher.Sessions()
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			var ids []string
			for _, s := range snap.Sessions {
				ids = append(ids, s.ID)
			}
			if !slices.Equal(ids, tt.wantIDs) {
				t.Errorf("ids = %v, want %v", ids, tt.wantIDs)
			}
		})
	}
}

func TestWatcherWithoutCallbacks(t *testing.T) {
	source := &stubSource{}
	w := NewWatcher(source, WatcherOptions{
		Repos:      func() []Repo { return nil },
		StaleAfter: func() time.Duration { return time.Hour },
		Interval:   func() time.Duration { return time.Millisecond },
	})
	w.Poll()
	source.set(waiting("a"))
	w.Poll()
}

func TestWatcherRunPollsUntilCancelled(t *testing.T) {
	r := newRecorder()
	r.source.reads = make(chan struct{}, 1)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		r.watcher.Run(ctx)
	}()

	for range 3 {
		select {
		case <-r.source.reads:
		case <-time.After(5 * time.Second):
			t.Fatal("no poll")
		}
		if _, err := r.watcher.Sessions(); err != nil {
			t.Fatal(err)
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
	}
}

func TestWatcherEndedSessions(t *testing.T) {
	one := Session{ID: "one", Cwd: watchTree}
	r := newRecorder()
	poll := func(sessions ...Session) {
		r.source.set(sessions...)
		r.watcher.Poll()
	}
	take := func(why string, wantFound, wantStarting bool) {
		t.Helper()
		got, found, starting := r.watcher.TakeEnded(one.ID)
		if found != wantFound || starting != wantStarting || (found && got != one) {
			t.Errorf("%s: TakeEnded = %+v, %v, %v, want found %v, starting %v", why, got, found, starting, wantFound, wantStarting)
		}
	}
	poll(one)
	take("a live session", false, false)
	poll()
	take("a session missed by one poll", false, false)
	poll()
	take("an ended session", true, false)
	take("taken twice", true, true)
	r.now = r.now.Add(restartHold - time.Second)
	poll()
	take("within the hold", true, true)
	r.now = r.now.Add(time.Second)
	take("after the hold", true, false)
	r.watcher.ReturnEnded(one)
	take("returned", true, false)
	poll(one)
	take("live again", false, false)
	r.watcher.ReturnEnded(one)
	take("returned while live", false, false)
	poll()
	poll()
	take("ended again", true, false)
}

func TestWatcherForgetsTheOldestEnded(t *testing.T) {
	r := newRecorder()
	for i := range maxEnded + 1 {
		r.watcher.ReturnEnded(Session{ID: strconv.Itoa(i)})
	}
	if _, found, _ := r.watcher.TakeEnded("0"); found {
		t.Error("the oldest is still remembered")
	}
	if _, found, _ := r.watcher.TakeEnded("1"); !found {
		t.Error("the second oldest is forgotten")
	}
}

func TestWatcherNamesTheDirectoriesOfAMove(t *testing.T) {
	const thirdDir = "/srv/demo/third"
	in := func(id, cwd string) Session { return Session{ID: id, Cwd: cwd, Status: StatusBusy} }
	tests := []struct {
		name  string
		polls [][]Session
		want  []string
	}{
		{"starts", [][]Session{{busy("a"), in("b", otherDir)}}, []string{otherDir}},
		{"ends", [][]Session{{}, {}}, []string{watchTree}},
		{"moves", [][]Session{{startedIn(watchTree, 1)}, {startedIn(otherDir, 1)}}, []string{otherDir, watchTree}},
		{"two in one directory", [][]Session{{busy("a"), in("b", thirdDir), in("c", thirdDir)}}, []string{thirdDir}},
		{"only the status", [][]Session{{waiting("a")}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRecorder()
			r.source.set(busy("a"))
			r.watcher.Poll()
			for _, sessions := range tt.polls {
				r.source.set(sessions...)
				r.watcher.Poll()
			}
			slices.Sort(tt.want)
			if !slices.Equal(r.movedDirs, tt.want) {
				t.Errorf("moved = %v, want %v", r.movedDirs, tt.want)
			}
		})
	}
}
