package config

import (
	"testing"
	"time"
)

func TestWorktreeStaleAfter(t *testing.T) {
	const day = 24 * time.Hour
	tests := []struct {
		name string
		yaml string
		want time.Duration
	}{
		{"unset", "server_port: 8420\n", DefaultWorktreeStaleAfterDays * day},
		{"set", "worktree_stale_after_days: 3\n", 3 * day},
		{"zero", "worktree_stale_after_days: 0\n", DefaultWorktreeStaleAfterDays * day},
		{"negative", "worktree_stale_after_days: -1\n", DefaultWorktreeStaleAfterDays * day},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := parse([]byte(tt.yaml))
			if err != nil {
				t.Fatal(err)
			}
			if got := cfg.WorktreeStaleAfter(); got != tt.want {
				t.Errorf("WorktreeStaleAfter = %v, want %v", got, tt.want)
			}
		})
	}
}
