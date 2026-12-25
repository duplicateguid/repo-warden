package git

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// setupFiles creates files and directories in root from a map of relative paths to contents.
// A trailing "/" in the key creates a directory instead of a file.
func setupFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		full := filepath.Join(root, name)
		if name[len(name)-1] == '/' {
			if err := os.MkdirAll(full, 0o755); err != nil {
				t.Fatalf("mkdir %s: %v", name, err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdirall %s: %v", filepath.Dir(name), err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
}

// assertStringSlice compares two string slices, allowing both to be nil.
func assertStringSlice(t *testing.T, label string, got, want []string) {
	t.Helper()
	if want == nil {
		if got != nil {
			t.Fatalf("%s: want nil, got %v", label, got)
		}
		return
	}
	if len(got) != len(want) {
		t.Fatalf("%s: want %v, got %v", label, want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%s: want %v, got %v", label, want, got)
		}
	}
}

func TestDetectEcosystems(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{
			name:  "empty directory",
			files: nil,
			want:  nil,
		},
		{
			name:  "go.mod only",
			files: map[string]string{"go.mod": ""},
			want:  []string{"go"},
		},
		{
			name:  "go.mod and Dockerfile sorted",
			files: map[string]string{"go.mod": "", "Dockerfile": ""},
			want:  []string{"docker", "go"},
		},
		{
			name:  "package.json",
			files: map[string]string{"package.json": ""},
			want:  []string{"node"},
		},
		{
			name:  "Cargo.toml",
			files: map[string]string{"Cargo.toml": ""},
			want:  []string{"rust"},
		},
		{
			name:  "pyproject.toml",
			files: map[string]string{"pyproject.toml": ""},
			want:  []string{"python"},
		},
		{
			name:  "requirements.txt",
			files: map[string]string{"requirements.txt": ""},
			want:  []string{"python"},
		},
		{
			name:  "Makefile and go.mod",
			files: map[string]string{"Makefile": "", "go.mod": ""},
			want:  []string{"go", "make"},
		},
		{
			name: "lowercase taskfile.yml with golem marker",
			files: map[string]string{
				"taskfile.yml": "# Required by golem.\ntasks:\n  build:",
			},
			want: []string{"golem", "task"},
		},
		{
			name: "Taskfile.yml with golem marker",
			files: map[string]string{
				"Taskfile.yml": "# Required by golem\ntasks:\n  build:",
			},
			want: []string{"golem", "task"},
		},
		{
			name: "Taskfile.yml without golem marker",
			files: map[string]string{
				"Taskfile.yml": "tasks:\n  build:",
			},
			want: []string{"task"},
		},
		{
			name:  "Chart.yaml",
			files: map[string]string{"Chart.yaml": ""},
			want:  []string{"helm"},
		},
		{
			name:  "main.tf",
			files: map[string]string{"main.tf": ""},
			want:  []string{"terraform"},
		},
		{
			name:  ".terraform directory",
			files: map[string]string{".terraform/": ""},
			want:  []string{"terraform"},
		},
		{
			name: "all marker files present",
			files: map[string]string{
				"go.mod":         "",
				"package.json":   "",
				"Cargo.toml":     "",
				"pyproject.toml": "",
				"Dockerfile":     "",
				"Chart.yaml":     "",
				"Makefile":       "",
				"Taskfile.yml":   "# Required by golem",
				"Gemfile":        "",
				"main.tf":        "",
			},
			want: []string{
				"docker", "go", "golem", "helm", "make", "node",
				"python", "ruby", "rust", "task", "terraform",
			},
		},
		{
			name: "subdirectory detection via DetectEcosystems",
			files: map[string]string{
				"sub/go.mod": "",
			},
			want: []string{"go"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if tt.files != nil {
				setupFiles(t, dir, tt.files)
			}

			got := DetectEcosystems(dir)
			assertStringSlice(t, "tags", got, tt.want)
		})
	}
}

func TestDetectEcosystemsDeep(t *testing.T) {
	tests := []struct {
		name      string
		files     map[string]string
		wantTags  []string
		wantPaths map[string][]string
	}{
		{
			name:      "empty directory",
			files:     nil,
			wantTags:  nil,
			wantPaths: map[string][]string{},
		},
		{
			name:     "root marker returns dot path",
			files:    map[string]string{"go.mod": ""},
			wantTags: []string{"go"},
			wantPaths: map[string][]string{
				"go": {"."},
			},
		},
		{
			name: "subdirectory detection at depth 1",
			files: map[string]string{
				"services/api/package.json": "",
			},
			wantTags: []string{"node"},
			wantPaths: map[string][]string{
				"node": {filepath.Join("services", "api")},
			},
		},
		{
			name: "detection at depth 3 still works",
			files: map[string]string{
				"a/b/c/Cargo.toml": "",
			},
			wantTags: []string{"rust"},
			wantPaths: map[string][]string{
				"rust": {filepath.Join("a", "b", "c")},
			},
		},
		{
			name: "depth 4 not detected",
			files: map[string]string{
				"a/b/c/d/Cargo.toml": "",
			},
			wantTags:  nil,
			wantPaths: map[string][]string{},
		},
		{
			name: "skip node_modules",
			files: map[string]string{
				"node_modules/some-pkg/package.json": "",
			},
			wantTags:  nil,
			wantPaths: map[string][]string{},
		},
		{
			name: "skip vendor directory",
			files: map[string]string{
				"vendor/lib/go.mod": "",
			},
			wantTags:  nil,
			wantPaths: map[string][]string{},
		},
		{
			name: "skip .git directory",
			files: map[string]string{
				".git/hooks/Makefile": "",
			},
			wantTags:  nil,
			wantPaths: map[string][]string{},
		},
		{
			name: "multiple ecosystems at different paths",
			files: map[string]string{
				"go.mod":                  "",
				"frontend/package.json":   "",
				"services/api/Cargo.toml": "",
				"services/worker/go.mod":  "",
			},
			wantTags: []string{"go", "node", "rust"},
			wantPaths: map[string][]string{
				"go":   {".", filepath.Join("services", "worker")},
				"node": {"frontend"},
				"rust": {filepath.Join("services", "api")},
			},
		},
		{
			name: "same ecosystem at root and subdirectory",
			files: map[string]string{
				"go.mod":              "",
				"projects/lib/go.mod": "",
			},
			wantTags: []string{"go"},
			wantPaths: map[string][]string{
				"go": {".", filepath.Join("projects", "lib")},
			},
		},
		{
			name: "golem detection in subdirectory",
			files: map[string]string{
				"infra/Taskfile.yml": "# Required by golem\ntasks:",
			},
			wantTags: []string{"golem", "task"},
			wantPaths: map[string][]string{
				"golem": {"infra"},
				"task":  {"infra"},
			},
		},
		{
			name: "skip build and dist directories",
			files: map[string]string{
				"build/Dockerfile":  "",
				"dist/package.json": "",
				"target/Cargo.toml": "",
			},
			wantTags:  nil,
			wantPaths: map[string][]string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if tt.files != nil {
				setupFiles(t, dir, tt.files)
			}

			got := DetectEcosystemsDeep(dir)

			assertStringSlice(t, "Tags", got.Tags, tt.wantTags)

			if len(got.Paths) != len(tt.wantPaths) {
				t.Fatalf("Paths: want %d ecosystems, got %d\nwant: %v\ngot:  %v",
					len(tt.wantPaths), len(got.Paths), tt.wantPaths, got.Paths)
			}
			for eco, wantPaths := range tt.wantPaths {
				gotPaths, ok := got.Paths[eco]
				if !ok {
					t.Fatalf("Paths: missing ecosystem %q, got %v", eco, got.Paths)
				}
				sort.Strings(wantPaths)
				assertStringSlice(t, "Paths["+eco+"]", gotPaths, wantPaths)
			}
		})
	}
}

func TestDetectEcosystemsAt(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{
			name:  "empty directory",
			files: nil,
			want:  nil,
		},
		{
			name:  "go.mod",
			files: map[string]string{"go.mod": ""},
			want:  []string{"go"},
		},
		{
			name: "multiple markers",
			files: map[string]string{
				"go.mod":     "",
				"Dockerfile": "",
				"Makefile":   "",
			},
			want: []string{"docker", "go", "make"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if tt.files != nil {
				setupFiles(t, dir, tt.files)
			}

			got := detectEcosystemsAt(dir)
			sort.Strings(got)

			if tt.want == nil {
				if len(got) != 0 {
					t.Fatalf("want empty, got %v", got)
				}
				return
			}
			assertStringSlice(t, "ecosystems", got, tt.want)
		})
	}
}
