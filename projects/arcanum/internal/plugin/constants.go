package plugin

const (
	// EnvRepoPath is the variable that tells a plugin which repository it was run for.
	EnvRepoPath = "ARCANUM_REPO_PATH"

	logKeyParent       = "parent"
	manifestKeyEnabled = "enabled"
	logKeyPlugin       = "plugin"
	pluginTypeValue    = logKeyPlugin
	sourceTypeGit      = "git"
	sourceTypeLocal    = "local"
	sourceTypeRelease  = "release"
	// repoRootSubdir marks a plugin that is a whole repository.
	repoRootSubdir = "."
)
