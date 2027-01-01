package proposal

import (
	"path/filepath"
	"slices"
	"strings"

	"udit.ca/arcanum/internal/instructions"
)

const (
	gitName        = ".git"
	claudeDirName  = ".claude"
	copilotDirName = ".copilot"
	githubDirName  = ".github"
	agentsDirName  = ".agents"

	agentsFileName  = "AGENTS.md"
	claudeFileName  = "CLAUDE.md"
	localFileName   = "CLAUDE.local.md"
	copilotFileName = "copilot-instructions.md"
	rulesDirName    = "rules"
	ruleSuffix      = ".md"
)

// The names below are in lower case, and compared so: some file systems ignore
// case. A directory whose name starts with a dot and is none of agentDirs belongs
// to some other program: only what is in a loadedDirs of it, or has the name of an
// instruction file, is one there.
var (
	// agentDirs are the directories in which coding agents keep their
	// configuration. In one, only a text file directly in it or anything below
	// loadedDirs is an instruction file.
	agentDirs = []string{
		claudeDirName, copilotDirName, githubDirName, agentsDirName, ".codex", ".cursor", ".gemini",
	}
	loadedDirs = []string{rulesDirName, "instructions"}
	// otherDirs hold what agents load as something else than instructions, as in
	// the repository of a plugin. Only a file with one of the names of
	// instruction files is one there.
	otherDirs = []string{"skills", "agents", "commands", "hooks", "memory"}
	// otherNames are never instruction files.
	otherNames = []string{"skill.md", "memory.md"}

	instructionNames  = []string{"agents.md", "claude.md", "claude.local.md", copilotFileName}
	instructionSuffix = ".instructions.md"
)

// isInstructionPath reports whether the path rel, below the root of a repository
// or starting with the name of a tool's directory, can be an instruction file
// (W-1). That a file is in the report is not enough: an import can name any file.
// It has to be one both by its name as it is and by what that can be taken for. For
// what is on the disk, rel has the names from diskName.
func isInstructionPath(rel string) bool {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	return isInstruction(mapped(parts, strings.ToLower)) && isInstruction(mapped(parts, foldName))
}

func mapped(parts []string, change func(string) string) []string {
	changed := make([]string, len(parts))
	for i, part := range parts {
		changed[i] = change(part)
	}
	return changed
}

// isInstruction is isInstructionPath for the parts of a path in lower case.
func isInstruction(parts []string) bool {
	dirs, base := parts[:len(parts)-1], parts[len(parts)-1]
	if slices.Contains(parts, gitName) || slices.Contains(otherNames, base) || !instructions.IsTextName(base) {
		return false
	}
	inAgentDir := false
	for i := 0; i < len(dirs); i++ {
		switch {
		case slices.Contains(agentDirs, dirs[i]):
			inAgentDir = true
			if i++; i < len(dirs) && !slices.Contains(loadedDirs, dirs[i]) {
				return false
			}
		case !inAgentDir && isForeignDir(dirs[i:]) && !hasInstructionName(base):
			return false
		}
	}
	return true
}

// isForeignDir reports whether the first of dirs, which is in no agent's
// directory, holds something else than instructions.
func isForeignDir(dirs []string) bool {
	if slices.Contains(otherDirs, dirs[0]) {
		return true
	}
	return strings.HasPrefix(dirs[0], ".") && (len(dirs) == 1 || !slices.Contains(loadedDirs, dirs[1]))
}

func hasInstructionName(base string) bool {
	return slices.Contains(instructionNames, base) || strings.HasSuffix(base, instructionSuffix)
}

// below returns path relative to root, if it is strictly inside it.
func below(root, path string) (string, bool) {
	if root == "" || path == "" {
		return "", false
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return "", false
	}
	return rel, true
}

// inGit reports whether a part of path is ".git", or can be taken for it.
func inGit(path string) bool {
	return slices.ContainsFunc(strings.Split(filepath.ToSlash(path), "/"), func(part string) bool {
		return foldName(part) == gitName
	})
}
