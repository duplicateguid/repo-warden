package instructions

import (
	"gopkg.in/yaml.v3"
)

// maxYAMLBytes is the largest YAML text that is parsed. Its tree takes some
// 250 bytes of memory for each byte of text while it is read.
const maxYAMLBytes = 128 << 10

// mergeKey is the key that copies another mapping into one.
const mergeKey = "<<"

// parseYAML returns the first document of data as a tree of nodes, paid for by
// m. The tree is read as it is, and never decoded into maps or structs: the
// decoder compares every pair of a mapping's keys and expands aliases, which a
// small text can make very costly. It fails for a text that is too large, does
// not parse, or that there is no budget for.
func parseYAML(m *meter, data []byte) (root *yaml.Node, ok bool) {
	if len(data) > maxYAMLBytes || !m.spend(yamlCost*len(data)) {
		return nil, false
	}
	// The parser reports some malformed texts by panicking.
	defer func() {
		if recover() != nil {
			root, ok = nil, false
		}
	}()
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil || len(doc.Content) == 0 {
		return nil, false
	}
	return deref(doc.Content[0]), true
}

// deref is the node an alias stands for, or n itself.
func deref(n *yaml.Node) *yaml.Node {
	if n != nil && n.Kind == yaml.AliasNode && n.Alias != nil {
		return n.Alias
	}
	return n
}

// yamlPair is one key of a mapping and its value, with aliases followed.
type yamlPair struct {
	key   string
	value *yaml.Node
}

// pairs lists the keys of a mapping that are plain texts, with their values,
// each paid for by m. ok is false for a node that is no mapping, for one that
// merges another mapping in, whose keys are then not all known, and once the
// budget is used up.
func pairs(m *meter, n *yaml.Node) (list []yamlPair, ok bool) {
	if n == nil || n.Kind != yaml.MappingNode || !m.spend(len(n.Content)) {
		return nil, false
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		key := n.Content[i]
		if key.Kind != yaml.ScalarNode || key.Value == mergeKey {
			return nil, false
		}
		list = append(list, yamlPair{key.Value, deref(n.Content[i+1])})
	}
	return list, true
}

// scalars lists the texts of a node that is one text or a list of them, with
// aliases followed, at most limit of them. Each is paid for by m. ok is false
// for any other node, and once the budget is used up.
func scalars(m *meter, n *yaml.Node, limit int) (values []string, ok bool) {
	n = deref(n)
	if n == nil {
		return nil, false
	}
	if n.Kind == yaml.ScalarNode {
		return []string{n.Value}, m.spend(1)
	}
	if n.Kind != yaml.SequenceNode {
		return nil, false
	}
	for _, item := range n.Content[:min(len(n.Content), limit)] {
		item = deref(item)
		if item.Kind != yaml.ScalarNode || !m.spend(1) {
			return nil, false
		}
		values = append(values, item.Value)
	}
	return values, true
}
