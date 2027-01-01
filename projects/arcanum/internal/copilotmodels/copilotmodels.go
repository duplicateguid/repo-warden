// Package copilotmodels discovers the AI models the local Copilot CLI can use and
// resolves a configured model against that list.
//
// The list comes from the Agent Client Protocol (`copilot --acp`), because the
// CLI has no command for it and `copilot help config` also names models that the
// signed-in account cannot use. Resolve replaces a configured model that is no
// longer offered by the newest one of its family, or by Default.
//
// Entry points: NewLister, Lister.List and Resolve.
package copilotmodels

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Auto is the sentinel model that lets the Copilot CLI pick a model itself.
// The agent reports it as an ordinary entry in its catalogue.
const Auto = "auto"

// Default is the model used when nothing is configured and the safety net for
// every fallback path. It is deliberately a specific high-capability model
// rather than Auto so agent work gets consistent, predictable reasoning.
const Default = "claude-opus-5"

// Model is an AI model the Copilot CLI offers, with the label its own picker
// shows.
type Model struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// IDs projects models down to their identifiers.
func IDs(models []Model) []string {
	ids := make([]string, 0, len(models))
	for _, m := range models {
		ids = append(ids, m.ID)
	}
	return ids
}

// DefaultTTL is how long a successfully discovered model list is cached before
// the CLI is consulted again. Shelling out to the CLI costs ~1s, and the model
// catalogue changes on the order of weeks.
const DefaultTTL = time.Hour

// discoveryTimeout bounds the `copilot --acp` invocation.
const discoveryTimeout = 30 * time.Second

// validModelPattern guards against shell metacharacters and option injection.
// Model identifiers are interpolated into shell command lines as a standalone
// token after --model, so anything outside this set is rejected rather than
// escaped, and the first character must be alphanumeric so a value like
// "--help" can never be parsed as another Copilot CLI flag.
var validModelPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// versionTokenPattern matches the version component of a model identifier,
// e.g. "4.6" in claude-opus-4.6 or "k2.7" in kimi-k2.7-code.
var versionTokenPattern = regexp.MustCompile(`^([a-z]?)(\d+(?:\.\d+)*)$`)

// fallbackModels is used when the Copilot CLI is unavailable or its response
// cannot be parsed. It exists purely so the UI can still render a usable
// picker; Resolve never auto-corrects against it.
var fallbackModels = []Model{
	{ID: Auto, Name: "Auto"},
	{ID: "claude-opus-5", Name: "Claude Opus 5"},
	{ID: "claude-sonnet-5", Name: "Claude Sonnet 5"},
	{ID: "claude-haiku-4.5", Name: "Claude Haiku 4.5"},
	{ID: "gpt-5.6-sol", Name: "GPT-5.6 Sol"},
	{ID: "gemini-3.7-flash", Name: "Gemini 3.7 Flash"},
}

// Source describes where a returned model catalogue came from, and in
// particular whether it may be trusted to auto-correct a user's configuration.
type Source int

const (
	// SourceFallback is the built-in catalogue, used when discovery failed and
	// nothing had ever been discovered.
	SourceFallback Source = iota
	// SourceCLI is a live answer from the Copilot CLI. Only this source is
	// authoritative.
	SourceCLI
	// SourceStaleCache is a previously discovered catalogue whose refresh
	// failed. It is good enough to display but must never rewrite config: a
	// model added since it was cached would look retired.
	SourceStaleCache
)

// Authoritative reports whether the catalogue reflects the current state of the
// Copilot CLI, and may therefore be used to auto-correct configuration.
func (s Source) Authoritative() bool {
	switch s {
	case SourceCLI:
		return true
	case SourceFallback, SourceStaleCache:
		return false
	}
	return false
}

// String returns the identifier reported to API clients.
func (s Source) String() string {
	switch s {
	case SourceCLI:
		return "cli"
	case SourceStaleCache:
		return "stale"
	case SourceFallback:
		return "fallback"
	}
	return "fallback"
}

// IsValid reports whether model is safe to pass to the Copilot CLI on a shell
// command line.
func IsValid(model string) bool {
	return validModelPattern.MatchString(model)
}

// Lister discovers and caches the Copilot CLI model catalogue.
type Lister struct {
	mu        sync.Mutex
	cached    []Model
	fetchedAt time.Time
	ttl       time.Duration

	// run executes the discovery command. Overridden in tests.
	run func(ctx context.Context) (string, error)
	now func() time.Time
}

// NewLister returns a Lister that queries the local Copilot CLI.
func NewLister() *Lister {
	return NewListerFunc(runCopilotACP)
}

// NewListerFunc returns a Lister backed by a custom discovery command. It
// exists so callers (and tests) can supply an ACP response without shelling
// out.
func NewListerFunc(run func(ctx context.Context) (string, error)) *Lister {
	return &Lister{
		ttl: DefaultTTL,
		run: run,
		now: time.Now,
	}
}

// List returns the discovered model catalogue along with its provenance.
// Callers must consult Source.Authoritative before treating the result as a
// reason to rewrite configuration: a stale cache is returned for display when
// a refresh fails, but it may be missing models that have since appeared.
func (l *Lister) List(ctx context.Context) (models []Model, src Source) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if len(l.cached) > 0 && l.now().Sub(l.fetchedAt) < l.ttl {
		return append([]Model(nil), l.cached...), SourceCLI
	}

	out, err := l.run(ctx)
	if err == nil {
		if parsed := ParseModels(out); len(parsed) > 0 {
			l.cached = parsed
			l.fetchedAt = l.now()
			return append([]Model(nil), parsed...), SourceCLI
		}
	}

	if len(l.cached) > 0 {
		// Discovery failed but a previous (stale) result beats the fallback
		// for display purposes. It is not authoritative.
		return append([]Model(nil), l.cached...), SourceStaleCache
	}
	return append([]Model(nil), fallbackModels...), SourceFallback
}

// SetClock overrides the clock used for cache expiry. It exists so callers in
// other packages can exercise a stale cache without waiting out DefaultTTL.
func (l *Lister) SetClock(now func() time.Time) {
	l.mu.Lock()
	l.now = now
	l.mu.Unlock()
}

// Resolve maps a configured model onto the available catalogue.
//
// An exact match is returned untouched. An empty selection resolves to the
// catalogue's preferred model. A model that has disappeared from the catalogue
// is upgraded to the newest remaining model in the same family, preferring an
// identical variant suffix (claude-opus-4.8-fast -> claude-opus-5-fast if it
// exists, otherwise claude-opus-5). When no comparable model survives, the
// catalogue's preferred model is returned.
//
// changed reports whether the resolved value differs from configured, which
// callers use to persist the auto-fix back to config.
func Resolve(configured string, available []Model) (resolved string, changed bool) {
	trimmed := strings.TrimSpace(configured)
	ids := IDs(available)
	if trimmed == "" || !IsValid(trimmed) {
		return preferred(ids), true
	}
	for _, id := range ids {
		if id == trimmed {
			return trimmed, trimmed != configured
		}
	}
	if best := newestInFamily(trimmed, ids); best != "" {
		return best, true
	}
	return preferred(ids), true
}

// Effective returns the model to run for a configured value, and whether that is
// a correction worth saving. A catalogue that is not authoritative corrects
// nothing: a configured value that is safe is then used as it is.
func Effective(configured string, available []Model, src Source) (model string, corrected bool) {
	resolved, changed := Resolve(configured, available)
	if !changed {
		return resolved, false
	}
	if !src.Authoritative() {
		if IsValid(configured) {
			return configured, false
		}
		return Default, false
	}
	return resolved, true
}

// preferred picks the safety-net model for a catalogue that does not contain
// the configured one. Default is used only when the catalogue actually offers
// it: an account limited to, say, auto and Sonnet must not have Opus written
// back into its config, because discovery has already proved that model
// unusable. Auto is the next choice — every Copilot CLI build offers it and it
// delegates the pick to the CLI — then any surviving entry, and finally
// Default when the catalogue is empty and there is nothing better to say.
func preferred(ids []string) string {
	for _, want := range []string{Default, Auto} {
		for _, id := range ids {
			if id == want {
				return want
			}
		}
	}
	if len(ids) > 0 {
		return ids[0]
	}
	return Default
}

// modelID is a model identifier decomposed into its comparable parts.
type modelID struct {
	family  string
	prefix  string
	version []int
	suffix  string
	ok      bool
}

// parseModelID splits an identifier such as "claude-opus-4.8-fast" into the
// family ("claude-opus"), version ([4 8]) and variant suffix ("fast").
func parseModelID(name string) modelID {
	tokens := strings.Split(name, "-")
	for i, tok := range tokens {
		if i == 0 {
			continue
		}
		m := versionTokenPattern.FindStringSubmatch(tok)
		if m == nil {
			continue
		}
		return modelID{
			family:  strings.Join(tokens[:i], "-"),
			prefix:  m[1],
			version: parseVersion(m[2]),
			suffix:  strings.Join(tokens[i+1:], "-"),
			ok:      true,
		}
	}
	return modelID{}
}

// parseVersion converts a dotted numeric version into comparable components.
func parseVersion(v string) []int {
	parts := strings.Split(v, ".")
	nums := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil
		}
		nums = append(nums, n)
	}
	return nums
}

// compareVersions returns a positive number when a is newer than b.
func compareVersions(a, b []int) int {
	for i := 0; i < len(a) || i < len(b); i++ {
		var av, bv int
		if i < len(a) {
			av = a[i]
		}
		if i < len(b) {
			bv = b[i]
		}
		if av != bv {
			return av - bv
		}
	}
	return 0
}

// familyCandidate tracks the best match found so far while scanning.
type familyCandidate struct {
	name    string
	version []int
}

// consider replaces the candidate when name is newer than what is held.
func (c *familyCandidate) consider(name string, version []int) {
	if c.name == "" || compareVersions(version, c.version) > 0 {
		c.name, c.version = name, version
	}
}

// newestInFamily returns the highest-versioned available model sharing the
// family of configured, preferring candidates with the same variant suffix.
// It returns "" when the family has no survivors.
func newestInFamily(configured string, available []string) string {
	want := parseModelID(configured)
	if !want.ok {
		return ""
	}

	var sameSuffix, anySuffix familyCandidate
	for _, candidate := range available {
		got := parseModelID(candidate)
		if !got.ok || got.family != want.family || got.prefix != want.prefix {
			continue
		}
		if got.suffix == want.suffix {
			sameSuffix.consider(candidate, got.version)
		}
		anySuffix.consider(candidate, got.version)
	}
	if sameSuffix.name != "" {
		return sameSuffix.name
	}
	return anySuffix.name
}
