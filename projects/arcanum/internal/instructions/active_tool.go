package instructions

import "cmp"

// activeTool is the configured tool, or Claude if none is. If its home was not
// found and the other's was, it is that other one.
func activeTool(configured Tool, homes map[Tool]ToolHome) Tool {
	tool := cmp.Or(configured, ToolClaude)
	if homes[tool].Found {
		return tool
	}
	for other, home := range homes {
		if home.Found {
			return other
		}
	}
	return tool
}
