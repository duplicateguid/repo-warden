// Package notification provides a notification system with an in-process event
// bus, persistent store, and WebSocket push channel for real-time delivery.
//
// Entry points: NewEventBus, NewHub and NewDigester.
package notification

import (
	"crypto/rand"
	"fmt"
	"strings"
	"time"
)

// Severity represents the importance level of a notification.
type Severity string

const (
	SeverityInfo    Severity = "info"
	SeveritySuccess Severity = "success"
	SeverityWarning Severity = "warning"
	SeverityError   Severity = "error"
)

// SeverityRank returns a severity's place on the ladder of the minimum-severity
// filter: info < warning < error. SeveritySuccess is not on it and returns -1: it
// says how something went, not how serious it is, so CategoryPreference's
// IncludeSuccess filters it (ADR 011). An unknown severity also returns -1, which
// fails every floor.
func SeverityRank(s Severity) int {
	switch s {
	case SeverityInfo:
		return 0
	case SeverityWarning:
		return 1
	case SeverityError:
		return 2
	case SeveritySuccess:
		// Off-ladder by design; see doc comment. Callers filtering on success
		// must consult CategoryPreference.IncludeSuccess.
		return -1
	default:
		return -1
	}
}

// SeverityPriority returns how much a severity deserves to lead a summary. Higher
// wins. Unlike SeverityRank it covers all four: a digest window that holds
// successes and infos is headlined as a success.
func SeverityPriority(s Severity) int {
	switch s {
	case SeverityInfo:
		return 0
	case SeveritySuccess:
		return 1
	case SeverityWarning:
		return 2
	case SeverityError:
		return 3
	default:
		return -1
	}
}

// AllSeverities returns every severity, least to most prominent.
func AllSeverities() []Severity {
	return []Severity{SeverityInfo, SeveritySuccess, SeverityWarning, SeverityError}
}

// AllSeverityFloors returns the severities that may be chosen as a min-severity
// floor, least to most severe. Success is absent: it is a separate axis.
//
// Derived from AllSeverities rather than written out again, so the two lists
// cannot drift apart -- the rule "a floor is any severity on the ladder" is
// expressed once.
func AllSeverityFloors() []Severity {
	all := AllSeverities()
	floors := make([]Severity, 0, len(all))
	for _, s := range all {
		if SeverityRank(s) >= 0 {
			floors = append(floors, s)
		}
	}
	return floors
}

// Category groups related event types under a common label.
type Category string

const (
	CategoryRefresh  Category = "refresh"
	CategorySecurity Category = "security"
	CategoryCommand  Category = "command"
	CategoryJob      Category = "job"
	CategorySystem   Category = "system"
)

// AllCategories returns every defined category.
func AllCategories() []Category {
	return []Category{
		CategoryRefresh,
		CategorySecurity,
		CategoryCommand,
		CategoryJob,
		CategorySystem,
	}
}

// EventType identifies a specific kind of notification event.
// The format is "category.action" or "category.sub.action".
type EventType string

const (
	// Refresh events — emitted by the scheduler after background git refresh.
	EventRefreshComplete EventType = "refresh.complete"
	EventRefreshError    EventType = "refresh.error"
	EventRefreshDiverged EventType = "refresh.diverged"
	// EventRefreshBlocked is emitted at once by every sync that the server runs,
	// when a repository becomes blocked. See Blocked.
	EventRefreshBlocked EventType = "refresh.blocked"

	// EventRebaseHandedOver is emitted when a sync hands a rebase that stopped
	// on a conflict to an agent. See RebaseHandedOver.
	EventRebaseHandedOver EventType = "refresh.rebase.handed_over"
	// EventRebaseResolved is emitted when what the agent made of such a rebase
	// was accepted and pushed. See RebaseResolved.
	EventRebaseResolved EventType = "refresh.rebase.resolved"
	// EventRebaseRolledBack is emitted when such a rebase was not accepted or
	// pushed: it was rolled back, or could not be. See RebaseRolledBack.
	EventRebaseRolledBack EventType = "refresh.rebase.rolled_back"

	// EventPRRefreshComplete is emitted after a background refresh of the
	// cross-repo PR cache finishes. It is broadcast as a silent signal so the
	// PR pane can live-refresh without creating a user-visible notification.
	EventPRRefreshComplete EventType = "refresh.pr.complete"

	// EventEcosystemComplete is emitted after background ecosystem detection
	// finishes. Like the PR refresh, it is a silent signal: detection is
	// housekeeping nobody acts on, but the UI needs to know when repo
	// ecosystem tags have changed underneath it.
	EventEcosystemComplete EventType = "refresh.ecosystem.complete"

	// Security events — emitted by the security scanner and fixer.
	EventSecurityScanComplete EventType = "security.scan.complete"
	EventSecurityScanFailed   EventType = "security.scan.failed"
	EventSecurityFixComplete  EventType = "security.fix.complete"
	EventSecurityFixFailed    EventType = "security.fix.failed"

	// Command events — emitted when long-running commands complete, also those
	// that ran as jobs. Failures reuse this type with an error severity rather
	// than a separate type.
	EventCommandComplete EventType = "command.complete"

	// EventJobEnded is emitted when a background job other than a command ends,
	// unless it was cancelled, and for a cantrip only if it did not succeed or
	// ran long. The severity says how it ended, and Metadata has its "jobId" and
	// "state". A command job is reported as EventCommandComplete.
	EventJobEnded EventType = "job.ended"

	// System events — emitted during server lifecycle.
	EventSystemUpdate EventType = "system.update"

	// EventSessionWaiting is emitted when an agent session starts waiting for
	// the user. Its name has no category prefix; see unprefixedCategories.
	EventSessionWaiting EventType = "session_waiting"

	// EventDigestSuffix is appended to a category to form the synthetic event
	// type published by the digest aggregator, e.g. "refresh.digest".
	EventDigestSuffix = ".digest"
)

// DigestEventType returns the synthetic event type used for a category's
// rolled-up digest notification.
func DigestEventType(c Category) EventType {
	return EventType(string(c) + EventDigestSuffix)
}

// IsDigest reports whether an event type is a synthetic digest event.
func IsDigest(t EventType) bool {
	return strings.HasSuffix(string(t), EventDigestSuffix)
}

// unprefixedCategories gives a category to the event types whose names carry
// none. Without it their notifications would be dropped as unknown.
var unprefixedCategories = map[EventType]Category{
	EventSessionWaiting: CategorySystem,
}

// CategoryOf extracts the category from an event type by taking the prefix
// before the first dot. For example, "security.scan.complete" → "security".
// The types in unprefixedCategories are looked up instead.
func CategoryOf(t EventType) Category {
	if c, ok := unprefixedCategories[t]; ok {
		return c
	}
	s := string(t)
	if idx := strings.IndexByte(s, '.'); idx > 0 {
		return Category(s[:idx])
	}
	return Category(s)
}

// CategoryLabel returns the human-readable display name for a category.
// internal/tsgen generates the frontend's labels from it, so digest titles
// rendered on the server read the same as headings rendered in the UI.
func CategoryLabel(c Category) string {
	switch c {
	case CategoryRefresh:
		return "Git"
	case CategorySecurity:
		return "Security"
	case CategoryCommand:
		return "Commands"
	case CategoryJob:
		return "Jobs"
	case CategorySystem:
		return "System"
	default:
		return string(c)
	}
}

// Notification is the core data structure representing a user-visible notification.
type Notification struct {
	ID        string            `json:"id"`
	Type      EventType         `json:"type"`
	Severity  Severity          `json:"severity"`
	Title     string            `json:"title"`
	Detail    string            `json:"detail,omitempty"`
	RepoID    string            `json:"repoId,omitempty"`
	Timestamp time.Time         `json:"timestamp"`
	Read      bool              `json:"read"`
	ActionURL string            `json:"actionUrl,omitempty"`
	Metadata  map[string]string `json:"metadata,omitempty"`
	// Silent marks the notification as an internal signal: it is broadcast to
	// WebSocket clients (so the UI can react) but is not persisted to the store
	// nor surfaced as a toast or entry in the notification center.
	Silent bool `json:"silent,omitempty"`
	// Transient marks a notification that should be shown to the user but not
	// archived. Digest summaries are transient: the individual notifications
	// they summarise are already in the store, so persisting the roll-up too
	// would double-count the same events in the panel.
	Transient bool `json:"transient,omitempty"`
}

// Category returns the category of this notification's event type.
func (n Notification) Category() Category {
	return CategoryOf(n.Type)
}

// Event wraps a Notification for delivery through the event bus.
type Event struct {
	Notification Notification
}

// Option is a functional option for configuring a Notification via New.
type Option func(*Notification)

// WithDetail sets the detail text.
func WithDetail(detail string) Option {
	return func(n *Notification) { n.Detail = detail }
}

// WithRepoID sets the repository ID.
func WithRepoID(repoID string) Option {
	return func(n *Notification) { n.RepoID = repoID }
}

// WithActionURL sets the action URL for click-to-navigate.
func WithActionURL(url string) Option {
	return func(n *Notification) { n.ActionURL = url }
}

// WithMetadata sets a single metadata key-value pair.
func WithMetadata(key, value string) Option {
	return func(n *Notification) {
		if n.Metadata == nil {
			n.Metadata = make(map[string]string)
		}
		n.Metadata[key] = value
	}
}

// AsSilent marks the notification as an internal signal that should be pushed
// to clients but not persisted or surfaced to the user.
func AsSilent() Option {
	return func(n *Notification) { n.Silent = true }
}

// AsTransient marks the notification as shown-but-not-archived.
func AsTransient() Option {
	return func(n *Notification) { n.Transient = true }
}

// New creates a Notification with a generated ID, current timestamp,
// and any additional options applied.
func New(eventType EventType, severity Severity, title string, opts ...Option) Notification {
	n := Notification{
		ID:        generateID(),
		Type:      eventType,
		Severity:  severity,
		Title:     title,
		Timestamp: time.Now(),
	}
	for _, opt := range opts {
		opt(&n)
	}
	return n
}

// generateID produces a random 16-byte hex string suitable for notification IDs.
func generateID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%x", b)
}
