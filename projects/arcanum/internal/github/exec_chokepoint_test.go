package github

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// The structural guard behind the behavioural ones.
//
// # Why a table of entry points was not enough
//
// TestGHCallsHonourTheDeadline walks this package's exported entry points and
// proves each one comes back when its context expires. That is the right test
// and it caught real bugs — but it can only ever assert something about the
// functions somebody remembered to list, and this package has now shipped the
// same defect twice for exactly that reason.
//
// The first time, `run.go` claimed to be a package-wide chokepoint while three
// sites still built their own `exec.CommandContext`; the table omitted precisely
// those three, so the gap and the bug concealed each other. The second time, the
// table was extended and its comment upgraded to claim exhaustiveness it still
// did not have — `UpdateImplementationPlan`, `ResolveIssueTypes`,
// `CreateTypedIssue`, `AddSubIssue` and half a dozen others had no row. Both
// times the *comment* was the thing that was wrong, and no build, vet or test
// could have said so.
//
// A list that must be kept complete by hand will not stay complete. So the
// exhaustiveness claim moves here, where it is checked against the source rather
// than asserted in prose: no file in this package may reach for `exec` directly.
// A new call site does not need to be remembered, because it cannot compile past
// this test without either going through `ghCommand`/`runGH` or being added to
// the exemptions below with a reason.
//
// The behavioural table keeps its job — proving the bound actually fires, which
// this cannot — and its comment no longer has to promise coverage it cannot
// deliver.

// execExemptions names the files allowed to construct a subprocess directly, and
// why. An entry here is a claim that has to survive review, which is the point:
// adding one is a visible decision rather than a silent omission.
var execExemptions = map[string]string{
	// run.go *is* the chokepoint. It is where the bound is applied.
	"run.go": "the chokepoint itself",

	// preflight.go probes `azdoctl version`, not `gh`. Two things make it safe
	// without WaitDelay, and both are load-bearing: it is a different binary
	// with no credential helper or pager to orphan the pipes to, and it uses
	// cmd.Run() with Stdout and Stderr left nil — so os/exec wires them to
	// /dev/null and Wait has no pipe to block draining. The failure this package
	// guards against needs an inherited pipe to exist at all.
	"preflight.go": "azdoctl version probe with no output pipes to inherit",
}

// TestNoFileReachesForExecDirectly is the exhaustiveness claim, checked.
func TestNoFileReachesForExecDirectly(t *testing.T) {
	t.Parallel()

	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", nil, parser.ParseComments)
	if err != nil {
		t.Fatalf("parsing the package: %v", err)
	}

	checked := 0
	for _, pkg := range pkgs {
		for path, file := range pkg.Files {
			name := filepath.Base(path)
			// Test files are exempt wholesale: the stubs deliberately exec
			// throwaway shell scripts, and bounding those would be bounding the
			// harness rather than the code.
			if strings.HasSuffix(name, "_test.go") {
				continue
			}
			if _, exempt := execExemptions[name]; exempt {
				continue
			}
			checked++
			assertNoExecCalls(t, fset, name, file)
		}
	}

	if checked == 0 {
		// A refactor that renamed every file into the exemption map, or a
		// parser that silently matched nothing, would otherwise leave this test
		// passing while checking nothing at all.
		t.Fatal("no files were checked — this guard is not looking at the package")
	}
}

// assertNoExecCalls fails for every os/exec constructor call in one file.
func assertNoExecCalls(t *testing.T, fset *token.FileSet, name string, file *ast.File) {
	t.Helper()
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		if fn := execConstructor(call); fn != "" {
			t.Errorf("%s:%d calls exec.%s directly. Every gh invocation in this package must go "+
				"through ghCommand or runGH, or the WaitDelay that makes a deadline actually "+
				"interrupt it is silently absent — see run.go. If this call genuinely cannot, add "+
				"the file to execExemptions with the reason.",
				name, fset.Position(call.Pos()).Line, fn)
		}
		return true
	})
}

// execConstructor returns the os/exec constructor a call expression invokes, or
// the empty string. It matches on the `exec` selector rather than resolving the
// import, which is enough here because this package imports os/exec under its
// own name everywhere and a deliberately aliased import would be a stranger
// thing than the bug being guarded against.
func execConstructor(call *ast.CallExpr) string {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	ident, ok := selector.X.(*ast.Ident)
	if !ok || ident.Name != "exec" {
		return ""
	}
	switch selector.Sel.Name {
	case "Command", "CommandContext":
		return selector.Sel.Name
	default:
		return ""
	}
}
