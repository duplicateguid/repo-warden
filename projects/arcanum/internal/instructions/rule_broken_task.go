package instructions

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

const maxTaskNameBytes = 128

var (
	// taskCommand matches "task <name>" where a command starts.
	taskCommand = regexp.MustCompile(`(?:^\s*(?:\$\s+)?|&&\s*|\|\|\s*|;\s*)task[ \t]+([A-Za-z0-9_:][A-Za-z0-9_.:-]*)(?:[ \t;&|)]|$)`)
	// changesDir matches a command that leaves the directory it started in.
	changesDir = regexp.MustCompile(`(?:^|[\s;&|(])cd\s`)
)

// codeChunks returns the code of a Markdown text: each line of a fenced block,
// and each code span outside them.
func codeChunks(text string) []string {
	var chunks []string
	fence := ""
	for _, line := range strings.Split(text, "\n") {
		if match := fencePattern.FindStringSubmatch(line); match != nil {
			switch fence {
			case "":
				fence = match[1]
			case match[1]:
				fence = ""
			}
			continue
		}
		if fence != "" {
			chunks = append(chunks, line)
			continue
		}
		for _, span := range codeSpan.FindAllString(line, -1) {
			chunks = append(chunks, strings.Trim(span, "`"))
		}
	}
	return chunks
}

// namedTasks lists the tasks the code in text runs, each once. Code that changes
// directory is left out, since its tasks may be another Taskfile's, and so is a
// name over maxTaskNameBytes.
func namedTasks(text string) []string {
	var names []string
	seen := map[string]bool{}
	for _, chunk := range codeChunks(text) {
		if changesDir.MatchString(chunk) {
			continue
		}
		for _, match := range taskCommand.FindAllStringSubmatch(chunk, -1) {
			name := strings.TrimRight(match[1], ".:")
			if name != "" && len(name) <= maxTaskNameBytes && !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}
	return names
}

// taskDir is the directory whose Taskfiles a file's commands run with.
func taskDir(f File, root string) string {
	if f.BaseDir() != "" {
		return filepath.Join(root, filepath.FromSlash(path.Clean(f.BaseDir())))
	}
	return filepath.Dir(f.Path())
}

// undefinedTasks adds the tasks a file names that no Taskfile of its
// repository, which is at root, defines. A repository without one gives
// nothing, and the file is then not read.
func (e *evaluation) undefinedTasks(found *findings, f File, root string) {
	s := found.s
	chain := s.tasks.chain(filepath.Clean(root), taskDir(f, root))
	if len(chain) == 0 {
		return
	}
	text, ok := e.text(s, f)
	if !ok || !s.m.spend(taskScanCost*len(text)) {
		return
	}
	for _, name := range namedTasks(text) {
		if e.ctx.Err() != nil {
			return
		}
		defined, told := s.tasks.defines(chain, name)
		if !told {
			return
		}
		if defined {
			continue
		}
		message := fmt.Sprintf("%s names \"task %s\", which the Taskfile does not define.", shownName(f), name)
		if !found.add(KindBroken, f, "task:"+name, message) {
			return
		}
	}
}
