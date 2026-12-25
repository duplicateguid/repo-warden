package security

const (
	securityLabel = "security-fixes"
	securityName  = "security"

	// artifactsDirName, sarifDirName, and sbomsDirName name the well-known
	// artifact subdirectories under a repo's root. All artifact paths are
	// built from these so no directory name is duplicated inline.
	artifactsDirName = "artifacts"
	sarifDirName     = "sarif"
	sbomsDirName     = "sboms"

	// versionFileName is the golem version marker at a repo's root. Its
	// presence is the single definition of "this repo is golem-managed",
	// matching git.GetInfo (which drives the UI's hasGolem flag).
	versionFileName = "version.yaml"

	ghsaPrefix = "GHSA-"

	stepBuildingPromptMessage      = "Building agent prompt"
	stepInvokingAgentMessage       = "Invoking AI agent"
	stepCreatingGitWorktreeMessage = "Creating git worktree"
	stepCreatingPRMessage          = "Creating pull request"
	stepVerifyingFixesMessage      = "Verifying fixes"
)
