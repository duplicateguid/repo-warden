package security

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// sarifReport represents the top-level SARIF v2.1.0 structure.
type sarifReport struct {
	Runs []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool    sarifTool     `json:"tool"`
	Results []sarifResult `json:"results"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name    string      `json:"name"`
	Version string      `json:"version"`
	Rules   []sarifRule `json:"rules"`
}

type sarifRule struct {
	ID               string         `json:"id"`
	ShortDescription sarifMessage   `json:"shortDescription"`
	FullDescription  sarifMessage   `json:"fullDescription"`
	Help             sarifHelp      `json:"help"`
	Properties       sarifRuleProps `json:"properties"`
}

type sarifMessage struct {
	Text string `json:"text"`
}

type sarifHelp struct {
	Text string `json:"text"`
}

type sarifRuleProps struct {
	PURLs            []string `json:"purls"`
	SecuritySeverity string   `json:"security-severity"`
}

type sarifResult struct {
	RuleID  string       `json:"ruleId"`
	Level   string       `json:"level"`
	Message sarifMessage `json:"message"`
}

// ParseSARIFFile reads a SARIF file and returns parsed vulnerabilities.
func ParseSARIFFile(path string) ([]Vulnerability, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading SARIF file: %w", err)
	}
	return ParseSARIF(data)
}

// ParseSARIF parses SARIF JSON bytes into vulnerabilities.
// Each unique rule in the SARIF report becomes one Vulnerability.
func ParseSARIF(data []byte) ([]Vulnerability, error) {
	var report sarifReport
	if err := json.Unmarshal(data, &report); err != nil {
		return nil, fmt.Errorf("parsing SARIF JSON: %w", err)
	}

	if len(report.Runs) == 0 {
		return []Vulnerability{}, nil
	}

	run := report.Runs[0]
	vulns := make([]Vulnerability, 0, len(run.Tool.Driver.Rules))

	for _, rule := range run.Tool.Driver.Rules {
		v := parseRuleToVuln(rule)
		vulns = append(vulns, v)
	}

	return vulns, nil
}

// parseRuleToVuln extracts a Vulnerability from a SARIF rule.
// The help.text field contains structured key-value lines like:
//
//	Vulnerability GHSA-93m4-6634-74q7
//	Severity: medium
//	Package: vite
//	Version: 6.3.5
//	Fix Version: 6.4.1
//	Type: npm
func parseRuleToVuln(rule sarifRule) Vulnerability {
	fields := parseHelpText(rule.Help.Text)

	// Extract CVE/GHSA ID from the help text or fall back to rule ID
	cve := fields["vulnerability"]
	if cve == "" {
		// Rule ID format is like "GHSA-xxxx-yyyy-zzzz-package" or "CVE-xxxx-xxxxx-package"
		cve = extractVulnID(rule.ID)
	}

	severity := parseSeverity(fields["severity"])

	return Vulnerability{
		Package:     fields["package"],
		Installed:   fields["version"],
		FixedIn:     fields["fix version"],
		Type:        fields["type"],
		CVE:         cve,
		Severity:    severity,
		Location:    fields["location"],
		Description: rule.FullDescription.Text,
		Link:        extractLink(fields["link"]),
	}
}

// parseHelpText parses the structured key-value help text from a grype SARIF rule.
func parseHelpText(text string) map[string]string {
	fields := make(map[string]string)
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if idx := strings.Index(line, ": "); idx > 0 {
			key := strings.ToLower(strings.TrimSpace(line[:idx]))
			val := strings.TrimSpace(line[idx+2:])
			fields[key] = val
		}
	}
	return fields
}

// extractVulnID extracts the CVE or GHSA ID from a SARIF rule ID.
// Rule IDs look like "CVE-2024-21626-stdlib" or "GHSA-93m4-6634-74q7-vite".
func extractVulnID(ruleID string) string {
	if strings.HasPrefix(ruleID, "CVE-") {
		return extractPrefixedID(ruleID, "CVE-")
	}
	if strings.HasPrefix(ruleID, ghsaPrefix) {
		return extractGHSAID(ruleID)
	}
	return ruleID
}

// extractPrefixedID extracts "CVE-YYYY-NNNNN" from "CVE-YYYY-NNNNN-package".
// CVE IDs always have exactly two numeric segments after the prefix.
func extractPrefixedID(ruleID, prefix string) string {
	rest := ruleID[len(prefix):]
	parts := strings.SplitN(rest, "-", 3)
	if len(parts) < 2 {
		return ruleID
	}
	return prefix + parts[0] + "-" + parts[1]
}

// extractGHSAID extracts "GHSA-xxxx-yyyy-zzzz" from "GHSA-xxxx-yyyy-zzzz-package".
func extractGHSAID(ruleID string) string {
	// GHSA format is always GHSA-xxxx-yyyy-zzzz (4 segments of 4 chars)
	rest := ruleID[len(ghsaPrefix):]
	parts := strings.SplitN(rest, "-", 4)
	if len(parts) < 3 {
		return ruleID
	}
	return ghsaPrefix + parts[0] + "-" + parts[1] + "-" + parts[2]
}

// extractLink extracts the URL from a markdown link like "[text](url)".
func extractLink(s string) string {
	start := strings.Index(s, "(")
	end := strings.LastIndex(s, ")")
	if start >= 0 && end > start {
		return s[start+1 : end]
	}
	return s
}

// sarifDir returns the well-known directory where security SARIF reports are
// written for the given repo path.
func sarifDir(repoPath string) string {
	return filepath.Join(repoPath, artifactsDirName, sarifDirName, securityName)
}

// FindSARIFFiles looks for all SARIF output files in the repo's artifacts
// directory. When SBOMs exist, grype scans each one individually and writes
// multiple .sarif files (repo filesystem + one per container image), so
// callers that need the full result set must use this rather than
// FindSARIFFile. Returns paths sorted newest-first by modification time,
// with ties broken by file name for deterministic ordering. Returns an
// empty slice (never an error, never panics) if the directory is missing or
// unreadable.
func FindSARIFFiles(repoPath string) []string {
	dir := sarifDir(repoPath)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []string{}
	}

	type sarifEntry struct {
		name    string
		path    string
		modTime int64
	}

	var found []sarifEntry
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sarif") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		found = append(found, sarifEntry{
			name:    entry.Name(),
			path:    filepath.Join(dir, entry.Name()),
			modTime: info.ModTime().UnixNano(),
		})
	}

	sort.SliceStable(found, func(i, j int) bool {
		if found[i].modTime != found[j].modTime {
			return found[i].modTime > found[j].modTime
		}
		return found[i].name < found[j].name
	})

	paths := make([]string, 0, len(found))
	for _, f := range found {
		paths = append(paths, f.path)
	}
	return paths
}

// FindSARIFFile looks for the SARIF output file in the repo's artifacts directory.
// Returns the path to the most recent .sarif file, or empty string if none found.
//
// When SBOMs are scanned individually, multiple .sarif files may exist;
// prefer FindSARIFFiles and ParseSARIFFiles when the full set of reports is
// needed instead of silently discarding all but the newest.
func FindSARIFFile(repoPath string) string {
	paths := FindSARIFFiles(repoPath)
	if len(paths) == 0 {
		return ""
	}
	return paths[0]
}

// vulnKey uniquely identifies a vulnerability for dedupe purposes across
// multiple SARIF reports.
type vulnKey struct {
	cve       string
	pkg       string
	installed string
	typ       string
}

// ParseSARIFFiles parses every path in paths and merges the resulting
// vulnerabilities, deduping on (CVE, Package, Installed, Type). A single
// corrupt or unreadable file is skipped rather than failing the whole merge.
// An error is only returned when every supplied path failed to parse and at
// least one path was supplied.
func ParseSARIFFiles(paths []string) ([]Vulnerability, error) {
	seen := make(map[vulnKey]struct{})
	merged := make([]Vulnerability, 0, len(paths))

	var failures int
	for _, path := range paths {
		vulns, err := ParseSARIFFile(path)
		if err != nil {
			failures++
			continue
		}
		for _, v := range vulns {
			key := vulnKey{cve: v.CVE, pkg: v.Package, installed: v.Installed, typ: v.Type}
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			merged = append(merged, v)
		}
	}

	if len(paths) > 0 && failures == len(paths) {
		return nil, fmt.Errorf("failed to parse all %d SARIF file(s)", len(paths))
	}

	return merged, nil
}
