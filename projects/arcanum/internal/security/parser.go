package security

import (
	"strings"
)

// ParseGrypeOutput parses the plain-text table output from grype and returns
// a slice of Vulnerability structs. Non-table lines (stderr noise, blank lines)
// are silently skipped.
func ParseGrypeOutput(output string) ([]Vulnerability, error) {
	lines := strings.Split(output, "\n")

	headerIdx, columns := findHeader(lines)
	if headerIdx < 0 {
		return []Vulnerability{}, nil
	}

	var vulns []Vulnerability
	for _, line := range lines[headerIdx+1:] {
		if strings.TrimSpace(line) == "" {
			continue
		}
		v, ok := parseLine(line, columns)
		if ok {
			vulns = append(vulns, v)
		}
	}

	if vulns == nil {
		vulns = []Vulnerability{}
	}
	return vulns, nil
}

// columnPositions holds the start indices of each column in the grype header.
type columnPositions struct {
	name, installed, fixedIn, typ, vuln, severity int
}

// findHeader locates the header row and returns its index and column positions.
// Returns -1 if no header is found.
func findHeader(lines []string) (int, columnPositions) {
	for i, line := range lines {
		upper := strings.ToUpper(line)
		if !strings.Contains(upper, "NAME") || !strings.Contains(upper, "VULNERABILITY") {
			continue
		}
		if !strings.Contains(upper, "INSTALLED") || !strings.Contains(upper, "SEVERITY") {
			continue
		}
		cols := columnPositions{
			name:      strings.Index(upper, "NAME"),
			installed: strings.Index(upper, "INSTALLED"),
			fixedIn:   strings.Index(upper, "FIXED-IN"),
			typ:       strings.Index(upper, "TYPE"),
			vuln:      strings.Index(upper, "VULNERABILITY"),
			severity:  strings.Index(upper, "SEVERITY"),
		}
		if cols.fixedIn < 0 {
			cols.fixedIn = cols.typ // fall back: treat FIXED-IN as absent
		}
		return i, cols
	}
	return -1, columnPositions{}
}

// parseLine extracts a vulnerability from a single data line using column positions.
func parseLine(line string, cols columnPositions) (Vulnerability, bool) {
	if len(line) <= cols.name {
		return Vulnerability{}, false
	}

	v := Vulnerability{
		Package:   extractField(line, cols.name, cols.installed),
		Installed: extractField(line, cols.installed, cols.fixedIn),
		FixedIn:   extractField(line, cols.fixedIn, cols.typ),
		Type:      extractField(line, cols.typ, cols.vuln),
		CVE:       extractField(line, cols.vuln, cols.severity),
		Severity:  parseSeverity(extractField(line, cols.severity, len(line))),
	}

	// Require at least a package name and CVE to be a valid row
	if v.Package == "" || v.CVE == "" {
		return Vulnerability{}, false
	}
	return v, true
}

// extractField extracts and trims the substring between start and end column positions.
func extractField(line string, start, end int) string {
	if start < 0 || start >= len(line) {
		return ""
	}
	if end > len(line) {
		end = len(line)
	}
	if start >= end {
		return ""
	}
	return strings.TrimSpace(line[start:end])
}

// parseSeverity converts a severity string to the Severity type (case-insensitive).
func parseSeverity(s string) Severity {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "critical":
		return SeverityCritical
	case "high":
		return SeverityHigh
	case "medium":
		return SeverityMedium
	case "low":
		return SeverityLow
	case "negligible":
		return SeverityNegligible
	default:
		return SeverityUnknown
	}
}
