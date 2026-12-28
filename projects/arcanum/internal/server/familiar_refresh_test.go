package server

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
)

const routeRefreshFamiliars = "/api/familiars/refresh"

func TestHandleListFamiliarsReadTimes(t *testing.T) {
	tests := []struct {
		name         string
		disabled     bool
		wantSessions bool
		wantTrees    bool
	}{
		{"enabled", false, true, true},
		{"aspect off", true, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, aspects := newToggleServer(t, newFamGit(), &fakeSource{})
			disableOnDisk(t, aspects, !tt.disabled)
			before := time.Now()

			var resp familiar.ListResponse
			if status := serve(t, s, http.MethodGet, "/api/familiars", "", &resp); status != http.StatusOK {
				t.Fatalf("status %d", status)
			}
			for field, got := range map[string]struct {
				at   *time.Time
				want bool
			}{
				"sessionsCheckedAt": {resp.SessionsCheckedAt, tt.wantSessions},
				"worktreesReadAt":   {resp.WorktreesReadAt, tt.wantTrees},
			} {
				if (got.at != nil) != got.want {
					t.Errorf("%s = %v, want present %v", field, got.at, got.want)
				} else if got.at != nil && got.at.Before(before.Add(-time.Second)) {
					t.Errorf("%s = %v, before the request", field, got.at)
				}
			}
		})
	}
}

func TestHandleRefreshFamiliars(t *testing.T) {
	tests := []struct {
		name         string
		disabled     bool
		failRegistry bool
		listErr      error
		wantStatus   int
		wantListings int
		wantEvents   int
	}{
		{name: "refreshes", wantStatus: http.StatusNoContent, wantListings: 1, wantEvents: 1},
		{name: "unreadable registry", failRegistry: true, wantStatus: http.StatusInternalServerError, wantListings: 1, wantEvents: 1},
		{name: "unlistable repository", listErr: errors.New("no git"), wantStatus: http.StatusNoContent, wantEvents: 1},
		{name: "aspect off", disabled: true, wantStatus: http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			source := &fakeSource{}
			g := newFamGit()
			if tt.listErr != nil {
				g.listWorktrees = func(string) ([]git.WorktreeInfo, error) { return nil, tt.listErr }
			}
			s, aspects := newToggleServer(t, g, source)
			if tt.failRegistry {
				source.fail()
			}
			disableOnDisk(t, aspects, !tt.disabled)
			events := make(chan notification.Event, 8)
			filter := notification.SubscribeFilter{EventTypes: []notification.EventType{familiar.EventFamiliarChanged}}
			t.Cleanup(s.eventBus.Subscribe(filter, func(e notification.Event) { events <- e }))

			if status := serve(t, s, http.MethodPost, routeRefreshFamiliars, "", nil); status != tt.wantStatus {
				t.Fatalf("status %d, want %d", status, tt.wantStatus)
			}
			if g.listings() != tt.wantListings {
				t.Errorf("listed %d times, want %d", g.listings(), tt.wantListings)
			}
			for range tt.wantEvents {
				receive(t, events)
			}
		})
	}
}

func TestRefreshListsAgain(t *testing.T) {
	g := newFamGit()
	s := newFamServer(t, g, &fakeSource{})
	s.loadMissingWorktrees(t.Context(), s.RepoPaths())
	first, _ := s.familiars.cache.OldestRead(s.RepoPaths())

	if status := serve(t, s, http.MethodPost, routeRefreshFamiliars, "", nil); status != http.StatusNoContent {
		t.Fatalf("status %d", status)
	}
	if again, _ := s.familiars.cache.OldestRead(s.RepoPaths()); g.listings() != 2 || !again.After(first) {
		t.Errorf("listed %d times, read at %v then %v", g.listings(), first, again)
	}
}

func TestRefreshGateJoins(t *testing.T) {
	var g refreshGate
	run, leader := g.join()
	if !leader {
		t.Fatal("the first caller must lead")
	}
	if again, leader := g.join(); leader || again != run {
		t.Fatal("a second caller must join the run under way")
	}

	want := errors.New("boom")
	joined := make(chan error, 1)
	go func() {
		joined <- g.do(func() error { return errors.New("ran a second time") })
	}()
	// The run stays under way until finished, so the call above can only join
	// it or, if it starts late, run its own function.
	select {
	case err := <-joined:
		t.Fatalf("returned %v before the run finished", err)
	case <-time.After(20 * time.Millisecond):
	}
	g.finish(run, want)
	if err := receive(t, joined); !errors.Is(err, want) {
		t.Errorf("err = %v, want %v", err, want)
	}

	if err := g.do(func() error { return nil }); err != nil {
		t.Errorf("a later call must run again, got %v", err)
	}
}
