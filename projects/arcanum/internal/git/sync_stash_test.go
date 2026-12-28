package git

import (
	"errors"
	"strings"
	"testing"
)

const (
	mockStashPush = testRepo + " stash push -u -m " + stashMessage
	mockStashList = testRepo + " stash list --format=%H %gs"
	stashSaved    = "Saved working directory and index state On feature: " + stashMessage
	listedSHA     = "5a5"
)

func TestStashChanges(t *testing.T) {
	entries := "0b0 On main: " + stashMessage + " ANOTHER\n" + listedSHA + " On feature: " + stashMessage + "\n1c1 On main: mine"
	tests := []struct {
		name         string
		mock         map[string]resp
		wantSHA      string
		wantErr      error
		wantStranded bool
	}{
		{name: "clean repo", mock: map[string]resp{mockStashPush: {output: "No local changes to save"}}},
		{name: "clean repo in another language", mock: map[string]resp{mockStashPush: {output: "Keine lokalen \u00c4nderungen zum Speichern"}}},
		{
			name:    "finds its own entry among those of others",
			mock:    map[string]resp{mockStashPush: {output: stashSaved}, mockStashList: {output: entries}},
			wantSHA: listedSHA,
		},
		{
			name:    "push fails and stored nothing",
			mock:    map[string]resp{mockStashPush: {err: errTest}, mockStashList: {output: "0b0 On main: " + stashMessage + " ANOTHER"}},
			wantErr: errTest,
		},
		{
			name:         "push fails and the stash cannot be read",
			mock:         map[string]resp{mockStashPush: {err: errTest}, mockStashList: {err: errStopped}},
			wantErr:      errStopped,
			wantStranded: true,
		},
		{
			name:         "stored but the stash cannot be read",
			mock:         map[string]resp{mockStashPush: {output: stashSaved}, mockStashList: {err: errStopped}},
			wantErr:      errStopped,
			wantStranded: true,
		},
		{
			name:         "stored but not in the list",
			mock:         map[string]resp{mockStashPush: {output: stashSaved}, mockStashList: {}},
			wantStranded: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMock(tt.mock)
			useMock(t, m)
			got, err := stashChanges(t.Context(), testRepo)
			var stranded *strandedError
			if errors.As(err, &stranded) != tt.wantStranded || (tt.wantErr != nil && !errors.Is(err, tt.wantErr)) {
				t.Fatalf("stashChanges() error = %v, want %v, stranded %v", err, tt.wantErr, tt.wantStranded)
			}
			if tt.wantStranded && !strings.Contains(err.Error(), m.stashed) {
				t.Errorf("error %q does not name the entry %q", err, m.stashed)
			}
			if err != nil {
				return
			}
			if (got == nil) != (tt.wantSHA == "") || (got != nil && got.sha != tt.wantSHA) {
				t.Errorf("stashChanges() = %+v, want %q", got, tt.wantSHA)
			}
		})
	}
}

func TestAutoStashMessagesDiffer(t *testing.T) {
	if a, b := newAutoStash(), newAutoStash(); a.message == b.message || !strings.HasPrefix(a.message, stashMessage+" ") {
		t.Errorf("messages %q and %q", a.message, b.message)
	}
}

// TestRestoreStash covers a restore that fails at the end of a sync.
func TestRestoreStash(t *testing.T) {
	synced := &SyncResult{Status: SyncStatusSynced}
	tests := []struct {
		name          string
		applyErr, err error
		wantStranded  bool
	}{
		{name: "restored"},
		{name: "stopped after a sync that went well", applyErr: errStopped, wantStranded: true},
		{name: "failed after a sync that did not", applyErr: errTest, err: errStopped, wantStranded: true},
		{name: "conflict after a sync that went well", applyErr: errTest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(map[string]resp{testRepo + " stash apply " + listedSHA: {err: tt.applyErr}}))
			res, err := restoreStash(t.Context(), testRepo, &autoStash{sha: listedSHA}, synced, tt.err)
			var stranded *strandedError
			if errors.As(err, &stranded) != tt.wantStranded || (tt.err != nil && !errors.Is(err, tt.err)) {
				t.Fatalf("restoreStash() = %+v, %v", res, err)
			}
			if tt.wantStranded && (res != nil || !strings.Contains(err.Error(), "git stash apply "+listedSHA)) {
				t.Errorf("restoreStash() = %+v, %v, want an error that names the stash", res, err)
			}
		})
	}
}

// TestAutoStashFinishFails checks that nothing is reset without knowing that
// the stash holds it.
func TestAutoStashFinishFails(t *testing.T) {
	const (
		fromHead  = testRepo + " diff --name-status -z --no-renames --ignore-submodules=all HEAD --"
		fromStash = testRepo + " diff --name-status -z --no-renames --ignore-submodules=all " + listedSHA + " --"
		reset     = testRepo + " reset --hard --no-recurse-submodules HEAD"
	)
	tests := []struct {
		name string
		mock map[string]resp
		want string
	}{
		{name: "changes unknown", mock: map[string]resp{fromHead: {err: errTest}}, want: "comparing with HEAD"},
		{name: "stash unreadable", mock: map[string]resp{fromHead: {}, fromStash: {err: errTest}}, want: "comparing with " + listedSHA},
		{name: "edited since", mock: map[string]resp{fromHead: {output: "M\x00a b\x00D\x00c\x00"}, fromStash: {output: "D\x00c\x00M\x00a b\x00"}}, want: "a b has changes"},
		{name: "reset fails", mock: map[string]resp{fromHead: {output: "M\x00a\x00"}, fromStash: {}, reset: {err: errTest}}, want: "hard reset"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			err := (&autoStash{sha: listedSHA}).finish(t.Context(), testRepo)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("finish() = %v, want %q", err, tt.want)
			}
		})
	}
}
