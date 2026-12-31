package instructions

import (
	"context"
	"slices"
	"strings"
)

// rule finds one sort of problem in a report.
type rule func(*evaluation) []Finding

// rules returns every rule, in the order their findings are listed.
func rules() []rule {
	return []rule{whole(missingRule), whole(wrongToolRule), whole(weightRule), brokenFindings, driftFindings, riskFindings}
}

// whole is a rule that reads no files and so is not stopped part-way.
func whole(find func(Report) []Finding) rule {
	return func(e *evaluation) []Finding { return find(e.report) }
}

// evaluation is one run of the rules over a report.
type evaluation struct {
	ctx    context.Context
	report Report
	budget int
	// scopes holds what is read for the user's files, under "", and for each
	// repository.
	scopes map[string]*evalScope
}

// evalScope is what the rules read for the files of one repository, or for the
// user's. The work has the budget that listing them had (see meter): files past
// it are not read, and nothing is reported about them.
type evalScope struct {
	m *meter
	// w follows the paths of the files, of the repository's tree and of its
	// Taskfiles.
	w     *walker
	tree  *repoTree
	tasks *taskLookup
}

func newEvaluation(ctx context.Context, r Report, budget int) *evaluation {
	return &evaluation{ctx: ctx, report: r, budget: budget, scopes: map[string]*evalScope{}}
}

// newEvalScope is the scope of the repository at root, or of the user's files
// if root is empty.
func newEvalScope(budget int, root string) *evalScope {
	m := newMeter(budget)
	s := &evalScope{m: m, w: newWalker(m)}
	s.tasks = &taskLookup{sets: map[string]*taskSet{}, scope: s}
	if root != "" {
		s.tree = &repoTree{root: root, scope: s}
	}
	return s
}

// scope is the scope of the repository with the ID.
func (e *evaluation) scope(repoID string) *evalScope {
	if s, ok := e.scopes[repoID]; ok {
		return s
	}
	root := ""
	if i := slices.IndexFunc(e.report.Repos, func(repo Repo) bool { return repo.RepoID == repoID }); i >= 0 {
		root = e.report.Repos[i].Path()
	}
	e.scopes[repoID] = newEvalScope(e.budget, root)
	return e.scopes[repoID]
}

// stopped reports that no more is read for the repository with the ID.
func (e *evaluation) stopped(repoID string) bool {
	return e.ctx.Err() != nil || e.scope(repoID).m.over()
}

// text returns the file's content with "\n" line ends, and false for a file
// whose content is not served or is past its scope's budget. Whether its path
// still leads to it is checked with each directory on the way looked at once
// for the scope; File.Read looks at them all, each time.
func (e *evaluation) text(f File) (string, bool) {
	data, _, err := f.read(e.scope(f.RepoID).w)
	if err != nil {
		return "", false
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n"), true
}

// Evaluate runs every rule on the report. The same report gives the same
// findings, with the same IDs, in the same order. It stops once ctx is done, and
// the findings are then incomplete.
func Evaluate(ctx context.Context, r Report) []Finding {
	return newEvaluation(ctx, r, scopeBudget).run()
}

func (e *evaluation) run() []Finding {
	findings := []Finding{}
	for _, find := range rules() {
		if e.ctx.Err() != nil {
			break
		}
		findings = append(findings, find(e)...)
	}
	return findings
}

// keyedFinding builds a finding with a key that tells apart the findings of one
// kind on one file or repository.
func keyedFinding(kind Kind, fileID, repoID, key, text string) Finding {
	return Finding{
		ID:     findingID(kind, fileID, repoID, key),
		Kind:   kind,
		FileID: fileID,
		RepoID: repoID,
		Text:   text,
	}
}

// fileFinding is a finding about one file.
func fileFinding(kind Kind, f File, key, text string) Finding {
	return keyedFinding(kind, f.ID, f.RepoID, key, text)
}

// shownName is how a finding's text names a file.
func shownName(f File) string {
	if f.RepoID != "" {
		return f.Name
	}
	return f.Dir + "/" + f.Name
}
