package execguard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	calls       = "package p\n\nimport \"os/exec\"\n\nvar _ = exec.Command(\"git\")\n"
	empty       = "package p\n"
	callsOffset = "a.go:5 uses exec.Command:"
)

func TestInspect(t *testing.T) {
	tests := []struct {
		name   string
		files  map[string]string
		exempt map[string]string
		want   []string // a part of each problem, in order
	}{
		{
			name:  "a call",
			files: map[string]string{"a.go": calls},
			want:  []string{callsOffset},
		},
		{
			name:  "a call with a context",
			files: map[string]string{"a.go": "package p\n\nimport \"os/exec\"\n\nvar _ = exec.CommandContext(nil, \"git\")\n"},
			want:  []string{"uses exec.CommandContext"},
		},
		{
			name:  "the function passed on without a call",
			files: map[string]string{"a.go": "package p\n\nimport \"os/exec\"\n\nvar build = exec.Command\n"},
			want:  []string{callsOffset},
		},
		{
			name:  "an import under another name",
			files: map[string]string{"a.go": "package p\n\nimport run \"os/exec\"\n\nvar _ = run.Command(\"git\")\n"},
			want:  []string{callsOffset},
		},
		{
			name:  "a dot import",
			files: map[string]string{"a.go": "package p\n\nimport . \"os/exec\"\n\nvar _ = Command(\"git\")\n"},
			want:  []string{"a.go dot-imports"},
		},
		{
			name:  "a literal",
			files: map[string]string{"a.go": "package p\n\nimport \"os/exec\"\n\nvar _ = &exec.Cmd{Path: \"git\"}\n"},
			want:  []string{"uses exec.Cmd{}"},
		},
		{
			name: "what makes no command",
			files: map[string]string{
				"a.go": "package p\n\nimport \"os/exec\"\n\nvar _ *exec.Cmd\nvar _, _ = exec.LookPath(\"git\")\nvar _ = exec.ErrWaitDelay\n",
				"b.go": "package p\n\ntype maker struct{}\n\nfunc (maker) Command() {}\n\nfunc f(exec maker) { exec.Command() }\n",
			},
		},
		{
			name:  "a test file",
			files: map[string]string{"a.go": empty, "a_test.go": calls},
		},
		{
			name:  "files in directories below",
			files: map[string]string{"a.go": empty, "cmd/a.go": calls, "internal/x/y/a.go": calls},
			want:  []string{"cmd/a.go:5 uses", "internal/x/y/a.go:5 uses"},
		},
		{
			name: "directories left out",
			files: map[string]string{
				"a.go": empty, "internal/boundedexec/a.go": calls, "internal/boundedexec/sub/a.go": calls,
				"node_modules/m/a.go": calls, "testdata/a.go": calls, "vendor/a.go": calls,
				".cache/a.go": calls, "_old/a.go": calls,
			},
		},
		{
			name:  "a directory named like boundedexec elsewhere",
			files: map[string]string{"a.go": empty, "cmd/boundedexec/a.go": calls},
			want:  []string{"cmd/boundedexec/a.go:5"},
		},
		{
			name:   "an exempt file below",
			files:  map[string]string{"cmd/a.go": calls, "cmd/b.go": calls, "c.go": empty},
			exempt: map[string]string{"cmd/a.go": "reason"},
			want:   []string{"cmd/b.go:5"},
		},
		{
			name:   "an exempt file",
			files:  map[string]string{"a.go": calls, "b.go": empty},
			exempt: map[string]string{"a.go": "reason"},
		},
		{
			name:   "exemptions that are not needed",
			files:  map[string]string{"a.go": empty, "b.go": empty},
			exempt: map[string]string{"b.go": "reason", "gone.go": "reason"},
			want:   []string{"b.go is exempt", "gone.go is exempt"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := inspect(writePackage(t, tt.files), tt.exempt)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("problems = %q, want %d", got, len(tt.want))
			}
			for i, want := range tt.want {
				if !strings.Contains(got[i], want) {
					t.Errorf("problem %d = %q, want it to contain %q", i, got[i], want)
				}
			}
		})
	}
}

func TestInspectErrors(t *testing.T) {
	tests := []struct {
		name   string
		dir    func(t *testing.T) string
		exempt map[string]string
	}{
		{name: "nothing to check", dir: func(t *testing.T) string { return t.TempDir() }},
		{name: "everything exempt", exempt: map[string]string{"a.go": "reason"}, dir: func(t *testing.T) string {
			return writePackage(t, map[string]string{"a.go": calls})
		}},
		{name: "no directory", dir: func(t *testing.T) string { return filepath.Join(t.TempDir(), "gone") }},
		{name: "a file that does not parse", dir: func(t *testing.T) string {
			return writePackage(t, map[string]string{"a.go": "not go"})
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := inspect(tt.dir(t), tt.exempt); err == nil {
				t.Fatalf("inspect() = %q, want an error", got)
			}
		})
	}
}

func writePackage(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}
