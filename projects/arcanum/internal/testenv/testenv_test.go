package testenv

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
)

const (
	importPath  = `"udit.ca/arcanum/internal/testenv"`
	moduleRoot  = "../.."
	testSuffix  = "_test.go"
	testMain    = "TestMain"
	packageName = "testenv"
)

func TestMain(m *testing.M) { Run(m) }

func TestUserDirectoriesAreOutOfReach(t *testing.T) {
	realHome := os.Getenv(realHomeEnv)
	if realHome == "" {
		t.Fatal("the real home was not recorded")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{home, configDir, cacheDir, config.ConfigDir()} {
		if dir == realHome || strings.HasPrefix(dir, filepath.Join(realHome, ".config")) ||
			strings.HasPrefix(dir, filepath.Join(realHome, ".cache")) {
			t.Errorf("%s is under the real home %s", dir, realHome)
		}
		if !strings.HasPrefix(dir, home) {
			t.Errorf("%s is outside the test home %s", dir, home)
		}
	}
}

func TestAgentCommandsAreStandIns(t *testing.T) {
	for _, name := range blockedCommands {
		path, err := exec.LookPath(name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !strings.HasPrefix(path, os.Getenv(homeEnv)) {
			t.Errorf("%s resolves to %s", name, path)
		}
		if err := exec.Command(path).Run(); err == nil { //nolint:gosec // our own stand-in
			t.Errorf("%s succeeded", name)
		}
	}
}

func TestIsolateLeavesAHelperProcessAlone(t *testing.T) {
	before := os.Getenv(homeEnv)
	cleanup, err := Isolate()
	if err != nil {
		t.Fatal(err)
	}
	cleanup()
	if got := os.Getenv(homeEnv); got != before {
		t.Errorf("HOME = %s, want %s", got, before)
	}
}

func TestIsolateRedirectsAndCleansUp(t *testing.T) {
	realHome := t.TempDir()
	// Recorded so that they are restored once Isolate has changed them.
	for _, name := range append([]string{homeEnv, profileEnv, pathEnv}, overrideEnv...) {
		t.Setenv(name, os.Getenv(name))
	}
	for name := range xdgDirs {
		t.Setenv(name, os.Getenv(name))
	}
	t.Setenv(realHomeEnv, "")
	t.Setenv(homeEnv, realHome)
	t.Setenv("GH_TOKEN", "test-value")

	cleanup, err := Isolate()
	if err != nil {
		t.Fatal(err)
	}
	home := os.Getenv(homeEnv)
	if home == realHome || os.Getenv(realHomeEnv) != realHome {
		t.Errorf("HOME = %s, recorded %s", home, os.Getenv(realHomeEnv))
	}
	if _, set := os.LookupEnv("GH_TOKEN"); set {
		t.Error("GH_TOKEN survived")
	}
	locked := filepath.Join(home, "locked")
	if err := os.Mkdir(locked, 0o500); err != nil {
		t.Fatal(err)
	}
	cleanup()
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Errorf("%s was not removed: %v", home, err)
	}
}

func TestRun(t *testing.T) {
	cleaned := false
	ok := func() (func(), error) { return func() { cleaned = true }, nil }
	if code := run(ok, func() int { return 3 }); code != 3 || !cleaned {
		t.Errorf("run() = %d, cleaned %v", code, cleaned)
	}

	failed := func() (func(), error) { return nil, os.ErrPermission }
	if code := run(failed, func() int { t.Error("tests ran"); return 0 }); code != 1 {
		t.Errorf("run() = %d, want 1", code)
	}
}

// Every way of failing to isolate has to be reported, so that no test runs
// against the real directories.
func TestIsolateReportsFailures(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	tests := map[string]map[string]string{
		"no home":          {homeEnv: "", profileEnv: ""},
		"no temp dir":      {"TMPDIR": blocked, "TMP": blocked},
		"broken go binary": {pathEnv: brokenGo(t)},
	}
	for name, env := range tests {
		t.Run(name, func(t *testing.T) {
			t.Setenv(realHomeEnv, "")
			for key, value := range env {
				t.Setenv(key, value)
			}
			if cleanup, err := Isolate(); err == nil {
				cleanup()
				t.Error("Isolate() succeeded")
			}
		})
	}
	if err := writeStandIns(filepath.Join(blocked, "bin")); err == nil {
		t.Error("writeStandIns() succeeded under a file")
	}
}

// brokenGo returns a directory whose go command fails.
func brokenGo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil { //nolint:gosec // it has to be executable
		t.Fatal(err)
	}
	return dir
}

// TestEveryPackageIsIsolated is the guard: a package with tests but without the
// TestMain can read and write the user's real directories.
func TestEveryPackageIsIsolated(t *testing.T) {
	isolated := map[string]bool{}
	err := filepath.WalkDir(moduleRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return skipDir(d.Name())
		}
		if !strings.HasSuffix(path, testSuffix) {
			return nil
		}
		calls, err := isolates(path)
		dir := filepath.Dir(path)
		isolated[dir] = isolated[dir] || calls
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var missing []string
	for dir, ok := range isolated {
		if !ok {
			missing = append(missing, strings.TrimPrefix(dir, moduleRoot+"/"))
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("packages whose tests can reach the real user directories; "+
			"add a TestMain that calls testenv.Run: %s", strings.Join(missing, ", "))
	}
}

func skipDir(name string) error {
	if name == "node_modules" {
		return filepath.SkipDir
	}
	return nil
}

// isolates reports whether the file's TestMain calls testenv.Run or Isolate.
func isolates(path string) (bool, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		return false, err
	}
	own := file.Name.Name == packageName
	if !own && !imports(file, importPath) {
		return false, nil
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if ok && fn.Recv == nil && fn.Name.Name == testMain {
			return callsIsolation(fn, own), nil
		}
	}
	return false, nil
}

func imports(file *ast.File, path string) bool {
	for _, spec := range file.Imports {
		if spec.Path.Value == path {
			return true
		}
	}
	return false
}

func callsIsolation(fn *ast.FuncDecl, own bool) bool {
	found := false
	ast.Inspect(fn, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch f := call.Fun.(type) {
		case *ast.SelectorExpr:
			pkg, ok := f.X.(*ast.Ident)
			found = found || ok && pkg.Name == packageName && isIsolation(f.Sel.Name)
		case *ast.Ident:
			found = found || own && isIsolation(f.Name)
		}
		return true
	})
	return found
}

func isIsolation(name string) bool { return name == "Run" || name == "Isolate" }

func TestIsolates(t *testing.T) {
	const header = "package p\nimport (\n\t\"testing\"\n\t" + importPath + "\n)\n"
	tests := map[string]struct {
		source string
		want   bool
	}{
		"run":         {header + "func TestMain(m *testing.M) { testenv.Run(m) }", true},
		"no testmain": {header + "func TestX(t *testing.T) { testenv.Run(nil) }", false},
		"no call":     {header + "func TestMain(m *testing.M) { m.Run() }", false},
		"no import":   {"package p\nfunc TestMain() {}", false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "x"+testSuffix)
			if err := os.WriteFile(path, []byte(tt.source), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := isolates(path)
			if err != nil || got != tt.want {
				t.Errorf("isolates() = %v, %v; want %v", got, err, tt.want)
			}
		})
	}
}
