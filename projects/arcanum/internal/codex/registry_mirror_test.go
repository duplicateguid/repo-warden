package codex

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// plugins/ and the root codex.yaml are the published copies of the embedded
// registry. These tests fail when the two drift apart.

const (
	registryDir   = "registry"
	indexFileName = "codex.yaml"
)

var repoRoot = filepath.Join("..", "..", "..", "..")

// cantripIndexNames maps a cantrip file to its index name where the two differ:
// "golem" is already taken by the rune.
var cantripIndexNames = map[string]string{"golem": "golem-cantrips"}

func publishedDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(repoRoot, "plugins")
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		t.Skip("plugins directory not available in this build environment")
	}
	return dir
}

// treeFiles returns the content of every file under root, keyed by slash path,
// leaving out the index, which lives beside the trees rather than in plugins/.
func treeFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	tree := os.DirFS(root)
	err := fs.WalkDir(tree, ".", func(name string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || name == indexFileName {
			return walkErr
		}
		data, err := fs.ReadFile(tree, name)
		files[name] = string(data)
		return err
	})
	if err != nil {
		t.Fatalf("walking %s: %v", root, err)
	}
	return files
}

func TestPluginsMirrorRegistry(t *testing.T) {
	published := treeFiles(t, publishedDir(t))
	embedded := treeFiles(t, registryDir)

	for name, content := range embedded {
		if other, ok := published[name]; !ok {
			t.Errorf("registry/%s has no copy in plugins/", name)
		} else if other != content {
			t.Errorf("plugins/%s differs from registry/%s", name, name)
		}
	}
	for name := range published {
		if _, ok := embedded[name]; !ok {
			t.Errorf("plugins/%s has no copy in registry/", name)
		}
	}
}

func TestPublishedRuneExecutables(t *testing.T) {
	for _, name := range coreRuneNames {
		assertExecutable(t, filepath.Join(publishedDir(t), "runes", name, runeBinDir, name))
	}
}

func TestRootIndexMatchesEmbeddedIndex(t *testing.T) {
	publishedDir(t)
	root := readTestFile(t, filepath.Join(repoRoot, indexFileName))
	if root != readTestFile(t, filepath.Join(registryDir, indexFileName)) {
		t.Error("codex.yaml differs from registry/codex.yaml")
	}
}

func TestIndexListsBundledPlugins(t *testing.T) {
	idx, err := LoadIndex()
	if err != nil {
		t.Fatalf("LoadIndex() error: %v", err)
	}

	tests := []struct {
		kind    string
		entries []CodexEntry
		want    []string
	}{
		{"runes", idx.Runes, registryNames(t, "runes")},
		{"aspects", idx.Aspects, registryNames(t, "aspects")},
		{"cantrips", idx.Cantrips, registryNames(t, "cantrips")},
	}
	for _, tt := range tests {
		t.Run(tt.kind, func(t *testing.T) {
			got := make([]string, 0, len(tt.entries))
			for _, e := range tt.entries {
				got = append(got, e.Name)
			}
			slices.Sort(got)
			if !slices.Equal(got, tt.want) {
				t.Errorf("index %s = %v, want %v", tt.kind, got, tt.want)
			}
		})
	}
}

// Every embedded rune and aspect must also be registered for seeding.
func TestRegistryMatchesSeededNames(t *testing.T) {
	tests := []struct {
		kind   string
		seeded []string
	}{
		{"runes", coreRuneNames},
		{"aspects", bundledAspectNames},
	}
	for _, tt := range tests {
		t.Run(tt.kind, func(t *testing.T) {
			seeded := slices.Sorted(slices.Values(tt.seeded))
			if want := registryNames(t, tt.kind); !slices.Equal(seeded, want) {
				t.Errorf("seeded %s = %v, want %v", tt.kind, seeded, want)
			}
		})
	}
}

// registryNames returns the sorted index names of one kind of embedded plugin.
func registryNames(t *testing.T, kind string) []string {
	t.Helper()
	entries, err := fs.ReadDir(EmbeddedRegistry, registryDir+"/"+kind)
	if err != nil {
		t.Fatalf("reading embedded %s: %v", kind, err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		name := strings.TrimSuffix(e.Name(), ".yaml")
		if alias, ok := cantripIndexNames[name]; ok && !e.IsDir() {
			name = alias
		}
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}
