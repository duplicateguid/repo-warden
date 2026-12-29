package tsgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	sampleFile = "sample"
	sampleType = "sample.T"
)

// sampleSource is a module whose package internal/sample has this source after
// its imports, and whose package internal/other is always the same.
func sampleSource(t *testing.T, code string) *source {
	t.Helper()
	root := t.TempDir()
	write := func(pkg, name, content string) {
		dir := filepath.Join(root, "internal", pkg)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(sampleFile, "sample.go", "package sample\n\nimport (\n\t\"encoding/json\"\n\t\"net/http\"\n\t\"time\"\n\n\t\"udit.ca/arcanum/internal/other\"\n)\n\n"+code)
	// Neither is read: one is a test, the other is for another platform.
	write(sampleFile, "sample_test.go", "package sample\n\ntype T int\n")
	write(sampleFile, "sample_darwin.go", "package sample\n\ntype T int\n")
	write("other", "other.go", "package other\n\ntype Kind string\n\nconst (\n\tKindB Kind = \"b\"\n\tKindA Kind = \"a's\"\n)\n\ntype Item struct {\n\tID int `json:\"id\"`\n}\n")
	return newSource(root)
}

func renderSample(t *testing.T, code string, extra ...entry) (string, error) {
	t.Helper()
	files := []outputFile{
		{name: sampleFile, types: append([]entry{{sampleType, "T"}}, extra...)},
		{name: "other", types: []entry{{"other.Kind", "Kind"}, {"other.Item", "Item"}}},
	}
	out, err := generate(sampleSource(t, code), files, nil)
	return strings.TrimPrefix(out[sampleFile+fileExt], header), err
}

func TestRenderTypes(t *testing.T) {
	tests := []struct {
		name, code, want string
		extra            []entry
	}{
		{
			name: "an unexported struct, required and optional fields",
			code: "type T struct {\n\tName string `json:\"name\"`\n\tCount int64 `json:\"count,omitempty\"`\n\tAt time.Time `json:\"at,omitzero\"`\n\tTook time.Duration `json:\"took\"`\n\tRatio float64 `json:\"ratio\"`\n\tOn bool\n\thidden int\n\tSkipped int `json:\"-\"`\n}\n",
			want: "\nexport interface T {\n  name: string;\n  count?: number;\n  at?: string;\n  took: number;\n  ratio: number;\n  On: boolean;\n}\n",
		},
		{
			name: "pointers, lists and maps",
			code: "type T struct {\n\tP *int `json:\"p\"`\n\tQ *int `json:\"q,omitempty\"`\n\tL []string `json:\"l\"`\n\tLP []*int `json:\"lp\"`\n\tB []byte `json:\"b\"`\n\tM map[string][]int `json:\"m\"`\n\tA any `json:\"a\"`\n\tR json.RawMessage `json:\"r\"`\n}\n",
			want: "\nexport interface T {\n  p: number | null;\n  q?: number;\n  l: string[];\n  lp: (number | null)[];\n  b: string;\n  m: Record<string, number[]>;\n  a: unknown;\n  r: unknown;\n}\n",
		},
		{
			name: "types of another file",
			code: "type T struct {\n\tItem other.Item `json:\"item\"`\n\tByKind map[other.Kind]other.Item `json:\"byKind\"`\n}\n",
			want: "\nimport type { Item, Kind } from './other';\n\nexport interface T {\n  item: Item;\n  byKind: Record<Kind, Item>;\n}\n",
		},
		{
			name: "a listed embedded struct is a base, any other is written out",
			code: "type loose struct {\n\tX int `json:\"x\"`\n}\n\ntype T struct {\n\t*other.Item\n\tloose\n\tY int `json:\"y\"`\n}\n",
			want: "\nimport type { Item } from './other';\n\nexport interface T extends Item {\n  x: number;\n  y: number;\n}\n",
		},
		{
			name: "tags",
			code: "type T struct {\n\tA string `json:\"a\" ts:\"Exclude<Kind, 'b'> | ''\"`\n\tB string `json:\"b\" ts:\"Kind,optional\"`\n\tC *int `json:\"c\" ts:\",optional\"`\n\tD int `json:\"d\" ts:\"-\"`\n\tE string `json:\"e\" ts:\"T\"`\n\tF any `json:\"f\" ts:\"GolemStatsDetail\"`\n}\n",
			want: "\nimport type { GolemStatsDetail } from '../types/golem';\nimport type { Kind } from './other';\n\nexport interface T {\n  a: Exclude<Kind, 'b'> | '';\n  b?: Kind;\n  c?: number | null;\n  e: T;\n  f: GolemStatsDetail;\n}\n",
		},
		{
			name: "comments",
			code: "// T is one thing. T stays.\ntype T struct {\n\t// RepoID is set with Name, as http.Name\n\t// is not. It ends with */.\n\tRepoID string `json:\"repoId\"`\n\tName string `json:\"name\"` // shown first\n}\n",
			want: "\n/** `T` is one thing. T stays. */\nexport interface T {\n  /**\n   * `repoId` is set with `name`, as http.Name\n   * is not. It ends with *\\/.\n   */\n  repoId: string;\n  /** shown first */\n  name: string;\n}\n",
		},
		{
			name: "a union keeps the order of the source and drops a repeated value",
			code: "type T string\n\nconst (\n\tZ T = \"z\"\n\tA T = \"a\"\n)\n\nconst Default = Z\n",
			want: "\nexport type T = 'z' | 'a';\n",
		},
		{
			name:  "a grouped type has its own comment",
			code:  "// Both.\ntype (\n\t// T is first.\n\tT struct{}\n\tu struct{}\n)\n",
			extra: []entry{{"sample.u", "U"}},
			want:  "\n/** `T` is first. */\nexport interface T {\n}\n\nexport interface U {\n}\n",
		},
		{
			name: "a struct that omitzero can leave out, and a pointer that omitempty can",
			code: "type T struct {\n\tAt time.Time `json:\"at,omitempty,omitzero\"`\n\tP *time.Time `json:\"p,omitempty\"`\n}\n",
			want: "\nexport interface T {\n  at?: string;\n  p?: string;\n}\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := renderSample(t, tt.code, tt.extra...)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

func TestRenderTypesRefusesWhatItWouldLoosen(t *testing.T) {
	field := func(f string) string { return "type T struct {\n\t" + f + "\n}\n" }
	tests := []struct{ name, code, want string }{
		{"no such type", "type U int\n", "declares no T"},
		{"not a type", "const T = 1\n", "not a defined type"},
		{"a string without constants", "type T string\n", "no constants"},
		{"a list", "type T []int\n", "cannot generate"},
		{"an unlisted struct", "type u struct{}\n\n" + field("U u `json:\"u\"`"), "add sample.u to typeFiles"},
		{"an unlisted union", "type u string\n\nconst v u = \"v\"\n\n" + field("U []u `json:\"u\"`"), "add sample.u to typeFiles"},
		{"an unlisted key", "type u string\n\nconst v u = \"v\"\n\n" + field("U map[u]int `json:\"u\"`"), "add sample.u to typeFiles"},
		{"a type outside the module", field("H http.Header `json:\"h\"`"), "cannot generate"},
		{"a function", field("F func() `json:\"f\"`"), "cannot generate"},
		{"a method set", field("E interface{ M() } `json:\"e\"`"), "cannot generate"},
		{"a complex number", field("C complex128 `json:\"c\"`"), "cannot generate"},
		{"a number sent as a string", field("N int `json:\"n,string\"`"), "not supported"},
		{"an embedded string", "type u string\n\n" + field("u"), "must be a struct"},
		{"an omitempty time", field("At time.Time `json:\"at,omitempty\"`"), "use omitzero"},
		{"an omitempty struct", field("I other.Item `json:\"i,omitempty\"`"), "use omitzero"},
		{"an omitempty struct with a tag", field("At time.Time `json:\"at,omitempty\" ts:\"string\"`"), "use omitzero"},
		{"a tag with an unknown type", field("A string `json:\"a\" ts:\"Nowhere\"`"), "names Nowhere"},
		{"source that does not parse", "type T struct {\n", "expected"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := renderSample(t, tt.code); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestLookupRefusesABareName(t *testing.T) {
	if _, err := newSource(t.TempDir()).lookup("T"); err == nil {
		t.Error("want an error")
	}
}
