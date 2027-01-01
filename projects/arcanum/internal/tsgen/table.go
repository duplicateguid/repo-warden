package tsgen

// A Go type is named here by its package, relative to internal/, and its own
// name.

// entry gives one Go type its name in TypeScript.
type entry struct {
	goType string // "git.RepoInfo", exported or not
	name   string // "RepoInfo"
}

// outputFile is one generated file of types, <name>.ts.
type outputFile struct {
	name  string
	types []entry
}

// typeFiles lists every generated type. A type that one of them uses must be
// listed too: generating fails otherwise, rather than writing a looser type.
var typeFiles = []outputFile{
	{name: "cluster", types: []entry{
		{"server.clusterHealthResponse", "ClusterHealthResponse"},
		{"server.clusterNodeSummary", "NodeSummary"},
		{"server.clusterPodSummary", "PodSummary"},
		{"server.problemPodsResponse", "ProblemPodsResponse"},
		{"server.problemPod", "ProblemPod"},
		{"server.nodeResourcesResponse", "NodeResourcesResponse"},
		{"server.nodeResources", "NodeResource"},
		{"server.clusterEventsResponse", "ClusterEventsResponse"},
		{"server.warningEvent", "WarningEvent"},
		{"server.clusterChartsResponse", "ClusterChartsResponse"},
		{"cluster.ChartMapping", "ChartMapping"},
		{"server.helmReleasesResponse", "HelmReleasesResponse"},
		{"server.helmRelease", "HelmRelease"},
		{"server.deployDriftResponse", "DeployDriftResponse"},
		{"server.deployDrift", "DeployDrift"},
	}},
	{name: "editor", types: []entry{
		{"server.openInEditorRequest", "OpenInEditorRequest"},
		{"server.EditorResponse", "EditorResponse"},
	}},
	{name: "familiars", types: []entry{
		{"git.WorktreeInfo", "WorktreeInfo"},
		{"git.Commit", "Commit"},
		{"familiar.WorktreeState", "WorktreeState"},
		{"familiar.SessionStatus", "SessionStatus"},
		{"familiar.Origin", "Origin"},
		{"familiar.Session", "Session"},
		{"familiar.PRRef", "PRRef"},
		{"familiar.Cleanup", "Cleanup"},
		{"familiar.Worktree", "RepoWorktree"},
		{"familiar.Familiar", "Familiar"},
		{"familiar.ListResponse", "FamiliarsResponse"},
		{"familiar.OpenMethod", "OpenMethod"},
		{"familiar.TerminalRequest", "TerminalRequest"},
		{"familiar.TerminalResponse", "TerminalResponse"},
		{"familiar.ResumeResponse", "ResumeResponse"},
		{"familiar.PruneSkip", "PruneSkip"},
		{"familiar.PruneResponse", "PruneResponse"},
	}},
	{name: "golem", types: []entry{
		{"server.golemCluster", "GolemCluster"},
		{"server.golemClusterState", "GolemClusterState"},
		{"server.golemClusterStatus", "GolemClusterStatus"},
		{"server.golemClustersResponse", "GolemClustersResponse"},
		{"golemstats.Bar", "GolemStatsBar"},
		{"golemstats.StepTime", "GolemStepTime"},
		{"golemstats.StepFailures", "GolemStepFailures"},
		{"golemstats.AchievementGroup", "GolemAchievementGroup"},
		{"golemstats.Tier", "GolemTier"},
		{"golemstats.Achievement", "GolemAchievement"},
		{"golemstats.Summary", "GolemStatsSummary"},
		{"server.golemStatsResponse", "GolemStatsResponse"},
	}},
	{name: "instructions", types: []entry{
		{"instructions.Tool", "InstructionTool"},
		{"instructions.Loads", "InstructionLoads"},
		{"instructions.Kind", "InstructionFindingKind"},
		{"instructions.File", "InstructionFile"},
		{"instructions.Repo", "InstructionRepo"},
		{"instructions.Finding", "InstructionFinding"},
		{"instructions.ToolHome", "InstructionToolHome"},
		{"instructions.Report", "InstructionsReport"},
		{"server.instructionFileResponse", "InstructionFileContent"},
		{"instructions.SetupState", "InstructionSetupState"},
		{"instructions.SetupRow", "InstructionSetupRow"},
		{"instructions.SetupPreview", "InstructionSetupPreview"},
		{"instructions.SetupInstallState", "InstructionSetupInstallState"},
		{"instructions.SetupInstall", "InstructionSetupInstall"},
		{"server.agentSessionKind", "InstructionAgentSessionKind"},
		{"server.agentSessionRequest", "StartAgentSessionRequest"},
		{"server.agentSessionResponse", "AgentSessionResponse"},
		{"instructions.Risk", "InstructionRisk"},
		{"instructions/proposal.Status", "InstructionProposalStatus"},
		{"instructions/proposal.Action", "InstructionProposalAction"},
		{"instructions/proposal.SummaryFile", "InstructionProposalFile"},
		{"instructions/proposal.Summary", "InstructionProposal"},
		{"instructions/proposal.LostUndo", "InstructionProposalLostUndo"},
		{"instructions/proposal.Dropped", "InstructionProposalDropped"},
		{"instructions/proposal.ChangeDetail", "InstructionProposalChange"},
		{"instructions/proposal.Detail", "InstructionProposalDetail"},
		{"server.proposalListResponse", "InstructionProposalList"},
		{"server.proposalWriteMode", "InstructionProposalWriteMode"},
		{"server.applyProposalRequest", "ApplyInstructionProposalRequest"},
		{"instructions/proposal.FixKind", "InstructionFixKind"},
		{"server.fixFindingRequest", "FixInstructionFindingRequest"},
		{"server.fixFindingResponse", "InstructionFixProposal"},
		{"instructions/pass.Kind", "InstructionPassKind"},
		{"instructions/pass.Status", "InstructionPassStatus"},
		{"instructions/pass.Pass", "InstructionPass"},
		{"server.passRequest", "InstructionPassRequest"},
		{"server.passResponse", "InstructionPassResponse"},
	}},
	{name: "jobs", types: []entry{
		{"jobs.Kind", "JobKind"},
		{"jobs.State", "JobState"},
		{"jobs.Step", "JobStep"},
		{"jobs.Session", "JobSession"},
		{"jobs.Fix", "JobFix"},
		{"jobs.Job", "Job"},
		{"jobs.ListResponse", "JobsResponse"},
		{"jobs.OutputLine", "JobOutputLine"},
		{"jobs.Runtime", "JobRuntime"},
	}},
	{name: "notifications", types: []entry{
		{"notification.Severity", "Severity"},
		{"notification.Category", "NotificationCategory"},
		{"notification.Notification", "NotificationData"},
		{"notification.DigestWindow", "DigestWindow"},
		{"notification.CategoryPreference", "CategoryPreference"},
		{"notification.DigestPreference", "DigestPreference"},
		{"notification.Preferences", "NotificationPreferences"},
		{"server.notificationListResponse", "NotificationListResponse"},
		{"server.testNotificationResponse", "TestNotificationResult"},
		{"notification.wsEnvelope", "NotificationSocketMessage"},
	}},
	{name: "plugins", types: []entry{
		{"config.Cantrip", "Cantrip"},
		{"cantrip.Result", "CantripResult"},
		{"server.cantripRunResponse", "CantripRunResponse"},
		{"server.runeListEntry", "RuneInfo"},
		{"server.srcInfo", "PluginSource"},
		{"server.aspectListEntry", "AspectInfo"},
		{"plugin.AspectTab", "AspectTab"},
	}},
	{name: "pullRequests", types: []entry{
		{"github.PRInfo", "PRInfo"},
		{"server.prBadge", "PRBadgeEntry"},
		{"server.prBadgesResponse", "PRBadgesResponse"},
		{"github.SearchRole", "SearchRole"},
		{"server.prItem", "SearchPRInfo"},
		{"server.prListResponse", "PRListResponse"},
		{"github.BulkPRTarget", "BulkPRTarget"},
		{"server.bulkResult", "BulkPRResult"},
		{"server.bulkPRActionResponse", "BulkPRActionResponse"},
	}},
	{name: "repos", types: []entry{
		{"git.RepoStatus", "RepoStatus"},
		{"git.RemoteProtocol", "RemoteProtocol"},
		{"git.SyncBlockReason", "SyncBlockReason"},
		{"git.SyncBlock", "SyncBlock"},
		{"git.RepoInfo", "RepoInfo"},
		{"familiar.RepoSummary", "RepoSummary"},
		{"server.scanResponse", "ScanResult"},
		{"config.RepoLabel", "RepoLabel"},
		{"docserver.Status", "DocsStatus"},
		{"docserver.State", "DocsState"},
		{"refresh.Summary", "RefreshSummary"},
		{"server.refreshStatusResponse", "RefreshStatus"},
		{"git.SyncResult", "SyncResult"},
		{"server.syncResponse", "SyncResponse"},
		{"rebaseassist.Status", "RebaseAssistStatus"},
		{"rebaseassist.Job", "RebaseAssistJob"},
		{"server.rebaseAssistResponse", "RebaseAssistResponse"},
		{"server.repoSyncRequest", "RepoSyncRequest"},
		{"server.amendResponse", "AmendResponse"},
	}},
	{name: "security", types: []entry{
		{"security.Severity", "Severity"},
		{"security.ScanStatus", "ScanStatus"},
		{"security.FixStatus", "FixStatus"},
		{"security.Vulnerability", "Vulnerability"},
		{"security.ScanSummary", "ScanSummary"},
		{"security.ScanResult", "ScanResult"},
	}},
	{name: "sessions", types: []entry{
		{"session.OutputLine", "SessionOutputLine"},
		{"session.SessionEntry", "SessionEntry"},
		{"session.RepoSession", "RepoSession"},
	}},
	{name: "settings", types: []entry{
		{"config.PRDisplayFields", "PRDisplayFields"},
		{"config.PRLayout", "PRLayout"},
		{"config.RepoEntry", "RepoEntry"},
		{"config.Config", "AppConfig"},
		{"agentcli.CLI", "AgentCli"},
		{"config.ClaudeConfig", "ClaudeConfig"},
		{"config.CopilotConfig", "CopilotConfig"},
		{"config.InstructionsConfig", "InstructionsConfig"},
		{"config.JobsConfig", "JobsConfig"},
		{"copilotmodels.Model", "CopilotModel"},
		{"server.copilotModelsResponse", "CopilotModels"},
		{"config.AppearanceConfig", "AppearanceConfig"},
		{"platform.Capabilities", "PlatformCapabilities"},
		{"server.versionResponse", "VersionInfo"},
	}},
	{name: "usage", types: []entry{
		{"usage.FeatureRow", "UsageCounterRow"},
		{"usage.ErrorGroup", "UsageErrorGroup"},
		{"usage.CantripRow", "UsageCantripRow"},
		{"usage.DayRow", "UsageDayRow"},
		{"usage.Report", "UsageReport"},
	}},
}

// plainTypes are the types written as a basic one: those that encoding/json
// writes in a form of its own, and a string whose values are not all known.
var plainTypes = map[string]string{
	"time.Time":                tsString, // RFC 3339
	"time.Duration":            tsNumber, // nanoseconds
	"encoding/json.RawMessage": tsUnknown,
	"notification.EventType":   tsString, // a digest's type is put together at run time
}

// handWritten are the types a ts tag may name that are written by hand, with
// the module each is in, relative to the generated files.
var handWritten = map[string]string{
	"GolemStatsDetail": "../types/golem",
}
