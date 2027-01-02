package instructions

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// maxPointerBytes is the size of the largest file that can be a pointer to
// AGENTS.md, headings, comments and the prose around the link included.
const maxPointerBytes = 400

var (
	claudeSources = []string{claudeFileName, claudeDirName + "/" + claudeFileName}
	copilotSource = githubDirName + "/" + copilotFileName

	htmlComment  = regexp.MustCompile(`(?s)` + commentOpen + `.*?` + commentClose)
	markdownLink = regexp.MustCompile(`\[[^\]]*\]\(([^()\s]+)\)`)
)

// driftFindings reports repositories with instruction files of one tool that one
// AGENTS.md should take the place of: any of them beside AGENTS.md, or those of
// both Claude and Copilot without one.
func driftFindings(e *evaluation) []Finding {
	files := newFileIndex(e.report.Files)
	var findings []Finding
	for _, repo := range e.report.Repos {
		if e.ctx.Err() != nil {
			break
		}
		if repo.Partial {
			// A file not listed may change what is said.
			continue
		}
		scope := e.scope(KindDrift, repo.RepoID)
		text := e.driftText(scope, rootFiles(repo, files))
		if text == "" || e.stopped(scope) {
			continue
		}
		findings = append(findings, keyedFinding(KindDrift, "", repo.RepoID, "sources", text))
	}
	return findings
}

// rootFiles are the repository's own instruction files by name.
func rootFiles(repo Repo, files *fileIndex) map[string]File {
	byName := map[string]File{}
	for _, id := range repo.FileIDs {
		if f, ok := files.get(id); ok && f.RepoID == repo.RepoID {
			byName[f.Name] = f
		}
	}
	return byName
}

// driftText says what to do about the main files of a repository, or is empty
// if nothing is to be done.
func (e *evaluation) driftText(s *evalScope, root map[string]File) string {
	agents, shared := root[agentsFileName]
	if shared {
		_, _, shared = e.textCut(s, agents)
	}
	var names []string
	// distinct holds the files that the names lead to: two names of one file
	// are not two files to keep in step.
	distinct := map[string]bool{}
	claude, copilot := false, false
	for _, name := range append(slices.Clone(claudeSources), copilotSource) {
		f, ok := root[name]
		if !ok || shared && f.ResolvedPath() == agents.ResolvedPath() || !e.holdsOwnText(s, f) {
			continue
		}
		names = append(names, name)
		distinct[f.ResolvedPath()] = true
		claude = claude || name != copilotSource
		copilot = copilot || name == copilotSource
	}
	switch {
	case shared && len(names) > 0:
		return besideText(names)
	case !shared && claude && copilot && len(distinct) > 1:
		return joinNames(names) + " are separate files to keep in step: move their text into one " + agentsFileName + ", then remove them."
	}
	return ""
}

// holdsOwnText reports whether the file may be read and holds more than a
// pointer to AGENTS.md. A file that was cut may hold anything.
func (e *evaluation) holdsOwnText(s *evalScope, f File) bool {
	text, cut, readable := e.textCut(s, f)
	return readable && (cut || !onlyPointsToAgents(path.Dir(f.Name), text))
}

// onlyPointsToAgents reports whether text, of a file in dir of a repository, is
// at most maxPointerBytes long and holds, besides headings and comments, only
// paragraphs that each import or link to the AGENTS.md at the root.
func onlyPointsToAgents(dir, text string) bool {
	if len(text) > maxPointerBytes {
		return false
	}
	text = htmlComment.ReplaceAllString(strings.TrimPrefix(text, byteOrderMark), "")
	found, ok := paragraphs(text)
	return ok && len(found) > 0 && !slices.ContainsFunc(found, func(paragraph string) bool {
		return !leadsToAgents(dir, paragraph)
	})
}

// paragraphs lists the paragraphs of text, each on one line, without its
// headings. A list item or a table row is one of its own, and so is a line that
// starts with an import. ok is false for a text with a fence or an indented
// line, which may be code.
func paragraphs(text string) (found []string, ok bool) {
	// open reports that the next line continues the last paragraph.
	open := false
	for line := range strings.SplitSeq(text, "\n") {
		if strings.TrimSpace(line) == "" || heading.MatchString(line) {
			open = false
			continue
		}
		if indentColumn(line) >= codeIndent || fenceOpener.MatchString(line) {
			return nil, false
		}
		line = strings.TrimSpace(line)
		imports := startsWithImport(line)
		if open && !imports && !blockStart.MatchString(line) {
			found[len(found)-1] += " " + line
			continue
		}
		found = append(found, line)
		open = !imports
	}
	return found, true
}

// startsWithImport reports whether line, without blanks around it, has an
// import for its first word.
func startsWithImport(line string) bool {
	at := importPattern.FindStringIndex(line)
	return at != nil && at[0] == 0
}

// leadsToAgents reports whether line, as written in a file in dir, has an
// import of, or a Markdown link to, the AGENTS.md at the root. One in a code
// span or a fence is neither.
func leadsToAgents(dir, line string) bool {
	return slices.ContainsFunc(lineTargets(proseLines(line)[0]), func(target string) bool {
		target, _, _ = strings.Cut(target, "#")
		return !path.IsAbs(target) && path.Join(dir, target) == agentsFileName
	})
}

// lineTargets lists what the Markdown links and imports of a line lead to.
func lineTargets(line string) []string {
	var targets []string
	for _, match := range markdownLink.FindAllStringSubmatch(line, -1) {
		targets = append(targets, match[1])
	}
	for _, match := range importPattern.FindAllStringSubmatch(line, -1) {
		targets = append(targets, refOf(withoutMarkup(match[1]), tailMarks))
	}
	return targets
}

func besideText(names []string) string {
	verb, held, them := " is", "it holds", "it"
	if len(names) > 1 {
		verb, held, them = " are", "they hold", "them"
	}
	return joinNames(names) + verb + " beside " + agentsFileName + ", which should be the only one: move what " +
		held + " into " + agentsFileName + ", then remove " + them + "."
}

// joinNames joins names as a sentence names them.
func joinNames(names []string) string {
	last := len(names) - 1
	if last == 0 {
		return names[0]
	}
	return strings.Join(names[:last], ", ") + " and " + names[last]
}
