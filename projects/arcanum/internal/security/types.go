package security

import (
	"time"
)

// FixJobState is the persistable snapshot of a fix job.
type FixJobState struct {
	RepoID       string          `json:"repoId"`
	RepoPath     string          `json:"repoPath,omitempty"`
	Status       FixStatus       `json:"status"`
	Step         int             `json:"step"`
	Output       []string        `json:"output"`
	PRURL        string          `json:"prUrl,omitempty"`
	Error        string          `json:"error,omitempty"`
	VerifyDelta  *VerifyDelta    `json:"verifyDelta,omitempty"`
	StartedAt    time.Time       `json:"startedAt"`
	UpdatedAt    time.Time       `json:"updatedAt"`
	WorktreePath string          `json:"worktreePath,omitempty"`
	BranchName   string          `json:"branchName,omitempty"`
	CVEs         []Vulnerability `json:"cves,omitempty"`
	// AgentCLI is the AI CLI that ran the fix step, kept so a resumed job
	// credits the tool that actually produced the changes.
	AgentCLI string `json:"agentCli,omitempty"`
	// JobID is the background job that runs the fix, or ran it. It is empty for a
	// fix that ran in the daemon.
	JobID string `json:"jobId,omitempty"`
	// OutputBefore is how many lines of Output are of the runs before that of the
	// job, which the job's own output does not have.
	OutputBefore int `json:"outputBefore,omitempty"`
}

// Severity represents a vulnerability severity level.
type Severity string

const (
	SeverityCritical   Severity = "Critical"
	SeverityHigh       Severity = "High"
	SeverityMedium     Severity = "Medium"
	SeverityLow        Severity = "Low"
	SeverityNegligible Severity = "Negligible"
	SeverityUnknown    Severity = "Unknown"
)

// ScanStatus represents the current state of a security scan.
type ScanStatus string

const (
	StatusIdle     ScanStatus = "idle"
	StatusBuilding ScanStatus = "building"
	StatusScanning ScanStatus = "scanning"
	StatusComplete ScanStatus = "complete"
	StatusFailed   ScanStatus = "failed"
)

// FixStatus represents the current state of an AI-agent fix workflow.
type FixStatus string

const (
	FixIdle             FixStatus = "idle"
	FixCreatingWorktree FixStatus = "creating_worktree"
	FixAnalyzing        FixStatus = "analyzing"
	FixFixing           FixStatus = "fixing"
	FixCommitting       FixStatus = "committing"
	FixVerifying        FixStatus = "verifying"
	FixCreatingPR       FixStatus = "creating_pr"
	FixDone             FixStatus = "done"
	FixFailed           FixStatus = "failed"
	// FixClearing is what the API reports while the last fix is discarded. No
	// job has it and none is saved with it.
	FixClearing FixStatus = "clearing"
)

// Vulnerability represents a single security finding from grype.
type Vulnerability struct {
	Package     string   `json:"package"`
	Installed   string   `json:"installed"`
	FixedIn     string   `json:"fixedIn"`
	Type        string   `json:"type"`
	CVE         string   `json:"cve"`
	Severity    Severity `json:"severity"`
	Location    string   `json:"location,omitempty"`
	Description string   `json:"description,omitempty"`
	Link        string   `json:"link,omitempty"`
}

// ScanSummary holds aggregated vulnerability counts by severity.
type ScanSummary struct {
	Critical   int `json:"critical"`
	High       int `json:"high"`
	Medium     int `json:"medium"`
	Low        int `json:"low"`
	Negligible int `json:"negligible"`
	Total      int `json:"total"`
}

// ScanResult holds the complete output of a security scan for a repo.
type ScanResult struct {
	RepoID          string          `json:"repoId"`
	RepoPath        string          `json:"repoPath"`
	Branch          string          `json:"branch"`
	ScannedAt       time.Time       `json:"scannedAt"`
	Duration        string          `json:"duration"`
	Vulnerabilities []Vulnerability `json:"vulnerabilities"`
	Summary         ScanSummary     `json:"summary"`
	RawOutput       string          `json:"rawOutput"`
	Error           string          `json:"error,omitempty"`
	Status          ScanStatus      `json:"status"`
	// LastCompletedTotal is set on a failed result: how many vulnerabilities the
	// last scan that completed had found, if one had.
	LastCompletedTotal int `json:"lastCompletedTotal,omitempty"`
}

// completedTotal is how many vulnerabilities the last completed scan had found
// when this result was stored, 0 if none had completed or there is no result.
func (r *ScanResult) completedTotal() int {
	switch {
	case r == nil:
		return 0
	case r.Status == StatusComplete:
		return r.Summary.Total
	}
	return r.LastCompletedTotal
}

// ComputeSummary tallies vulnerabilities by severity and populates the Summary field.
func (r *ScanResult) ComputeSummary() {
	var s ScanSummary
	for _, v := range r.Vulnerabilities {
		switch v.Severity {
		case SeverityCritical:
			s.Critical++
		case SeverityHigh:
			s.High++
		case SeverityMedium:
			s.Medium++
		case SeverityLow:
			s.Low++
		case SeverityNegligible:
			s.Negligible++
		case SeverityUnknown:
			// counted only in total
		}
		s.Total++
	}
	r.Summary = s
}

// SeverityRank returns a numeric rank for sorting (lower = more severe).
func SeverityRank(s Severity) int {
	switch s {
	case SeverityCritical:
		return 0
	case SeverityHigh:
		return 1
	case SeverityMedium:
		return 2
	case SeverityLow:
		return 3
	case SeverityNegligible:
		return 4
	case SeverityUnknown:
		return 5
	default:
		return 6
	}
}
