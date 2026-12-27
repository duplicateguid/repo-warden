package git

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
	"udit.ca/arcanum/internal/docserver"
	"udit.ca/arcanum/internal/security"
)

// Runner abstracts execution of git commands for testability.
type Runner interface {
	Run(repoPath string, args ...string) (string, error)
}

type execRunner struct{}

func (execRunner) Run(repoPath string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", repoPath}, args...)...)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

var runner Runner = execRunner{}

const (
	gitSubcmdRemote        = "remote"
	gitSubcmdRemoteGetURL  = "get-url"
	gitSubcmdRevParse      = "rev-parse"
	gitSubcmdWorktree      = "worktree"
	gitOutputErrorFormat   = "%s: %s"
	remoteOrigin           = "origin"
	remoteOriginPrefix     = "origin/"
	remoteRefsOriginPrefix = "refs/remotes/origin/"
	flagNoMerges           = "--no-merges"
	endOfOptions           = "--"
	versionFileName        = "version.yaml"
)

// DefaultRunner returns the current git command runner.
func DefaultRunner() Runner { return runner }

// SetRunner replaces the git command runner (used in tests).
func SetRunner(r Runner) { runner = r }

type RepoStatus string

const (
	StatusClean       RepoStatus = "clean"
	StatusUncommitted RepoStatus = "uncommitted"
	StatusAhead       RepoStatus = "ahead"
	StatusBehind      RepoStatus = "behind"
	StatusDiverged    RepoStatus = "diverged"
	StatusConflict    RepoStatus = "conflict"
	StatusMissing     RepoStatus = "missing"
)

type RemoteProtocol string

const (
	ProtocolSSH     RemoteProtocol = "ssh"
	ProtocolHTTPS   RemoteProtocol = "https"
	ProtocolUnknown RemoteProtocol = "unknown"
)

type RepoInfo struct {
	ID                 string     `json:"id"`
	Name               string     `json:"name"`
	Path               string     `json:"path"`
	Branch             string     `json:"branch"`
	Status             RepoStatus `json:"status"`
	LastCommit         string     `json:"lastCommit"`
	LastPull           string     `json:"lastPull"`
	Ahead              int        `json:"ahead"`
	Behind             int        `json:"behind"`
	UncommittedChanges int        `json:"uncommittedChanges"`
	IsGitHub           bool       `json:"isGitHub"`
	HasGolem           bool       `json:"hasGolem"`
	// HasDocs reports a Hugo site under docs/ that the docs server can serve.
	HasDocs         bool                  `json:"hasDocs"`
	HeadCommit      string                `json:"headCommit"`
	SecuritySummary *security.ScanSummary `json:"securitySummary,omitempty"`
	SecurityStatus  string                `json:"securityStatus,omitempty"`
	Ecosystems      []string              `json:"ecosystems,omitempty"`
	EcosystemPaths  map[string][]string   `json:"ecosystemPaths,omitempty"`
	RemoteURL       string                `json:"remoteUrl"`
	RemoteProtocol  RemoteProtocol        `json:"remoteProtocol"`
	IsWorktree      bool                  `json:"isWorktree"`
	MainRepoPath    string                `json:"mainRepoPath,omitempty"`
	Worktrees       []WorktreeInfo        `json:"worktrees,omitempty"`
	Version         string                `json:"version,omitempty"`
}

func parseBranch(repoPath string) (string, error) {
	branch, err := runner.Run(repoPath, gitSubcmdRevParse, "--abbrev-ref", "HEAD")
	if err != nil {
		return "", fmt.Errorf("getting branch: %w", err)
	}
	return branch, nil
}

func countUncommitted(statusOutput string) int {
	if statusOutput == "" {
		return 0
	}
	// Count porcelain lines without allocating a slice via strings.Split. The
	// output has no trailing newline, so line count is newline count + 1.
	return strings.Count(statusOutput, "\n") + 1
}

func detectConflicts(statusOutput string) bool {
	if statusOutput == "" {
		return false
	}
	for _, line := range strings.Split(statusOutput, "\n") {
		if len(line) >= 2 && (line[0] == 'U' || line[1] == 'U' ||
			(line[0] == 'A' && line[1] == 'A') ||
			(line[0] == 'D' && line[1] == 'D')) {
			return true
		}
	}
	return false
}

func parseAheadBehind(repoPath string) (ahead, behind int) {
	ahead, behind, _ = aheadBehind(repoPath)
	return ahead, behind
}

// aheadBehind counts the commits against the upstream of HEAD. ok is false,
// with both counts zero, when there is no upstream or git cannot compare.
func aheadBehind(repoPath string) (ahead, behind int, ok bool) {
	upstream, upErr := runner.Run(repoPath, gitSubcmdRevParse, "--abbrev-ref", "@{upstream}")
	if upErr != nil || upstream == "" {
		return 0, 0, false
	}
	revList, rlErr := runner.Run(repoPath, "rev-list", "--left-right", "--count", "HEAD...@{upstream}")
	if rlErr != nil {
		return 0, 0, false
	}
	parts := strings.Fields(revList)
	if len(parts) != 2 {
		return 0, 0, false
	}
	ahead, aheadErr := strconv.Atoi(parts[0])
	behind, behindErr := strconv.Atoi(parts[1])
	return ahead, behind, aheadErr == nil && behindErr == nil
}

func determineStatus(uncommitted int, ahead, behind int) RepoStatus {
	switch {
	case uncommitted > 0:
		return StatusUncommitted
	case ahead > 0 && behind > 0:
		return StatusDiverged
	case ahead > 0:
		return StatusAhead
	case behind > 0:
		return StatusBehind
	default:
		return StatusClean
	}
}

func GetRepoInfo(repoPath string) (*RepoInfo, error) {
	absPath, err := filepath.Abs(repoPath)
	if err != nil {
		return nil, err
	}

	info := &RepoInfo{
		ID:   PathToID(absPath),
		Name: filepath.Base(absPath),
		Path: absPath,
	}

	branch, err := parseBranch(repoPath)
	if err != nil {
		return nil, err
	}
	info.Branch = branch

	statusOut, err := runner.Run(repoPath, "status", "--porcelain")
	if err != nil {
		return nil, fmt.Errorf("getting status: %w", err)
	}

	info.UncommittedChanges = countUncommitted(statusOut)

	if detectConflicts(statusOut) {
		info.Status = StatusConflict
	} else {
		info.Ahead, info.Behind = parseAheadBehind(repoPath)
		info.Status = determineStatus(info.UncommittedChanges, info.Ahead, info.Behind)
	}

	if commitTime, err := runner.Run(repoPath, "log", "-1", "--format=%cr"); err == nil {
		info.LastCommit = commitTime
	}
	if headSHA, err := runner.Run(repoPath, gitSubcmdRevParse, "--short", "HEAD"); err == nil {
		info.HeadCommit = headSHA
	}

	info.LastPull = getLastPullTime(repoPath)

	// Fetch the origin remote URL once and derive both the GitHub flag and the
	// protocol from it, instead of shelling out to `git remote get-url origin`
	// separately for IsGitHubRemote and GetRemoteURL.
	if remoteURL, err := GetRemoteURL(repoPath); err == nil {
		info.RemoteURL = remoteURL
		info.IsGitHub = strings.Contains(strings.ToLower(remoteURL), "github.com")
		info.RemoteProtocol = DetectProtocol(remoteURL)
	} else {
		info.RemoteProtocol = ProtocolUnknown
	}

	// Detect golem-managed repos by presence of version.yaml
	_, err = os.Stat(filepath.Join(absPath, versionFileName))
	if err == nil {
		info.HasGolem = true
		info.Version = resolveRepoVersion(absPath)
	}

	info.HasDocs = docserver.HasDocs(absPath)

	attachWorktreeSummary(info, repoPath)

	return info, nil
}

// attachWorktreeSummary populates worktree fields on info. The main worktree's
// own status is already captured on info, so per-worktree status is computed
// only when more than one worktree exists (the case that drives the UI badge).
func attachWorktreeSummary(info *RepoInfo, repoPath string) {
	worktrees, err := listWorktreesRaw(repoPath)
	if err != nil {
		return
	}
	if len(worktrees) <= 1 {
		return
	}
	defaultBranch, _ := GetDefaultBranch(repoPath)
	for i := range worktrees {
		enrichWorktreeStatus(&worktrees[i], defaultBranch)
	}
	info.Worktrees = worktrees
}

func getLastPullTime(repoPath string) string {
	fetchHead := filepath.Join(repoPath, ".git", "FETCH_HEAD")
	info, err := os.Stat(fetchHead)
	if err != nil {
		return "never"
	}
	return timeAgo(info.ModTime())
}

func timeAgo(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		m := int(d.Minutes())
		if m == 1 {
			return "1m ago"
		}
		return fmt.Sprintf("%dm ago", m)
	case d < 24*time.Hour:
		h := int(d.Hours())
		if h == 1 {
			return "1h ago"
		}
		return fmt.Sprintf("%dh ago", h)
	case d < 7*24*time.Hour:
		days := int(d.Hours() / 24)
		if days == 1 {
			return "1d ago"
		}
		return fmt.Sprintf("%dd ago", days)
	default:
		weeks := int(d.Hours() / 24 / 7)
		if weeks == 1 {
			return "1w ago"
		}
		return fmt.Sprintf("%dw ago", weeks)
	}
}

// IsGitHubRemote returns true if the origin remote URL points to github.com.
func IsGitHubRemote(repoPath string) bool {
	out, err := runner.Run(repoPath, gitSubcmdRemote, gitSubcmdRemoteGetURL, remoteOrigin)
	if err != nil {
		return false
	}
	url := strings.ToLower(strings.TrimSpace(out))
	return strings.Contains(url, "github.com")
}

// GetRepoFullName returns the "owner/repo" from the GitHub origin remote URL.
// Returns empty string if the repo is not a GitHub repo.
func GetRepoFullName(repoPath string) string {
	out, err := runner.Run(repoPath, gitSubcmdRemote, gitSubcmdRemoteGetURL, remoteOrigin)
	if err != nil {
		return ""
	}
	url := strings.TrimSpace(out)

	// SSH format: git@github.com:owner/repo.git
	if idx := strings.Index(url, "github.com:"); idx >= 0 {
		name := url[idx+len("github.com:"):]
		return strings.TrimSuffix(name, ".git")
	}
	// HTTPS format: https://github.com/owner/repo.git
	if idx := strings.Index(url, "github.com/"); idx >= 0 {
		name := url[idx+len("github.com/"):]
		return strings.TrimSuffix(name, ".git")
	}
	return ""
}

// GetRemoteURL returns the origin remote URL for the repository.
func GetRemoteURL(repoPath string) (string, error) {
	out, err := runner.Run(repoPath, gitSubcmdRemote, gitSubcmdRemoteGetURL, remoteOrigin)
	if err != nil {
		return "", fmt.Errorf("getting remote URL: %w", err)
	}
	return strings.TrimSpace(out), nil
}

// DetectProtocol classifies a remote URL as SSH, HTTPS, or unknown.
func DetectProtocol(remoteURL string) RemoteProtocol {
	switch {
	case strings.HasPrefix(remoteURL, "https://") || strings.HasPrefix(remoteURL, "http://"):
		return ProtocolHTTPS
	case strings.HasPrefix(remoteURL, "git@") || strings.HasPrefix(remoteURL, "ssh://"):
		return ProtocolSSH
	default:
		return ProtocolUnknown
	}
}

// ConvertHTTPSToSSH converts an HTTPS remote URL to its scp-like SSH form.
func ConvertHTTPSToSSH(httpsURL string) (string, error) {
	if !strings.HasPrefix(httpsURL, "https://") && !strings.HasPrefix(httpsURL, "http://") {
		return "", fmt.Errorf("not an HTTPS URL: %s", httpsURL)
	}

	parsed, err := url.Parse(httpsURL)
	if err != nil {
		return "", fmt.Errorf("parsing URL: %w", err)
	}

	host := parsed.Hostname()
	path := strings.TrimPrefix(parsed.Path, "/")
	if path == "" {
		return "", fmt.Errorf("URL has no path: %s", httpsURL)
	}

	return fmt.Sprintf("git@%s:%s", host, path), nil
}

// SetRemoteURL updates the URL of the named remote.
func SetRemoteURL(repoPath, remoteName, newURL string) error {
	out, err := runner.Run(repoPath, gitSubcmdRemote, "set-url", remoteName, newURL)
	if err != nil {
		return fmt.Errorf("setting remote URL: %s: %s", err, out)
	}
	return nil
}

// SwitchOriginToSSH converts the origin remote from HTTPS to SSH and returns the new URL.
func SwitchOriginToSSH(repoPath string) (string, error) {
	currentURL, err := GetRemoteURL(repoPath)
	if err != nil {
		return "", err
	}

	protocol := DetectProtocol(currentURL)
	switch protocol {
	case ProtocolSSH:
		return "", fmt.Errorf("remote is already using SSH: %s", currentURL)
	case ProtocolUnknown:
		return "", fmt.Errorf("unrecognized remote URL format: %s", currentURL)
	case ProtocolHTTPS:
		// proceed with conversion
	}

	sshURL, err := ConvertHTTPSToSSH(currentURL)
	if err != nil {
		return "", err
	}

	if err := SetRemoteURL(repoPath, remoteOrigin, sshURL); err != nil {
		return "", err
	}

	return sshURL, nil
}

func Fetch(repoPath string) error {
	out, err := runner.Run(repoPath, "fetch", "--all")
	if err != nil {
		return fmt.Errorf(gitOutputErrorFormat, err, out)
	}
	return nil
}

func Pull(repoPath string) error {
	// Fetch all remotes with prune to update tracking branches and remove stale ones.
	if out, err := runner.Run(repoPath, "fetch", "--all", "--prune"); err != nil {
		return fmt.Errorf(gitOutputErrorFormat, err, out)
	}
	out, err := runner.Run(repoPath, "pull")
	if err != nil {
		return fmt.Errorf(gitOutputErrorFormat, err, out)
	}
	return nil
}

// idEscapeByte marks a byte that is hex-escaped in a repository ID. "~" is
// used because it is one of the few characters encodeURIComponent leaves
// alone; a percent would itself be re-escaped by the client.
const idEscapeByte = '~'

const idHexDigits = "0123456789ABCDEF"

// idByteAllowed reports whether c may appear literally in a repository ID.
//
// Repository IDs travel through a URL path segment, and the frontend puts them
// there with encodeURIComponent. That escapes characters such as "@", "&",
// "+", ";", "=", "$" and "," which are themselves legal in a path segment, so
// the escape is non-canonical, Go keeps it in URL.RawPath, and chi routes on
// the escaped form — the handler would then compare "foo%40bar" against the
// stored "foo@bar" and return 404 from every per-repository endpoint.
//
// The allowed set is therefore exactly the characters encodeURIComponent never
// escapes, minus the escape marker itself and "." (which collapses to a dash
// below). Keeping it that wide matters: IDs are durable storage keys, so every
// character dropped from this set orphans existing state for paths containing
// it. In particular "_" is common in repository paths and must stay literal.
func idByteAllowed(c byte) bool {
	switch {
	case c >= 'a' && c <= 'z':
		return true
	case c >= 'A' && c <= 'Z':
		return true
	case c >= '0' && c <= '9':
		return true
	default:
		return strings.IndexByte("-_!*'()", c) >= 0
	}
}

// LegacyPathToID reproduces the ID format used before IDs were made invariant
// under URL encoding. It exists so state persisted under the old key can be
// migrated rather than silently orphaned; nothing should generate new IDs with
// it.
//
// It must stay byte-for-byte faithful to the released implementation, which
// mapped only "/" and "." — notably not "\" or ":", both of which are legal in
// a POSIX filename and were therefore left literal in existing keys.
func LegacyPathToID(p string) string {
	var b strings.Builder
	b.Grow(len(p))
	for i := 0; i < len(p); i++ {
		c := p[i]
		if c == '/' || c == '.' {
			c = '-'
		}
		_ = b.WriteByte(c)
	}
	return truncateID(b.String())
}

// maxIDLen caps a repository ID so it stays a comfortable URL path segment.
const maxIDLen = 64

// idHashLen is the number of hex characters of the full-ID digest appended to
// a truncated ID.
//
// 32 hex characters is 128 bits. A shorter disambiguator is not enough: the
// digest is the *only* thing separating two paths whose surviving tails are
// identical, and such paths are cheap to construct rather than accidental
// (any two distinct prefixes followed by the same long tail qualify). At 32
// bits a birthday collision needs only ~2^16 repositories' worth of search,
// and an earlier 8-character form did collide in practice: "/prefix33273/"
// and "/prefix58725/", each followed by 70 "a" bytes, both produced
// "aaa...aaa-609a1509". A collision is not cosmetic here — findRepoByID
// routes both paths to whichever repository is configured first, and the ID
// migration treats the shared destination as occupied and discards the other
// repository's session, scan and fix state.
const idHashLen = 32

// truncateID trims the leading dashes left by an absolute path and caps the
// length, keeping the most specific (trailing) part of the path. It is used
// only for the legacy format, whose output has no multi-byte tokens.
func truncateID(id string) string {
	id = strings.TrimLeft(id, "-")
	if len(id) > maxIDLen {
		id = id[len(id)-maxIDLen:]
	}
	return id
}

// truncateEscapedID caps id at maxIDLen without ever splitting a "~XX" escape,
// and disambiguates the result with a digest of the untruncated ID.
//
// starts holds the byte offset of every encoded token, so the cut can be moved
// forward to a token boundary. Cutting mid-escape would both corrupt the
// encoding and lose injectivity: "/x@" + 62*"a" and "/40" + 62*"a" encode to
// tails that differ only in the dropped "~", so a naive tail slice gives them
// the same ID and findRepoByID would route both to whichever repo is
// configured first. The digest suffix keeps distinct paths distinct even when
// their surviving tails are identical.
func truncateEscapedID(id string, starts []int) string {
	if len(id) <= maxIDLen {
		return id
	}
	sum := sha256.Sum256([]byte(id))
	suffix := "-" + hex.EncodeToString(sum[:])[:idHashLen]
	budget := maxIDLen - len(suffix)

	cut := len(id) - budget
	// Advance to the first token that starts at or after the cut, so the tail
	// always begins on a token boundary.
	i, _ := slices.BinarySearch(starts, cut)
	if i == len(starts) {
		return suffix[1:]
	}
	return strings.TrimLeft(id[starts[i]:], "-") + suffix
}

func PathToID(p string) string {
	// Simple deterministic ID from path. The input is walked byte-wise (not by
	// rune) so invalid UTF-8 in paths is preserved rather than being decoded
	// to U+FFFD.
	var b strings.Builder
	b.Grow(len(p))
	// starts records where each encoded token begins, so truncation can land
	// on a boundary rather than inside a "~XX" escape.
	starts := make([]int, 0, len(p))
	for i := 0; i < len(p); i++ {
		c := p[i]
		starts = append(starts, b.Len())
		switch {
		case c == '/' || c == '.':
			// Path separators collapse to a dash, which keeps IDs readable.
			// Only these two are collapsed, matching the released format.
			// "\" and ":" are deliberately not: they are ordinary filename
			// bytes on POSIX, so folding them here would make "/tmp/a:b" and
			// "/tmp/a/b" share an ID and route one repository to the other.
			// They are escaped by the default branch instead, which keeps
			// Windows paths URL-safe without losing injectivity.
			_ = b.WriteByte('-')
		case idByteAllowed(c):
			_ = b.WriteByte(c)
		default:
			// Spaces, non-ASCII bytes and the punctuation listed above are
			// hex-escaped. The marker is not in the allowed set, so it escapes
			// to "~7E" and the encoding stays injective — two paths differing
			// only in accented characters keep distinct IDs.
			_ = b.WriteByte(idEscapeByte)
			_ = b.WriteByte(idHexDigits[c>>4])
			_ = b.WriteByte(idHexDigits[c&0x0F])
		}
	}

	id := b.String()
	// Leading dashes come from the root of an absolute path and carry no
	// information. Dropping them shifts the token offsets equally.
	trimmed := strings.TrimLeft(id, "-")
	offset := len(id) - len(trimmed)
	kept := starts[:0:0]
	for _, s := range starts {
		if s >= offset {
			kept = append(kept, s-offset)
		}
	}
	return truncateEscapedID(trimmed, kept)
}

// CanonicalRepoKey returns a stable identity for the repository backing
// repoPath so that path aliases — symlinks, duplicate config entries, and
// linked worktrees — collapse to the same key. It prefers Git's common
// directory and falls back to the resolved absolute path when git is
// unavailable (e.g. the path is not a repository). Distinct repositories always
// get distinct keys, so callers can serialize aliases while keeping unrelated
// repos concurrent.
func CanonicalRepoKey(repoPath string) string {
	if out, err := runner.Run(repoPath, gitSubcmdRevParse, "--git-common-dir"); err == nil {
		if dir := strings.TrimSpace(out); dir != "" {
			if !filepath.IsAbs(dir) {
				dir = filepath.Join(repoPath, dir)
			}
			return canonicalizePath(dir)
		}
	}
	return canonicalizePath(repoPath)
}

func canonicalizePath(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = p
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	return abs
}

// versionCacheEntry caches a resolved version keyed by the version.yaml mtime so
// repeated repo scans avoid re-reading the file or shelling out to golem.
type versionCacheEntry struct {
	mtime   time.Time
	version string
}

var (
	versionCacheMu sync.Mutex
	versionCache   = map[string]versionCacheEntry{}
)

// VersionResolverFunc resolves a repo version from its path. Overridable in tests.
var VersionResolverFunc = defaultResolveRepoVersion

// resolveRepoVersion returns the cached version for repoPath, recomputing it
// whenever version.yaml changes (or is absent from the cache).
func resolveRepoVersion(repoPath string) string {
	versionFile := filepath.Join(repoPath, versionFileName)
	var mtime time.Time
	if fi, err := os.Stat(versionFile); err == nil {
		mtime = fi.ModTime()
	}

	versionCacheMu.Lock()
	if entry, ok := versionCache[repoPath]; ok && entry.mtime.Equal(mtime) {
		versionCacheMu.Unlock()
		return entry.version
	}
	versionCacheMu.Unlock()

	version := VersionResolverFunc(repoPath)

	versionCacheMu.Lock()
	versionCache[repoPath] = versionCacheEntry{mtime: mtime, version: version}
	versionCacheMu.Unlock()
	return version
}

// defaultResolveRepoVersion reads version.yaml (the fast path) and falls back to
// `gol repo-version` when a present version.yaml is unparseable. GetRepoInfo
// only resolves versions for repos with version.yaml, which detects Golem repos
// without shelling out for every scanned repo.
func defaultResolveRepoVersion(repoPath string) string {
	if v := versionFromFile(filepath.Join(repoPath, versionFileName)); v != "" {
		return v
	}
	return versionFromGolem(repoPath)
}

// versionFromFile parses a major/minor/patch version.yaml into "major.minor.patch".
func versionFromFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var v struct {
		Major *int `yaml:"major"`
		Minor *int `yaml:"minor"`
		Patch *int `yaml:"patch"`
	}
	if yaml.Unmarshal(data, &v) != nil {
		return ""
	}
	if v.Major == nil || v.Minor == nil || v.Patch == nil {
		return ""
	}
	return fmt.Sprintf("%d.%d.%d", *v.Major, *v.Minor, *v.Patch)
}

// versionFromGolem shells out to `gol repo-version` inside repoPath.
func versionFromGolem(repoPath string) string {
	cmd := exec.Command("gol", "repo-version")
	cmd.Dir = repoPath
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
