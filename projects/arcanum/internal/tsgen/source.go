package tsgen

import (
	"errors"
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"go/types"
	"path"
	"path/filepath"
	"strings"
)

// modulePath is the import path of the module whose types are generated.
const modulePath = "udit.ca/arcanum/"

// buildOS is the platform the source is read for, so that the output does not
// depend on the machine that generates it.
const buildOS = "linux"

// Types of the standard library that API structs use. They are declared here
// rather than read: checking the standard library too would take seconds.
const (
	pkgTime = "time"
	pkgJSON = "encoding/json"
)

// source type-checks packages of the module from their files, function bodies
// left out. It starts no process, and does not need a built dashboard, which
// internal/server embeds.
type source struct {
	root     string // directory of go.mod
	fset     *token.FileSet
	packages map[string]*types.Package
	// comments holds what is written about each declared name, by its position.
	comments map[token.Pos]string
	errs     []error
}

func newSource(root string) *source {
	return &source{
		root:     root,
		fset:     token.NewFileSet(),
		packages: map[string]*types.Package{pkgTime: timeStub(), pkgJSON: jsonStub()},
		comments: map[token.Pos]string{},
	}
}

// load returns the package at an import path relative to internal/.
func (s *source) load(name string) (*types.Package, error) {
	pkg, err := s.Import(modulePath + internalDir + name)
	return pkg, errors.Join(append([]error{err}, s.errs...)...)
}

// Import implements types.Importer. A package outside the module is returned
// empty: whatever uses it has an invalid type, which is refused if it turns up
// in a generated one.
func (s *source) Import(importPath string) (*types.Package, error) {
	if pkg, ok := s.packages[importPath]; ok {
		return pkg, nil
	}
	pkg := types.NewPackage(importPath, path.Base(importPath))
	pkg.MarkComplete()
	if dir, ok := strings.CutPrefix(importPath, modulePath); ok {
		files, err := s.parse(filepath.Join(s.root, filepath.FromSlash(dir)))
		if err != nil {
			// types.Config reports a failed import as one more type error, and
			// those are ignored.
			s.errs = append(s.errs, err)
			return nil, err
		}
		conf := types.Config{Importer: s, IgnoreFuncBodies: true, Error: func(error) {}}
		// Errors are expected, for everything the empty packages do not declare.
		pkg, _ = conf.Check(importPath, s.fset, files, nil)
	}
	s.packages[importPath] = pkg
	return pkg, nil
}

// parse reads the non-test files of a package that are built for buildOS.
func (s *source) parse(dir string) ([]*ast.File, error) {
	ctx := build.Default
	ctx.GOOS = buildOS
	names, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return nil, err
	}
	var files []*ast.File
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		match, err := ctx.MatchFile(dir, filepath.Base(name))
		if err != nil {
			return nil, err
		}
		if !match {
			continue
		}
		file, err := parser.ParseFile(s.fset, name, nil, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		s.collectComments(file)
		files = append(files, file)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no Go files in %s", dir)
	}
	return files, nil
}

// collectComments records what the file says about its types, struct fields and
// constants, above them or at the end of their line.
func (s *source) collectComments(file *ast.File) {
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl:
			return false
		case *ast.GenDecl:
			s.collectDecl(n)
		case *ast.Field:
			s.comment(n.Names, n.Doc, n.Comment)
		}
		return true
	})
}

// collectDecl records the comments of a declaration. That of an ungrouped one is
// the declaration's own, not its spec's.
func (s *source) collectDecl(decl *ast.GenDecl) {
	var shared *ast.CommentGroup
	if !decl.Lparen.IsValid() {
		shared = decl.Doc
	}
	for _, spec := range decl.Specs {
		switch spec := spec.(type) {
		case *ast.TypeSpec:
			s.comment([]*ast.Ident{spec.Name}, shared, spec.Doc, spec.Comment)
		case *ast.ValueSpec:
			s.comment(spec.Names, shared, spec.Doc, spec.Comment)
		}
	}
}

func (s *source) comment(names []*ast.Ident, groups ...*ast.CommentGroup) {
	var parts []string
	for _, group := range groups {
		if text := strings.TrimSpace(group.Text()); text != "" {
			parts = append(parts, text)
		}
	}
	for _, name := range names {
		s.comments[name.Pos()] = strings.Join(parts, "\n")
	}
}

func timeStub() *types.Package {
	pkg := types.NewPackage(pkgTime, pkgTime)
	declare(pkg, "Time", types.NewStruct(nil, nil))
	declare(pkg, "Duration", types.Typ[types.Int64])
	pkg.MarkComplete()
	return pkg
}

func jsonStub() *types.Package {
	pkg := types.NewPackage(pkgJSON, path.Base(pkgJSON))
	declare(pkg, "RawMessage", types.NewSlice(types.Typ[types.Byte]))
	pkg.MarkComplete()
	return pkg
}

func declare(pkg *types.Package, name string, underlying types.Type) {
	obj := types.NewTypeName(token.NoPos, pkg, name, nil)
	types.NewNamed(obj, underlying, nil)
	pkg.Scope().Insert(obj)
}
