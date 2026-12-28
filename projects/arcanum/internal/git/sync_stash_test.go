package git

import (
	"fmt"
	"testing"
)

// ---------------------------------------------------------------------------
// Stash helpers
// ---------------------------------------------------------------------------

func TestStashChanges(t *testing.T) {
	tests := []struct {
		name      string
		mock      map[string]resp
		wantStash bool
		wantErr   bool
	}{
		{
			name:      "clean repo — no stash created",
			mock:      map[string]resp{testRepo + " stash push -u -m arcanum-auto-stash": {output: "No local changes to save"}},
			wantStash: false,
		},
		{
			name:      "dirty repo — stash created",
			mock:      map[string]resp{testRepo + " stash push -u -m arcanum-auto-stash": {output: "Saved working directory and index state On feature: arcanum-auto-stash"}},
			wantStash: true,
		},
		{
			name:    "stash command fails",
			mock:    map[string]resp{testRepo + " stash push -u -m arcanum-auto-stash": {output: "error", err: fmt.Errorf("cannot stash")}},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			got, err := stashChanges(t.Context(), testRepo)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.wantStash {
				t.Errorf("stashChanges = %v, want %v", got, tt.wantStash)
			}
		})
	}
}

func TestPopStash(t *testing.T) {
	tests := []struct {
		name    string
		mock    map[string]resp
		wantErr bool
	}{
		{
			name: "pop succeeds",
			mock: map[string]resp{testRepo + " stash pop": {output: ""}},
		},
		{
			name:    "pop fails",
			mock:    map[string]resp{testRepo + " stash pop": {output: "conflict", err: fmt.Errorf("merge conflict")}},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			err := popStash(t.Context(), testRepo)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
