package instructions

import (
	"fmt"
	"testing"
)

const (
	workflowsRel = "code/app/.github/workflows"
	ciWorkflow   = "ci.yml"
)

// fillDir writes n plain files into dir, none of them a workflow.
func fillDir(f fixture, dir string, n int) {
	for i := range n {
		f.write(fmt.Sprintf("%s/%d.txt", dir, i), "x")
	}
}

// TestAFullWorkflowsDirectoryIsPartial: a workflows directory with more entries
// than are read may hold a workflow among those not read. Inside the repository
// that leaves it partial; a workflow among those read still counts as automation.
func TestAFullWorkflowsDirectoryIsPartial(t *testing.T) {
	const limit = 10
	cases := []struct {
		name       string
		plain      int
		workflow   bool
		automation bool
		partial    bool
	}{
		{"fewer entries than the limit", 4, false, false, false},
		{"a workflow among fewer entries", 3, true, true, false},
		{"the limit with no workflow", limit, false, false, true},
		{"the limit with a workflow among them", limit - 1, true, true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.write("code/app/CLAUDE.md", "x")
			fillDir(f, workflowsRel, tc.plain)
			if tc.workflow {
				f.write(workflowsRel+"/"+ciWorkflow, "on: push\n")
			}
			repo := f.capped(func(c *collector) { c.maxListed = limit }).Repos[0]
			if repo.HasAutomation() != tc.automation || repo.Partial != tc.partial {
				t.Errorf("automation %v, partial %v", repo.HasAutomation(), repo.Partial)
			}
		})
	}
}

// TestAWorkflowsLinkOutOfTheRepositoryIsNotPartial: a workflows directory that a
// link takes out of the repository is not looked into, so a full one there tells
// nothing: the repository is not partial for it, whichever way the link goes.
func TestAWorkflowsLinkOutOfTheRepositoryIsNotPartial(t *testing.T) {
	const limit = 10
	// The inside directory is hidden, so that the walk of the repository does
	// not read it, and only the workflows listing can set partial.
	cases := map[string]struct {
		target  func(f fixture) string
		partial bool
	}{
		"out of the repository": {func(f fixture) string { return f.path("secret") }, false},
		"inside the repository": {func(f fixture) string { return "../.inner" }, true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.write("code/app/CLAUDE.md", "x")
			fillDir(f, "secret", limit)
			fillDir(f, "code/app/.inner", limit)
			f.link(tc.target(f), workflowsRel)
			repo := f.capped(func(c *collector) { c.maxListed = limit }).Repos[0]
			if repo.HasAutomation() || repo.Partial != tc.partial {
				t.Errorf("automation %v, partial %v", repo.HasAutomation(), repo.Partial)
			}
		})
	}
}
