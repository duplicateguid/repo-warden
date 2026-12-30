package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/repolock"
)

// removers are the three ways the server removes a worktree.
var removers = []struct {
	name   string
	remove func(t *testing.T, s *Server)
}{
	{name: "removal", remove: func(t *testing.T, s *Server) {
		serveRecorder(s, http.MethodDelete, removePath, removeBody(pruneLanded, false))
	}},
	{name: "prune", remove: func(t *testing.T, s *Server) {
		serveRecorder(s, http.MethodPost, prunePath, "")
	}},
	{name: "prune after a sync", remove: func(t *testing.T, s *Server) {
		s.cfg.WorktreeAutoPrune = true
		s.autoPruneWorktrees(t.Context(), []string{famRepo}, nil)
	}},
}

func landedWorktrees() []git.WorktreeInfo {
	return []git.WorktreeInfo{{Path: famRepo, IsMain: true}, {Path: pruneLanded, Merged: true}}
}

// A sync of the worktree, or of another one of its repository, must not start
// while the worktree is removed.
func TestRemovalHoldsTheWorktree(t *testing.T) {
	for _, tt := range removers {
		t.Run(tt.name, func(t *testing.T) {
			siblingRunner(t)
			g := newPruneGit(landedWorktrees()...)
			s := newFamServer(t, g, &fakeSource{})
			g.afterRemove = func() {
				if _, err := s.locks.Acquire(endedContext(t), pruneLanded); !errors.Is(err, repolock.ErrBusy) {
					t.Errorf("Acquire() of the worktree = %v, want ErrBusy", err)
				}
				if _, err := s.locks.Acquire(endedContext(t), famRepo); !errors.Is(err, context.Canceled) {
					t.Errorf("Acquire() of the repository = %v, want it to wait", err)
				}
			}

			tt.remove(t, s)

			if want := []string{pruneLanded}; !slices.Equal(g.removals, want) {
				t.Fatalf("removals = %v, want %v", g.removals, want)
			}
			release, err := s.locks.Acquire(t.Context(), pruneLanded)
			if err != nil {
				t.Fatalf("Acquire() after the removal: %v", err)
			}
			release()
		})
	}
}

// A worktree that is being synced is not removed.
func TestRemovalLeavesAHeldWorktree(t *testing.T) {
	for _, tt := range removers {
		t.Run(tt.name, func(t *testing.T) {
			g := newPruneGit(landedWorktrees()...)
			s := newFamServer(t, g, &fakeSource{})
			release, err := s.locks.Acquire(t.Context(), pruneLanded)
			if err != nil {
				t.Fatal(err)
			}
			defer release()

			tt.remove(t, s)

			if len(g.removals) != 0 {
				t.Errorf("removed %v during its sync", g.removals)
			}
		})
	}
}

func TestHandleRemoveWorktree_Lock(t *testing.T) {
	tests := []struct {
		name string
		// hold is the checkout that is held when the request arrives.
		hold       string
		closed     bool
		gone       bool
		wantStatus int
		wantBody   string
	}{
		{name: "the worktree is being synced", hold: pruneLanded, wantStatus: http.StatusConflict, wantBody: repolock.ErrBusy.Error()},
		{name: "the client leaves while it waits", hold: famRepo, gone: true, wantStatus: http.StatusInternalServerError, wantBody: context.Canceled.Error()},
		{name: "the server is stopping", closed: true, wantStatus: http.StatusServiceUnavailable, wantBody: repolock.ErrClosed.Error()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := newPruneGit(landedWorktrees()...)
			s := newFamServer(t, g, &fakeSource{})
			if tt.hold != "" {
				release, err := s.locks.Acquire(t.Context(), tt.hold)
				if err != nil {
					t.Fatal(err)
				}
				defer release()
			}
			if tt.closed {
				s.locks.Close()
			}
			req := newLocalRequest(http.MethodDelete, removePath, strings.NewReader(removeBody(pruneLanded, true)))
			if tt.gone {
				req = req.WithContext(endedContext(t))
			}

			rr := httptest.NewRecorder()
			s.Handler().ServeHTTP(rr, req)

			requireStatus(t, rr, tt.wantStatus)
			if !strings.Contains(rr.Body.String(), tt.wantBody) {
				t.Errorf("body = %s, want %s", rr.Body.String(), tt.wantBody)
			}
			if len(g.removals) != 0 {
				t.Errorf("removed %v", g.removals)
			}
		})
	}
}

// The wait to hold a worktree can be long, so a session that started in it
// meanwhile keeps it.
func TestRemovalReadsSessionsOnceTheWorktreeIsHeld(t *testing.T) {
	for _, tt := range removers {
		t.Run(tt.name, func(t *testing.T) {
			g := newPruneGit(landedWorktrees()...)
			source := &fakeSource{}
			s := newFamServer(t, g, source)
			commonDir := t.TempDir()
			// The lock asks for the repository after it has claimed the worktree.
			git.SetRunner(&mockRunner{run: func(_ string, args ...string) (string, error) {
				if slices.Contains(args, "--git-common-dir") {
					source.set(famSession("late", pruneLanded, familiar.StatusBusy))
				}
				return commonDir, nil
			}})
			t.Cleanup(func() { git.SetRunner(nil) })

			tt.remove(t, s)

			if len(g.removals) != 0 {
				t.Errorf("removed %v with a session in it", g.removals)
			}
		})
	}
}
