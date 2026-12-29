// Package execguard fails a source tree that starts subprocesses with os/exec
// directly instead of through boundedexec, where a new call could be written
// without the bound and nothing would say so. It is for tests:
//
//	func TestNoFileReachesForExecDirectly(t *testing.T) {
//		execguard.Check(t, moduleRoot, nil)
//	}
//
// It reads the source, so it needs no list of calls that somebody has to keep
// complete, and it reads the files of every platform. What it cannot tell is
// whether a context has a deadline.
package execguard

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const (
	execPath   = "os/exec"
	goSuffix   = ".go"
	testSuffix = "_test.go"
	hint       = "build the command with boundedexec, or exempt the file with the reason"
	// boundedPath is the one place that may use os/exec, relative to the root.
	boundedPath = "internal/boundedexec"
)

// builders are the names in os/exec that make a command. Cmd counts where a
// value of it is made, not where a type is named.
var builders = map[string]bool{"Command": true, "CommandContext": true}

// Check fails t for every Go file under root, outside internal/boundedexec,
// that uses os/exec to make a command. exempt maps the slash path, relative to
// root, of a file that may to the reason; an entry that is not needed fails
// too. Test files are not checked.
func Check(t *testing.T, root string, exempt map[string]string) {
	t.Helper()
	problems, err := inspect(root, exempt)
	if err != nil {
		t.Fatalf("execguard: %v", err)
	}
	for _, problem := range problems {
		t.Error(problem)
	}
}

// inspect returns what Check reports for the tree under root. A tree without a
// file to check is an error, so that the guard cannot pass by looking at
// nothing.
func inspect(root string, exempt map[string]string) ([]string, error) {
	files, err := sourceFiles(root)
	if err != nil {
		return nil, err
	}
	var problems []string
	needed := map[string]bool{}
	checked := 0
	for _, name := range files {
		found, err := inspectFile(filepath.Join(root, filepath.FromSlash(name)), name)
		if err != nil {
			return nil, err
		}
		if _, ok := exempt[name]; ok {
			needed[name] = len(found) > 0
			continue
		}
		checked++
		problems = append(problems, found...)
	}
	if checked == 0 {
		return nil, fmt.Errorf("no files to check in %s", root)
	}
	return append(problems, staleExemptions(exempt, needed)...), nil
}

// sourceFiles lists the Go files under root that are not tests, as slash paths
// relative to it.
func sourceFiles(root string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		name := entry.Name()
		switch {
		case entry.IsDir() && skipped(rel, name):
			return fs.SkipDir
		case !entry.IsDir() && strings.HasSuffix(name, goSuffix) && !strings.HasSuffix(name, testSuffix):
			files = append(files, rel)
		}
		return nil
	})
	return files, err
}

// skipped reports whether the directory is left out: boundedexec itself, and
// what the go command does not build or did not come from this module.
func skipped(rel, name string) bool {
	if rel == "." {
		return false
	}
	return rel == boundedPath || name == "node_modules" || name == "testdata" || name == "vendor" ||
		strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}

// inspectFile returns a problem for each place where the file makes a command,
// whether it calls the function or only passes it on. rel names the file in a
// problem.
func inspectFile(path, rel string) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	name := execName(file)
	if name == "" {
		return nil, nil
	}
	if name == "." {
		return []string{fmt.Sprintf("%s dot-imports %s, which hides its use: %s", rel, execPath, hint)}, nil
	}
	var problems []string
	ast.Inspect(file, func(node ast.Node) bool {
		if used := builderIn(node, name); used != "" {
			problems = append(problems, fmt.Sprintf("%s:%d uses exec.%s: %s",
				rel, fset.Position(node.Pos()).Line, used, hint))
		}
		return true
	})
	return problems, nil
}

// execName is the name the file knows os/exec by, or "" when it does not import
// it.
func execName(file *ast.File) string {
	for _, spec := range file.Imports {
		if path, err := strconv.Unquote(spec.Path.Value); err != nil || path != execPath {
			continue
		}
		if spec.Name != nil {
			return spec.Name.Name
		}
		return filepath.Base(execPath)
	}
	return ""
}

// builderIn returns which name of os/exec node makes a command with, or "".
func builderIn(node ast.Node, execName string) string {
	switch n := node.(type) {
	case *ast.SelectorExpr:
		if selected := selectedFrom(n, execName); builders[selected] {
			return selected
		}
	case *ast.CompositeLit:
		if selectedFrom(n.Type, execName) == "Cmd" {
			return "Cmd{}"
		}
	}
	return ""
}

// selectedFrom returns X for the expression pkg.X, or "".
func selectedFrom(expr ast.Expr, pkg string) string {
	selector, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	if ident, ok := selector.X.(*ast.Ident); !ok || ident.Name != pkg {
		return ""
	}
	return selector.Sel.Name
}

// staleExemptions returns a problem for each exempt file that is gone or makes
// no command.
func staleExemptions(exempt map[string]string, needed map[string]bool) []string {
	var problems []string
	for name := range exempt {
		if !needed[name] {
			problems = append(problems, fmt.Sprintf("%s is exempt but makes no command with %s: drop the exemption", name, execPath))
		}
	}
	sort.Strings(problems)
	return problems
}
