package server

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/git"
	gh "udit.ca/arcanum/internal/github"
)

const (
	badgeRemote = "test/repo"
	badgeBranch = "feature"
)

// openPRScript notes each call in the file named by its %s, and answers `pr
// view` with an open pull request, number 5.
const openPRScript = `#!/bin/sh
echo "$3" >> '%s'
echo '{"number":5,"state":"OPEN","headRefName":"feature"}'
`

// badgeGH is a stand-in for gh that counts its calls.
type badgeGH struct{ log string }

// useBadgeGH makes script the gh that is found. script's %s is the call log.
func useBadgeGH(t *testing.T, script string) badgeGH {
	t.Helper()
	dir := t.TempDir()
	stub := badgeGH{log: filepath.Join(dir, "gh.log")}
	path := writeExecutable(t, dir, "gh", strings.Replace(script, "%s", stub.log, 1))
	useGHPath(t, path, nil)
	return stub
}

func useGHPath(t *testing.T, path string, err error) {
	t.Helper()
	original := lookPathFn
	t.Cleanup(func() { lookPathFn = original })
	lookPathFn = func(string, string) (string, error) { return path, err }
}

// calls are the branches gh was asked about.
func (b badgeGH) calls(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(b.log)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(string(data))
}

// useRunner makes run answer for git until the test ends.
func useRunner(t *testing.T, run func(repoPath string, args ...string) (string, error)) {
	t.Helper()
	old := git.DefaultRunner()
	git.SetRunner(&mockRunner{run: run})
	t.Cleanup(func() { git.SetRunner(old) })
}

func noGit(t *testing.T) {
	t.Helper()
	useRunner(t, func(repoPath string, args ...string) (string, error) {
		t.Errorf("git %v ran in %s", args, repoPath)
		return "", errors.New("unexpected")
	})
}

func newBadgeServer(t *testing.T, paths ...string) *Server {
	t.Helper()
	cfg := &config.Config{}
	for _, path := range paths {
		cfg.Repos = append(cfg.Repos, config.RepoEntry{Path: path})
	}
	s := testServerWithRepos(t, cfg)
	s.logWriter = io.Discard
	s.familiars.fetchPRs = nil
	return s
}

// remember stores what listing the repository would: one with a remote name is
// on GitHub.
func remember(s *Server, path, remote string, worktrees ...git.WorktreeInfo) {
	s.familiars.cache.Store(path, s.familiars.cache.Ticket(),
		familiar.RepoState{Remote: remote, IsGitHub: remote != "", Worktrees: worktrees})
}

func onBranch(branch string) git.WorktreeInfo {
	return git.WorktreeInfo{IsMain: true, Branch: branch}
}

func listPR(s *Server, number int, head, base string) {
	s.prCacheMu.Lock()
	defer s.prCacheMu.Unlock()
	s.prCache = append(s.prCache, prItem{SearchPRInfo: gh.SearchPRInfo{
		Number: number, State: "OPEN", RepoFullName: badgeRemote, HeadBranch: head, BaseBranch: base,
	}})
	s.prCacheTime = time.Now()
}

// getRepoPR returns the status of the badge request of the repository at path,
// and the pull request's number, 0 for none.
func getRepoPR(t *testing.T, s *Server, path, query string) (status, number int) {
	t.Helper()
	var body struct {
		PR *gh.PRInfo `json:"pr"`
	}
	status = serve(t, s, http.MethodGet, "/api/repos/"+git.PathToID(path)+"/pr"+query, "", &body)
	if body.PR != nil {
		number = body.PR.Number
	}
	return status, number
}

func TestBadgeCache(t *testing.T) {
	now := time.Now()
	key := branchBadgeKey{repoPath: "/repo", branch: badgeBranch}
	pr := &gh.PRInfo{Number: 3}

	cases := []struct {
		name      string
		asked     time.Time
		notBefore time.Time
		want      *gh.PRInfo
		wantOK    bool
	}{
		{name: "fresh", asked: now, notBefore: now.Add(-time.Minute), want: pr, wantOK: true},
		{name: "asked at the limit", asked: now, notBefore: now, want: pr, wantOK: true},
		{name: "too old", asked: now.Add(-time.Hour), notBefore: now.Add(-time.Minute)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var cache badgeCache
			if _, ok := cache.get(key, tc.notBefore); ok {
				t.Fatal("an empty cache answered")
			}
			cache.put(key, branchBadge{pr: pr, asked: tc.asked}, time.Time{})
			got, ok := cache.get(key, tc.notBefore)
			if got != tc.want || ok != tc.wantOK {
				t.Errorf("get = %+v, %v; want %+v, %v", got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestBadgeCachePutDropsExpired(t *testing.T) {
	now := time.Now()
	old := branchBadgeKey{repoPath: "/repo", branch: "old"}
	var cache badgeCache
	cache.put(old, branchBadge{asked: now.Add(-time.Hour)}, time.Time{})

	cache.put(branchBadgeKey{repoPath: "/repo", branch: "new"}, branchBadge{asked: now}, now.Add(-time.Minute))

	if _, ok := cache.entries[old]; ok || len(cache.entries) != 1 {
		t.Errorf("entries = %v, want only the new one", cache.entries)
	}
}

func TestLocalBranchKey(t *testing.T) {
	cases := []struct {
		name             string
		repo, head, base string
		fork, own        bool
		wantOK           bool
	}{
		{name: "a branch", repo: badgeRemote, head: badgeBranch, base: "main", wantOK: true},
		{name: "no repository", head: badgeBranch, base: "main"},
		{name: "no head", repo: badgeRemote, base: "main"},
		{name: "a fork's default branch", repo: badgeRemote, head: "main", base: "main"},
		{name: "another's fork", repo: badgeRemote, head: badgeBranch, base: "main", fork: true},
		{name: "the viewer's fork", repo: badgeRemote, head: badgeBranch, base: "main", fork: true, own: true, wantOK: true},
		{name: "the viewer's branch", repo: badgeRemote, head: badgeBranch, base: "main", own: true, wantOK: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			key, ok := localBranchKey(prItem{SearchPRInfo: gh.SearchPRInfo{
				RepoFullName: tc.repo, HeadBranch: tc.head, BaseBranch: tc.base,
				IsCrossRepository: tc.fork, ViewerDidAuthor: tc.own,
			}})
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}
			if ok && key != (prKey{repo: tc.repo, branch: tc.head}) {
				t.Errorf("key = %+v", key)
			}
		})
	}
}

func TestCheckedOutBranch(t *testing.T) {
	linked := git.WorktreeInfo{Branch: "other"}
	cases := []struct {
		name      string
		worktrees []git.WorktreeInfo
		want      string
		wantOK    bool
	}{
		{name: "main checkout", worktrees: []git.WorktreeInfo{linked, onBranch(badgeBranch)}, want: badgeBranch, wantOK: true},
		{name: "detached", worktrees: []git.WorktreeInfo{{IsMain: true, Detached: true}}, want: detachedBranch, wantOK: true},
		{name: "no branch", worktrees: []git.WorktreeInfo{{IsMain: true}}},
		{name: "no main checkout", worktrees: []git.WorktreeInfo{linked}},
		{name: "none"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := checkedOutBranch(tc.worktrees)
			if got != tc.want || ok != tc.wantOK {
				t.Errorf("checkedOutBranch = %q, %v; want %q, %v", got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestHandlePRBadges(t *testing.T) {
	const (
		listed     = "/repos/listed"
		remembered = "/repos/remembered"
		detached   = "/repos/detached"
		unknown    = "/repos/unknown"
		notGitHub  = "/repos/elsewhere"
		unread     = "/repos/unread"
		noBranch   = "/repos/no-branch"
	)
	noGit(t)
	useGHPath(t, "", errors.New("gh must not be needed"))
	s := newBadgeServer(t, listed, remembered, detached, unknown, notGitHub, unread, noBranch)
	remember(s, listed, badgeRemote, onBranch(badgeBranch))
	remember(s, remembered, "test/other", onBranch(badgeBranch))
	remember(s, detached, badgeRemote, git.WorktreeInfo{IsMain: true, Detached: true})
	remember(s, unknown, "test/other", onBranch("unasked"))
	remember(s, notGitHub, "", onBranch(badgeBranch))
	remember(s, noBranch, badgeRemote)
	listPR(s, 7, badgeBranch, "main")
	s.badges.put(branchBadgeKey{repoPath: remembered, branch: badgeBranch}, branchBadge{asked: time.Now()}, time.Time{})

	var resp prBadgesResponse
	if status := serve(t, s, http.MethodGet, badgesTarget, "", &resp); status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}

	if len(resp.Badges) != 3 {
		t.Fatalf("badges = %+v, want those of %s, %s and %s", resp.Badges, listed, remembered, detached)
	}
	if got := resp.Badges[git.PathToID(listed)]; got.Branch != badgeBranch || got.PR == nil || got.PR.Number != 7 {
		t.Errorf("listed = %+v, want pull request 7 of %s", got, badgeBranch)
	}
	if got := resp.Badges[git.PathToID(remembered)]; got.Branch != badgeBranch || got.PR != nil {
		t.Errorf("remembered = %+v, want no pull request", got)
	}
	if got := resp.Badges[git.PathToID(detached)]; got.Branch != detachedBranch || got.PR != nil {
		t.Errorf("detached = %+v, want no pull request", got)
	}
}

func TestHandlePRBadgesFetchesAStaleList(t *testing.T) {
	cases := []struct {
		name    string
		fetched time.Time
		want    int
	}{
		{name: "never fetched", want: 1},
		{name: "fresh", fetched: time.Now(), want: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newBadgeServer(t)
			fetches := 0
			s.familiars.fetchPRs = func() { fetches++ }
			s.prCacheTime = tc.fetched

			serve(t, s, http.MethodGet, badgesTarget, "", &prBadgesResponse{})

			if fetches != tc.want {
				t.Errorf("fetches = %d, want %d", fetches, tc.want)
			}
		})
	}
}

func TestHandleRepoPRAnswersWithoutGH(t *testing.T) {
	cases := []struct {
		name   string
		remote string
		query  string
		want   int
	}{
		{name: "not on GitHub", query: "?branch=feature"},
		{name: "detached", remote: badgeRemote, query: "?branch=HEAD"},
		{name: "listed", remote: badgeRemote, query: "?branch=feature", want: 7},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			noGit(t)
			useGHPath(t, "", errors.New("gh must not be needed"))
			repo := t.TempDir()
			s := newBadgeServer(t, repo)
			remember(s, repo, tc.remote, onBranch(badgeBranch))
			listPR(s, 7, badgeBranch, "main")

			status, number := getRepoPR(t, s, repo, tc.query)

			if status != http.StatusOK || number != tc.want {
				t.Errorf("status %d, pull request %d; want %d, %d", status, number, http.StatusOK, tc.want)
			}
		})
	}
}

func TestHandleRepoPRRemembersWhatGHSaid(t *testing.T) {
	cases := []struct {
		name string
		// between runs after the first request.
		between func(s *Server)
		calls   int
	}{
		{name: "asked once", between: func(*Server) {}, calls: 1},
		{name: "the list was fetched since", between: func(s *Server) { s.prCacheAsked = time.Now() }, calls: 2},
		{name: "older than the TTL", between: func(s *Server) {
			key := branchBadgeKey{repoPath: s.RepoPaths()[0], branch: badgeBranch}
			s.badges.entries[key] = branchBadge{asked: time.Now().Add(-s.prCacheTTL() - time.Minute)}
		}, calls: 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			noGit(t)
			stub := useBadgeGH(t, openPRScript)
			repo := t.TempDir()
			s := newBadgeServer(t, repo)
			remember(s, repo, badgeRemote, onBranch(badgeBranch))

			for request := range 2 {
				status, number := getRepoPR(t, s, repo, "?branch="+badgeBranch)
				if status != http.StatusOK || number != 5 {
					t.Fatalf("request %d: status %d, pull request %d", request, status, number)
				}
				if request == 0 {
					tc.between(s)
				}
			}

			if got := stub.calls(t); len(got) != tc.calls {
				t.Errorf("gh calls = %v, want %d", got, tc.calls)
			}
		})
	}
}

// A URL that is on GitHub but gives no "owner/repo" still has a badge: gh is
// asked, and what it said is remembered for both endpoints.
func TestBadgesOfARemoteWithoutAName(t *testing.T) {
	cases := []struct {
		name, url string
	}{
		{name: "SSH host alias", url: "git@github.com-work:test/repo.git"},
		{name: "capitalised host", url: "https://GitHub.com/test/repo.git"},
	}
	listings := []struct {
		name string
		list func(t *testing.T, s *Server, repo, url string)
	}{
		{name: "not yet listed", list: func(*testing.T, *Server, string, string) {}},
		{name: "listed by its worktrees", list: func(t *testing.T, s *Server, repo, _ string) {
			s.git = &mockGit{listWorktrees: func(string) ([]git.WorktreeInfo, error) {
				return []git.WorktreeInfo{onBranch(badgeBranch)}, nil
			}}
			if _, err := s.loadWorktrees(t.Context(), repo); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "listed by its status", list: func(t *testing.T, s *Server, repo, url string) {
			s.git = &mockGit{getRepoInfo: func(string) (*git.RepoInfo, error) {
				return &git.RepoInfo{Branch: badgeBranch, RemoteURL: url, IsGitHub: git.IsGitHubURL(url)}, nil
			}}
			if _, err := s.readRepoInfo(t.Context(), repo); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tc := range cases {
		for _, listing := range listings {
			t.Run(tc.name+", "+listing.name, func(t *testing.T) {
				useRunner(t, func(string, ...string) (string, error) { return tc.url, nil })
				stub := useBadgeGH(t, openPRScript)
				repo := t.TempDir()
				s := newBadgeServer(t, repo)
				// A list entry without a repository name must not be matched.
				listPR(s, 9, badgeBranch, "main")
				listing.list(t, s, repo, tc.url)

				for range 2 {
					status, number := getRepoPR(t, s, repo, "?branch="+badgeBranch)
					if status != http.StatusOK || number != 5 {
						t.Fatalf("status %d, pull request %d; want %d, 5", status, number, http.StatusOK)
					}
				}
				if got := stub.calls(t); len(got) != 1 {
					t.Errorf("gh calls = %v, want one", got)
				}
				assertBadge(t, s, repo, listing.name != "not yet listed")
			})
		}
	}
}

// assertBadge checks that the batch answers for repo with pull request 5, or
// not at all when the repository has not been listed.
func assertBadge(t *testing.T, s *Server, repo string, listed bool) {
	t.Helper()
	var resp prBadgesResponse
	if status := serve(t, s, http.MethodGet, badgesTarget, "", &resp); status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	got, ok := resp.Badges[git.PathToID(repo)]
	if ok != listed {
		t.Fatalf("badges = %+v, listed %v", resp.Badges, listed)
	}
	if listed && (got.PR == nil || got.PR.Number != 5) {
		t.Errorf("badge = %+v, want pull request 5", got)
	}
}

func TestHandleRepoPRAsksGitForWhatIsNotListed(t *testing.T) {
	var asked []string
	useRunner(t, func(_ string, args ...string) (string, error) {
		asked = append(asked, args[0])
		if args[0] == "remote" {
			return "git@github.com:" + badgeRemote + ".git", nil
		}
		return "current\n", nil
	})
	stub := useBadgeGH(t, openPRScript)
	repo := t.TempDir()
	s := newBadgeServer(t, repo)

	status, number := getRepoPR(t, s, repo, "")

	if status != http.StatusOK || number != 5 {
		t.Fatalf("status %d, pull request %d", status, number)
	}
	if want := []string{"remote", "rev-parse"}; !slices.Equal(asked, want) {
		t.Errorf("git ran %v, want %v", asked, want)
	}
	if got := stub.calls(t); !slices.Equal(got, []string{"current"}) {
		t.Errorf("gh was asked about %v", got)
	}
}

func TestHandleRepoPRErrors(t *testing.T) {
	const failing = "#!/bin/sh\necho boom >&2\nexit 1\n"
	cases := []struct {
		name   string
		query  string
		gh     func(t *testing.T)
		status int
	}{
		{name: "gh not installed", query: "?branch=feature", status: http.StatusServiceUnavailable,
			gh: func(t *testing.T) { useGHPath(t, "", errors.New("not found")) }},
		{name: "gh fails", query: "?branch=feature", status: http.StatusInternalServerError,
			gh: func(t *testing.T) { useBadgeGH(t, failing) }},
		{name: "no current branch", status: http.StatusInternalServerError,
			gh: func(t *testing.T) { useBadgeGH(t, openPRScript) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			useRunner(t, func(string, ...string) (string, error) { return "", errors.New("git failed") })
			tc.gh(t)
			repo := t.TempDir()
			s := newBadgeServer(t, repo)
			remember(s, repo, badgeRemote, onBranch(badgeBranch))

			status, _ := getRepoPR(t, s, repo, tc.query)

			if status != tc.status {
				t.Errorf("status = %d, want %d", status, tc.status)
			}
			if len(s.badges.entries) != 0 {
				t.Errorf("a failure was remembered: %v", s.badges.entries)
			}
		})
	}
}

func TestHandleRepoPRNotFound(t *testing.T) {
	s := newBadgeServer(t)
	if status, _ := getRepoPR(t, s, "/repos/none", ""); status != http.StatusNotFound {
		t.Errorf("status = %d, want %d", status, http.StatusNotFound)
	}
}

func TestBuildTrackedRepoSet(t *testing.T) {
	const (
		listed, listedElsewhere = "/repos/listed", "/repos/elsewhere"
		unlisted, unread        = "/repos/unlisted", "/repos/unread"
	)
	var mu sync.Mutex
	var asked []string
	useRunner(t, func(repoPath string, _ ...string) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, repoPath)
		return "https://github.com/asked" + repoPath + ".git", nil
	})
	s := newBadgeServer(t, listed, listedElsewhere, unlisted, unread)
	remember(s, listed, badgeRemote)
	remember(s, listedElsewhere, "")
	s.familiars.cache.Store(unlisted, s.familiars.cache.Ticket(), familiar.RepoState{Unlisted: true})

	got := mapKeys(s.buildTrackedRepoSet(t.Context()))

	slices.Sort(got)
	if want := []string{"asked/repos/unlisted", "asked/repos/unread", badgeRemote}; !slices.Equal(got, want) {
		t.Errorf("tracked = %v, want %v", got, want)
	}
	slices.Sort(asked)
	if want := []string{unlisted, unread}; !slices.Equal(asked, want) {
		t.Errorf("git was asked about %v, want %v", asked, want)
	}
}

func TestFetchPRsNotesWhenItBegan(t *testing.T) {
	useGHPath(t, writeExecutable(t, t.TempDir(), "gh", "#!/bin/sh\necho '{\"data\":{\"search\":{\"nodes\":[]}}}'\n"), nil)
	s := newBadgeServer(t)
	before := time.Now()

	if _, _, err := s.fetchPRs(); err != nil {
		t.Fatal(err)
	}

	if s.prCacheAsked.Before(before) || s.prCacheAsked.After(s.prCacheTime) {
		t.Errorf("asked %v, want between %v and %v", s.prCacheAsked, before, s.prCacheTime)
	}
}
