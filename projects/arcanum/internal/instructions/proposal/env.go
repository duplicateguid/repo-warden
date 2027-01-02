package proposal

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"udit.ca/arcanum/internal/instructions"
)

// Env is what the files of a proposal are found and checked with. The caller
// makes one for each call, from the report it has then.
type Env struct {
	// Report is the current report: only its files can be changed, and only its
	// repositories are tracked.
	Report instructions.Report
	// Home is the user's home directory, for showing paths.
	Home string
	// ToolDirs are the tools' user directories, from Options.ToolDirs.
	ToolDirs map[instructions.Tool]string
	// Hold runs change while the repository tracked at repoPath is held against
	// every other change to it (W-6), or fails without running it.
	Hold func(repoPath string, change func() error) error
	// Rebuild asks for a new report, without waiting for it. It is called after
	// something was written.
	Rebuild func()
}

func (e Env) rebuild() {
	if e.Rebuild != nil {
		e.Rebuild()
	}
}

// Display shortens a path in the home directory to start with "~".
func (e Env) Display(path string) string {
	if rel, ok := below(e.Home, path); ok {
		return "~/" + filepath.ToSlash(rel)
	}
	return path
}

// checkout is a tracked repository.
type checkout struct {
	id string
	// path is where it is tracked, and root that with links followed.
	path, root string
}

// toolDir is a tool's user directory.
type toolDir struct {
	// name is what it is called by default, whatever it is called here.
	name       string
	path, root string
}

// area is what the files of one call are checked against, with the links on the
// way to the directories the user configured followed.
type area struct {
	env       Env
	checkouts []checkout
	tools     []toolDir
	// targets are those of linkedTargets, once targetsRead.
	targets     []string
	targetsRead bool
	// projects are those of projectReach, by the root of the repository.
	projects map[string]projectReach
}

func (e Env) area() *area {
	a := &area{env: e}
	parents := map[string]string{}
	for _, repo := range e.Report.Repos {
		if root, ok := resolvedRoot(repo.Path(), parents); ok {
			a.checkouts = append(a.checkouts, checkout{repo.RepoID, filepath.Clean(repo.Path()), root})
		}
	}
	for _, tool := range []struct {
		tool instructions.Tool
		name string
	}{{instructions.ToolClaude, claudeDirName}, {instructions.ToolCopilot, copilotDirName}} {
		path := e.ToolDirs[tool.tool]
		if root, ok := resolvedRoot(path, parents); ok {
			a.tools = append(a.tools, toolDir{tool.name, filepath.Clean(path), root})
		}
	}
	return a
}

// resolvedRoot follows the links on the way to a repository or tool's directory.
// One that is not there, or that is in a .git, is not one that may be written in.
// The root has the names that the disk has, as the paths below it do. parents keeps
// where the directories above the roots are, which many have in common.
func resolvedRoot(path string, parents map[string]string) (string, bool) {
	if !filepath.IsAbs(path) {
		return "", false
	}
	path = filepath.Clean(path)
	dir := filepath.Dir(path)
	parent, known := parents[dir]
	if !known {
		var err error
		if parent, _, err = follow(separator, strings.TrimPrefix(dir, separator)); err != nil {
			return "", false
		}
		parents[dir] = parent
	}
	root, _, err := follow(parent, strings.TrimPrefix(path[len(dir):], separator))
	if err != nil || inGit(root) {
		return "", false
	}
	_, err = lstat(root)
	return root, err == nil
}

// checkoutOf is the innermost tracked repository that holds the path real, which
// has no links in it.
func (a *area) checkoutOf(real string) (found checkout, ok bool) {
	for _, c := range a.checkouts {
		if _, in := below(c.root, real); in && len(c.root) > len(found.root) {
			found, ok = c, true
		}
	}
	return found, ok
}

// toolDirOf is the tool's directory that holds the path real.
func (a *area) toolDirOf(real string) (found toolDir, ok bool) {
	i := slices.IndexFunc(a.tools, func(t toolDir) bool {
		_, in := below(t.root, real)
		return in
	})
	if i < 0 {
		return toolDir{}, false
	}
	return a.tools[i], true
}

func (a *area) repo(id string) (checkout, error) {
	i := slices.IndexFunc(a.checkouts, func(c checkout) bool { return c.id == id })
	if i < 0 {
		return checkout{}, refused("the repository is not tracked any more")
	}
	return a.checkouts[i], nil
}

func (a *area) tool(name string) (toolDir, error) {
	i := slices.IndexFunc(a.tools, func(t toolDir) bool { return t.name == name })
	if i < 0 {
		return toolDir{}, refused("there is no %s directory", name)
	}
	return a.tools[i], nil
}

// placePath is the path of a new file at the change's place.
func (a *area) placePath(repoID string, c *Change) (string, error) {
	switch c.Place {
	case PlaceRepoAgents:
		repo, err := a.repo(repoID)
		return filepath.Join(repo.path, agentsFileName), err
	case PlaceClaudeMemory:
		dir, err := a.tool(claudeDirName)
		return filepath.Join(dir.path, claudeFileName), err
	case PlaceClaudeRule:
		dir, err := a.tool(claudeDirName)
		return filepath.Join(dir.path, rulesDirName, c.RuleName+ruleSuffix), err
	case PlaceCopilotInstructions:
		dir, err := a.tool(copilotDirName)
		return filepath.Join(dir.path, copilotFileName), err
	}
	return "", invalid("unknown place %q", c.Place)
}

// pathOf is where the change's file is named, from the report or from its place.
func (a *area) pathOf(repoID string, c *Change) (string, error) {
	if c.Place != "" {
		return a.placePath(repoID, c)
	}
	file, ok := a.env.Report.File(c.FileID)
	switch {
	case !ok:
		return "", refused("the file is not in the report")
	case file.RepoID != repoID:
		return "", refused("%s belongs elsewhere", a.env.Display(file.Path()))
	case !file.Readable():
		return "", refused("%s cannot be read", a.env.Display(file.Path()))
	}
	return file.Path(), nil
}

// errUntold reports, with ErrRefused, a file that is refused only because the disk
// could not be looked at for it. That can pass by itself.
var errUntold = errors.New("it cannot be told")

func untold(format string, args ...any) error {
	return fmt.Errorf("%w: %w %s", ErrRefused, errUntold, fmt.Sprintf(format, args...))
}

func refused(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrRefused, fmt.Sprintf(format, args...))
}
