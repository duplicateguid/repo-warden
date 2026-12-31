package instructions

import (
	"strings"

	"gopkg.in/yaml.v3"
)

const frontmatterFence = "---"

// frontmatter is the fields read from a rule or an instructions file.
type frontmatter struct {
	Paths   patternList `yaml:"paths"`
	ApplyTo patternList `yaml:"applyTo"`
}

// patternList accepts a YAML list or a comma-separated string.
type patternList []string

// UnmarshalYAML implements yaml.Unmarshaler.
func (p *patternList) UnmarshalYAML(node *yaml.Node) error {
	var values []string
	if node.Kind == yaml.ScalarNode {
		values = []string{node.Value}
	} else if err := node.Decode(&values); err != nil {
		return err
	}
	for _, value := range values {
		*p = append(*p, splitPatterns(value)...)
	}
	return nil
}

// splitPatterns splits at the commas that are not inside braces.
func splitPatterns(value string) []string {
	var patterns []string
	depth, start := 0, 0
	add := func(end int) {
		if pattern := strings.TrimSpace(value[start:end]); pattern != "" {
			patterns = append(patterns, pattern)
		}
	}
	for i, r := range value {
		switch r {
		case '{':
			depth++
		case '}':
			depth--
		case ',':
			if depth <= 0 {
				add(i)
				start = i + 1
			}
		}
	}
	add(len(value))
	return patterns
}

// parseFrontmatter reads the block between the "---" lines that open a file.
// One that is missing or does not parse gives the zero value.
func parseFrontmatter(data []byte) frontmatter {
	text := strings.ReplaceAll(strings.TrimPrefix(string(data), "\ufeff"), "\r\n", "\n")
	rest, ok := strings.CutPrefix(text, frontmatterFence+"\n")
	if !ok {
		return frontmatter{}
	}
	block, _, ok := strings.Cut("\n"+rest, "\n"+frontmatterFence)
	if !ok {
		return frontmatter{}
	}
	var fm frontmatter
	if err := yaml.Unmarshal([]byte(block), &fm); err != nil {
		return frontmatter{}
	}
	return fm
}

// readFrontmatter reads the frontmatter of the file at path, if it may be read.
func (c *collector) readFrontmatter(s *scope, path string) frontmatter {
	resolved := c.walkPath(s, path).resolved
	if !c.mayServe(s, s.trust(), path, resolved) {
		return frontmatter{}
	}
	data, _, err := readCapped(resolved)
	if err != nil {
		return frontmatter{}
	}
	return parseFrontmatter(data)
}
