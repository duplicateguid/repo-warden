package notification

import "time"

// CategoryPreference is one category's delivery contract: whether it is live at
// all, how quiet an event has to be before it is dropped, and whether it may
// raise a desktop notification.
//
// Severity and desktop are per-category rather than global because the two axes
// genuinely differ per category: a user wants security errors on the desktop and
// refresh summaries only in the panel, and no single global pair can express
// that.
type CategoryPreference struct {
	Enabled bool `json:"enabled" yaml:"enabled"`
	// MinSeverity is the floor on the info < warning < error ladder. It does not
	// govern success notifications; see IncludeSuccess.
	MinSeverity Severity `json:"minSeverity" yaml:"min_severity"`
	// IncludeSuccess governs success notifications, which are not on the severity
	// ladder: see SeverityRank.
	IncludeSuccess bool `json:"includeSuccess" yaml:"include_success"`
	Desktop        bool `json:"desktop" yaml:"desktop"`
}

// DigestWindow is one of the fixed collection windows offered for digest mode.
type DigestWindow string

const (
	DigestWindow30s DigestWindow = "30s"
	DigestWindow2m  DigestWindow = "2m"
	DigestWindow5m  DigestWindow = "5m"
	DigestWindow15m DigestWindow = "15m"
)

// DefaultDigestWindow is the window used for new installs and as the fallback
// for an unrecognised stored value.
const DefaultDigestWindow = DigestWindow2m

// digestWindowDurations maps each offered window onto its duration. Windows are
// a closed set rather than a free-form duration so the UI can present them as a
// segmented control and so a typo in config.yaml cannot produce a 40-hour
// buffer.
var digestWindowDurations = map[DigestWindow]time.Duration{
	DigestWindow30s: 30 * time.Second,
	DigestWindow2m:  2 * time.Minute,
	DigestWindow5m:  5 * time.Minute,
	DigestWindow15m: 15 * time.Minute,
}

// AllDigestWindows returns the offered windows, shortest first.
func AllDigestWindows() []DigestWindow {
	return []DigestWindow{DigestWindow30s, DigestWindow2m, DigestWindow5m, DigestWindow15m}
}

// DigestPreference controls roll-up of many events into one per category.
//
// A refresh sweep emits one notification per repo, so any severity floor low
// enough to be useful is also low enough to drown the user — which is what
// pushes people to raise the floor and then miss things. Digest mode fixes the
// cause rather than the symptom: it buffers a window's arrivals and delivers a
// single summary per category, which is what makes an info floor usable.
type DigestPreference struct {
	Enabled bool         `json:"enabled" yaml:"enabled"`
	Window  DigestWindow `json:"window" yaml:"window"`
	// BreakOutErrors delivers error-severity events immediately instead of
	// holding them. A failed scan should not wait behind 38 successful
	// refreshes, which is the whole reason a digest is otherwise safe.
	BreakOutErrors bool `json:"breakOutErrors" yaml:"break_out_errors"`
	// IncludeDesktop digests desktop notifications too. When false, only toasts
	// and the panel are rolled up and desktop popups stay per-event.
	IncludeDesktop bool `json:"includeDesktop" yaml:"include_desktop"`
}

// Duration returns the configured window as a duration, falling back to the
// default when the stored value is not one of the offered windows.
func (d DigestPreference) Duration() time.Duration {
	if dur, ok := digestWindowDurations[d.Window]; ok {
		return dur
	}
	return digestWindowDurations[DefaultDigestWindow]
}

// Preferences controls which notifications are delivered to the user.
//
// Delivery is decided by the master switch, explicit event mutes, and each
// category's delivery contract.
type Preferences struct {
	// SchemaVersion records which migrations have been applied, 0 being every
	// config written by 0.56 or earlier. It cannot be derived: an old config with
	// an info floor looks the same as a new one with success turned off, and the
	// two need opposite outcomes.
	//
	// A client must send it back intact on every save. A body without it arrives
	// as 0 and runs the migration again, which turns IncludeSuccess back on for
	// every category with an info floor.
	SchemaVersion int                             `json:"schemaVersion" yaml:"schema_version"`
	Enabled       bool                            `json:"enabled" yaml:"enabled"`
	Categories    map[Category]CategoryPreference `json:"categories" yaml:"categories"`
	// MutedTypes suppresses individual event types regardless of category. It
	// holds fully-qualified event types ("security.scan.failed"), never bare
	// category names.
	MutedTypes        []string         `json:"mutedTypes" yaml:"muted_types" ts:"readonly string[]"`
	Digest            DigestPreference `json:"digest" yaml:"digest"`
	DesktopWhenHidden bool             `json:"desktopWhenHidden" yaml:"desktop_when_hidden"`
	// CollapseRepeats folds adjacent repeats of the same event on the same repo.
	// It applies only when digest mode is off; digest subsumes it.
	CollapseRepeats bool `json:"collapseRepeats" yaml:"collapse_repeats"`

	// --- Legacy fields, read once by Normalize and then cleared ---

	// LegacyBrowserNotify is the pre-0.57 global desktop switch.
	LegacyBrowserNotify *bool `json:"browserNotify,omitempty" ts:"-" yaml:"browser_notify,omitempty"`
	// LegacyMinSeverity is the pre-0.57 global severity floor.
	LegacyMinSeverity *Severity `json:"minSeverity,omitempty" ts:"-" yaml:"min_severity,omitempty"`
}

// defaultCategoryPreference is the contract of a category nobody has set.
func defaultCategoryPreference() CategoryPreference {
	return CategoryPreference{Enabled: true, MinSeverity: SeverityInfo, IncludeSuccess: true, Desktop: false}
}

// DefaultCategoryPreferences returns a live contract for every category: on,
// desktop off, and an info floor. Digest mode is what keeps that floor bearable;
// a warning floor would hide too much.
func DefaultCategoryPreferences() map[Category]CategoryPreference {
	categories := AllCategories()
	prefs := make(map[Category]CategoryPreference, len(categories))
	for _, c := range categories {
		prefs[c] = defaultCategoryPreference()
	}
	return prefs
}

// DefaultPreferences returns preferences for a new install.
func DefaultPreferences() Preferences {
	return Preferences{
		SchemaVersion: CurrentSchemaVersion,
		Enabled:       true,
		Categories:    DefaultCategoryPreferences(),
		MutedTypes:    []string{},
		Digest: DigestPreference{
			Enabled:        true,
			Window:         DefaultDigestWindow,
			BreakOutErrors: true,
			IncludeDesktop: true,
		},
		DesktopWhenHidden: true,
		CollapseRepeats:   true,
	}
}

// Clone returns a deep copy. Assigning a Preferences value only copies the map
// headers, so a caller that reads the stored preferences under a lock and then
// calls Normalize outside it would be writing into the live config's maps.
// Concurrent map writes are an unrecoverable runtime abort rather than a
// catchable panic, and the digest aggregator reads preferences on every
// published notification, so that aliasing has to be broken at the read.
func (p Preferences) Clone() Preferences {
	out := p

	// Clone the map so normalization cannot mutate the live configuration.
	if p.Categories != nil {
		out.Categories = make(map[Category]CategoryPreference, len(p.Categories))
		for c, cp := range p.Categories {
			out.Categories[c] = cp
		}
	}

	if p.MutedTypes != nil {
		out.MutedTypes = append([]string(nil), p.MutedTypes...)
	}
	return out
}

// Normalize fills in anything missing and migrates a pre-0.57 shape, so a config
// written by an older release keeps working and a partial PUT from the UI cannot
// leave the model half-populated.
func (p *Preferences) Normalize() {
	// The two migrations are gated differently -- migrateLegacy on the presence
	// of legacy fields, migrateSuccessFloors on the schema version -- and the
	// gates must agree. applyLegacyGlobals can promote an off-ladder "success"
	// floor into every category, so a config carrying both a current version
	// stamp and a legacy success floor still needs the success pass; without
	// this, normalizeCategories would reject the promoted floor and reset it to
	// info, discarding a deliberate "outcomes only" setting.
	migratedLegacy := p.migrateLegacy()
	if p.SchemaVersion < schemaVersionSuccessAxis || migratedLegacy {
		p.migrateSuccessFloors()
	}
	p.SchemaVersion = CurrentSchemaVersion
	p.normalizeCategories()

	if p.MutedTypes == nil {
		p.MutedTypes = []string{}
	}
	if _, ok := digestWindowDurations[p.Digest.Window]; !ok {
		p.Digest.Window = DefaultDigestWindow
	}
}

// normalizeCategories guarantees an entry for every surviving category with a
// valid severity, and drops entries for categories that no longer exist.
func (p *Preferences) normalizeCategories() {
	if p.Categories == nil {
		p.Categories = DefaultCategoryPreferences()
		return
	}
	for _, c := range AllCategories() {
		cur, ok := p.Categories[c]
		if !ok {
			cur = defaultCategoryPreference()
		}
		if SeverityRank(cur.MinSeverity) < 0 {
			cur.MinSeverity = SeverityInfo
		}
		p.Categories[c] = cur
	}
	for c := range p.Categories {
		if !isKnownCategory(c) {
			delete(p.Categories, c)
		}
	}
}

// schemaVersionSuccessAxis is the version that moved success off the severity
// ladder onto its own CategoryPreference flag.
const schemaVersionSuccessAxis = 1

// CurrentSchemaVersion is the version Normalize brings preferences up to.
const CurrentSchemaVersion = schemaVersionSuccessAxis

// migrateSuccessFloors converts a stored MinSeverity of the old ladder, which had
// "success" on it, to a floor plus IncludeSuccess. What is delivered stays the
// same (TestMigrateSuccessFloorsPreservesDelivery):
//
//	old floor    ->  new floor + IncludeSuccess  ->  delivers
//	info             info,    true                   info, success, warning, error
//	success          warning, true                   success, warning, error
//	warning          warning, false                  warning, error
//	error            error,   false                  error
//
// Run it after migrateLegacy, which can put a "success" floor in every category,
// and before normalizeCategories, which resets one to info. Run it only once, by
// SchemaVersion: a second run turns IncludeSuccess back on for an info floor.
func (p *Preferences) migrateSuccessFloors() {
	if p.Categories == nil {
		return
	}
	for c, cp := range p.Categories {
		switch cp.MinSeverity {
		case SeveritySuccess:
			cp.MinSeverity = SeverityWarning
			cp.IncludeSuccess = true
		case SeverityInfo:
			// On the old ladder a floor of info let success through as well.
			cp.IncludeSuccess = true
		case SeverityWarning, SeverityError:
			// These floors excluded success under the old ladder. The flag has to be
			// cleared: migrateLegacy seeds a category from DefaultCategoryPreferences,
			// where it is true, and overwrites only the floor.
			cp.IncludeSuccess = false
		default:
			// Unrecognised; normalizeCategories resets the floor to info, so
			// match the info case and keep success visible.
			cp.IncludeSuccess = true
		}
		p.Categories[c] = cp
	}
}

// migrateLegacy folds the pre-0.57 global fields into the per-category map. In
// those configs MutedTypes also holds bare category names, which are read as what
// the user meant: that category is off. It reports whether it folded anything in,
// so that Normalize can run the success-axis pass over the result.
func (p *Preferences) migrateLegacy() bool {
	if p.LegacyMinSeverity == nil && p.LegacyBrowserNotify == nil && !p.hasLegacyMutedCategory() {
		return false
	}
	if p.Categories == nil {
		p.Categories = DefaultCategoryPreferences()
	}
	p.applyLegacyMutes()
	p.applyLegacyGlobals()

	p.LegacyMinSeverity = nil
	p.LegacyBrowserNotify = nil
	return true
}

// applyLegacyMutes turns bare category names in MutedTypes into disabled
// categories, keeping any genuine event-type entries.
func (p *Preferences) applyLegacyMutes() {
	kept := make([]string, 0, len(p.MutedTypes))
	for _, mt := range p.MutedTypes {
		c := Category(mt)
		if !isKnownCategory(c) {
			kept = append(kept, mt)
			continue
		}
		cur := p.Categories[c]
		cur.Enabled = false
		p.Categories[c] = cur
	}
	p.MutedTypes = kept
}

// applyLegacyGlobals copies the old global severity floor and desktop switch
// onto every category.
func (p *Preferences) applyLegacyGlobals() {
	for c, cur := range p.Categories {
		// Checked with SeverityPriority, not SeverityRank, which rejects "success":
		// the old ladder had it as a floor, and migrateSuccessFloors converts it
		// straight after.
		if p.LegacyMinSeverity != nil && SeverityPriority(*p.LegacyMinSeverity) >= 0 {
			cur.MinSeverity = *p.LegacyMinSeverity
		}
		if p.LegacyBrowserNotify != nil {
			cur.Desktop = *p.LegacyBrowserNotify
		}
		p.Categories[c] = cur
	}
}

// hasLegacyMutedCategory reports whether MutedTypes holds a bare category name,
// which only the pre-0.57 UI ever wrote.
func (p Preferences) hasLegacyMutedCategory() bool {
	for _, mt := range p.MutedTypes {
		if isKnownCategory(Category(mt)) {
			return true
		}
	}
	return false
}

// isKnownCategory reports whether c is one of the surviving categories.
func isKnownCategory(c Category) bool {
	for _, known := range AllCategories() {
		if c == known {
			return true
		}
	}
	return false
}

// ShouldDeliver reports whether a notification passes the preference filters.
//
// The checks compose: master toggle, then the explicit per-type mute, then the
// category contract and severity floor. Digest events skip the severity check
// because they summarise notifications that already passed it.
func (p Preferences) ShouldDeliver(n Notification) bool {
	if !p.Enabled {
		return false
	}
	if p.isMuted(n.Type) {
		return false
	}

	cat := n.Category()
	cp, ok := p.categoryPreference(cat)
	if !ok || !cp.Enabled {
		return false
	}
	if IsDigest(n.Type) {
		return true
	}
	if n.Severity == SeveritySuccess {
		return cp.IncludeSuccess
	}
	return SeverityRank(n.Severity) >= SeverityRank(cp.MinSeverity)
}

// ShouldPush reports whether a notification may reach the client's live surfaces:
// the WebSocket, and from there the panel and any toast. It is ShouldDeliver,
// except that a silent notification always passes.
//
// Silent events are transport by which panes refresh, so no preference may stop
// them. Keep that check first, before the master toggle:
// TestEligibilityRulesMatchTheSharedFixture guards it. That the hub broadcasts
// regardless is guarded by TestSilentSignalsSurviveEveryPreferenceOff.
func (p Preferences) ShouldPush(n Notification) bool {
	if n.Silent {
		return true
	}
	return p.ShouldDeliver(n)
}

// ShouldShowInInbox reports whether a notification belongs in the bell/inbox:
// ShouldDeliver, less silent events, which are never history. A muted category
// does not reach the panel, by decision (ADR 011).
func (p Preferences) ShouldShowInInbox(n Notification) bool {
	if n.Silent {
		return false
	}
	return p.ShouldDeliver(n)
}

// ShouldDesktopNotify reports whether a notification may raise a desktop
// notification. It is a strictly narrower question than ShouldDeliver: an event
// must first be deliverable, and its category must additionally opt in.
func (p Preferences) ShouldDesktopNotify(n Notification) bool {
	if !p.ShouldDeliver(n) {
		return false
	}
	cp, ok := p.categoryPreference(n.Category())
	return ok && cp.Desktop
}

// isMuted reports whether an event type is explicitly muted.
func (p Preferences) isMuted(t EventType) bool {
	for _, mt := range p.MutedTypes {
		if string(t) == mt {
			return true
		}
	}
	return false
}

// categoryPreference resolves a category's contract, falling back to the default
// for a category that predates the stored config.
func (p Preferences) categoryPreference(c Category) (CategoryPreference, bool) {
	if !isKnownCategory(c) {
		return CategoryPreference{}, false
	}
	if cp, ok := p.Categories[c]; ok {
		return cp, true
	}
	return defaultCategoryPreference(), true
}
