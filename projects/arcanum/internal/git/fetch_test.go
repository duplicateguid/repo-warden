package git

import (
	"errors"
	"strings"
	"testing"
)

const (
	keySkipFetchAll = ".skipFetchAll"
	keySkipDefault  = ".skipDefaultUpdate"
)

// TestUpdatesFetchASkippedRemote has a remote that `git fetch --all` passes
// over. Without a fetch of its own, an update would succeed and do nothing.
func TestUpdatesFetchASkippedRemote(t *testing.T) {
	t.Parallel()
	sync := func(t *testing.T, repo string) {
		if res, err := SyncRepo(t.Context(), repo); err != nil || !syncDone(res, err) {
			t.Errorf("SyncRepo() = %+v, %v", res, err)
		}
	}
	pull := func(t *testing.T, repo string) {
		if err := Pull(t.Context(), repo); err != nil {
			t.Errorf("Pull() = %v", err)
		}
	}
	tests := []struct {
		name, key string
		branch    string
		update    func(t *testing.T, repo string)
	}{
		{name: "sync", key: keySkipFetchAll, branch: "main", update: sync},
		{name: "sync with the older name", key: keySkipDefault, branch: "main", update: sync},
		{name: "sync of a task branch", key: keySkipFetchAll, branch: sharedBranch, update: sync},
		{name: "pull", key: keySkipFetchAll, branch: "main", update: pull},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			gitRun(t, e.mine, "checkout", tt.branch)
			gitRun(t, e.mine, "config", "remote.origin"+tt.key, "true")
			e.advanceMain()
			tt.update(t, e.mine)
			if !e.mineHas(fileMain) {
				t.Error("the update did not bring the new commit")
			}
		})
	}
}

func TestFetchAll(t *testing.T) {
	const (
		all     = testRepo + " fetch --all --prune"
		named   = testRepo + " fetch --prune -- "
		current = testRepo + " rev-parse --abbrev-ref HEAD"
		remote  = testRepo + " config --get branch.main.remote"
		skip    = testRepo + " config --get --type=bool remote."
	)
	onFork := map[string]resp{all: {}, current: {output: "main"}, remote: {output: "fork"}}
	with := func(more map[string]resp) map[string]resp {
		for key, value := range onFork {
			if _, ok := more[key]; !ok {
				more[key] = value
			}
		}
		return more
	}
	tests := []struct {
		name   string
		mock   map[string]resp
		needed []string
		want   error
	}{
		{name: "nothing skipped", mock: with(map[string]resp{})},
		{name: "fetch fails", mock: map[string]resp{all: {err: errTest}}, want: errTest},
		{name: "detached", mock: map[string]resp{all: {}, current: {output: "HEAD"}}},
		{name: "branch unknown", mock: map[string]resp{all: {}, current: {err: errStopped}}, want: errStopped},
		{name: "remote unknown", mock: with(map[string]resp{remote: {err: errStopped}}), want: errStopped},
		{name: "setting unknown", mock: with(map[string]resp{skip + "fork.skipFetchAll": {err: errStopped}}), want: errStopped},
		{name: "tracked remote skipped", mock: with(map[string]resp{skip + "fork.skipFetchAll": {output: "true"}, named + "fork": {err: errTest}}), want: errTest},
		{
			name:   "needed remote skipped",
			mock:   with(map[string]resp{skip + "origin.skipFetchAll": {output: "true"}, named + "origin": {err: errTest}}),
			needed: []string{remoteOrigin}, want: errTest,
		},
		{name: "only the tracked one is fetched otherwise", mock: with(map[string]resp{skip + "origin.skipFetchAll": {output: "true"}, named + "origin": {err: errTest}})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			err := FetchAll(t.Context(), DefaultRunner(), testRepo, tt.needed...)
			if !errors.Is(err, tt.want) {
				t.Errorf("FetchAll() = %v, want %v", err, tt.want)
			}
			if tt.want == errTest && !strings.Contains(err.Error(), "fetch") {
				t.Errorf("error %q does not say what failed", err)
			}
		})
	}
}
