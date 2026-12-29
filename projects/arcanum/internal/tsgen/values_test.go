package tsgen

import (
	"errors"
	"go/types"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/notification"
)

func TestConstants(t *testing.T) {
	const code = "// Limit is the most.\nconst Limit = 5\n\nconst (\n\t// Label is shown.\n\tLabel = \"it's \\\"on\\\"\"\n)\n\ntype T struct{}\n"
	tests := []struct {
		name    string
		entry   constantEntry
		want    string
		wantErr string
	}{
		{"a number", constantEntry{"sample.Limit", "LIMIT", ""}, "/** `LIMIT` is the most. */\nexport const LIMIT = 5;\n", ""},
		{"a string with a type", constantEntry{"sample.Label", "LABEL", "Kind"}, "/** `LABEL` is shown. */\nexport const LABEL: Kind = 'it\\'s \"on\"';\n", ""},
		{"not a constant", constantEntry{sampleType, "T", ""}, "", "not a constant"},
		{"no such constant", constantEntry{"sample.None", "NONE", ""}, "", "declares no None"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.entry.render(sampleSource(t, code))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Errorf("got %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

func TestValueFileFailures(t *testing.T) {
	none := func() (string, error) { return "", nil }
	tests := []struct {
		name string
		file valueFile
	}{
		{"a constant", valueFile{constants: []constantEntry{{"sample.None", "NONE", ""}}, computed: none}},
		{"computing", valueFile{computed: func() (string, error) { return "", errors.New("failed") }}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := generate(sampleSource(t, ""), nil, []valueFile{tt.file}); err == nil {
				t.Error("want an error")
			}
		})
	}
}

func TestObjectLiteral(t *testing.T) {
	got, err := objectLiteral(map[string]any{"a": "x", "b-c": []string{}})
	if want := "{\n    a: 'x',\n    'b-c': []\n  }"; err != nil || got != want {
		t.Errorf("got %q, %v; want %q", got, err, want)
	}
	if _, err := objectLiteral(func() {}); err == nil {
		t.Error("want an error for a value without a JSON form")
	}
}

// The lists that Go returns at run time have to hold every constant that the
// generated unions are made of, or the dashboard would leave one out.
func TestListsMatchTheUnions(t *testing.T) {
	src := newSource(moduleRoot)
	tests := []struct {
		goType, list string
	}{
		{"notification.Category", list(notification.AllCategories())},
		{"notification.Severity", list(notification.AllSeverities())},
		{"notification.DigestWindow", list(notification.AllDigestWindows())},
		{"familiar.WorktreeState", list(familiar.WorktreeStates())},
	}
	for _, tt := range tests {
		t.Run(tt.goType, func(t *testing.T) {
			obj, err := src.lookup(tt.goType)
			if err != nil {
				t.Fatal(err)
			}
			values := constantValues(asNamed(t, obj))
			if got := "[" + strings.Join(values, ", ") + "]"; got != tt.list {
				t.Errorf("constants %s, list %s", got, tt.list)
			}
		})
	}
}

func asNamed(t *testing.T, obj types.Object) *types.Named {
	t.Helper()
	named, ok := obj.Type().(*types.Named)
	if !ok {
		t.Fatalf("%s is not a defined type", obj.Name())
	}
	return named
}
