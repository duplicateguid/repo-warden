package server

import (
	"strings"
	"testing"
)

// What the first prompts have to say, in the words that the agent reads. It is
// written out here, so that a change of a shared sentence is a choice.
func TestAgentPromptsKeepTheirFixedPoints(t *testing.T) {
	all := []agentSessionKind{agentSessionDraft, agentSessionSharedSource, agentSessionWork}
	existing := all[1:] // those for a repository that has files
	work := all[2:]
	if len(agentPrompts) != len(all) {
		t.Fatalf("%d kinds, and %d are tested", len(agentPrompts), len(all))
	}
	for _, tt := range []struct {
		name  string
		kinds []agentSessionKind
		text  string
	}{
		{"one pass", all, "Tell me in a few lines what you will change, then do it in one pass."},
		{"stops only for a removal", all, "stop only before you remove a file."},
		{"a removal is asked for", all, "Ask me before you remove a file."},
		{"its own branch", all, "Work on a new branch, never on the default one."},
		{"asks once", all, "show me a summary and ask me once whether to commit it and open a pull request that is ready for review, not a draft."},
		{"files for code review", existing, `Leave files whose front matter has excludeAgent: "cloud-agent" as they are`},
		{"what a pointer is", existing, "A file that only points to AGENTS.md is one short paragraph with a Markdown link to it"},
		{"other documents", existing, "search the repository for other documents that state the old one, and update them or list them for me."},
		{"commands that work", work, "Check that each command the files require works here. If one already fails before your changes, have the file say what to do about it."},
		{"why a file was kept", work, "quote anything in the repository or its history that says why it was kept, and list the rules that would be lost with it."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for _, kind := range tt.kinds {
				if n := strings.Count(agentPrompts[kind], tt.text); n != 1 {
					t.Errorf("%s: it is said %d times, want once", kind, n)
				}
			}
		})
	}
}

// Nothing has the agent wait for a choice, or leave its work uncommitted.
func TestAgentPromptsLeaveOutWhatWasReplaced(t *testing.T) {
	for kind, prompt := range agentPrompts {
		for _, old := range []string{"outline", "wait for me", "uncommitted"} {
			if strings.Contains(strings.ToLower(prompt), old) {
				t.Errorf("%s: the prompt says %q", kind, old)
			}
		}
	}
}
