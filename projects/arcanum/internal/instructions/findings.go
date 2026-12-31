package instructions

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// maxFindingsPerFile and maxFindingsPerScope are how many findings one rule
	// lists for one file, and for one repository or the user's files. The rest
	// are left out.
	maxFindingsPerFile  = 50
	maxFindingsPerScope = 500
	// maxShownBytes is how much of a name, a reference or a glob a finding's
	// text quotes.
	maxShownBytes = 160
	cutMark       = "…"
)

// rule finds one sort of problem in a report.
type rule func(*evaluation) []Finding

// rules returns every rule, in the order their findings are listed.
func rules() []rule {
	return []rule{whole(missingRule), wrongToolRule, whole(weightRule), brokenFindings, driftFindings, riskFindings}
}

// whole is a rule that reads no files and so is not stopped part-way.
func whole(find func(Report) []Finding) rule {
	return func(e *evaluation) []Finding { return find(e.report) }
}

// ruleBudget is the work a rule that reads files does for one scope.
func ruleBudget(kind Kind) int {
	switch kind {
	case KindBroken:
		return brokenBudget
	case KindRisk:
		return riskBudget
	case KindDrift:
		return driftBudget
	case KindMissing, KindWrongTool, KindWeight:
		// These read no files.
	}
	return 0
}

// evaluation is one run of the rules over a report.
type evaluation struct {
	ctx    context.Context
	report Report
	// budget is the work a rule does for one scope.
	budget func(Kind) int
	// roots are the paths of the repositories, by ID.
	roots map[string]string
	// uses holds what each rule has used up for each scope, which outlasts the
	// scope it is working in.
	uses map[useKey]*scopeUse
	// cur is the scope a rule is working in. Only one is kept, so that what is
	// remembered for a repository is dropped when the rule goes on to the next.
	cur *evalScope
	// clock replaces the clock of the rules' meters, in tests.
	clock func() time.Time
}

// useKey names one rule's work for the repository with the ID, or for the
// user's files if that is empty.
type useKey struct {
	kind   Kind
	repoID string
}

// scopeUse is what one rule has used up for one scope.
type scopeUse struct {
	m        *meter
	findings int
	// capped reports that a finding was left out for being one too many.
	capped bool
	// treeCut reports that a limit ended the listing of the repository's files,
	// so that its globs were not checked.
	treeCut bool
}

// evalScope is what one rule reads for the files of one repository, or for the
// user's. The work has a budget (see meter): files past it are not read, and
// nothing is reported about them.
type evalScope struct {
	key useKey
	use *scopeUse
	m   *meter
	// w follows the paths of the files, of the repository's tree and of its
	// Taskfiles.
	w     *walker
	tree  *repoTree
	tasks *taskLookup
}

func newEvaluation(ctx context.Context, r Report, budget func(Kind) int) *evaluation {
	e := &evaluation{ctx: ctx, report: r, budget: budget, roots: map[string]string{}, uses: map[useKey]*scopeUse{}}
	for _, repo := range r.Repos {
		e.roots[repo.RepoID] = repo.Path()
	}
	return e
}

// newEvalScope is the scope of the repository at root, or of the user's files
// if root is empty.
func newEvalScope(key useKey, use *scopeUse, root string) *evalScope {
	s := &evalScope{key: key, use: use, m: use.m, w: newWalker(use.m)}
	if root != "" {
		s.tree = &repoTree{root: root, scope: s}
		s.tasks = newTaskLookup(s, s.tree)
	}
	return s
}

// use is what the rule has used up for the repository with the ID.
func (e *evaluation) use(kind Kind, repoID string) *scopeUse {
	key := useKey{kind, repoID}
	if _, ok := e.uses[key]; !ok {
		e.uses[key] = &scopeUse{m: newMeter(e.budget(kind))}
		if e.clock != nil {
			e.uses[key].m.clock = e.clock
		}
	}
	return e.uses[key]
}

// scope is the scope a rule works in for the repository with the ID. Asking for
// another one drops what the last remembered, and keeps what it used up.
func (e *evaluation) scope(kind Kind, repoID string) *evalScope {
	key := useKey{kind, repoID}
	if e.cur == nil || e.cur.key != key {
		e.cur = newEvalScope(key, e.use(kind, repoID), e.roots[repoID])
	}
	return e.cur
}

// stopped reports that no more is read in the scope.
func (e *evaluation) stopped(s *evalScope) bool {
	return e.ctx.Err() != nil || s.m.over()
}

// text returns the file's content with "\n" line ends, and false for a file
// whose content is not served or is past the scope's budget. Whether its path
// still leads to it is checked with each directory on the way looked at once
// for the scope; File.Read looks at them all, each time.
func (e *evaluation) text(s *evalScope, f File) (string, bool) {
	text, _, ok := e.textCut(s, f)
	return text, ok
}

// textCut is text, and also reports whether the file was cut at the limit of
// what is read. The text is then what can be judged of it: see wholeText.
func (e *evaluation) textCut(s *evalScope, f File) (text string, cut, ok bool) {
	data, cut, err := f.read(s.w)
	if err != nil {
		return "", false, false
	}
	return strings.ReplaceAll(wholeText(string(data), cut), "\r\n", "\n"), cut, true
}

// Evaluate runs every rule on the report. The same report gives the same
// findings, with the same IDs, in the same order. It stops once ctx is done, and
// the findings are then incomplete.
func Evaluate(ctx context.Context, r Report) []Finding {
	found, _ := Check(ctx, r)
	return found
}

// Check is Evaluate, and also lists the IDs of the repositories that were not
// checked in full: a rule used up its budget of work there, found more than it
// lists, or could not list all the files to check globs against. The empty ID
// stands for the user's own files.
func Check(ctx context.Context, r Report) (found []Finding, unchecked []string) {
	e := newEvaluation(ctx, r, ruleBudget)
	return e.run(), e.unchecked()
}

func (e *evaluation) run() []Finding {
	found := []Finding{}
	for _, find := range rules() {
		if e.ctx.Err() != nil {
			break
		}
		found = append(found, find(e)...)
	}
	e.cur = nil
	return found
}

// unchecked lists the scopes in which a rule stopped short, in order.
func (e *evaluation) unchecked() []string {
	ids := []string{}
	for key, use := range e.uses {
		if (use.m.over() || use.capped || use.treeCut) && !slices.Contains(ids, key.repoID) {
			ids = append(ids, key.repoID)
		}
	}
	slices.Sort(ids)
	return ids
}

// findings collects what one rule finds in one file. It keeps to the limits of
// the file and of the scope, and pays for the text of each finding.
type findings struct {
	s      *evalScope
	inFile int
	list   []Finding
}

// add lists a finding about the file. It is false once no more are listed for
// the file: one limit is reached, or the budget is used up.
func (found *findings) add(kind Kind, f File, key, text string) bool {
	use := found.s.use
	if found.inFile >= maxFindingsPerFile || use.findings >= maxFindingsPerScope {
		use.capped = true
		return false
	}
	if !use.m.report(len(text)) {
		return false
	}
	found.inFile++
	use.findings++
	found.list = append(found.list, fileFinding(kind, f, key, text))
	return true
}

// shorten cuts a text that a finding quotes to maxShownBytes, at a character.
func shorten(text string) string {
	if len(text) <= maxShownBytes {
		return text
	}
	cut := maxShownBytes
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut] + cutMark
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

// fileFinding is a finding about one file, which concerns one tool if only one
// reads the file.
func fileFinding(kind Kind, f File, key, text string) Finding {
	finding := keyedFinding(kind, f.ID, f.RepoID, key, text)
	finding.Tool = onlyTool(f.Tools)
	return finding
}

// onlyTool is the tool of tools if there is just one, and empty otherwise.
func onlyTool(tools []Tool) Tool {
	if len(tools) != 1 {
		return ""
	}
	return tools[0]
}

// shownName is how a finding's text names a file.
func shownName(f File) string {
	if f.RepoID != "" {
		return shorten(f.Name)
	}
	return shorten(f.Dir + "/" + f.Name)
}
