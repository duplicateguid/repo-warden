package notification

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Digester collapses a burst of notifications into one summary per category.
//
// The problem it solves is structural rather than cosmetic: a refresh sweep
// across forty repositories emits one notification per repository, so any
// severity floor low enough to be useful is also low enough to bury the user.
// Digest mode inverts that — arrivals are buffered for a rolling window and
// delivered as a single roll-up per category, which is what makes an "info"
// floor a sane default.
//
// It lives on the server rather than in the browser deliberately. A fifteen
// minute window cannot survive on the client: a reload would discard the
// buffer, and two open tabs would each keep their own.
//
// The individual notifications are still published, persisted and shown in the
// panel. Only the interrupting surfaces — toasts and desktop popups — are
// replaced by the roll-up, so the archive stays complete.
type Digester struct {
	bus   *EventBus
	prefs func() Preferences

	mu      sync.Mutex
	buckets map[Category]*digestBucket
	closed  bool

	unsubscribe func()

	// newTimer is swapped in tests to avoid waiting on wall-clock windows.
	newTimer func(d time.Duration, fn func()) *time.Timer
}

// digestBucket accumulates the notifications seen for one category during the
// currently open window.
type digestBucket struct {
	timer  *time.Timer
	counts map[Severity]int
	repos  map[string]struct{}
	titles []string
	worst  Severity
	total  int
}

// NewDigester creates a Digester that reads live preferences via prefsFn.
// Preferences are read per event rather than captured, so toggling digest mode
// takes effect immediately without restarting the aggregator.
func NewDigester(bus *EventBus, prefsFn func() Preferences) *Digester {
	return &Digester{
		bus:      bus,
		prefs:    prefsFn,
		buckets:  make(map[Category]*digestBucket),
		newTimer: time.AfterFunc,
	}
}

// Start subscribes the digester to the bus. It is safe to call once.
func (d *Digester) Start() {
	if d == nil || d.bus == nil {
		return
	}
	d.unsubscribe = d.bus.Subscribe(SubscribeFilter{}, d.handle)
}

// Stop unsubscribes and flushes any open windows, so a shutdown does not
// silently swallow buffered notifications.
func (d *Digester) Stop() {
	if d == nil {
		return
	}
	if d.unsubscribe != nil {
		d.unsubscribe()
	}
	d.mu.Lock()
	d.closed = true
	pending := make([]Category, 0, len(d.buckets))
	for cat, b := range d.buckets {
		if b.timer != nil {
			b.timer.Stop()
		}
		pending = append(pending, cat)
	}
	d.mu.Unlock()

	for _, cat := range pending {
		d.flush(cat)
	}
}

// ShouldDigest reports whether a notification is buffered into a digest rather
// than delivered as its own toast. The frontend applies the same rule so that a
// notification is never both digested and toasted.
//
// EventSessionWaiting is never held: a session is stopped until the user
// answers it, so a late toast is a useless one.
func ShouldDigest(prefs Preferences, n Notification) bool {
	if !prefs.Digest.Enabled || n.Silent || IsDigest(n.Type) || n.Type == EventSessionWaiting {
		return false
	}
	if prefs.Digest.BreakOutErrors && n.Severity == SeverityError {
		return false
	}
	return prefs.ShouldDeliver(n)
}

func (d *Digester) handle(e Event) {
	n := e.Notification
	prefs := d.prefs()
	if !ShouldDigest(prefs, n) {
		return
	}

	cat := n.Category()
	window := prefs.Digest.Duration()

	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return
	}
	b, ok := d.buckets[cat]
	if !ok {
		b = &digestBucket{counts: make(map[Severity]int), repos: make(map[string]struct{})}
		d.buckets[cat] = b
	}
	b.add(n)
	if b.timer == nil {
		b.timer = d.newTimer(window, func() { d.flush(cat) })
	}
	d.mu.Unlock()
}

func (b *digestBucket) add(n Notification) {
	b.total++
	b.counts[n.Severity]++
	if n.RepoID != "" {
		b.repos[n.RepoID] = struct{}{}
	}
	// Keep a bounded sample of titles for the digest detail line; a window can
	// legitimately hold hundreds of events and the detail is only a preview.
	if len(b.titles) < digestTitleSample {
		b.titles = append(b.titles, n.Title)
	}
	if SeverityPriority(n.Severity) > SeverityPriority(b.worst) {
		b.worst = n.Severity
	}
}

const digestTitleSample = 3

// flush closes the window for a category and publishes its roll-up.
func (d *Digester) flush(cat Category) {
	d.mu.Lock()
	b, ok := d.buckets[cat]
	if !ok || b.total == 0 {
		delete(d.buckets, cat)
		d.mu.Unlock()
		return
	}
	delete(d.buckets, cat)
	d.mu.Unlock()

	if b.timer != nil {
		b.timer.Stop()
	}

	// A window holding a single notification has nothing to summarise, so the
	// roll-up borrows its title verbatim rather than reading "Git · 1
	// notification". It is still published as a digest event, because the
	// client suppressed the original's toast the moment it was buffered — every
	// digested notification must resurface exactly once.
	PublishIfBus(d.bus, New(
		DigestEventType(cat),
		b.worst,
		digestTitle(cat, b),
		WithDetail(digestDetail(b)),
		WithMetadata("category", string(cat)),
		WithMetadata("count", strconv.Itoa(b.total)),
		WithMetadata("repoCount", strconv.Itoa(len(b.repos))),
		AsTransient(),
	))
}

func digestTitle(cat Category, b *digestBucket) string {
	if b.total == 1 && len(b.titles) == 1 {
		return b.titles[0]
	}
	return fmt.Sprintf("%s · %d notifications", CategoryLabel(cat), b.total)
}

// digestDetail renders the severity breakdown, most severe first, so the line
// leads with the part the user cares about.
func digestDetail(b *digestBucket) string {
	parts := make([]string, 0, len(b.counts))
	severities := AllSeverities()
	sort.Slice(severities, func(i, j int) bool {
		return SeverityPriority(severities[i]) > SeverityPriority(severities[j])
	})
	for _, sev := range severities {
		if c := b.counts[sev]; c > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", c, severityNoun(sev, c)))
		}
	}
	detail := strings.Join(parts, ", ")
	if len(b.repos) > 1 {
		detail += fmt.Sprintf(" across %d repos", len(b.repos))
	}
	return detail
}

func severityNoun(s Severity, count int) string {
	var singular string
	switch s {
	case SeverityError:
		singular = "error"
	case SeverityWarning:
		singular = "warning"
	case SeveritySuccess:
		singular = "success"
	case SeverityInfo:
		singular = "info"
	default:
		singular = "other"
	}
	if s == SeverityInfo || count == 1 {
		return singular
	}
	if s == SeveritySuccess {
		return "successes"
	}
	return singular + "s"
}
