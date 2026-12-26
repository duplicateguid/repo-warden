package notification

import (
	"sync"
	"testing"
	"time"
)

// collector subscribes to a bus and records every notification it sees.
type collector struct {
	mu    sync.Mutex
	items []Notification
	got   chan struct{}
}

func newCollector(bus *EventBus) *collector {
	c := &collector{got: make(chan struct{}, 64)}
	_ = bus.Subscribe(SubscribeFilter{}, func(e Event) {
		c.mu.Lock()
		c.items = append(c.items, e.Notification)
		c.mu.Unlock()
		select {
		case c.got <- struct{}{}:
		default:
		}
	})
	return c
}

func (c *collector) digests() []Notification {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []Notification
	for _, n := range c.items {
		if IsDigest(n.Type) {
			out = append(out, n)
		}
	}
	return out
}

// waitForDigest blocks until at least one digest arrives or the test times out.
func (c *collector) waitForDigest(t *testing.T) Notification {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		if d := c.digests(); len(d) > 0 {
			return d[0]
		}
		select {
		case <-c.got:
		case <-deadline:
			t.Fatal("timed out waiting for a digest")
		}
	}
}

// newTestDigester wires a digester whose window fires almost immediately, so
// tests never wait on a real two-minute window.
func newTestDigester(bus *EventBus, prefs Preferences) *Digester {
	d := NewDigester(bus, func() Preferences { return prefs })
	d.newTimer = func(_ time.Duration, fn func()) *time.Timer {
		return time.AfterFunc(10*time.Millisecond, fn)
	}
	return d
}

func digestPrefs(mutate func(*Preferences)) Preferences {
	p := DefaultPreferences()
	p.Digest.Enabled = true
	p.Digest.BreakOutErrors = true
	if mutate != nil {
		mutate(&p)
	}
	return p
}

func TestDigesterRollsUpABurst(t *testing.T) {
	bus := NewEventBus()
	c := newCollector(bus)
	d := newTestDigester(bus, digestPrefs(nil))
	d.Start()
	defer d.Stop()

	for i := 0; i < 5; i++ {
		bus.Publish(Event{Notification: New(EventRefreshComplete, SeverityInfo, "updated", WithRepoID("repo-a"))})
	}

	got := c.waitForDigest(t)
	if got.Type != DigestEventType(CategoryRefresh) {
		t.Errorf("digest type = %q, want %q", got.Type, DigestEventType(CategoryRefresh))
	}
	if got.Metadata["count"] != "5" {
		t.Errorf("count = %q, want 5", got.Metadata["count"])
	}
	// A digest summarises notifications already in the store; persisting it too
	// would double-count them in the panel.
	if !got.Transient {
		t.Error("digest should be transient")
	}
}

func TestDigesterTakesTheWorstSeverity(t *testing.T) {
	bus := NewEventBus()
	c := newCollector(bus)
	// Errors would normally break out, so this case turns that off to check the
	// roll-up's own severity arithmetic.
	d := newTestDigester(bus, digestPrefs(func(p *Preferences) { p.Digest.BreakOutErrors = false }))
	d.Start()
	defer d.Stop()

	bus.Publish(Event{Notification: New(EventRefreshComplete, SeverityInfo, "ok")})
	bus.Publish(Event{Notification: New(EventRefreshDiverged, SeverityWarning, "diverged")})
	bus.Publish(Event{Notification: New(EventRefreshError, SeverityError, "failed")})

	got := c.waitForDigest(t)
	if got.Severity != SeverityError {
		t.Errorf("digest severity = %q, want error", got.Severity)
	}
}

func TestDigesterSeparatesCategories(t *testing.T) {
	bus := NewEventBus()
	c := newCollector(bus)
	d := newTestDigester(bus, digestPrefs(nil))
	d.Start()
	defer d.Stop()

	bus.Publish(Event{Notification: New(EventRefreshComplete, SeverityInfo, "a")})
	bus.Publish(Event{Notification: New(EventRefreshComplete, SeverityInfo, "b")})
	bus.Publish(Event{Notification: New(EventSecurityScanComplete, SeverityInfo, "c")})
	bus.Publish(Event{Notification: New(EventSecurityScanComplete, SeverityInfo, "d")})

	c.waitForDigest(t)
	time.Sleep(100 * time.Millisecond)

	seen := map[Category]bool{}
	for _, n := range c.digests() {
		seen[Category(n.Metadata["category"])] = true
	}
	if !seen[CategoryRefresh] || !seen[CategorySecurity] {
		t.Errorf("expected a digest per category, saw %v", seen)
	}
}

func TestDigesterStopFlushesOpenWindows(t *testing.T) {
	bus := NewEventBus()
	c := newCollector(bus)
	// A window long enough that only Stop's flush can produce the digest.
	d := NewDigester(bus, func() Preferences { return digestPrefs(nil) })
	d.Start()

	bus.Publish(Event{Notification: New(EventRefreshComplete, SeverityInfo, "a")})
	bus.Publish(Event{Notification: New(EventRefreshComplete, SeverityInfo, "b")})
	time.Sleep(50 * time.Millisecond)

	d.Stop()

	if got := c.waitForDigest(t); got.Metadata["count"] != "2" {
		t.Errorf("count = %q, want 2", got.Metadata["count"])
	}
}

func TestShouldDigest(t *testing.T) {
	tests := []struct {
		name  string
		prefs Preferences
		notif Notification
		want  bool
	}{
		{
			name:  "buffered when digest is on",
			prefs: digestPrefs(nil),
			notif: New(EventRefreshComplete, SeverityInfo, "a"),
			want:  true,
		},
		{
			name:  "passed through when digest is off",
			prefs: digestPrefs(func(p *Preferences) { p.Digest.Enabled = false }),
			notif: New(EventRefreshComplete, SeverityInfo, "a"),
			want:  false,
		},
		{
			// A failed scan must not wait behind thirty-eight successful
			// refreshes; this is what makes digesting safe at all.
			name:  "errors break out when configured",
			prefs: digestPrefs(nil),
			notif: New(EventRefreshError, SeverityError, "boom"),
			want:  false,
		},
		{
			name:  "errors are buffered when break-out is off",
			prefs: digestPrefs(func(p *Preferences) { p.Digest.BreakOutErrors = false }),
			notif: New(EventRefreshError, SeverityError, "boom"),
			want:  true,
		},
		{
			name:  "silent signals are never digested",
			prefs: digestPrefs(nil),
			notif: New(EventPRRefreshComplete, SeverityInfo, "sync", AsSilent()),
			want:  false,
		},
		{
			// Without this guard the aggregator would re-buffer its own output.
			name:  "a digest is not itself digested",
			prefs: digestPrefs(nil),
			notif: New(DigestEventType(CategoryRefresh), SeverityInfo, "roll-up"),
			want:  false,
		},
		{
			name: "an undeliverable notification is not digested",
			prefs: digestPrefs(func(p *Preferences) {
				cp := p.Categories[CategoryRefresh]
				cp.Enabled = false
				p.Categories[CategoryRefresh] = cp
			}),
			notif: New(EventRefreshComplete, SeverityInfo, "a"),
			want:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ShouldDigest(tt.prefs, tt.notif); got != tt.want {
				t.Errorf("ShouldDigest(%q) = %v, want %v", tt.notif.Type, got, tt.want)
			}
		})
	}
}

func TestDigestDetail(t *testing.T) {
	tests := []struct {
		name   string
		bucket *digestBucket
		want   string
	}{
		{
			name: "severity breakdown reads worst first",
			bucket: &digestBucket{
				counts: map[Severity]int{SeverityInfo: 3, SeverityError: 1},
				repos:  map[string]struct{}{},
			},
			want: "1 error, 3 info",
		},
		{
			name: "repo count is appended when several repos are involved",
			bucket: &digestBucket{
				counts: map[Severity]int{SeveritySuccess: 2},
				repos:  map[string]struct{}{"a": {}, "b": {}},
			},
			want: "2 successes across 2 repos",
		},
		{
			name: "a single repo is not called out",
			bucket: &digestBucket{
				counts: map[Severity]int{SeverityWarning: 1},
				repos:  map[string]struct{}{"a": {}},
			},
			want: "1 warning",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := digestDetail(tt.bucket); got != tt.want {
				t.Errorf("digestDetail() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDigestTitleBorrowsASingleNotification(t *testing.T) {
	b := &digestBucket{total: 1, titles: []string{"Scan complete for arcanum"}}
	if got := digestTitle(CategorySecurity, b); got != "Scan complete for arcanum" {
		t.Errorf("digestTitle() = %q, want the original title verbatim", got)
	}

	many := &digestBucket{total: 9}
	if got := digestTitle(CategoryRefresh, many); got != "Git · 9 notifications" {
		t.Errorf("digestTitle() = %q, want a roll-up title", got)
	}
}

func TestDigesterNilSafety(t *testing.T) {
	var d *Digester
	d.Start()
	d.Stop()

	// A digester with no bus must not panic when started.
	safe := NewDigester(nil, DefaultPreferences)
	safe.Start()
	safe.Stop()
}

// A session is stopped until the user answers it, so its notification is
// delivered at once whatever the digest settings are.
func TestSessionWaitingSkipsTheDigest(t *testing.T) {
	prefs := DefaultPreferences()
	prefs.Digest.Enabled, prefs.Digest.BreakOutErrors = true, false
	tests := []struct {
		name  string
		event EventType
		want  bool
	}{
		{"session waiting", EventSessionWaiting, false},
		{"another system event", EventSystemUpdate, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := New(tt.event, SeverityWarning, "title")
			if !prefs.ShouldDeliver(n) {
				t.Fatal("not delivered")
			}
			if got := ShouldDigest(prefs, n); got != tt.want {
				t.Errorf("ShouldDigest = %v, want %v", got, tt.want)
			}
		})
	}
}
