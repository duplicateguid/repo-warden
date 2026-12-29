package tsgen

import (
	"errors"
	"fmt"
	"go/constant"
	"go/types"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	tsString  = "string"
	tsNumber  = "number"
	tsBoolean = "boolean"
	tsUnknown = "unknown"
	tsNull    = " | null"
)

// tsTag is the struct tag that changes how a field is generated:
//
//	ts:"-"               leave the field out
//	ts:"Type"            use this TypeScript type
//	ts:"Type,optional"   and mark the field optional
//	ts:",optional"       only mark it optional
//
// Types that Type names must be generated ones or in handWritten.
const (
	tsTag         = "ts"
	tsTagSkip     = "-"
	tsTagOptional = ",optional"
)

// target is where a Go type is written to.
type target struct {
	file, name string
}

// renderer writes one file of types.
type renderer struct {
	src     *source
	targets map[string]target // by Go type
	file    string
	imports map[string]map[string]bool // names by module
}

// renderTypes returns the content of one generated file, without the header.
func renderTypes(src *source, file outputFile, targets map[string]target) (string, error) {
	r := &renderer{src: src, targets: targets, file: file.name, imports: map[string]map[string]bool{}}
	var body strings.Builder
	for _, e := range file.types {
		decl, err := r.declaration(e)
		if err != nil {
			return "", fmt.Errorf("%s: %w", e.goType, err)
		}
		body.WriteString("\n" + decl)
	}
	return r.importLines() + body.String(), nil
}

func (r *renderer) importLines() string {
	var out strings.Builder
	for _, module := range slices.Sorted(maps.Keys(r.imports)) {
		names := slices.Sorted(maps.Keys(r.imports[module]))
		_, _ = fmt.Fprintf(&out, "import type { %s } from '%s';\n", strings.Join(names, ", "), module)
	}
	if out.Len() > 0 {
		return "\n" + out.String()
	}
	return ""
}

// use records that the file names a type of another module.
func (r *renderer) use(module, name string) {
	if r.imports[module] == nil {
		r.imports[module] = map[string]bool{}
	}
	r.imports[module][name] = true
}

func (r *renderer) declaration(e entry) (string, error) {
	obj, err := r.src.lookup(e.goType)
	if err != nil {
		return "", err
	}
	named, ok := types.Unalias(obj.Type()).(*types.Named)
	if _, isType := obj.(*types.TypeName); !ok || !isType {
		return "", errors.New("not a defined type")
	}
	doc := r.src.declDoc(obj, e.name)
	switch underlying := named.Underlying().(type) {
	case *types.Struct:
		return r.structDecl(e.name, doc, underlying)
	case *types.Basic:
		values := constantValues(named)
		if len(values) == 0 {
			return "", errors.New("has no constants to make a union of")
		}
		return jsDoc(doc, "") + fmt.Sprintf("export type %s = %s;\n", e.name, strings.Join(values, " | ")), nil
	default:
		return "", fmt.Errorf("cannot generate %s", underlying)
	}
}

// lookup finds a type or constant named as in the table.
func (s *source) lookup(name string) (types.Object, error) {
	dir, ident, ok := strings.Cut(name, ".")
	if !ok {
		return nil, fmt.Errorf("%q is not package.Name", name)
	}
	pkg, err := s.load(dir)
	if err != nil {
		return nil, err
	}
	obj := pkg.Scope().Lookup(ident)
	if obj == nil {
		return nil, fmt.Errorf("package %s declares no %s", dir, ident)
	}
	return obj, nil
}

// declDoc is the comment on a declaration. Go starts it with the declared name,
// which becomes the TypeScript one.
func (s *source) declDoc(obj types.Object, name string) string {
	text := s.comments[obj.Pos()]
	if rest, ok := strings.CutPrefix(text, obj.Name()+" "); ok {
		return "`" + name + "` " + rest
	}
	return text
}

// constantValues are the TypeScript literals of the constants of a string type
// that its package declares, in the order of the source.
func constantValues(named *types.Named) []string {
	scope := named.Obj().Pkg().Scope()
	var constants []*types.Const
	for _, name := range scope.Names() {
		c, ok := scope.Lookup(name).(*types.Const)
		if ok && types.Identical(c.Type(), named) && c.Val().Kind() == constant.String {
			constants = append(constants, c)
		}
	}
	slices.SortFunc(constants, func(a, b *types.Const) int { return int(a.Pos() - b.Pos()) })
	var values []string
	for _, c := range constants {
		// A constant can name another one, as a default does.
		if value := quote(constant.StringVal(c.Val())); !slices.Contains(values, value) {
			values = append(values, value)
		}
	}
	return values
}

func (r *renderer) structDecl(name, doc string, st *types.Struct) (string, error) {
	var bases []string
	fields, err := r.fields(st, &bases)
	if err != nil {
		return "", err
	}
	extends := ""
	if len(bases) > 0 {
		extends = " extends " + strings.Join(bases, ", ")
	}
	return jsDoc(doc, "") + fmt.Sprintf("export interface %s%s {\n%s}\n", name, extends, fields), nil
}

// fields renders the fields of a struct. An embedded struct that is generated
// is added to bases; the fields of any other are written with the rest.
func (r *renderer) fields(st *types.Struct, bases *[]string) (string, error) {
	jsonNames := fieldNames(st)
	var out strings.Builder
	for i := range st.NumFields() {
		field, tag := st.Field(i), reflect.StructTag(st.Tag(i))
		name, options, _ := strings.Cut(tag.Get("json"), ",")
		if tag.Get("json") == "-" || tag.Get(tsTag) == tsTagSkip {
			continue
		}
		var text string
		var err error
		switch {
		case field.Embedded() && name == "":
			text, err = r.embedded(field, bases)
		case !field.Exported():
			continue
		default:
			text, err = r.field(field, jsonNames[field.Name()], options, tag.Get(tsTag))
			doc := renameWords(r.src.comments[field.Pos()], jsonNames)
			text = jsDoc(doc, "  ") + text
		}
		if err != nil {
			return "", fmt.Errorf("field %s: %w", field.Name(), err)
		}
		out.WriteString(text)
	}
	return out.String(), nil
}

// fieldNames maps the Go name of each field to the one it has in JSON.
func fieldNames(st *types.Struct) map[string]string {
	names := map[string]string{}
	for i := range st.NumFields() {
		goName := st.Field(i).Name()
		name, _, _ := strings.Cut(reflect.StructTag(st.Tag(i)).Get("json"), ",")
		switch {
		case name == "-" || st.Field(i).Embedded():
		case name == "":
			names[goName] = goName
		default:
			names[goName] = name
		}
	}
	return names
}

func (r *renderer) embedded(field *types.Var, bases *[]string) (string, error) {
	typ := types.Unalias(field.Type())
	if ptr, ok := typ.(*types.Pointer); ok {
		typ = types.Unalias(ptr.Elem())
	}
	st, ok := typ.Underlying().(*types.Struct)
	if !ok {
		return "", errors.New("an embedded field must be a struct")
	}
	if _, listed := r.targets[goName(typ)]; listed {
		base, err := r.typeOf(typ)
		*bases = append(*bases, base)
		return "", err
	}
	return r.fields(st, bases)
}

func (r *renderer) field(field *types.Var, name, options, tag string) (string, error) {
	if slices.Contains(strings.Split(options, ","), tsString) {
		return "", errors.New("the json option string is not supported")
	}
	if neverOmitted(field.Type(), options) {
		return "", errors.New("omitempty does not omit a struct, use omitzero")
	}
	override, forced := strings.CutSuffix(tag, tsTagOptional)
	omitted := strings.Contains(options, "omitempty") || strings.Contains(options, "omitzero")

	typ, err := r.fieldType(field.Type(), override, omitted)
	if err != nil {
		return "", err
	}
	mark := ""
	if forced || omitted {
		mark = "?"
	}
	return fmt.Sprintf("  %s%s: %s;\n", name, mark, typ), nil
}

// neverOmitted reports a field that asks to be left out when empty, which
// encoding/json never does: omitempty has no empty value for a struct, such as a
// time.Time.
func neverOmitted(typ types.Type, options string) bool {
	parts := strings.Split(options, ",")
	_, isStruct := typ.Underlying().(*types.Struct)
	return isStruct && slices.Contains(parts, "omitempty") && !slices.Contains(parts, "omitzero")
}

// fieldType is the type of a field: override when there is one. A nil pointer is
// sent as null, unless it is omitted.
func (r *renderer) fieldType(typ types.Type, override string, omitted bool) (string, error) {
	if override != "" {
		return override, r.useNamed(override)
	}
	ptr, ok := types.Unalias(typ).(*types.Pointer)
	if !ok {
		return r.typeOf(typ)
	}
	text, err := r.typeOf(ptr.Elem())
	if err == nil && !omitted {
		text += tsNull
	}
	return text, err
}

var (
	stringLiteral = regexp.MustCompile(`'[^']*'`)
	typeName      = regexp.MustCompile(`\b[A-Z]\w*`)
	// utilityTypes are TypeScript's own, which a ts tag may use.
	utilityTypes = []string{"Exclude", "Record", "Partial"}
)

// useNamed imports the types that a type written in a tag names.
func (r *renderer) useNamed(expr string) error {
	for _, name := range typeName.FindAllString(stringLiteral.ReplaceAllString(expr, ""), -1) {
		if slices.Contains(utilityTypes, name) {
			continue
		}
		if module, ok := handWritten[name]; ok {
			r.use(module, name)
			continue
		}
		if err := r.useGenerated(name); err != nil {
			return err
		}
	}
	return nil
}

// useGenerated imports a generated type by name, unless this file has it.
func (r *renderer) useGenerated(name string) error {
	var files []string
	for _, t := range r.targets {
		if t.name == name {
			files = append(files, t.file)
		}
	}
	switch {
	case slices.Contains(files, r.file):
	case len(files) == 1:
		r.use("./"+files[0], name)
	default:
		return fmt.Errorf("the ts tag names %s, which %d other files declare", name, len(files))
	}
	return nil
}

// goName is a type's name as the table writes it: the path of its package, from
// internal/ for one of the module, and its own name.
func goName(typ types.Type) string {
	named, ok := typ.(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return ""
	}
	return strings.TrimPrefix(named.Obj().Pkg().Path(), modulePath+internalDir) + "." + named.Obj().Name()
}

// typeOf is the TypeScript for the JSON form of a Go type.
func (r *renderer) typeOf(typ types.Type) (string, error) {
	typ = types.Unalias(typ)
	name := goName(typ)
	if plain, ok := plainTypes[name]; ok {
		return plain, nil
	}
	if t, ok := r.targets[name]; ok {
		if t.file != r.file {
			r.use("./"+t.file, t.name)
		}
		return t.name, nil
	}
	if named, ok := typ.(*types.Named); ok {
		if _, isStruct := named.Underlying().(*types.Struct); isStruct || len(constantValues(named)) > 0 {
			return "", fmt.Errorf("add %s to typeFiles", name)
		}
	}
	switch t := typ.Underlying().(type) {
	case *types.Basic:
		return basicType(t)
	case *types.Slice:
		return r.sliceType(t)
	case *types.Map:
		return r.mapType(t)
	case *types.Pointer:
		elem, err := r.typeOf(t.Elem())
		return elem + tsNull, err
	case *types.Interface:
		if t.Empty() {
			return tsUnknown, nil
		}
	}
	return "", fmt.Errorf("cannot generate %s", typ)
}

func basicType(t *types.Basic) (string, error) {
	switch info := t.Info(); {
	case info&types.IsBoolean != 0:
		return tsBoolean, nil
	case info&types.IsString != 0:
		return tsString, nil
	case info&types.IsInteger != 0, info&types.IsFloat != 0:
		return tsNumber, nil
	default:
		return "", fmt.Errorf("cannot generate %s", t)
	}
}

// sliceType takes a slice to be sent as [], as handlers have to, and never null.
func (r *renderer) sliceType(t *types.Slice) (string, error) {
	if types.Identical(t.Elem(), types.Typ[types.Byte]) {
		return tsString, nil // base64
	}
	elem, err := r.typeOf(t.Elem())
	if strings.Contains(elem, " | ") {
		elem = "(" + elem + ")"
	}
	return elem + "[]", err
}

func (r *renderer) mapType(t *types.Map) (string, error) {
	key, err := r.typeOf(t.Key())
	if err != nil {
		return "", err
	}
	value, err := r.typeOf(t.Elem())
	return fmt.Sprintf("Record<%s, %s>", key, value), err
}

// renameWords puts the names that TypeScript uses in a comment written about Go.
func renameWords(text string, names map[string]string) string {
	for _, from := range slices.Sorted(maps.Keys(names)) {
		word := regexp.MustCompile(`(^|[^\w.` + "`" + `"])` + from + `\b`)
		text = word.ReplaceAllString(text, "${1}`"+names[from]+"`")
	}
	return text
}

// jsDoc renders a comment, or nothing for an empty one.
func jsDoc(text, indent string) string {
	if text == "" {
		return ""
	}
	text = strings.ReplaceAll(text, "*/", `*\/`)
	lines := strings.Split(text, "\n")
	if len(lines) == 1 {
		return fmt.Sprintf("%s/** %s */\n", indent, text)
	}
	var out strings.Builder
	out.WriteString(indent + "/**\n")
	for _, line := range lines {
		out.WriteString(strings.TrimRight(indent+" * "+line, " \t") + "\n")
	}
	out.WriteString(indent + " */\n")
	return out.String()
}

// quote is a TypeScript string literal.
func quote(s string) string {
	double := strconv.Quote(s)
	inner := strings.ReplaceAll(double[1:len(double)-1], `\"`, `"`)
	return "'" + strings.ReplaceAll(inner, "'", `\'`) + "'"
}
