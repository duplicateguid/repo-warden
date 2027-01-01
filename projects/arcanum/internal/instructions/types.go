// Package instructions finds the instruction files that Claude Code and GitHub
// Copilot read, at user level and in each repository, and describes when each
// one is loaded.
//
// Entry points: Discover, DefaultOptions, Evaluate.
//
// # Claude Code
//
// The load rules follow https://code.claude.com/docs/en/memory:
//
//   - ~/.claude/CLAUDE.md and ~/.claude/rules/**/*.md load in every session.
//     A rule with a "paths" frontmatter field (a list or a comma-separated
//     string) loads only for matching files; frontmatter that does not parse
//     is ignored.
//   - CLAUDE.md, .claude/CLAUDE.md, CLAUDE.local.md and .claude/rules of the
//     directory a session starts in load at launch. Those of a subdirectory
//     load when a file there is read.
//   - "@path" imports are expanded at launch with the importing file, relative
//     to it, to a depth of four. Code spans and fenced blocks are skipped.
//   - AGENTS.md (and .claude/AGENTS.md) is read by default only when there is
//     no CLAUDE.md, .claude/CLAUDE.md or CLAUDE.local.md in the working
//     directory or above it, or when a CLAUDE.md imports or links to it. The
//     "Project instructions" setting can change this; only the default is
//     modelled.
//
// # GitHub Copilot CLI
//
// The load rules follow
// https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/add-custom-instructions:
//
//   - $HOME/.copilot (or $COPILOT_HOME) holds copilot-instructions.md and
//     instructions/**/*.instructions.md.
//   - A repository's .github/copilot-instructions.md,
//     .github/instructions/**/*.instructions.md, AGENTS.md, CLAUDE.md and
//     .claude/CLAUDE.md are read. It does not list CLAUDE.local.md or
//     .claude/rules.
//   - "@path" imports are expanded in copilot-instructions.md, AGENTS.md and
//     CLAUDE.md, for relative paths that stay inside the repository or the
//     custom instructions directory.
//   - An *.instructions.md file is included only when its "applyTo" pattern
//     matches a file being worked on. A pattern of "**" matches any file, so
//     such a file is counted as always loaded.
package instructions

import "time"

// Tool is a coding agent that reads instruction files.
type Tool string

// The tools whose files are listed.
const (
	ToolClaude  Tool = "claude"
	ToolCopilot Tool = "copilot"
)

// Loads says when a tool reads a file.
type Loads string

// The ways a file is loaded.
const (
	LoadsAlways Loads = "always"
	LoadsPaths  Loads = "paths"
	LoadsImport Loads = "import"
	LoadsLocal  Loads = "local"
)

// Kind is what a finding is about.
type Kind string

// The kinds of finding.
const (
	KindMissing   Kind = "missing"
	KindWrongTool Kind = "wrong_tool"
	KindBroken    Kind = "broken"
	KindDrift     Kind = "drift"
	KindWeight    Kind = "weight"
	KindRisk      Kind = "risk"
)

// File is one instruction file.
type File struct {
	// ID is a hash of the absolute path, and the only handle the API accepts.
	ID    string `json:"id"`
	Tools []Tool `json:"tools"`
	// RepoID is the repository whose directory the file is in, and empty for
	// any other file, which is the user's.
	RepoID string `json:"repoId"`
	Name   string `json:"name"`
	Dir    string `json:"dir"`
	Loads  Loads  `json:"loads"`
	// Patterns are the globs when Loads is "paths", relative to BaseDir in the
	// repository, or for a user-level rule to the session's directory.
	Patterns   []string  `json:"patterns"`
	Bytes      int64     `json:"bytes"`
	Tokens     int       `json:"tokens"`
	ModifiedAt time.Time `json:"modifiedAt"`
	// LinkTarget is set when the file is a symlink, or is reached through one:
	// it is the file an edit really changes, with "~" for the home, to be shown.
	LinkTarget string `json:"linkTarget"`
	// RealRepoID is the tracked repository whose checkout an edit changes, when it
	// is another one than RepoID: a file of the user's own has one where it, or the
	// directory it is in, is a link into a repository. It is empty otherwise.
	RealRepoID string `json:"realRepoId,omitempty"`

	path     string
	resolved string
	regular  bool
	readable bool
	baseDir  string
	// reviewOnly reports that only Copilot code review reads the file.
	reviewOnly bool
	start      []Tool
	imports    []Import
	// userStart are the tools whose sessions start with the file in every
	// directory, by way of the user's own files, whoever owns it.
	userStart []Tool
	// unowned reports that the file's owner does not reach it: it is listed
	// because the files of another one import it.
	unowned bool
}

// Import is one "@path" reference in a file.
type Import struct {
	// Ref is the text after the "@".
	Ref string
	// Path is the absolute path it names.
	Path string
	// Exists reports whether a regular file is there.
	Exists bool

	// dir reports that a directory is there.
	dir bool
}

// Repo is what one repository has.
type Repo struct {
	RepoID string `json:"repoId"`
	// FileIDs are the files of the repository that it reaches itself. One that
	// it imports from elsewhere is not among them, and neither is one of its
	// own that only others import.
	FileIDs []string `json:"fileIds"`
	// Sessions30d counts Claude transcripts changed in the last 30 days.
	Sessions30d int `json:"sessions30d"`
	// Tokens estimates what a session there starts with, user files and
	// imports from elsewhere included.
	Tokens map[Tool]int `json:"tokens"`

	// Partial reports that the repository was not looked through in full: a
	// limit, its budget of work or the time for the whole report ended the
	// listing or a rule. It may hold files that are not listed, and lack
	// findings; the rules that would report something missing say nothing.
	Partial bool `json:"partial"`

	path       string
	automation bool
}

// Finding is one thing wrong with a file or a repository.
type Finding struct {
	ID     string `json:"id"`
	Kind   Kind   `json:"kind"`
	FileID string `json:"fileId"`
	RepoID string `json:"repoId"`
	Text   string `json:"text"`
	// Tool is the only tool the finding concerns, and empty when it holds for
	// either.
	Tool Tool `json:"tool" ts:"InstructionTool | ''"`
}

// ToolHome is a tool's user-level directory.
type ToolHome struct {
	Found bool `json:"found"`
	// Dir is the directory as shown to the user, with "~" for the home.
	Dir string `json:"dir"`
}

// Report is the inventory and its findings.
type Report struct {
	CheckedAt time.Time         `json:"checkedAt"`
	Homes     map[Tool]ToolHome `json:"homes"`
	// ActiveTool is the agent that Arcanum is set to use, or the only tool
	// whose home was found if that one's was not.
	ActiveTool Tool `json:"activeTool"`
	// AlwaysLoadedTokens estimates, for each tool, the user-level text its
	// sessions start with, a file reached by two names counted once.
	AlwaysLoadedTokens map[Tool]int `json:"alwaysLoadedTokens"`
	// WeightBudgetTokens is the budget that the Weight rule held that text
	// against: instructions.weight_budget_tokens.
	WeightBudgetTokens int       `json:"weightBudgetTokens"`
	Files              []File    `json:"files"`
	Repos              []Repo    `json:"repos"`
	Findings           []Finding `json:"findings"`
	// UserPartial is Repo.Partial for the user's own files.
	UserPartial bool `json:"userPartial"`

	// scopeViews is how each repository, or the user for an empty ID, reaches the
	// files, those of others included.
	scopeViews map[string]views
}
