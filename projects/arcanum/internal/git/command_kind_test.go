package git

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestKindOf(t *testing.T) {
	tests := map[commandKind][]string{
		networkCall: {
			"fetch --all --prune", "pull", "pull --ff-only", "push --force-with-lease", "push origin HEAD:refs/heads/x",
			"-c a=b fetch", "-c a=b submodule update --recursive --",
		},
		localRead: {
			"status --porcelain", "rev-parse --abbrev-ref HEAD", "branch --show-current", "rev-list --count a..b", "log -1 --format=%s",
			"for-each-ref refs/heads/", "merge-base --is-ancestor a b", "merge-tree --write-tree a b",
			"symbolic-ref refs/remotes/origin/HEAD", "remote get-url origin", "worktree list --porcelain",
			"config --get branch.x.remote", "reflog show HEAD", "ls-files --others -z -- a", "-c a=b status",
			"stash list --format=%H", "diff --name-status HEAD --", "cat-file --filters HEAD:a", "submodule status --recursive", "config --get --type=bool a.b",
		},
		localWrite: {
			"add -A", "merge --ff-only @{upstream}", "pull . origin/x", "fetch --no-tags . a:b", "pull --ff-only . origin/x", "commit --amend --no-edit", "rebase origin/main", "rebase --abort", "checkout main",
			"branch -D x", "branch -f x origin/x", "reset --hard HEAD", "stash create x", "stash apply x", "stash store x", "update-ref -d x",
			"submodule update --no-fetch --recursive --", "submodule add x",
			"remote set-url origin x", "worktree remove -- /wt", "-c a=b worktree remove -- /wt",
			"symbolic-ref refs/remotes/origin/HEAD refs/remotes/origin/main", "config user.name x",
			"reflog expire --all", "unknown", "worktree", "-c a=b", "",
		},
	}
	for want, commands := range tests {
		for _, command := range commands {
			if got := kindOf(strings.Fields(command)); got != want {
				t.Errorf("kindOf(%q) = %d, want %d", command, got, want)
			}
		}
	}
}

func TestSubcommand(t *testing.T) {
	for command, want := range map[string]string{"status": "status", "-c a=b worktree remove": gitSubcmdWorktree, "": ""} {
		if got := subcommand(strings.Fields(command)); got != want {
			t.Errorf("subcommand(%q) = %q, want %q", command, got, want)
		}
	}
}

func TestCommandKindBounds(t *testing.T) {
	tests := []struct {
		name        string
		kind        commandKind
		timeout     time.Duration
		wantStopped bool
		wantEnv     []string
	}{
		{name: "read", kind: localRead, timeout: readTimeout, wantStopped: true, wantEnv: []string{envNoPrompt, envNoOptionalLocks}},
		{name: "network", kind: networkCall, timeout: networkTimeout, wantStopped: true, wantEnv: []string{envNoPrompt}},
		{name: "write", kind: localWrite, timeout: writeTimeout, wantEnv: []string{envNoPrompt}},
		{name: "unknown", kind: commandKind(99), timeout: writeTimeout, wantStopped: true, wantEnv: []string{envNoPrompt}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parent, end := context.WithCancel(t.Context())
			ctx, cancel := tt.kind.bound(parent)
			defer cancel()
			deadline, ok := ctx.Deadline()
			if left := time.Until(deadline); !ok || left > tt.timeout || left < tt.timeout-time.Minute/2 {
				t.Errorf("time left = %v, want about %v", left, tt.timeout)
			}
			end()
			if stopped := ctx.Err() != nil; stopped != tt.wantStopped {
				t.Errorf("stopped with the caller = %v, want %v", stopped, tt.wantStopped)
			}
			if got := tt.kind.env(); !slices.Equal(got, tt.wantEnv) {
				t.Errorf("env = %v, want %v", got, tt.wantEnv)
			}
		})
	}
}

func TestMayPrompt(t *testing.T) {
	tests := map[bool][]string{
		true: {
			"fetch --all", "submodule update --recursive", "push origin x", "pull", "commit --amend --message --abort", "rebase origin/main",
			"pull . refs/remotes/origin/x", "unknown", "",
		},
		false: {
			"status", "rev-parse HEAD", "stash create x", "update-ref -d x", "stash apply x", "submodule update --no-fetch", "reset --hard x", "checkout main", "branch -D x",
			"merge --ff-only @{upstream}", "pull --ff-only . refs/remotes/origin/x", "rebase --abort", "add -A",
			"-c a=b worktree remove -- /wt",
		},
	}
	for want, commands := range tests {
		for _, command := range commands {
			args := strings.Fields(command)
			if got := mayPrompt(kindOf(args), args); got != want {
				t.Errorf("mayPrompt(%q) = %v, want %v", command, got, want)
			}
			setHasTerminal(t, true)
			attr := gitCommand(t.Context(), kindOf(args), "/repo", args).SysProcAttr
			if alone := attr != nil && attr.Setsid; alone == want {
				t.Errorf("at a terminal, %q has its own session = %v", command, alone)
			}
			setHasTerminal(t, false)
			attr = gitCommand(t.Context(), kindOf(args), "/repo", args).SysProcAttr
			if attr == nil || !attr.Setsid {
				t.Errorf("in the service, %q has no session of its own", command)
			}
		}
	}
}
