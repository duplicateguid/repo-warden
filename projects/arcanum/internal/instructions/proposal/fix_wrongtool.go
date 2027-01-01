package proposal

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"udit.ca/arcanum/internal/instructions"
)

// FixKind is a fix with no agent of a finding about a repository's files.
type FixKind string

// The two fixes.
const (
	// FixRemove removes the files of one tool.
	FixRemove FixKind = "remove"
	// FixMigrate moves their text into the repository's AGENTS.md and removes
	// them.
	FixMigrate FixKind = "migrate"
)

// ErrNoFinding reports an ID with no finding in the current report.
var ErrNoFinding = errors.New("finding not found")

const (
	dotClaudeFile = claudeDirName + "/" + claudeFileName
	copilotName   = ".github/" + copilotFileName
	localName     = "CLAUDE.local.md"
	movedHeading  = "## From "
	frontFence    = "---"
	byteOrderMark = "\ufeff"
	// maxNamed and maxNameBytes keep a reason within its limit.
	maxNamed     = 5
	maxNameBytes = 100
)

// memoryNames are the files at a repository's root that keep Claude Code from
// reading its AGENTS.md.
var memoryNames = []string{claudeFileName, dotClaudeFile, localName}

// source is a file that a fix takes away.
type source struct {
	file instructions.File
	data []byte
}

// fixing is one fix of one repository's files.
type fixing struct {
	env    Env
	kind   FixKind
	repo   instructions.Repo
	agents *instructions.File
	// files are the repository's own that it reaches.
	files []instructions.File
	// sources are the files to take away, and left says why others stay.
	sources []source
	left    []string
}

// movedText is what a migration adds to AGENTS.md.
type movedText struct {
	// change is the change of AGENTS.md, or nil when it gains nothing.
	change *Change
	// bodies are the texts that it gains.
	bodies []string
	// holds reports that a source has text, which AGENTS.md then holds.
	holds bool
}

// Fix makes and stores the proposal that fixes the finding with the ID with no
// agent: a wrong_tool or drift finding of the current report. Nothing else is
// written until the proposal is approved. It fails with ErrNoFinding, with
// ErrInvalid for a finding that has no such fix, and with ErrRefused where the
// fix would do harm or has nothing to do.
//
// The sources are the tool's own files that the finding is about: for drift the
// root CLAUDE.md, .claude/CLAUDE.md and Copilot file, for wrong_tool the
// Copilot files. One that is a symlink, is reached through one or has one
// leading to it stays, and so does a pointer to AGENTS.md or a file that only
// Copilot code review reads. Migration also leaves what loads only for some
// paths. The reason of the proposal says what stays.
func (s *Store) Fix(findingID string, kind FixKind, env Env) (Proposal, error) {
	draft, err := fixDraft(findingID, kind, env)
	if err != nil {
		return Proposal{}, err
	}
	return s.Create(draft, env)
}

func fixDraft(findingID string, kind FixKind, env Env) (Draft, error) {
	if kind != FixRemove && kind != FixMigrate {
		return Draft{}, invalid("unknown fix %q", kind)
	}
	finding, err := findingOf(env.Report, findingID)
	if err != nil {
		return Draft{}, err
	}
	fx, err := newFixing(env, kind, finding.RepoID)
	if err != nil {
		return Draft{}, err
	}
	if err := fx.choose(finding.Kind); err != nil {
		return Draft{}, err
	}
	changes, err := fx.changes()
	if err != nil {
		return Draft{}, err
	}
	return Draft{
		FindingID: finding.ID, RepoID: finding.RepoID, Pass: string(kind),
		Reason: fx.reason(changes), Changes: changes,
	}, nil
}

func findingOf(report instructions.Report, id string) (instructions.Finding, error) {
	i := slices.IndexFunc(report.Findings, func(f instructions.Finding) bool { return f.ID == id })
	if i < 0 {
		return instructions.Finding{}, ErrNoFinding
	}
	found := report.Findings[i]
	switch found.Kind {
	case instructions.KindWrongTool, instructions.KindDrift:
		return found, nil
	case instructions.KindMissing, instructions.KindBroken, instructions.KindWeight, instructions.KindRisk:
		// These have no fix.
	}
	return instructions.Finding{}, invalid("a %s finding has no such fix", found.Kind)
}

func newFixing(env Env, kind FixKind, repoID string) (*fixing, error) {
	i := slices.IndexFunc(env.Report.Repos, func(r instructions.Repo) bool { return r.RepoID == repoID })
	if i < 0 {
		return nil, refused("the repository is not tracked any more")
	}
	fx := &fixing{env: env, kind: kind, repo: env.Report.Repos[i]}
	if fx.repo.Partial {
		return nil, refused("the repository was not looked through in full")
	}
	for _, id := range fx.repo.FileIDs {
		f, ok := env.Report.File(id)
		if !ok || f.RepoID != repoID {
			continue
		}
		fx.files = append(fx.files, f)
		if f.Name == agentsFileName {
			fx.agents = &f
		}
	}
	return fx, nil
}

// isSource reports whether a finding of the kind is about the file.
func isSource(kind instructions.Kind, name string) bool {
	if kind == instructions.KindDrift {
		return name == claudeFileName || name == dotClaudeFile || name == copilotName
	}
	return name == copilotName || strings.HasSuffix(name, ".instructions.md")
}

// choose sorts the finding's files into those to take away and those that stay.
func (fx *fixing) choose(kind instructions.Kind) error {
	for _, f := range fx.files {
		if !isSource(kind, f.Name) {
			continue
		}
		if f.ReviewOnly() {
			fx.leave(f, "only Copilot code review reads it")
			continue
		}
		if why := fx.linked(f); why != "" {
			fx.leave(f, why)
			continue
		}
		data, cut, err := f.Read()
		if err != nil || cut {
			return refused("%s cannot be read in full", f.Name)
		}
		switch {
		case instructions.PointsToAgents(path.Dir(f.Name), string(data)):
		case fx.kind == FixMigrate && (f.Loads != instructions.LoadsAlways || f.BaseDir() != ""):
			fx.leave(f, "it loads only for some paths")
		case fx.kind == FixMigrate && fx.importsMove(f):
			fx.leave(f, "its imports would lead elsewhere from the root")
		default:
			fx.sources = append(fx.sources, source{file: f, data: data})
		}
	}
	if len(fx.sources) > 0 {
		return nil
	}
	if len(fx.left) == 0 {
		return refused("there is nothing to %s", fx.kind)
	}
	return refused("there is nothing to %s: %s", fx.kind, named(fx.left))
}

// linked says why a file stays for the links to or from it, or is empty. A fix
// neither removes a link nor edits through one.
func (fx *fixing) linked(f instructions.File) string {
	if f.LinkTarget != "" {
		return "it is a link or is reached through one"
	}
	for _, other := range fx.env.Report.Files {
		if other.ID != f.ID && other.LinkTarget != "" && other.ResolvedPath() == f.ResolvedPath() {
			return "a link leads to it"
		}
	}
	return ""
}

// importsMove reports whether the file imports something by a path that means
// another file from the root.
func (fx *fixing) importsMove(f instructions.File) bool {
	if path.Dir(f.Name) == "." {
		return false
	}
	return slices.ContainsFunc(f.Imports(), func(i instructions.Import) bool {
		ref := i.Ref
		return !path.IsAbs(ref) && !strings.HasPrefix(ref, "~") && path.Join(path.Dir(f.Name), ref) != agentsFileName
	})
}

func (fx *fixing) leave(f instructions.File, why string) {
	fx.left = append(fx.left, short(f.Name)+" stays, since "+why)
}

func (fx *fixing) removed(id string) bool {
	return slices.ContainsFunc(fx.sources, func(s source) bool { return s.file.ID == id })
}

// changes are the proposal's, checked against the load rules.
func (fx *fixing) changes() ([]Change, error) {
	var moved movedText
	if fx.kind == FixMigrate {
		var err error
		if moved, err = fx.move(); err != nil {
			return nil, err
		}
	}
	if err := fx.checkImports(); err != nil {
		return nil, err
	}
	readsAgents := fx.claudeReadsAgents(moved)
	if err := fx.checkClaude(moved, readsAgents); err != nil {
		return nil, err
	}
	if err := fx.checkTwice(moved, readsAgents); err != nil {
		return nil, err
	}
	var changes []Change
	if moved.change != nil {
		changes = append(changes, *moved.change)
	}
	for _, s := range fx.sources {
		changes = append(changes, Change{FileID: s.file.ID, Remove: true, OldHash: HashOf(s.data)})
	}
	return changes, nil
}

// move is the change of AGENTS.md that gives it the text of the sources. It
// keeps its own, and gains each text it does not already hold, under a heading
// that names the file.
func (fx *fixing) move() (movedText, error) {
	old, err := fx.agentsText()
	if err != nil {
		return movedText{}, err
	}
	drop := fx.dropped()
	var moved movedText
	all := plain(old)
	added := ""
	for _, s := range fx.sources {
		body := movedBody(s.file.Name, s.data, drop)
		moved.holds = moved.holds || body != ""
		if body == "" || holdsBlock(all, body) {
			continue
		}
		section := movedHeading + s.file.Name + "\n\n" + body + "\n"
		if all != "" {
			section = "\n" + section
		}
		all, added = all+section, added+section
		moved.bodies = append(moved.bodies, body)
	}
	if added == "" {
		return moved, nil
	}
	if old != "" && !strings.HasSuffix(old, "\n") {
		added = "\n" + added
	}
	if strings.Contains(old, "\r\n") {
		added = strings.ReplaceAll(added, "\n", "\r\n")
	}
	moved.change = fx.agentsChange(old, old+added)
	return moved, fx.checkTarget()
}

// agentsText is what AGENTS.md holds, or is empty if there is none.
func (fx *fixing) agentsText() (string, error) {
	if fx.agents == nil {
		return "", nil
	}
	data, cut, err := fx.agents.Read()
	if err != nil || cut {
		return "", refused("%s cannot be read in full", agentsFileName)
	}
	return string(data), nil
}

// checkTarget checks that AGENTS.md can be given more text.
func (fx *fixing) checkTarget() error {
	if fx.agents != nil && fx.agents.LinkTarget != "" {
		return refused("%s is a link, and a fix does not edit through one", agentsFileName)
	}
	return nil
}

func (fx *fixing) agentsChange(old, text string) *Change {
	if fx.agents == nil {
		return &Change{Place: PlaceRepoAgents, Text: text, OldHash: Absent}
	}
	return &Change{FileID: fx.agents.ID, Text: text, OldHash: HashOf([]byte(old))}
}

// plain is a text with "\n" line ends and no byte order mark.
func plain(text string) string {
	return strings.ReplaceAll(strings.TrimPrefix(text, byteOrderMark), "\r\n", "\n")
}

// movedBody is the text of a source as it goes into AGENTS.md: without the
// frontmatter of an instructions file, and without the lines that import a file
// whose text is there.
func movedBody(name string, data []byte, drop map[string]bool) string {
	text := plain(string(data))
	if strings.HasSuffix(name, ".instructions.md") {
		text = withoutFrontmatter(text)
	}
	return strings.Trim(instructions.StripImports(path.Dir(name), text, drop), "\n \t")
}

func withoutFrontmatter(text string) string {
	rest, ok := strings.CutPrefix(text, frontFence+"\n")
	if !ok {
		return text
	}
	_, body, ok := strings.Cut("\n"+rest, "\n"+frontFence+"\n")
	if !ok {
		return text
	}
	return body
}

// holdsBlock reports whether text holds the whole lines of block, word for word.
func holdsBlock(text, block string) bool {
	return strings.Contains("\n"+text+"\n", "\n"+block+"\n")
}

// reason says what the fix does, and what it leaves.
func (fx *fixing) reason(changes []Change) string {
	names := make([]string, len(fx.sources))
	for i, s := range fx.sources {
		names[i] = short(s.file.Name)
	}
	text := fmt.Sprintf("Removes %s.", named(names))
	if fx.kind == FixMigrate {
		text = fmt.Sprintf("Removes %s, whose text %s already holds.", named(names), agentsFileName)
		if len(changes) > len(fx.sources) {
			text = fmt.Sprintf("Moves the text of %s into %s and removes the sources.", named(names), agentsFileName)
		}
	}
	if len(fx.left) > 0 {
		text += " " + named(fx.left) + "."
	}
	return text
}

// named joins the first maxNamed of names.
func named(names []string) string {
	if len(names) > maxNamed {
		return fmt.Sprintf("%s and %d more", strings.Join(names[:maxNamed], "; "), len(names)-maxNamed)
	}
	return strings.Join(names, "; ")
}

// short cuts a name that a reason quotes.
func short(name string) string {
	if len(name) <= maxNameBytes {
		return name
	}
	return strings.ToValidUTF8(name[:maxNameBytes], "") + "…"
}
