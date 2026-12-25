package notification

import (
	"testing"
	"time"
)

func TestDefaultPreferences(t *testing.T) {
	p := DefaultPreferences()

	if !p.Enabled {
		t.Error("default preferences should be enabled")
	}
	if len(p.Categories) != len(AllCategories()) {
		t.Errorf("got %d category contracts, want %d", len(p.Categories), len(AllCategories()))
	}
	for _, c := range AllCategories() {
		cp, ok := p.Categories[c]
		if !ok {
			t.Fatalf("category %q missing from defaults", c)
		}
		if !cp.Enabled {
			t.Errorf("category %q should default to enabled", c)
		}
		// An info floor is only defensible because digest mode is on by
		// default; a warning floor would silently drop every success event.
		if cp.MinSeverity != SeverityInfo {
			t.Errorf("category %q floor = %q, want info", c, cp.MinSeverity)
		}
	}
	if !p.Digest.Enabled || p.Digest.Window != DefaultDigestWindow {
		t.Errorf("digest defaults = %+v, want enabled at %q", p.Digest, DefaultDigestWindow)
	}
}

func TestShouldDeliver(t *testing.T) {
	base := func(mutate func(*Preferences)) Preferences {
		p := DefaultPreferences()
		if mutate != nil {
			mutate(&p)
		}
		return p
	}

	tests := []struct {
		name  string
		prefs Preferences
		notif Notification
		want  bool
	}{
		{
			name:  "delivered at default settings",
			prefs: base(nil),
			notif: New(EventRefreshComplete, SeverityInfo, "done"),
			want:  true,
		},
		{
			name:  "master toggle off suppresses everything",
			prefs: base(func(p *Preferences) { p.Enabled = false }),
			notif: New(EventSecurityScanFailed, SeverityError, "boom"),
			want:  false,
		},
		{
			// The regression guard for the headline bug: before the rewrite the
			// UI wrote a bare category name into MutedTypes, which every filter
			// compared against a fully-qualified event type, so disabling a
			// category suppressed precisely nothing.
			name: "disabled category suppresses its events",
			prefs: base(func(p *Preferences) {
				cp := p.Categories[CategorySecurity]
				cp.Enabled = false
				p.Categories[CategorySecurity] = cp
			}),
			notif: New(EventSecurityScanFailed, SeverityError, "boom"),
			want:  false,
		},
		{
			name: "disabling one category leaves others alone",
			prefs: base(func(p *Preferences) {
				cp := p.Categories[CategorySecurity]
				cp.Enabled = false
				p.Categories[CategorySecurity] = cp
			}),
			notif: New(EventRefreshComplete, SeverityInfo, "done"),
			want:  true,
		},
		{
			name: "severity below the category floor is dropped",
			prefs: base(func(p *Preferences) {
				p.Categories[CategoryRefresh] = CategoryPreference{Enabled: true, MinSeverity: SeverityWarning}
			}),
			notif: New(EventRefreshComplete, SeverityInfo, "done"),
			want:  false,
		},
		{
			name: "severity at the category floor is delivered",
			prefs: base(func(p *Preferences) {
				p.Categories[CategoryRefresh] = CategoryPreference{Enabled: true, MinSeverity: SeverityWarning}
			}),
			notif: New(EventRefreshDiverged, SeverityWarning, "diverged"),
			want:  true,
		},
		{
			// Per-category floors are the point of the redesign: a strict
			// security floor must not silence routine refresh notices.
			name: "floors are independent per category",
			prefs: base(func(p *Preferences) {
				p.Categories[CategorySecurity] = CategoryPreference{Enabled: true, MinSeverity: SeverityError}
			}),
			notif: New(EventRefreshComplete, SeverityInfo, "done"),
			want:  true,
		},
		{
			name:  "explicitly muted event type is dropped",
			prefs: base(func(p *Preferences) { p.MutedTypes = []string{string(EventRefreshComplete)} }),
			notif: New(EventRefreshComplete, SeverityInfo, "done"),
			want:  false,
		},
		{
			name:  "unknown category is not delivered",
			prefs: base(nil),
			notif: New(EventType("cluster.pod.failing"), SeverityError, "gone"),
			want:  false,
		},
		{
			// A digest has, by construction, already been filtered: every event
			// inside it passed ShouldDeliver on the way in.
			name: "digest bypasses the severity floor",
			prefs: base(func(p *Preferences) {
				p.Categories[CategoryRefresh] = CategoryPreference{Enabled: true, MinSeverity: SeverityError}
			}),
			notif: New(DigestEventType(CategoryRefresh), SeverityInfo, "Git · 12 notifications"),
			want:  true,
		},
		{
			name: "digest still respects a disabled category",
			prefs: base(func(p *Preferences) {
				p.Categories[CategoryRefresh] = CategoryPreference{Enabled: false, MinSeverity: SeverityInfo}
			}),
			notif: New(DigestEventType(CategoryRefresh), SeverityInfo, "Git · 12 notifications"),
			want:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.prefs.ShouldDeliver(tt.notif); got != tt.want {
				t.Errorf("ShouldDeliver(%q/%q) = %v, want %v", tt.notif.Type, tt.notif.Severity, got, tt.want)
			}
		})
	}
}

func TestShouldDesktopNotify(t *testing.T) {
	withDesktop := func(c Category, desktop bool) Preferences {
		p := DefaultPreferences()
		cp := p.Categories[c]
		cp.Desktop = desktop
		p.Categories[c] = cp
		return p
	}

	tests := []struct {
		name  string
		prefs Preferences
		notif Notification
		want  bool
	}{
		{
			name:  "desktop off by default",
			prefs: DefaultPreferences(),
			notif: New(EventSecurityScanFailed, SeverityError, "boom"),
			want:  false,
		},
		{
			name:  "desktop on for the opted-in category",
			prefs: withDesktop(CategorySecurity, true),
			notif: New(EventSecurityScanFailed, SeverityError, "boom"),
			want:  true,
		},
		{
			// Desktop is strictly narrower than delivery: opting a category into
			// desktop must not smuggle past its own severity floor.
			name: "desktop cannot override the severity floor",
			prefs: func() Preferences {
				p := withDesktop(CategoryRefresh, true)
				cp := p.Categories[CategoryRefresh]
				cp.MinSeverity = SeverityError
				p.Categories[CategoryRefresh] = cp
				return p
			}(),
			notif: New(EventRefreshComplete, SeverityInfo, "done"),
			want:  false,
		},
		{
			name:  "desktop opt-in on one category does not leak to another",
			prefs: withDesktop(CategorySecurity, true),
			notif: New(EventRefreshComplete, SeverityInfo, "done"),
			want:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.prefs.ShouldDesktopNotify(tt.notif); got != tt.want {
				t.Errorf("ShouldDesktopNotify(%q) = %v, want %v", tt.notif.Type, got, tt.want)
			}
		})
	}
}

func TestNormalizeMigratesLegacyShape(t *testing.T) {
	warning := SeverityWarning
	browserOn := true

	tests := []struct {
		name   string
		input  Preferences
		verify func(t *testing.T, p Preferences)
	}{
		{
			name:  "zero value gains a full category map",
			input: Preferences{},
			verify: func(t *testing.T, p Preferences) {
				if len(p.Categories) != len(AllCategories()) {
					t.Errorf("got %d categories, want %d", len(p.Categories), len(AllCategories()))
				}
			},
		},
		{
			name:  "legacy global severity becomes every category's floor",
			input: Preferences{Enabled: true, LegacyMinSeverity: &warning},
			verify: func(t *testing.T, p Preferences) {
				for c, cp := range p.Categories {
					if cp.MinSeverity != SeverityWarning {
						t.Errorf("category %q floor = %q, want warning", c, cp.MinSeverity)
					}
				}
				if p.LegacyMinSeverity != nil {
					t.Error("legacy severity should be cleared after migration")
				}
			},
		},
		{
			name:  "legacy global browserNotify becomes every category's desktop switch",
			input: Preferences{Enabled: true, LegacyBrowserNotify: &browserOn},
			verify: func(t *testing.T, p Preferences) {
				for c, cp := range p.Categories {
					if !cp.Desktop {
						t.Errorf("category %q desktop = false, want true", c)
					}
				}
				if p.LegacyBrowserNotify != nil {
					t.Error("legacy browserNotify should be cleared after migration")
				}
			},
		},
		{
			// The old UI wrote bare category names here. Migration reads them
			// for what the user plainly meant rather than discarding them.
			name:  "bare category name in mutedTypes becomes a disabled category",
			input: Preferences{Enabled: true, MutedTypes: []string{"security"}},
			verify: func(t *testing.T, p Preferences) {
				if p.Categories[CategorySecurity].Enabled {
					t.Error("security should have been disabled by migration")
				}
				for _, mt := range p.MutedTypes {
					if mt == "security" {
						t.Error("bare category name should have been removed from mutedTypes")
					}
				}
			},
		},
		{
			name:  "genuine event types survive migration",
			input: Preferences{Enabled: true, MutedTypes: []string{"security", string(EventRefreshComplete)}},
			verify: func(t *testing.T, p Preferences) {
				if len(p.MutedTypes) != 1 || p.MutedTypes[0] != string(EventRefreshComplete) {
					t.Errorf("mutedTypes = %v, want only %q", p.MutedTypes, EventRefreshComplete)
				}
			},
		},
		{
			name: "deleted categories are dropped",
			input: Preferences{
				Enabled: true,
				Categories: map[Category]CategoryPreference{
					Category("cluster"): {Enabled: true, MinSeverity: SeverityInfo},
					Category("plugin"):  {Enabled: true, MinSeverity: SeverityInfo},
				},
			},
			verify: func(t *testing.T, p Preferences) {
				if _, ok := p.Categories[Category("cluster")]; ok {
					t.Error("cluster should have been dropped")
				}
				if _, ok := p.Categories[Category("plugin")]; ok {
					t.Error("plugin should have been dropped")
				}
			},
		},
		{
			name:  "an unrecognised digest window falls back to the default",
			input: Preferences{Enabled: true, Digest: DigestPreference{Window: DigestWindow("40h")}},
			verify: func(t *testing.T, p Preferences) {
				if p.Digest.Window != DefaultDigestWindow {
					t.Errorf("window = %q, want %q", p.Digest.Window, DefaultDigestWindow)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := tt.input
			p.Normalize()
			tt.verify(t, p)
		})
	}
}

func TestNormalizeIsIdempotent(t *testing.T) {
	warning := SeverityWarning
	p := Preferences{Enabled: true, LegacyMinSeverity: &warning, MutedTypes: []string{"security"}}
	p.Normalize()
	first := p
	p.Normalize()

	if len(p.Categories) != len(first.Categories) {
		t.Errorf("category count changed on second normalize: %d then %d", len(first.Categories), len(p.Categories))
	}
	if p.Categories[CategorySecurity].Enabled {
		t.Error("second normalize re-enabled a category the first one disabled")
	}
}

func TestDigestPreferenceDuration(t *testing.T) {
	tests := []struct {
		window DigestWindow
		want   time.Duration
	}{
		{DigestWindow30s, 30 * time.Second},
		{DigestWindow2m, 2 * time.Minute},
		{DigestWindow5m, 5 * time.Minute},
		{DigestWindow15m, 15 * time.Minute},
		{DigestWindow("nonsense"), 2 * time.Minute},
		{DigestWindow(""), 2 * time.Minute},
	}
	for _, tt := range tests {
		t.Run(string(tt.window), func(t *testing.T) {
			got := DigestPreference{Window: tt.window}.Duration()
			if got != tt.want {
				t.Errorf("Duration(%q) = %v, want %v", tt.window, got, tt.want)
			}
		})
	}
}

func TestAllDigestWindowsAreResolvable(t *testing.T) {
	windows := AllDigestWindows()
	if len(windows) == 0 {
		t.Fatal("AllDigestWindows() returned nothing")
	}
	for _, w := range windows {
		if _, ok := digestWindowDurations[w]; !ok {
			t.Errorf("offered window %q has no duration", w)
		}
	}
}

// TestCloneBreaksMapAliasing guards the crash this indirection exists to
// prevent: Normalize writes into the maps it is handed, so a shallow copy of
// stored preferences would mutate the live config. Concurrent map writes abort
// the process outright rather than panicking, and the digester reads
// preferences on every published notification.
func TestCloneBreaksMapAliasing(t *testing.T) {
	original := DefaultPreferences()
	original.MutedTypes = []string{string(EventRefreshComplete)}

	clone := original.Clone()
	clone.Categories[CategoryRefresh] = CategoryPreference{Enabled: false}
	clone.MutedTypes[0] = "mutated"

	if !original.Categories[CategoryRefresh].Enabled {
		t.Error("mutating the clone's categories changed the original")
	}
	if original.MutedTypes[0] != string(EventRefreshComplete) {
		t.Error("mutating the clone's mutedTypes changed the original")
	}
}

// TestCloneNormalizeDoesNotTouchOriginal is the end-to-end shape of the same
// guarantee: the read path must be genuinely read-only.
func TestCloneNormalizeDoesNotTouchOriginal(t *testing.T) {
	original := Preferences{
		Enabled: true,
		Categories: map[Category]CategoryPreference{
			Category("cluster"): {Enabled: true, MinSeverity: SeverityInfo},
		},
	}

	got := original.Clone()
	got.Normalize()

	if _, ok := original.Categories[Category("cluster")]; !ok {
		t.Error("Normalize on a clone deleted a key from the original")
	}
	if _, ok := got.Categories[Category("cluster")]; ok {
		t.Error("Normalize should have dropped the stale category from the clone")
	}
}

// TestCloneKeepsNilMapsNil ensures Clone does not turn omitted maps into empty
// maps before Normalize supplies their defaults.
func TestCloneKeepsNilMapsNil(t *testing.T) {
	clone := Preferences{Enabled: true}.Clone()

	if clone.Categories != nil {
		t.Error("nil Categories should stay nil through Clone")
	}
	if clone.MutedTypes != nil {
		t.Error("nil MutedTypes should stay nil through Clone")
	}
}

// TestMigrateSuccessFloorsPreservesDelivery is the load-bearing test for the
// two-axis change: for every pre-0.58 floor, the set of severities delivered
// after migration must be byte-identical to the set delivered before. The old
// ladder is a strict subset of the new model, so a user's notifications must
// not change at all -- only the vocabulary does.
func TestMigrateSuccessFloorsPreservesDelivery(t *testing.T) {
	// oldDelivers replicates the pre-0.58 rule: rank on info<success<warning<error.
	oldRank := map[Severity]int{SeverityInfo: 0, SeveritySuccess: 1, SeverityWarning: 2, SeverityError: 3}
	oldDelivers := func(floor, sev Severity) bool { return oldRank[sev] >= oldRank[floor] }

	all := []Severity{SeverityInfo, SeveritySuccess, SeverityWarning, SeverityError}

	for _, floor := range all {
		t.Run(string(floor), func(t *testing.T) {
			p := Preferences{
				Enabled: true,
				Categories: map[Category]CategoryPreference{
					CategoryCommand: {Enabled: true, MinSeverity: floor},
				},
			}
			p.Normalize()

			for _, sev := range all {
				n := New(EventCommandComplete, sev, "t")
				got := p.ShouldDeliver(n)
				want := oldDelivers(floor, sev)
				if got != want {
					t.Errorf("floor %q, severity %q: ShouldDeliver = %v, want %v (migration changed behaviour)",
						floor, sev, got, want)
				}
			}
		})
	}
}

// A migrated config must not be migrated again. Re-running the pass would force
// IncludeSuccess back on for anyone on an info floor, destroying the one
// combination the two-axis model exists to make expressible.
func TestMigrateSuccessFloorsIsNotReapplied(t *testing.T) {
	p := Preferences{
		Enabled: true,
		Categories: map[Category]CategoryPreference{
			CategoryCommand: {Enabled: true, MinSeverity: SeverityInfo, IncludeSuccess: true},
		},
	}
	p.Normalize()

	// The user now deliberately opts out of success confirmations while keeping
	// full chatter -- impossible under the old single-ladder model.
	cp := p.Categories[CategoryCommand]
	cp.IncludeSuccess = false
	p.Categories[CategoryCommand] = cp

	p.Normalize()

	if p.Categories[CategoryCommand].IncludeSuccess {
		t.Fatal("re-normalizing forced IncludeSuccess back on, discarding the user's choice")
	}
	if !p.ShouldDeliver(New(EventCommandComplete, SeverityInfo, "t")) {
		t.Error("info should still be delivered on an info floor")
	}
	if p.ShouldDeliver(New(EventCommandComplete, SeveritySuccess, "t")) {
		t.Error("success should be suppressed when IncludeSuccess is false")
	}
}

// Normalize stamps the schema version so the migration is gated correctly.
func TestNormalizeStampsSchemaVersion(t *testing.T) {
	p := Preferences{Enabled: true}
	p.Normalize()
	if p.SchemaVersion != CurrentSchemaVersion {
		t.Errorf("SchemaVersion = %d, want %d", p.SchemaVersion, CurrentSchemaVersion)
	}
}

// The newly-expressible combination has to actually work end to end.
func TestSuccessAxisIsIndependentOfFloor(t *testing.T) {
	tests := []struct {
		name           string
		floor          Severity
		includeSuccess bool
		want           map[Severity]bool
	}{
		{
			name: "everything", floor: SeverityInfo, includeSuccess: true,
			want: map[Severity]bool{SeverityInfo: true, SeveritySuccess: true, SeverityWarning: true, SeverityError: true},
		},
		{
			name: "chatter and problems but no success", floor: SeverityInfo, includeSuccess: false,
			want: map[Severity]bool{SeverityInfo: true, SeveritySuccess: false, SeverityWarning: true, SeverityError: true},
		},
		{
			name: "outcomes and problems", floor: SeverityWarning, includeSuccess: true,
			want: map[Severity]bool{SeverityInfo: false, SeveritySuccess: true, SeverityWarning: true, SeverityError: true},
		},
		{
			name: "problems only", floor: SeverityWarning, includeSuccess: false,
			want: map[Severity]bool{SeverityInfo: false, SeveritySuccess: false, SeverityWarning: true, SeverityError: true},
		},
		{
			name: "errors only", floor: SeverityError, includeSuccess: false,
			want: map[Severity]bool{SeverityInfo: false, SeveritySuccess: false, SeverityWarning: false, SeverityError: true},
		},
		{
			name: "errors plus success", floor: SeverityError, includeSuccess: true,
			want: map[Severity]bool{SeverityInfo: false, SeveritySuccess: true, SeverityWarning: false, SeverityError: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := DefaultPreferences()
			p.Categories[CategoryCommand] = CategoryPreference{
				Enabled: true, MinSeverity: tt.floor, IncludeSuccess: tt.includeSuccess,
			}
			p.Normalize()

			for sev, want := range tt.want {
				if got := p.ShouldDeliver(New(EventCommandComplete, sev, "t")); got != want {
					t.Errorf("severity %q: ShouldDeliver = %v, want %v", sev, got, want)
				}
			}
		})
	}
}

// The real upgrade path: a shipped 0.56 config carried a single global
// minSeverity, which migrateLegacy promotes into every category. When that
// global floor was "success", migrateSuccessFloors has to catch it after the
// promotion -- otherwise normalizeCategories rejects the now-invalid floor and
// silently resets a deliberate "outcomes only" setting to full chatter.
func TestLegacyGlobalSuccessFloorMigrates(t *testing.T) {
	legacy := SeveritySuccess
	p := Preferences{
		Enabled:           true,
		LegacyMinSeverity: &legacy,
	}
	p.Normalize()

	for _, c := range AllCategories() {
		cp := p.Categories[c]
		if cp.MinSeverity != SeverityWarning {
			t.Errorf("category %q: MinSeverity = %q, want %q", c, cp.MinSeverity, SeverityWarning)
		}
		if !cp.IncludeSuccess {
			t.Errorf("category %q: IncludeSuccess = false, want true", c)
		}
	}

	// Behaviour must match the old global success floor exactly.
	cases := map[Severity]bool{
		SeverityInfo:    false,
		SeveritySuccess: true,
		SeverityWarning: true,
		SeverityError:   true,
	}
	for sev, want := range cases {
		if got := p.ShouldDeliver(New(EventCommandComplete, sev, "t")); got != want {
			t.Errorf("severity %q: ShouldDeliver = %v, want %v", sev, got, want)
		}
	}
}
