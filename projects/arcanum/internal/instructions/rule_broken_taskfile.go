package instructions

import (
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	maxIncludeDepth = 5

	tasksField    = "tasks"
	includesField = "includes"
	aliasesField  = "aliases"
	taskfileField = "taskfile"
	flattenField  = "flatten"
	yamlTrue      = "true"
	namespaceEnd  = ":"
	wildcardMark  = "*"
	// lookupCost is what looking a name up in one Taskfile costs besides the
	// bytes that are compared.
	lookupCost = 4
	// aliasCost is what one alias of a task or an include costs to read.
	aliasCost = 4
	// chainShare is how many bytes of a directory's path cost a unit when its
	// chain of Taskfiles is put together, and chainEntryBytes the memory one
	// Taskfile takes in a chain.
	chainShare      = 8
	chainEntryBytes = 16
	// maxIncludeAliases is how many other namespaces of an include are read.
	maxIncludeAliases = 32
)

// taskNames are the files "task" looks for in a directory.
var taskNames = []string{
	"Taskfile.yml", "taskfile.yml", "Taskfile.yaml", "taskfile.yaml",
	"Taskfile.dist.yml", "taskfile.dist.yml", "Taskfile.dist.yaml", "taskfile.dist.yaml",
}

// taskDefs is what one Taskfile defines. The tasks of the files it includes are
// not copied into it under their namespaces: a lookup goes to them instead, so
// that a Taskfile takes no more memory than its own text.
type taskDefs struct {
	names map[string]bool
	// wildcards are the names with a "*" in them.
	wildcards []string
	includes  []taskInclude
	// unknown reports a Taskfile that could not be read in full: it may define
	// any name.
	unknown bool
}

// taskInclude is one entry of a Taskfile's includes.
type taskInclude struct {
	// namespaces are the names the included tasks are reached under; none for
	// one that is flattened into the including file.
	namespaces []string
	// file is the included Taskfile, or empty for one that cannot be found:
	// remote, templated, absent or outside the repository.
	file string
}

var unknownTasks = &taskDefs{unknown: true}

// taskLookup reads each Taskfile of one repository once, and finds the one of
// each directory once.
type taskLookup struct {
	// tree knows the repository's root with its links followed. Only Taskfiles
	// inside it are read.
	tree *repoTree
	// scope pays for looking for the Taskfiles, for reading them and for
	// looking names up in them.
	scope *evalScope
	files map[string]*taskDefs
	// inDir is the Taskfile of a directory, or empty, and chains the Taskfiles
	// of a directory and of those above it.
	inDir  map[string]string
	chains map[string][]string
}

func newTaskLookup(s *evalScope, tree *repoTree) *taskLookup {
	return &taskLookup{tree: tree, scope: s, files: map[string]*taskDefs{}, inDir: map[string]string{}, chains: map[string][]string{}}
}

// chain lists the Taskfiles whose tasks can be run from dir in the repository
// at root: its own and those of the directories above it. The chain of each
// directory is put together once, from that of the one above, and is nil once
// the budget is used up.
func (l *taskLookup) chain(root, dir string) []string {
	if files, ok := l.chains[dir]; ok {
		return files
	}
	// The path is gone through to find the directory above, and to tell
	// whether that is in the repository.
	if !l.scope.m.spend(partCost + len(dir)/chainShare) {
		return nil
	}
	var files []string
	if file := l.taskfileIn(dir); file != "" {
		files = []string{file}
	}
	if above := filepath.Dir(dir); dir != root {
		if _, inside := within(root, above); inside {
			files = append(files, l.chain(root, above)...)
		}
	}
	if l.scope.m.over() || !l.scope.m.keep(len(dir)+chainEntryBytes*len(files)) {
		return nil
	}
	l.chains[dir] = files
	return files
}

func (l *taskLookup) taskfileIn(dir string) string {
	if file, ok := l.inDir[dir]; ok {
		return file
	}
	file := ""
	for _, name := range taskNames {
		if p := filepath.Join(dir, name); l.scope.w.presentIn(l.tree.resolved(), p) {
			file = p
			break
		}
	}
	if !l.scope.m.over() && l.scope.m.keep(len(dir)+len(file)) {
		l.inDir[dir] = file
	}
	return file
}

// defines reports whether one of the Taskfiles defines the task. told is false
// once the budget is used up, when that cannot be told.
func (l *taskLookup) defines(chain []string, name string) (defined, told bool) {
	name = strings.TrimPrefix(name, namespaceEnd)
	for _, file := range chain {
		if defined, told = l.definedIn(file, name, 0); defined || !told {
			return defined, told
		}
	}
	return false, true
}

// definedIn reports whether the Taskfile at file, or one it includes, defines
// the task. A file that cannot be read in full defines any.
func (l *taskLookup) definedIn(file, name string, depth int) (defined, told bool) {
	m := l.scope.m
	if !m.spend(lookupCost) {
		return false, false
	}
	if file == "" || depth > maxIncludeDepth {
		return true, true
	}
	defs := l.load(file)
	if m.over() {
		return false, false
	}
	if defs.unknown || defs.names[name] {
		return true, true
	}
	if defined, told = defs.matchesWildcard(m, name); defined || !told {
		return defined, told
	}
	for _, inc := range defs.includes {
		if defined, told = l.definedThrough(inc, name, depth); defined || !told {
			return defined, told
		}
	}
	return false, true
}

// definedThrough reports whether the include gives the task: as a namespace
// itself, or as a task of the included file under it.
func (l *taskLookup) definedThrough(inc taskInclude, name string, depth int) (defined, told bool) {
	if len(inc.namespaces) == 0 {
		return l.definedIn(inc.file, name, depth+1)
	}
	for _, namespace := range inc.namespaces {
		if !l.scope.m.spend(1 + len(namespace)/lookupShare) {
			return false, false
		}
		// The namespace alone runs the included file's default task. Whether
		// it has one is not looked up: the file may be remote, or outside the
		// repository, where nothing is read.
		if name == namespace {
			return true, true
		}
		rest, under := strings.CutPrefix(name, namespace)
		if rest, under = strings.CutPrefix(rest, namespaceEnd); !under {
			continue
		}
		if defined, told = l.definedIn(inc.file, rest, depth+1); defined || !told {
			return defined, told
		}
	}
	return false, true
}

// matchesWildcard reports whether one of the names with a "*" in them stands
// for name. Each one tried is paid for by its length.
func (d *taskDefs) matchesWildcard(m *meter, name string) (matches, told bool) {
	for _, wildcard := range d.wildcards {
		if !m.spend(1 + len(wildcard) + len(name)) {
			return false, false
		}
		if matchesWildcard(wildcard, name) {
			return true, true
		}
	}
	return false, true
}

// matchesWildcard reports whether name is pattern, in which each "*" stands
// for any text.
func matchesWildcard(pattern, name string) bool {
	parts := strings.Split(pattern, wildcardMark)
	last := len(parts) - 1
	rest, ok := strings.CutPrefix(name, parts[0])
	if !ok || last == 0 {
		return ok && rest == ""
	}
	for _, part := range parts[1:last] {
		if _, rest, ok = strings.Cut(rest, part); !ok {
			return false
		}
	}
	return strings.HasSuffix(rest, parts[last])
}

// load returns what the Taskfile at file defines, reading it the first time.
func (l *taskLookup) load(file string) *taskDefs {
	if defs, ok := l.files[file]; ok {
		return defs
	}
	defs := l.read(file)
	if !l.scope.m.over() && l.scope.m.keep(len(file)) {
		l.files[file] = defs
	}
	return defs
}

// read parses the Taskfile at file. One outside the repository or in a .git
// directory is not read, as a link or an include could otherwise make the
// findings tell what a file elsewhere holds.
func (l *taskLookup) read(file string) *taskDefs {
	at := l.scope.w.walk(file)
	if _, inside := within(l.tree.resolved(), at.resolved); !at.regular || !inside || at.inGit || inGitDir(at.resolved) {
		return unknownTasks
	}
	data, truncated, err := l.scope.m.readFile(at.resolved)
	if err != nil || truncated {
		return unknownTasks
	}
	root, ok := parseYAML(l.scope.m, data)
	if !ok {
		return unknownTasks
	}
	fields, ok := pairs(l.scope.m, root)
	if !ok {
		return unknownTasks
	}
	defs := &taskDefs{names: map[string]bool{}}
	for _, field := range fields {
		switch field.key {
		case tasksField:
			ok = l.addTasks(defs, field.value)
		case includesField:
			ok = l.addIncludes(defs, filepath.Dir(file), field.value)
		}
		if !ok {
			return unknownTasks
		}
	}
	return defs
}

func (d *taskDefs) add(name string) {
	if d.names[name] {
		return
	}
	if strings.Contains(name, wildcardMark) {
		d.wildcards = append(d.wildcards, name)
	}
	d.names[name] = true
}

// addTasks adds the names and aliases of the tasks mapping.
func (l *taskLookup) addTasks(defs *taskDefs, node *yaml.Node) bool {
	tasks, ok := pairs(l.scope.m, node)
	if !ok {
		// A Taskfile may have no tasks of its own.
		return node == nil || node.Kind == yaml.ScalarNode && node.Value == ""
	}
	for _, task := range tasks {
		defs.add(task.key)
		// A task written as a command or a list of them has no aliases.
		if task.value == nil || task.value.Kind != yaml.MappingNode {
			continue
		}
		if !l.eachAlias(task.value, maxYAMLBytes, defs.add) {
			return false
		}
	}
	return true
}

// eachAlias gives fn the other names a task or an include goes by. It keeps
// none of them itself, so that a list of names that many tasks share by a YAML
// alias costs each of them units and no memory. It fails when the names cannot
// all be told: for more than limit of them, for a mapping that merges another
// one in, and once the budget is used up.
func (l *taskLookup) eachAlias(node *yaml.Node, limit int, fn func(string)) bool {
	m := l.scope.m
	list, ok := aliasList(m, node)
	if !ok || list != nil && len(list.Content) > limit {
		return false
	}
	if list == nil {
		return true
	}
	for _, item := range list.Content {
		item = deref(item)
		if item == nil || item.Kind != yaml.ScalarNode {
			continue
		}
		// A name is looked up by all of its bytes.
		if !m.spend(aliasCost + len(item.Value)/lookupShare) {
			return false
		}
		fn(item.Value)
	}
	return true
}

// aliasList is the list under "aliases" in a mapping, or nil if it has none.
// It makes no list of the mapping's fields, which would take memory for each
// task that shares the mapping.
func aliasList(m *meter, node *yaml.Node) (list *yaml.Node, ok bool) {
	if !m.spend(len(node.Content) / 2) {
		return nil, false
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		key := node.Content[i]
		if key.Kind != yaml.ScalarNode {
			continue
		}
		if key.Value == mergeKey {
			return nil, false
		}
		if list = deref(node.Content[i+1]); key.Value == aliasesField && list != nil && list.Kind == yaml.SequenceNode {
			return list, true
		}
	}
	return nil, true
}

// addIncludes adds the files the includes mapping names.
func (l *taskLookup) addIncludes(defs *taskDefs, dir string, node *yaml.Node) bool {
	includes, ok := pairs(l.scope.m, node)
	if !ok {
		return node == nil || node.Kind == yaml.ScalarNode && node.Value == ""
	}
	for _, include := range includes {
		inc, ok := l.include(dir, include.key, include.value)
		if !ok {
			return false
		}
		defs.includes = append(defs.includes, inc)
	}
	return true
}

// include reads one entry of includes, written as a path or as a mapping. It
// fails once the budget is used up.
func (l *taskLookup) include(dir, namespace string, node *yaml.Node) (taskInclude, bool) {
	inc := taskInclude{namespaces: []string{namespace}}
	ref := ""
	switch {
	case node == nil:
	case node.Kind == yaml.ScalarNode:
		ref = node.Value
	case node.Kind == yaml.MappingNode:
		fields, _ := pairs(l.scope.m, node)
		for _, field := range fields {
			switch {
			case field.key == taskfileField && field.value.Kind == yaml.ScalarNode:
				ref = field.value.Value
			case field.key == flattenField && field.value.Kind == yaml.ScalarNode && strings.EqualFold(field.value.Value, yamlTrue):
				inc.namespaces = nil
			}
		}
		if inc.namespaces != nil && !l.includeAliases(&inc, node) {
			return inc, false
		}
	}
	inc.file = l.includedFile(dir, ref)
	return inc, l.scope.m.keep(len(inc.file)) && !l.scope.m.over()
}

// includeAliases adds the other namespaces of an include, each paid for as
// something kept.
func (l *taskLookup) includeAliases(inc *taskInclude, node *yaml.Node) bool {
	return l.eachAlias(node, maxIncludeAliases, func(alias string) {
		if l.scope.m.spend(partCost * aliasCost) {
			inc.namespaces = append(inc.namespaces, alias)
		}
	}) && !l.scope.m.over()
}

// includedFile is the local Taskfile an include names, or empty for one that
// cannot be found: remote, templated or absent.
func (l *taskLookup) includedFile(dir, ref string) string {
	if ref == "" || len(ref) > maxPathBytes || strings.Contains(ref, "{{") || strings.Contains(ref, "://") {
		return ""
	}
	// The path is paid for before it is put together.
	if !l.scope.m.spend(len(dir) + len(ref)) {
		return ""
	}
	if !filepath.IsAbs(ref) {
		ref = filepath.Join(dir, ref)
	}
	ref = filepath.Clean(ref)
	if l.scope.w.walk(ref).dir {
		return l.taskfileIn(ref)
	}
	if !l.scope.w.presentIn(l.tree.resolved(), ref) {
		return ""
	}
	return ref
}
