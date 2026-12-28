// Package execguard fails a package that starts subprocesses with os/exec
// directly instead of through boundedexec, where a new call could be written
// without the bound and nothing would say so. It is for tests:
//
//	func TestNoFileReachesForExecDirectly(t *testing.T) {
//		execguard.Check(t, nil)
//	}
//
// It reads the source, so it needs no list of calls that somebody has to keep
// complete. What it cannot tell is whether a context has a deadline.
package execguard

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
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
)

// builders are the names in os/exec that make a command. Cmd counts where a
// value of it is made, not where a type is named.
var builders = map[string]bool{"Command": true, "CommandContext": true}

// Check fails t for every file of the package under test that uses os/exec to
// make a command. exempt maps the name of a file that may to the reason; an
// entry that is not needed fails too. Test files are not checked.
func Check(t *testing.T, exempt map[string]string) {
	t.Helper()
	problems, err := inspect(".", exempt)
	if err != nil {
		t.Fatalf("execguard: %v", err)
	}
	for _, problem := range problems {
		t.Error(problem)
	}
}

// inspect returns what Check reports for the package in dir. A directory
// without a file to check is an error, so that the guard cannot pass by looking
// at nothing.
func inspect(dir string, exempt map[string]string) ([]string, error) {
	files, err := sourceFiles(dir)
	if err != nil {
		return nil, err
	}
	var problems []string
	needed := map[string]bool{}
	checked := 0
	for _, name := range files {
		found, err := inspectFile(filepath.Join(dir, name))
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
		return nil, fmt.Errorf("no files to check in %s", dir)
	}
	return append(problems, staleExemptions(exempt, needed)...), nil
}

// sourceFiles lists the Go files of dir that are not tests.
func sourceFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() && strings.HasSuffix(name, goSuffix) && !strings.HasSuffix(name, testSuffix) {
			files = append(files, name)
		}
	}
	return files, nil
}

// inspectFile returns a problem for each place where the file makes a command,
// whether it calls the function or only passes it on.
func inspectFile(path string) ([]string, error) {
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
		return []string{fmt.Sprintf("%s dot-imports %s, which hides its use: %s", filepath.Base(path), execPath, hint)}, nil
	}
	var problems []string
	ast.Inspect(file, func(node ast.Node) bool {
		if used := builderIn(node, name); used != "" {
			problems = append(problems, fmt.Sprintf("%s:%d uses exec.%s: %s",
				filepath.Base(path), fset.Position(node.Pos()).Line, used, hint))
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
