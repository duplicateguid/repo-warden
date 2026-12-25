package plugin

import (
	"fmt"
	"os"
	"strconv"

	"gopkg.in/yaml.v3"
)

// setManifestEnabled toggles the top-level `enabled` field of a plugin/aspect
// manifest at manifestPath. label is used to qualify error messages (e.g.
// `plugin "x"` or `aspect "x"`). Shared by SetEnabled (runes) and
// SetAspectEnabled (aspects).
func setManifestEnabled(manifestPath, label string, enabled bool) error {
	return editManifest(manifestPath, label, func(mapping *yaml.Node) error {
		setMappingValue(mapping, manifestKeyEnabled, boolNode(enabled))
		return nil
	})
}

// writeInstallMetadata records where a plugin was installed from and, when
// enabled is non-nil, its enabled state. Everything else is left as written, so
// runes and aspects keep their own fields.
func writeInstallMetadata(manifestPath string, source SourceInfo, enabled *bool) error {
	return editManifest(manifestPath, manifestPath, func(mapping *yaml.Node) error {
		var node yaml.Node
		if err := node.Encode(source); err != nil {
			return fmt.Errorf("encoding source: %w", err)
		}
		setMappingValue(mapping, "source", &node)
		if enabled != nil {
			setMappingValue(mapping, manifestKeyEnabled, boolNode(*enabled))
		}
		return nil
	})
}

// editManifest applies edit to the manifest's root mapping, preserving comments
// and formatting via a yaml.Node round-trip.
func editManifest(manifestPath, label string, edit func(*yaml.Node) error) error {
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return fmt.Errorf("reading %s: %w", label, err)
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("parsing manifest for %s: %w", label, err)
	}

	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return fmt.Errorf("invalid manifest structure for %s", label)
	}

	mapping := doc.Content[0]
	if mapping.Kind != yaml.MappingNode {
		return fmt.Errorf("manifest root is not a mapping for %s", label)
	}

	if err := edit(mapping); err != nil {
		return err
	}

	out, err := yaml.Marshal(&doc)
	if err != nil {
		return fmt.Errorf("marshaling manifest for %s: %w", label, err)
	}

	return os.WriteFile(manifestPath, out, manifestFileMode)
}

func boolNode(v bool) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Value: strconv.FormatBool(v), Tag: "!!bool"}
}

func setMappingValue(mapping *yaml.Node, key string, value *yaml.Node) {
	for i := 0; i < len(mapping.Content)-1; i += 2 {
		if mapping.Content[i].Value == key {
			mapping.Content[i+1] = value
			return
		}
	}
	mapping.Content = append(mapping.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Value: key, Tag: "!!str"}, value)
}
