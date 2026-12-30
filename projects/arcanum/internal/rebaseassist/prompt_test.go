package rebaseassist

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/git"
)

func TestBuildPrompt(t *testing.T) {
	var many []string
	for i := range maxPromptFiles + 2 {
		many = append(many, "file"+strconv.Itoa(i))
	}
	tests := []struct {
		name string
		kept git.KeptRebase
		want []string
		not  []string
	}{
		{
			name: "onto the default branch",
			kept: git.KeptRebase{Branch: topicBranch, DefaultBranch: mainBranch, OntoDefault: true, Files: []string{"a\nb"}},
			want: []string{"branch topic onto origin/main", `- "a\nb"`, "git rebase --continue", "git rebase --skip", "git push"},
			not:  []string{"and 0 more"},
		},
		{
			name: "onto the branch on origin",
			kept: git.KeptRebase{Branch: topicBranch, DefaultBranch: mainBranch, Files: []string{conflicted}},
			want: []string{"branch topic onto origin/topic"},
		},
		{
			name: "many files",
			kept: git.KeptRebase{Branch: topicBranch, Files: many},
			want: []string{"- and 2 more"},
			not:  []string{strconv.Quote(many[maxPromptFiles])},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildPrompt(&tt.kept)
			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("prompt lacks %q:\n%s", want, got)
				}
			}
			for _, not := range tt.not {
				if strings.Contains(got, not) {
					t.Errorf("prompt has %q", not)
				}
			}
		})
	}
}

func TestAgentCommand(t *testing.T) {
	kept := &git.KeptRebase{RepoPath: t.TempDir(), Branch: topicBranch, Settings: []string{"a.b=it's"}}
	tests := []struct {
		name  string
		agent Agent
		want  string
	}{
		{name: "claude", agent: Agent{CLI: "claude", Model: "opus"}, want: `claude -p "$1" --model opus`},
		{name: "copilot", agent: Agent{CLI: "copilot", Model: "gpt-5"}, want: `copilot -p "$1" --model gpt-5`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := agentCommand(t.Context(), kept, tt.agent)
			script := agentScript(kept.Env(), tt.agent)
			if !slices.Contains(cmd.Args, script) || !strings.Contains(script, tt.want) {
				t.Errorf("Args = %q, want the script with %q", cmd.Args, tt.want)
			}
			if !strings.HasPrefix(script, "export 'GIT_EDITOR=true' ") {
				t.Errorf("script = %q, want the environment first", script)
			}
			if cmd.Args[len(cmd.Args)-1] != buildPrompt(kept) || cmd.Dir != kept.RepoPath {
				t.Errorf("Args = %q in %q", cmd.Args, cmd.Dir)
			}
			for _, assignment := range kept.Env() {
				if !slices.Contains(cmd.Env, assignment) {
					t.Errorf("Env lacks %q", assignment)
				}
			}
		})
	}
}
