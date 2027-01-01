package instructions

// ToolDirs are the user directories of the tools, with the defaults filled in.
// They are as configured, and may be or lead through symlinks.
func (o Options) ToolDirs() map[Tool]string {
	o = o.withDefaults()
	return map[Tool]string{ToolClaude: o.ClaudeDir, ToolCopilot: o.CopilotDir}
}

// FileIDOf is the File.ID that a report gives to the file at path.
func FileIDOf(path string) string { return fileID(path) }

// IsTextName reports whether the extension of path is one of the text files that
// instructions are written in. It says nothing about what is at the path.
func IsTextName(path string) bool { return isText(path) }
