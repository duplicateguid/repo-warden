package codex

import (
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const defaultCodexSource = "duplicateguid/repo-warden"

// CodexEntry represents a single plugin in the codex index.
type CodexEntry struct {
	Name        string   `yaml:"name"              json:"name"`
	Description string   `yaml:"description"       json:"description"`
	Author      string   `yaml:"author"            json:"author"`
	Source      string   `yaml:"source"            json:"source"`
	Tags        []string `yaml:"tags"              json:"tags"`
	Homepage    string   `yaml:"homepage,omitempty" json:"homepage,omitempty"`
	Type        string   `yaml:"type,omitempty"    json:"type,omitempty"` // aspects only
}

// CodexIndex is the full codex registry.
type CodexIndex struct {
	Version  int          `yaml:"version"  json:"version"`
	Updated  time.Time    `yaml:"updated"  json:"updated"`
	Runes    []CodexEntry `yaml:"runes"    json:"runes"`
	Aspects  []CodexEntry `yaml:"aspects"  json:"aspects"`
	Cantrips []CodexEntry `yaml:"cantrips" json:"cantrips"`
}

// codexHTTPClient bounds how long a codex index fetch can block on a slow or
// unreachable remote instead of hanging indefinitely on http.DefaultClient.
var codexHTTPClient = &http.Client{Timeout: 30 * time.Second}

// httpGetFn is replaceable for testing.
var httpGetFn = func(url string) ([]byte, error) {
	resp, err := codexHTTPClient.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, url)
	}
	return io.ReadAll(resp.Body)
}

// LoadIndex loads the embedded codex registry that ships with the binary.
// This is the primary index source — no network required.
func LoadIndex() (*CodexIndex, error) {
	data, err := EmbeddedRegistry.ReadFile("registry/codex.yaml")
	if err != nil {
		return nil, fmt.Errorf("reading embedded codex: %w", err)
	}
	return ParseIndex(data)
}

// FetchIndex fetches the codex index from the given source (GitHub org/repo shorthand).
func FetchIndex(source string) (*CodexIndex, error) {
	if source == "" {
		source = defaultCodexSource
	}

	// Build raw content URL for GitHub
	url := fmt.Sprintf("https://raw.githubusercontent.com/%s/main/codex.yaml", source)

	data, err := httpGetFn(url)
	if err != nil {
		return nil, fmt.Errorf("fetching codex from %s: %w", source, err)
	}

	var idx CodexIndex
	if err := yaml.Unmarshal(data, &idx); err != nil {
		return nil, fmt.Errorf("parsing codex index: %w", err)
	}

	return &idx, nil
}

// ParseIndex parses a codex index from raw YAML bytes.
func ParseIndex(data []byte) (*CodexIndex, error) {
	var idx CodexIndex
	if err := yaml.Unmarshal(data, &idx); err != nil {
		return nil, fmt.Errorf("parsing codex index: %w", err)
	}
	return &idx, nil
}

// Search returns entries matching the query by name, description, or tags.
func Search(idx *CodexIndex, query string) []CodexEntry {
	if query == "" {
		return AllEntries(idx)
	}
	q := strings.ToLower(query)
	var results []CodexEntry

	for _, e := range idx.Runes {
		if matchesQuery(e, q) {
			results = append(results, e)
		}
	}
	for _, e := range idx.Aspects {
		if matchesQuery(e, q) {
			results = append(results, e)
		}
	}
	for _, e := range idx.Cantrips {
		if matchesQuery(e, q) {
			results = append(results, e)
		}
	}
	return results
}

// AllEntries returns all runes, aspects, and cantrips in the index.
func AllEntries(idx *CodexIndex) []CodexEntry {
	all := make([]CodexEntry, 0, len(idx.Runes)+len(idx.Aspects)+len(idx.Cantrips))
	all = append(all, idx.Runes...)
	all = append(all, idx.Aspects...)
	all = append(all, idx.Cantrips...)
	return all
}

// Resolve looks up a name in the index and returns its source.
func Resolve(idx *CodexIndex, name string) (*CodexEntry, error) {
	for i := range idx.Runes {
		if idx.Runes[i].Name == name {
			return &idx.Runes[i], nil
		}
	}
	for i := range idx.Aspects {
		if idx.Aspects[i].Name == name {
			return &idx.Aspects[i], nil
		}
	}
	for i := range idx.Cantrips {
		if idx.Cantrips[i].Name == name {
			return &idx.Cantrips[i], nil
		}
	}
	return nil, fmt.Errorf("entry %q not found in codex", name)
}

func matchesQuery(e CodexEntry, q string) bool {
	if strings.Contains(strings.ToLower(e.Name), q) {
		return true
	}
	if strings.Contains(strings.ToLower(e.Description), q) {
		return true
	}
	for _, tag := range e.Tags {
		if strings.Contains(strings.ToLower(tag), q) {
			return true
		}
	}
	return false
}

// CantripDefinition mirrors the cantrip YAML schema used in plugins/cantrips/ files.
type CantripDefinition struct {
	Description string `yaml:"description" json:"description"`
	Run         string `yaml:"run"         json:"run"`
	Scope       string `yaml:"scope"       json:"scope"`
	Group       string `yaml:"group"       json:"group"`
	Output      string `yaml:"output"      json:"output"`
	Trigger     string `yaml:"trigger"     json:"trigger"`
	Ecosystem   string `yaml:"ecosystem,omitempty" json:"ecosystem,omitempty"`
	Condition   string `yaml:"condition,omitempty" json:"condition,omitempty"`
	Reason      string `yaml:"reason,omitempty"    json:"reason,omitempty"`
	Confirm     bool   `yaml:"confirm,omitempty"   json:"confirm,omitempty"`
	Detach      bool   `yaml:"detach,omitempty"    json:"detach,omitempty"`
}

// LoadCantripFiles reads all cantrip YAML files from the embedded registry
// and returns a merged map of name → definition.
func LoadCantripFiles() (map[string]CantripDefinition, error) {
	result := make(map[string]CantripDefinition)

	entries, err := fs.ReadDir(EmbeddedRegistry, "registry/cantrips")
	if err != nil {
		return nil, fmt.Errorf("reading embedded cantrips dir: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".yaml" {
			continue
		}

		data, err := EmbeddedRegistry.ReadFile("registry/cantrips/" + entry.Name())
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", entry.Name(), err)
		}

		var file map[string]CantripDefinition
		if err := yaml.Unmarshal(data, &file); err != nil {
			return nil, fmt.Errorf("parsing %s: %w", entry.Name(), err)
		}

		for name, def := range file {
			result[name] = def
		}
	}

	return result, nil
}
