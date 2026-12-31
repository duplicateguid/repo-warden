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
	// changesDir matches a command that leaves the directory it started in: cd,
	// and pushd or popd, which move the shell's directory in the same way.
	changesDir = regexp.MustCompile(`(?:^|[\s;&|(])(?:cd|pushd|popd)(?:\s|$)`)
	// blockFence is a line that may open or close a fenced block: its marker and
	// what follows it.
	blockFence = regexp.MustCompile("^\\s*(`{3,}|~{3,})(.*)$")
	// shellTags are the tags of a fenced block whose lines are commands; a block
	// without a tag may be one too.
	shellTags = map[string]bool{
		"": true, "sh": true, "shell": true, "bash": true, "zsh": true, "fish": true, "console": true,
		"terminal": true, "shellscript": true, "shellsession": true, "shell-session": true, "sh-session": true,
		"powershell": true, "pwsh": true, "ps1": true, "cmd": true, "bat": true,
	}
)

// codeBlock is the fenced block that a line of a Markdown text is in.
type codeBlock struct {
	// marker is what opened the block, and empty outside one.
	marker string
	// skip reports that the rest of the block is not read: it is not of
	// commands, or one of them has changed directory.
	skip bool
}

// turns opens or closes a block if the line is the fence that does it. A block
// is closed only by its own character, at least as many times as opened it, so
// that a block quoted inside another one does not end it.
func (b *codeBlock) turns(line string) bool {
	match := blockFence.FindStringSubmatch(line)
	if match == nil {
		return false
	}
	marker, info := match[1], strings.TrimSpace(match[2])
	if b.marker == "" {
		// "```x```" is a code span, not a fence.
		if marker[0] == '`' && strings.ContainsRune(info, '`') {
			return false
		}
		b.marker, b.skip = marker, !shellTags[fenceTag(info)]
		return true
	}
	if info != "" || !strings.HasPrefix(marker, b.marker) {
		return false
	}
	b.marker = ""
	return true
}

// fenceTag is the language that the text after a fence names, as in "sh",
// "{.sh}" or "bash title".
func fenceTag(info string) string {
	words := strings.FieldsFunc(info, func(r rune) bool { return strings.ContainsRune(" \t{},", r) })
	if len(words) == 0 {
		return ""
	}
	return strings.ToLower(strings.TrimPrefix(words[0], "."))
}

// reads reports whether a line of the block is a command to look for tasks in.
// After a change of directory, on that line or later, the tasks may be another
// Taskfile's.
func (b *codeBlock) reads(line string) bool {
	b.skip = b.skip || changesDir.MatchString(line)
	return !b.skip
}

// codeChunks returns the code of a Markdown text that may run a task: the lines
// of fenced blocks of commands, up to a change of directory, and each code span
// outside fenced blocks that does not change directory.
func codeChunks(text string) []string {
	var chunks []string
	var block codeBlock
	for _, line := range strings.Split(text, "\n") {
		switch {
		case block.turns(line):
		case block.marker != "":
			if block.reads(line) {
				chunks = append(chunks, line)
			}
		default:
			chunks = append(chunks, spansHere(line)...)
		}
	}
	return chunks
}

// spansHere returns the code spans of a line that stay in their directory.
func spansHere(line string) []string {
	var spans []string
	for _, span := range codeSpan.FindAllString(line, -1) {
		if code := strings.Trim(span, "`"); !changesDir.MatchString(code) {
			spans = append(spans, code)
		}
	}
	return spans
}

// namedTasks lists the tasks the code in text runs, each once. A name over
// maxTaskNameBytes is left out.
func namedTasks(text string) []string {
	var names []string
	seen := map[string]bool{}
	for _, chunk := range codeChunks(text) {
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
