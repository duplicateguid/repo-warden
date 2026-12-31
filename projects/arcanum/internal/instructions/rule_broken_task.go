package instructions

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

const maxIncludeDepth = 5

var (
	// taskNames are the files "task" looks for in a directory.
	taskNames = []string{
		"Taskfile.yml", "taskfile.yml", "Taskfile.yaml", "taskfile.yaml",
		"Taskfile.dist.yml", "taskfile.dist.yml", "Taskfile.dist.yaml", "taskfile.dist.yaml",
	}
	// taskCommand matches "task <name>" where a command starts.
	taskCommand = regexp.MustCompile(`(?:^\s*(?:\$\s+)?|&&\s*|\|\|\s*|;\s*)task[ \t]+([A-Za-z0-9_:][A-Za-z0-9_.:-]*)(?:[ \t;&|)]|$)`)
	// changesDir matches a command that leaves the directory it started in.
	changesDir = regexp.MustCompile(`(?:^|[\s;&|(])cd\s`)
)

// taskSet is the tasks some Taskfiles define.
type taskSet struct {
	names map[string]bool
	// wildcards are the names with a "*" in them.
	wildcards []string
	// unknown are the namespaces whose tasks could not be listed; "" is every
	// name.
	unknown []string
}

func (s *taskSet) add(name string) {
	if strings.Contains(name, "*") {
		s.wildcards = append(s.wildcards, name)
	}
	s.names[name] = true
}

func (s *taskSet) has(name string) bool {
	name = strings.TrimPrefix(name, ":")
	if s.names[name] {
		return true
	}
	if slices.ContainsFunc(s.unknown, func(prefix string) bool { return strings.HasPrefix(name, prefix) }) {
		return true
	}
	return slices.ContainsFunc(s.wildcards, func(wildcard string) bool {
		expr := "^" + strings.ReplaceAll(regexp.QuoteMeta(wildcard), `\*`, ".*") + "$"
		matched, err := regexp.MatchString(expr, name)
		return err == nil && matched
	})
}

type taskfile struct {
	Tasks    map[string]yaml.Node `yaml:"tasks"`
	Includes map[string]yaml.Node `yaml:"includes"`
}

type taskInclude struct {
	Taskfile string   `yaml:"taskfile"`
	Flatten  bool     `yaml:"flatten"`
	Aliases  []string `yaml:"aliases"`
}

// taskLookup reads the Taskfiles of each directory once.
type taskLookup map[string]*taskSet

func newTaskLookup() taskLookup { return taskLookup{} }

// at returns the tasks that can be run from dir in the repository at root, which
// include those of the directories above it, or nil if there is no Taskfile.
func (l taskLookup) at(ctx context.Context, root, dir string) *taskSet {
	if set, ok := l[dir]; ok {
		return set
	}
	set := &taskSet{names: map[string]bool{}}
	found := false
	for at := dir; ; at = filepath.Dir(at) {
		if file := taskfileIn(at); file != "" {
			found = true
			set.load(ctx, file, "", 0)
		}
		if _, ok := within(root, filepath.Dir(at)); !ok || at == root {
			break
		}
	}
	if !found {
		set = nil
	}
	l[dir] = set
	return set
}

func taskfileIn(dir string) string {
	for _, name := range taskNames {
		if p := filepath.Join(dir, name); present(p) {
			return p
		}
	}
	return ""
}

// load adds the tasks of the Taskfile at file under the namespace prefix.
func (s *taskSet) load(ctx context.Context, file, prefix string, depth int) {
	data, truncated, err := readCapped(file)
	var parsed taskfile
	if ctx.Err() != nil || err != nil || truncated || depth > maxIncludeDepth || yaml.Unmarshal(data, &parsed) != nil {
		s.unknown = append(s.unknown, prefix)
		return
	}
	for name, node := range parsed.Tasks {
		s.add(prefix + name)
		var task struct {
			Aliases []string `yaml:"aliases"`
		}
		// A task written as a command or a list of them has no aliases.
		if node.Decode(&task) == nil {
			for _, alias := range task.Aliases {
				s.add(prefix + alias)
			}
		}
	}
	for namespace, node := range parsed.Includes {
		s.include(ctx, filepath.Dir(file), prefix, namespace, node, depth)
	}
}

func (s *taskSet) include(ctx context.Context, dir, prefix, namespace string, node yaml.Node, depth int) {
	var inc taskInclude
	var err error
	if node.Kind == yaml.ScalarNode {
		inc.Taskfile = node.Value
	} else {
		err = node.Decode(&inc)
	}
	prefixes := []string{}
	for _, name := range append([]string{namespace}, inc.Aliases...) {
		if inc.Flatten {
			prefixes = append(prefixes, prefix)
			break
		}
		prefixes = append(prefixes, prefix+name+":")
	}
	file := includedFile(dir, inc.Taskfile)
	for _, p := range prefixes {
		if err != nil || file == "" {
			s.unknown = append(s.unknown, p)
			continue
		}
		s.add(strings.TrimSuffix(p, ":"))
		s.load(ctx, file, p, depth+1)
	}
}

// includedFile is the local Taskfile an include names, or empty for one that
// cannot be found: remote, templated or absent.
func includedFile(dir, ref string) string {
	if ref == "" || strings.Contains(ref, "{{") || strings.Contains(ref, "://") {
		return ""
	}
	if !filepath.IsAbs(ref) {
		ref = filepath.Join(dir, ref)
	}
	if isDir(ref) {
		return taskfileIn(ref)
	}
	if !present(ref) {
		return ""
	}
	return ref
}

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
// directory is left out, since its tasks may be another Taskfile's.
func namedTasks(text string) []string {
	var names []string
	seen := map[string]bool{}
	for _, chunk := range codeChunks(text) {
		if changesDir.MatchString(chunk) {
			continue
		}
		for _, match := range taskCommand.FindAllStringSubmatch(chunk, -1) {
			name := strings.TrimRight(match[1], ".:")
			if name != "" && !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}
	return names
}

// undefinedTasks reports the tasks a file names that no Taskfile of its
// repository defines. A repository without one gives nothing.
func undefinedTasks(ctx context.Context, f File, root string, lookup taskLookup) []Finding {
	text, ok := readText(f)
	if !ok {
		return nil
	}
	names := namedTasks(text)
	if len(names) == 0 {
		return nil
	}
	dir := filepath.Dir(f.Path())
	if f.BaseDir() != "" {
		dir = filepath.Join(root, filepath.FromSlash(path.Clean(f.BaseDir())))
	}
	tasks := lookup.at(ctx, filepath.Clean(root), dir)
	if tasks == nil {
		return nil
	}
	var findings []Finding
	for _, name := range names {
		if ctx.Err() != nil {
			break
		}
		if tasks.has(name) {
			continue
		}
		message := fmt.Sprintf("%s names \"task %s\", which the Taskfile does not define.", shownName(f), name)
		findings = append(findings, fileFinding(KindBroken, f, "task:"+name, message))
	}
	return findings
}
