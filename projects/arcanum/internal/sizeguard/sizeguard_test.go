package sizeguard

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Run(m) }

const (
	// A file has to stay under the limit for its kind.
	sourceLimit = 500
	testLimit   = 800

	// generatedWithin is how far into a file its "Code generated" line is
	// looked for.
	generatedWithin = 20

	projectPath = "projects/arcanum"
)

var (
	projectDir = filepath.Join("..", "..")
	repoRoot   = filepath.Join("..", "..", "..", "..")

	// outsideProject are the directories checked beside the project. The root
	// itself is not walked: it holds worktrees and build output.
	outsideProject = []string{"docs", "scripts", "plugins"}

	// allowed maps a file that may be longer to the reason. Generated files,
	// lock files and testdata need no entry.
	allowed = map[string]string{}

	// skippedNames are directories of dependencies, build output and test
	// data, wherever they are; skippedPaths are Hugo's build output.
	skippedNames = map[string]bool{"node_modules": true, "dist": true, "coverage": true, "artifacts": true, "vendor": true, "testdata": true}
	skippedPaths = map[string]bool{"docs/public": true, "docs/resources": true}

	// Lock files have none of these, so they are never checked.
	checkedExtensions = map[string]bool{".go": true, ".ts": true, ".tsx": true, ".mts": true, ".cts": true, ".css": true, ".sh": true, ".py": true}

	scriptShebang = regexp.MustCompile(`^#!.*\b(sh|bash|dash|zsh|python[0-9.]*)\b`)
	testName      = regexp.MustCompile(`(_test\.(go|sh|py)|\.(test|spec)\.(ts|tsx|mts|cts))$|^test_.*\.py$`)
	generatedLine = regexp.MustCompile(`^\s*(//|/\*|\*|#)\s*Code generated\b`)
)

// guardedRoots maps the name each checked directory has in the repository to
// where it is. Containerized builds see only the project.
func guardedRoots(repo, project string) (map[string]string, error) {
	roots := map[string]string{projectPath: project}
	_, err := os.Stat(filepath.Join(repo, filepath.FromSlash(projectPath), "go.mod"))
	if errors.Is(err, fs.ErrNotExist) {
		return roots, nil
	}
	if err != nil {
		return nil, err
	}
	for _, name := range outsideProject {
		roots[name] = filepath.Join(repo, name)
	}
	return roots, nil
}

// inspect returns a problem for each file under roots that is too long, and for
// each entry of allow that no file needs. A root without a file to check is an
// error, so that the guard cannot pass by looking at nothing.
func inspect(roots, allow map[string]string) ([]string, error) {
	var problems []string
	needed := map[string]bool{}
	for name, dir := range roots {
		checked, err := inspectRoot(name, dir, func(file, problem string) {
			if _, ok := allow[file]; ok {
				needed[file] = true
				return
			}
			problems = append(problems, problem)
		})
		if err != nil {
			return nil, err
		}
		if checked == 0 {
			return nil, fmt.Errorf("no files to check in %s", name)
		}
	}
	for file := range allow {
		if !needed[file] && underAny(file, roots) {
			problems = append(problems, file+" is allowed to be long but is gone or within its limit: drop the entry")
		}
	}
	slices.Sort(problems)
	return problems, nil
}

func underAny(file string, roots map[string]string) bool {
	for name := range roots {
		if strings.HasPrefix(file, name+"/") {
			return true
		}
	}
	return false
}

// inspectRoot walks dir, calls report for each file that is too long, and
// returns how many files it checked. name is what dir is called in the
// repository.
func inspectRoot(name, dir string, report func(file, problem string)) (int, error) {
	checked := 0
	err := filepath.WalkDir(dir, func(p string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		file := path.Join(name, filepath.ToSlash(rel))
		if entry.IsDir() {
			return skipDir(rel, file, entry.Name())
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		content, ok, err := readChecked(p)
		if err != nil || !ok {
			return err
		}
		checked++
		if problem := tooLong(file, content); problem != "" {
			report(file, problem)
		}
		return nil
	})
	return checked, err
}

func skipDir(rel, file, name string) error {
	if rel != "." && (skippedNames[name] || skippedPaths[file] || strings.HasPrefix(name, ".")) {
		return fs.SkipDir
	}
	return nil
}

// readChecked returns the content of the file when it is code: by its
// extension, or, without one, by naming a shell or Python on its first line.
func readChecked(p string) (content []byte, ok bool, err error) {
	ext := filepath.Ext(p)
	if ext != "" && !checkedExtensions[ext] {
		return nil, false, nil
	}
	content, err = os.ReadFile(p)
	if err != nil {
		return nil, false, err
	}
	first, _, _ := bytes.Cut(content, []byte("\n"))
	return content, ext != "" || scriptShebang.Match(first), nil
}

// tooLong returns a problem for a file that has reached its limit, unless it is
// generated.
func tooLong(file string, content []byte) string {
	limit := sourceLimit
	if testName.MatchString(path.Base(file)) {
		limit = testLimit
	}
	lines := bytes.Count(content, []byte("\n"))
	if len(content) > 0 && content[len(content)-1] != '\n' {
		lines++
	}
	if lines < limit || generated(content) {
		return ""
	}
	return fmt.Sprintf("%s has %d lines and has to stay under %d: split it along a responsibility", file, lines, limit)
}

func generated(content []byte) bool {
	for range generatedWithin {
		line, rest, found := bytes.Cut(content, []byte("\n"))
		if generatedLine.Match(line) {
			return true
		}
		if !found {
			return false
		}
		content = rest
	}
	return false
}

func TestSourceFilesStayUnderTheirLimit(t *testing.T) {
	roots, err := guardedRoots(repoRoot, projectDir)
	if err != nil {
		t.Fatal(err)
	}
	problems, err := inspect(roots, allowed)
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range problems {
		t.Error(problem)
	}
}
