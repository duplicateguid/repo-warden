package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"udit.ca/arcanum/internal/git"
)

// repoStateFile describes one class of per-repository state file that is keyed
// by repository ID.
//
// Both the filename and a field inside the JSON carry the ID, so a migration
// has to rewrite both: renaming alone would leave the stale ID in the payload,
// and the next save would write it straight back out under the legacy
// filename.
type repoStateFile struct {
	// dir is the directory the files live in.
	dir string
	// class names this file class. It only ever appears in staging file names,
	// where it keeps one class's staged files out of another's way: the
	// classes share a directory and their name functions can produce the same
	// file name for different repositories.
	class string
	// name builds the file name for a repository ID.
	name func(repoID string) string
	// idKey is the JSON object key holding the repository ID, or "" when the
	// payload does not embed one.
	idKey string
	// pathKey is the JSON object key holding the repository's path, or "" when
	// the payload does not embed one. It disambiguates ownership when several
	// repositories share a legacy ID.
	pathKey string
}

func sessionStateFiles(dir string) []repoStateFile {
	return []repoStateFile{
		{dir: dir, class: "session", name: func(id string) string { return id + ".json" }, idKey: "repo_id", pathKey: "repo_path"},
	}
}

func securityStateFiles(dir string) []repoStateFile {
	return []repoStateFile{
		{dir: dir, class: "scan", name: func(id string) string { return id + ".json" }, idKey: "repoId", pathKey: "repoPath"},
		{dir: dir, class: "fix", name: func(id string) string { return "fix-" + id + ".json" }, idKey: "repoId", pathKey: "repoPath"},
	}
}

// migrateLegacyRepoIDs moves per-repository state written under the
// pre-URL-invariant ID format onto the current one.
//
// Session history, cached scan results and resumable fix state are all stored
// per repository ID, so changing the ID alphabet changes a durable storage key.
// Without this, an upgrade would silently orphan all three for any repository
// whose path contains a character that is now escaped.
//
// The migration is best-effort and idempotent: a repository whose ID is
// unchanged is skipped, state already present under the new ID wins, and any
// individual failure is collected and returned rather than aborting the rest.
//
// File classes sharing a directory are migrated as a single transaction. They
// share one filename namespace — "fix-" is a prefix, not a separate namespace,
// so the scan destination for "/fix/foo@bar" is literally the legacy fix-state
// file name of "/foo~40bar". Migrating them one class at a time would let the
// first class read the second's untouched legacy file as an occupied
// destination and discard its own staged state as stale.
func migrateLegacyRepoIDs(repoPaths []string, files ...repoStateFile) []error {
	byDir := make(map[string][]repoStateFile, len(files))
	dirs := make([]string, 0, len(files))
	for _, f := range files {
		if f.dir == "" {
			continue
		}
		if _, seen := byDir[f.dir]; !seen {
			dirs = append(dirs, f.dir)
		}
		byDir[f.dir] = append(byDir[f.dir], f)
	}

	var errs []error
	for _, dir := range dirs {
		errs = append(errs, migrateNamespace(byDir[dir], repoPaths)...)
	}
	return errs
}

// stagedState is a legacy file that has been moved aside and is waiting to be
// published under its repository's current ID.
type stagedState struct {
	// claim identifies whose state this is and where it is going.
	claim
	// path is the staging location the payload currently occupies.
	path string
	// published is set once the destination has been written from this staged
	// file, so a later abort knows to vacate it again.
	published bool
	// dropped is set when the staged file was discarded because the
	// destination already held this repository's current state.
	dropped bool
}

// migrateNamespace moves every class of state file sharing one directory, in
// two passes.
//
// A single pass is not safe, because the legacy and current ID namespaces
// overlap: one repository's destination can be another repository's source.
// With repositories "/foo@bar" and "/foo~40bar", the first migrates
// "foo@bar" to "foo~40bar" — which is exactly the second's legacy file. A
// one-pass migration would see an occupied destination, conclude the first
// repository's state was stale and delete it, then move the second's file
// away, losing the first repository's state for good.
//
// The overlap is not confined to one file class, which is why every class in
// the directory is staged before anything is published. "fix-" is a filename
// prefix rather than a separate namespace, so a repository whose ID begins
// "fix-" has a scan file name that is another repository's legacy fix-state
// file name.
//
// So every legacy source is first staged under a name that cannot collide with
// anything. Once that pass is done, any file still sitting at a destination is
// genuinely that repository's current state, and can be trusted.
//
// Both passes are all-or-nothing. The same overlap means a partial result is
// not merely incomplete but destructive, so any failure unwinds everything
// this call did and leaves the directory as it was for the next startup.
func migrateNamespace(files []repoStateFile, repoPaths []string) []error {
	if len(files) == 0 {
		return nil
	}
	claims := buildClaims(files, repoPaths)
	destinations := destinationOwners(claims)
	sources, errs, err := resolveSources(claims, destinations)
	if err != nil {
		// The directory could not be read well enough to reason about safely.
		// Nothing has been moved yet, so the honest outcome is to report and
		// leave it exactly as it is for the next startup.
		return append(errs, err)
	}

	staged, stageErrs := stageAll(claims, sources)
	if len(stageErrs) > 0 {
		return append(append(errs, stageErrs...), abort(staged)...)
	}
	return append(errs, publishAll(staged)...)
}

// claim is one file class's interest in one repository's state file. It is the
// unit the whole migration is expressed in: both the staging name and the
// destination name are functions of the claim rather than of a shared ID, so
// once a legacy file has been attributed to a claim every subsequent move is
// collision-free by construction.
type claim struct {
	f       repoStateFile
	repo    string
	legacy  string
	current string
}

func (c claim) sourceName() string  { return c.f.name(c.legacy) }
func (c claim) destName() string    { return c.f.name(c.current) }
func (c claim) sourcePath() string  { return filepath.Join(c.f.dir, c.sourceName()) }
func (c claim) destPath() string    { return filepath.Join(c.f.dir, c.destName()) }
func (c claim) stagingPath() string { return c.f.stagingPath(c.legacy) }

// isSameAs reports whether two claims are the same file class acting for the
// same repository. The zero claim equals no real claim, which is what makes it
// usable as "nobody owns this".
func (c claim) isSameAs(o claim) bool { return c.f.class == o.f.class && c.repo == o.repo }

// buildClaims enumerates every (file class, repository) pair in the namespace,
// including repositories whose ID is unchanged. Those never migrate anything
// themselves, but they must still be able to *win* a contested name: a path at
// exactly the 64-byte cap has legacy == current, so the file under that name is
// its live current state and is simultaneously the legacy name of any longer
// path sharing that tail. Leaving them out lets the longer path walk off with
// that live state, silently and with no error.
func buildClaims(files []repoStateFile, repoPaths []string) []claim {
	// Duplicate config entries for one repository are supported (aliases,
	// symlinks, linked worktrees), but two identical claims would contest their
	// own name and then stage the same file twice, so collapse them first.
	repoPaths = slices.Compact(slices.Sorted(slices.Values(repoPaths)))
	claims := make([]claim, 0, len(files)*len(repoPaths))
	for _, f := range files {
		for _, repo := range repoPaths {
			claims = append(claims, claim{
				f: f, repo: repo,
				legacy:  git.LegacyPathToID(repo),
				current: git.PathToID(repo),
			})
		}
	}
	return claims
}

// destinationOwners maps each destination file name to the repositories whose
// live current state belongs there.
func destinationOwners(claims []claim) map[string][]string {
	dst := make(map[string][]string, len(claims))
	for _, c := range claims {
		if name := c.destName(); !slices.Contains(dst[name], c.repo) {
			dst[name] = append(dst[name], c.repo)
		}
	}
	return dst
}

// errUnreadable marks a failure to read the state directory. It makes the
// whole namespace unsafe to migrate rather than leaving one file unmigrated,
// because a file that could not be read may be sitting on another
// repository's destination.
var errUnreadable = errors.New("state directory could not be read")

// source is one legacy file name, resolved: where its payload actually is and
// which claimant is entitled to migrate it.
type source struct {
	// owner is the claimant entitled to this file. The zero claim means the
	// file must be left alone -- either nothing claims it, or several do and
	// the payload cannot say which.
	owner claim
	// at is where the payload currently lives. Staging removes the legacy
	// file, so after an interrupted run this is a staging name rather than the
	// legacy name.
	at string
	// resumed is set when the payload was found under a staging name, meaning
	// a previous run stopped between the two passes.
	resumed bool
}

// resolveSources locates and attributes every legacy file the claims name,
// reading each one exactly once.
//
// This is the only genuinely ambiguous step in the migration. Source names
// collide two ways. The legacy format truncates to a bare 64-byte tail with no
// disambiguator, so two paths sharing their final 64 bytes collapse to one
// legacy ID. And "fix-" is a filename prefix rather than a separate namespace,
// so the scan source of "/fix/foo@bar" and the fix-state source of "/foo@bar"
// are both "fix-foo@bar.json". Either way there is one file and several
// claimants; unhandled, they stage the same payload, rewrite its embedded ID
// for the wrong repository, or race it to different destinations.
//
// Everything downstream is collision-free by construction, because both the
// staging name and the destination name are derived from the owning claim
// rather than from the contested ID. So resolving ownership here once is what
// makes the rest of the migration a pair of ordinary renames.
//
// Every name is resolved, not just the contested ones. Deleting a repository
// removes its directory and its config entry but leaves its state files
// behind, so a file can name a repository that is no longer configured while a
// single surviving repository happens to claim its name. Validating even a
// sole claim stops that leftover being adopted and rewritten under somebody
// else's ID.
func resolveSources(claims []claim, destinations map[string][]string) (map[string]source, []error, error) {
	byName := make(map[string][]claim, len(claims))
	names := make([]string, 0, len(claims))
	for _, c := range claims {
		name := c.sourceName()
		if _, seen := byName[name]; !seen {
			names = append(names, name)
		}
		byName[name] = append(byName[name], c)
	}

	var errs []error
	sources := make(map[string]source, len(names))
	for _, name := range names {
		src, err := attribute(byName[name], destinations)
		if errors.Is(err, errUnreadable) {
			return nil, errs, err
		}
		if err != nil {
			errs = append(errs, err)
		}
		sources[name] = src
	}
	return sources, errs, nil
}

// attribute decides which of the claimants on one source name owns the payload
// found there.
//
// Ownership comes from the repository path persisted inside the payload, which
// is authoritative. A payload with no recorded path at all predates that field,
// so there is no ownership metadata to contradict: a sole claimant is the best
// answer available, and refusing to migrate would strand the very state this
// migration exists to rescue. A payload that does record a path and still
// matches nobody is a leftover from a repository that is no longer configured;
// it is left alone, silently, because it is not this startup's business.
//
// A contested name is different: several repositories want it and the file
// cannot say which, so that is reported rather than guessed at, leaving the
// data intact instead of destroying it to force progress.
func attribute(cs []claim, destinations map[string][]string) (source, error) {
	data, at, resumed, err := locate(cs, destinations)
	switch {
	case err != nil:
		return source{}, fmt.Errorf("%w: %w", errUnreadable, err)
	case at == "":
		// Nothing to own, so no migration and nothing to report.
		return source{}, nil
	}

	src := source{at: at, resumed: resumed}
	for _, c := range cs {
		if recorded, ok := c.f.ownerPath(data); ok && recorded == c.repo {
			src.owner = c
			return src, nil
		}
	}

	recorded, recordedOK := cs[0].f.ownerPath(data)
	switch {
	case len(cs) > 1:
		return src, fmt.Errorf(
			"%s is claimed by %d repository/state-file pairs and its recorded path (%q) identifies none of them; "+
				"leaving it unmigrated rather than guessing an owner", cs[0].sourcePath(), len(cs), recorded)
	case !recordedOK:
		src.owner = cs[0]
	}
	return src, nil
}

// locate finds the payload behind a source name.
//
// A file that is already somebody's live destination is not a source, so it is
// skipped: the namespaces overlap, and after an interrupted run a published
// destination can be sitting on another repository's source name. Staging also
// removes the source, so the payload may exist only under a staging name.
// Without both fallbacks a claimant finds nothing, skips the name on the next
// startup, and its staged state is stranded for good.
func locate(cs []claim, destinations map[string][]string) ([]byte, string, bool, error) {
	f := cs[0].f
	name := cs[0].sourceName()
	if !isRepresentableFilename(name) {
		// Legacy IDs only rewrite "/" and ".", so a Windows path keeps its
		// drive colon and backslashes. Statting such a name does not report
		// absence: Windows answers ERROR_INVALID_NAME, which Go does not map
		// to fs.ErrNotExist, so it would surface as errUnreadable and abort
		// the whole namespace on every startup.
		//
		// Nothing is lost by skipping it. The filesystem that rejects the name
		// now also rejected it then, so no legacy file -- and no staging file,
		// which embeds the same ID -- can ever have been written under it. The
		// legacy-to-current mapping used for pins and notifications is
		// unaffected; those are values inside config, not file names.
		return nil, "", false, nil
	}
	path := cs[0].sourcePath()
	data, exists, err := readIfExists(path)
	if err != nil {
		return nil, "", false, err
	}
	if exists && !isLiveDestination(data, name, f, destinations) {
		return data, path, false, nil
	}
	for _, c := range cs {
		staged, stagedExists, err := readIfExists(c.stagingPath())
		if err != nil {
			return nil, "", false, err
		}
		if stagedExists {
			return staged, c.stagingPath(), true, nil
		}
	}
	return nil, "", false, nil
}

// isLiveDestination reports whether a file is the current state of a
// repository that this file name belongs to as a destination.
//
// Ownership is decided by the recorded path alone. The embedded ID cannot
// help: where the namespaces overlap one repository's current ID is another's
// legacy ID, so an already-migrated destination and an untouched legacy source
// would be indistinguishable, and nothing else on disk resolves it -- another
// claimant's missing destination equally describes a repository that simply
// has no state yet. This is sound because publishing stamps the owning path,
// so every file this migration produces is self-identifying; a payload without
// one has never been migrated and is therefore a legacy source.
func isLiveDestination(data []byte, name string, f repoStateFile, destinations map[string][]string) bool {
	recorded, ok := f.ownerPath(data)
	return ok && slices.Contains(destinations[name], recorded)
}

// stageAll runs the staging pass, moving every legacy source out of both ID
// namespaces and under a name derived from its owner.
//
// It stops at the first failure: a legacy file left in place may be sitting on
// an already-staged repository's destination, and publish would then read it as
// that repository's current state and delete its only copy.
func stageAll(claims []claim, sources map[string]source) ([]*stagedState, []error) {
	staged := make([]*stagedState, 0, len(claims))
	for _, c := range claims {
		// A repository whose ID is unchanged has nothing to move. It still
		// takes part in resolution, where it can win a contested name.
		if c.legacy == c.current {
			continue
		}
		// Only the resolved owner may stage a source. Anyone else would adopt
		// the same payload and rewrite it for the wrong repository, and an
		// unowned or absent source has the zero claim as its owner.
		if !sources[c.sourceName()].owner.isSameAs(c) {
			continue
		}
		s, err := c.stage(sources[c.sourceName()])
		if err != nil {
			return staged, []error{err}
		}
		staged = append(staged, s)
	}
	return staged, nil
}

// publishAll runs the publish pass, moving every staged file to its
// destination.
func publishAll(staged []*stagedState) []error {
	for _, s := range staged {
		published, err := s.publish()
		s.published = published
		if err != nil {
			// Rolling this one file back on its own is not safe: its source
			// name may be a destination an earlier publish already filled, so
			// restoring it would overwrite that repository's migrated state.
			return append([]error{err}, abort(staged)...)
		}
		s.dropped = !published
	}
	return nil
}

// reservedFilenameChars are the bytes the running platform's filesystem
// refuses in a single path component.
//
// It is a variable so tests can exercise the Windows rule from any host; the
// behaviour it guards is not reproducible on Linux, where these names are
// perfectly legal and may hold real state that must still migrate.
var reservedFilenameChars = func() string {
	if runtime.GOOS == "windows" {
		return "<>:\"/\\|?*\x00"
	}
	return "/\x00"
}()

// isRepresentableFilename reports whether name can exist as a file name here.
func isRepresentableFilename(name string) bool {
	return !strings.ContainsAny(name, reservedFilenameChars)
}

// readIfExists returns a file's contents, distinguishing absence from error.
func readIfExists(path string) ([]byte, bool, error) {
	switch exists, err := fileExists(path); {
	case err != nil:
		return nil, false, err
	case !exists:
		return nil, false, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false, fmt.Errorf("reading %s: %w", path, err)
	}
	return data, true, nil
}

// readEmbeddedString returns the non-empty string stored under key.
func readEmbeddedString(data []byte, key string) (string, bool) {
	if key == "" {
		return "", false
	}
	var payload map[string]json.RawMessage
	if json.Unmarshal(data, &payload) != nil {
		return "", false
	}
	raw, ok := payload[key]
	if !ok {
		return "", false
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil || value == "" {
		return "", false
	}
	return value, true
}

// ownerPath returns the repository path recorded in a payload of this class.
// It is the single source of ownership truth this migration reasons with.
func (f repoStateFile) ownerPath(data []byte) (string, bool) {
	return readEmbeddedString(data, f.pathKey)
}

// abort undoes everything migrateAll did, restoring every legacy file to the
// name the next startup will look for.
//
// Destinations are vacated before any source is restored, because a
// destination can itself be another repository's source name; unwinding in the
// other order would overwrite one repository's data with another's.
func abort(staged []*stagedState) []error {
	var errs []error
	for _, s := range staged {
		if !s.published {
			continue
		}
		dst := s.destPath()
		if err := os.Rename(dst, s.path); err != nil {
			errs = append(errs, fmt.Errorf("unwinding %s: %w", dst, err))
			continue
		}
		s.published = false
	}
	for _, s := range staged {
		// A dropped file was deliberately discarded as stale and its
		// destination was never touched, so there is nothing to restore.
		if s.dropped || s.published {
			continue
		}
		// The namespaces overlap, so this source name can be another
		// repository's live destination — after a crash that already published
		// it, that file is not ours to replace. Restoring would rename straight
		// over somebody else's state on POSIX and fail outright on Windows.
		// Leaving the staged file where it is loses nothing: the staging name is
		// deterministic, so the next startup finds it and retries.
		switch occupied, err := fileExists(s.sourcePath()); {
		case err != nil:
			errs = append(errs, fmt.Errorf("checking %s before restoring it: %w", s.sourcePath(), err))
			continue
		case occupied:
			continue
		}
		if err := os.Rename(s.path, s.sourcePath()); err != nil {
			errs = append(errs, fmt.Errorf("restoring %s after an aborted migration: %w", s.sourcePath(), err))
		}
	}
	return errs
}

// errStagingFmt wraps any failure to move a legacy file aside for migration.
const errStagingFmt = "staging %s: %w"

// stagingPrefix and stagingSuffix bracket the name a legacy file is parked
// under while it is being migrated.
//
// The name embeds the legacy ID rather than being random. That is what makes
// the migration crash-safe: staging removes the only discoverable copy of the
// data, so if the process stops between stage and publish the next startup
// must be able to find it again. It recomputes the legacy ID for each
// configured repository and probes this exact path, so a staged file is always
// re-associated with the repository it came from instead of being orphaned.
//
// The bracketing also keeps the name outside both ID namespaces: real state
// files are "<id>.json" and "fix-<id>.json", never a dot-prefixed ".tmp". The
// class name is included because the file classes share a directory and their
// name functions can produce the same file name for different repositories.
const (
	stagingPrefix = ".repo-id-migration-"
	stagingSuffix = ".tmp"
)

// stagingPath returns the deterministic staging location for a legacy ID.
func (f repoStateFile) stagingPath(legacy string) string {
	return filepath.Join(f.dir, stagingPrefix+f.class+"-"+legacy+stagingSuffix)
}

// stage moves the payload out of both ID namespaces, under a name derived from
// the owning claim rather than from the contested ID.
//
// It also resumes an interrupted run: a payload already sitting at its staging
// name is adopted as-is, so its data completes the migration rather than being
// stranded under a name nothing looks for.
func (c claim) stage(src source) (*stagedState, error) {
	s := &stagedState{claim: c, path: c.stagingPath()}
	if src.resumed {
		return s, nil
	}
	// A staged file found alongside a live source is a stale duplicate left by
	// an aborted run that restored the source. The source is authoritative, and
	// the duplicate has to go before the rename: renaming onto an existing file
	// fails outright on Windows.
	if err := os.Remove(s.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf(errStagingFmt, c.sourcePath(), err)
	}
	if err := os.Rename(src.at, s.path); err != nil {
		return nil, fmt.Errorf(errStagingFmt, c.sourcePath(), err)
	}
	return s, nil
}

// destinationBelongsTo reports whether an occupying destination file is this
// repository's own state.
//
// A recorded path is decisive. Its absence is deliberately *not* treated as
// ambiguity. The two readings are byte-identical — an unstamped occupant is
// equally the repository's own post-upgrade state or a removed repository's
// leftover on an overlapping name — and nothing else on disk separates them,
// since removed repositories are by definition not in the configuration.
// Reporting ambiguity instead would break two established guarantees: existing
// current state is never overwritten, and a store the user has cleared is
// never repopulated from a stale legacy file. Those are everyday paths; the
// leftover case needs an overlapping namespace *and* a deleted repository, and
// is non-destructive in either reading of this check.
func (f repoStateFile) destinationBelongsTo(occupant []byte, repo string) bool {
	recorded, ok := f.ownerPath(occupant)
	return !ok || recorded == repo
}

// publish moves a staged file to its destination, rewriting the repository ID
// embedded in it. It reports whether a destination was written, which an abort
// needs in order to vacate it again.
//
// The staged file is removed only once the destination is fully in place, so a
// failure at any point keeps the data and the next startup retries.
func (s *stagedState) publish() (bool, error) {
	dst := s.destPath()
	switch occupant, exists, err := readIfExists(dst); {
	case err != nil:
		return false, err
	case exists && !s.f.destinationBelongsTo(occupant, s.repo):
		// Only configured repositories are staged, so an occupant can belong to
		// a repository that has been removed: its leftover file can sit exactly
		// on a surviving repository's destination name. Dropping the staged
		// payload would discard live state in favour of a dead one, so keep it
		// where the next startup can still find it and report the clash.
		return false, fmt.Errorf("destination %s holds state that does not belong to %s; leaving %s staged",
			dst, s.repo, s.sourcePath())
	case exists:
		// Staging has already removed every legacy file, so this is genuinely
		// the repository's current state and wins. Drop the legacy copy rather
		// than restoring it: kept around, it would be migrated again after the
		// user clears the current state, resurrecting data they deleted.
		if err := os.Remove(s.path); err != nil {
			return false, fmt.Errorf("removing stale %s: %w", s.sourcePath(), err)
		}
		return false, nil
	}

	data, err := os.ReadFile(s.path)
	if err != nil {
		return false, fmt.Errorf("reading %s: %w", s.sourcePath(), err)
	}
	patched, err := s.f.rewrite(data, s.current, s.repo)
	if err != nil {
		return false, fmt.Errorf("rewriting %s for migration: %w", s.sourcePath(), err)
	}
	if err := writeFileAtomic(dst, patched); err != nil {
		return false, err
	}
	if err := os.Remove(s.path); err != nil {
		// The destination is already written, so report it as published: an
		// abort must vacate it rather than leave two copies behind.
		return true, fmt.Errorf("removing migrated %s: %w", s.sourcePath(), err)
	}
	return true, nil
}

// writeFileAtomic publishes data at path via a same-directory temporary file,
// so a partial write is never observable as the real file.
func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("publishing %s: %w", path, err)
	}
	return nil
}

// fileExists reports whether path exists, distinguishing a genuine absence
// from a permission or I/O error so the latter is not silently swallowed.
func fileExists(path string) (bool, error) {
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("inspecting %s: %w", path, err)
	}
	return true, nil
}

// rewrite returns a migrated payload: the embedded repository ID updated to
// current, and the owning repository path recorded.
//
// Stamping the path is what makes a migrated file self-identifying. The
// namespaces overlap, so a destination can land on another repository's legacy
// name and the embedded ID alone cannot tell the two apart. A payload carrying
// no recorded path has therefore never been migrated, which is what lets later
// startups treat it as a legacy source without guessing.
//
// Unknown fields are preserved, so a payload this package does not model is
// carried across intact.
func (f repoStateFile) rewrite(data []byte, current, repo string) ([]byte, error) {
	stamp := f.pathKey != "" && repo != ""
	if f.idKey == "" && !stamp {
		return data, nil
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, err
	}
	if payload == nil {
		// A literal "null" decodes without error but leaves no object to write
		// into. Report it so the caller keeps the staged data, rather than
		// panicking on a nil map and taking startup down with it.
		return nil, errors.New("state file does not contain a JSON object")
	}
	// A payload that carries no ID field is left without one: the class simply
	// does not embed an ID in this record, and inventing one would be a change
	// rather than a migration.
	if _, ok := payload[f.idKey]; ok {
		if err := setString(payload, f.idKey, current); err != nil {
			return nil, err
		}
	}
	if stamp {
		if err := setString(payload, f.pathKey, repo); err != nil {
			return nil, err
		}
	}
	return json.Marshal(payload)
}

// setString encodes value into the payload under key.
func setString(payload map[string]json.RawMessage, key, value string) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	payload[key] = encoded
	return nil
}

// repoPathsFromConfig lists the configured repository paths.
func (s *Server) repoPathsFromConfig() []string {
	if s.cfg == nil {
		return nil
	}
	paths := make([]string, 0, len(s.cfg.Repos))
	for _, r := range s.cfg.Repos {
		if r.Path != "" {
			paths = append(paths, r.Path)
		}
	}
	return paths
}

// unambiguousIDMapping maps each legacy repository ID to the current ID it
// unambiguously belongs to.
//
// Loose ID references inherit the state files' collision hazard, so the mapping
// is built from every configured path and only records a legacy ID that names
// exactly one current ID. A legacy key claimed by several repositories names no
// single destination, and a repository whose ID is unchanged holds that key as
// its own *current* reference — rewriting either would repoint a valid
// reference at somebody else's repository.
func unambiguousIDMapping(repoPaths []string) map[string]string {
	claims := make(map[string][]string, len(repoPaths))
	currents := make(map[string]bool, len(repoPaths))
	for _, p := range repoPaths {
		legacy, current := git.LegacyPathToID(p), git.PathToID(p)
		currents[current] = true
		if !slices.Contains(claims[legacy], current) {
			claims[legacy] = append(claims[legacy], current)
		}
	}
	byLegacy := make(map[string]string, len(claims))
	for legacy, ids := range claims {
		// A key that is already some repository's current ID is a live
		// reference, not a legacy one: the namespaces overlap, so one path's
		// legacy ID can be another's current ID, and rewriting it would
		// repoint a valid reference at the wrong repository.
		if len(ids) == 1 && !currents[legacy] {
			byLegacy[legacy] = ids[0]
		}
	}
	return byLegacy
}

// migratePinnedRepoIDs rewrites the pinned repository list onto the current ID
// format, reporting whether anything changed.
//
// pinned_repos is a durable store keyed by repository ID just like the
// per-repo state files: the UI writes repo.id into it (togglePin) and matches
// it back against repo.id on load. It simply lives in the config file rather
// than in its own file, so it needs the same migration — otherwise changing
// the ID alphabet silently unpins every repository whose path is now escaped,
// which on Windows is all of them.
//
// Entries that are already current, or that match no configured repository,
// are left untouched: an unknown pin may belong to a repository the user has
// not re-added yet, and dropping it would lose the pin for good.
func migratePinnedRepoIDs(pinned, repoPaths []string) ([]string, bool) {
	if len(pinned) == 0 {
		return pinned, false
	}
	byLegacy := unambiguousIDMapping(repoPaths)

	out := make([]string, 0, len(pinned))
	seen := make(map[string]bool, len(pinned))
	changed := false
	for _, id := range pinned {
		if current, ok := byLegacy[id]; ok {
			id = current
			changed = true
		}
		// A repository pinned under both its legacy and current ID collapses
		// to one entry, so the migration cannot duplicate a pin.
		if seen[id] {
			changed = true
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out, changed
}

// migrateRepoState runs the legacy ID migration across every store keyed by
// repository ID, logging failures rather than blocking startup.
func (s *Server) migrateRepoState() {
	var files []repoStateFile
	if s.sessions != nil {
		files = append(files, sessionStateFiles(s.sessions.Dir())...)
	}
	if s.securityStore != nil {
		files = append(files, securityStateFiles(s.securityStore.Dir())...)
	}
	repoPaths := s.repoPathsFromConfig()
	for _, err := range migrateLegacyRepoIDs(repoPaths, files...) {
		_, _ = fmt.Fprintf(s.logWriter, "%s repo-id migration: %v\n",
			time.Now().Format(logTimeLayout), err)
	}

	s.migrateNotificationRepoIDs(repoPaths)
	s.migratePins(repoPaths)
}

// migrateNotificationRepoIDs rewrites the repository IDs stored in the
// notification history. They are navigation targets rather than display text,
// so a stale one is a dead link.
func (s *Server) migrateNotificationRepoIDs(repoPaths []string) {
	if s.notifStore == nil {
		return
	}
	if _, err := s.notifStore.MigrateRepoIDs(unambiguousIDMapping(repoPaths)); err != nil {
		_, _ = fmt.Fprintf(s.logWriter, "%s repo-id migration: migrating notifications: %v\n",
			time.Now().Format(logTimeLayout), err)
	}
}

// migratePins rewrites the pinned and auto-sync-excluded repository lists in the
// config; both are ID-keyed lists, so they share migratePinnedRepoIDs.
func (s *Server) migratePins(repoPaths []string) {
	if s.cfg == nil || s.save == nil {
		return
	}
	pinned, pinsChanged := migratePinnedRepoIDs(s.cfg.PinnedRepos, repoPaths)
	excluded, excludedChanged := migratePinnedRepoIDs(s.cfg.AutoSyncExcludedRepos, repoPaths)
	if !pinsChanged && !excludedChanged {
		return
	}
	s.cfg.PinnedRepos = pinned
	s.cfg.AutoSyncExcludedRepos = excluded
	if err := s.save(s.cfg); err != nil {
		_, _ = fmt.Fprintf(s.logWriter, "%s repo-id migration: persisting migrated pins and exclusions: %v\n",
			time.Now().Format(logTimeLayout), err)
	}
}
