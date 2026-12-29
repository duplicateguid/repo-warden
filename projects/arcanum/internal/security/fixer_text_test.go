package security

import (
	"strings"
	"testing"

	"udit.ca/arcanum/internal/agentcli"
)

func TestBuildFixPrompt(t *testing.T) {
	cves := []Vulnerability{
		{
			Package:   "golang.org/x/crypto",
			Installed: "v0.0.0-20210921155107",
			FixedIn:   "0.17.0",
			Type:      "go-module",
			CVE:       "CVE-2023-48795",
			Severity:  SeverityHigh,
		},
		{
			Package:   "libssl1.1",
			Installed: "1.1.1f",
			FixedIn:   "",
			Type:      "deb",
			CVE:       "CVE-2023-0286",
			Severity:  SeverityCritical,
		},
	}

	prompt := buildFixPrompt("/home/user/my-repo", "main", cves)

	checks := []struct {
		name     string
		contains string
	}{
		{"repo name", "my-repo"},
		{"branch", "main"},
		{"first CVE id", "CVE-2023-48795"},
		{"first CVE severity", "High"},
		{"first CVE package", "golang.org/x/crypto"},
		{"fix version arrow", "\u2192 0.17.0"},
		{"second CVE id", "CVE-2023-0286"},
		{"second CVE severity", "Critical"},
		{"minimal changes instruction", "minimal, targeted changes"},
		{"build verification", "builds successfully"},
		{"go ecosystem", "go.mod"},
		{"java ecosystem", "pom.xml"},
		{"dotnet ecosystem", "csproj"},
		{"python ecosystem", "requirements.txt"},
		{"ruby ecosystem", "Gemfile"},
		{"npm ecosystem", "package.json"},
		{"transitive deps", "transitive dependency"},
		{"version conflicts", "Version conflicts"},
		{"version bump", "version.yaml"},
		{"alpha exception", "alpha"},
		{"patch only", "only patch"},
		{"changelog paths", "changelog.md or CHANGELOG.md"},
		{"no changelog creation", "If no changelog file exists, do NOT create one."},
	}

	for _, tc := range checks {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(prompt, tc.contains) {
				t.Fatalf("prompt missing %q:\n%s", tc.contains, prompt)
			}
		})
	}
}

func TestBuildCommitMessage(t *testing.T) {
	cves := []Vulnerability{
		{
			Package:   "pkg-a",
			Installed: "1.0.0",
			FixedIn:   "2.0.0",
			Type:      "go-module",
			CVE:       "CVE-2024-0001",
			Severity:  SeverityCritical,
		},
		{
			Package:   "pkg-b",
			Installed: "3.0.0",
			FixedIn:   "",
			Type:      "deb",
			CVE:       "CVE-2024-0002",
			Severity:  SeverityHigh,
		},
	}

	msg := buildCommitMessage(cves, agentcli.Claude)

	checks := []struct {
		name     string
		contains string
	}{
		{"title", "fix(security): remediate 2 CVEs"},
		{"first CVE", "CVE-2024-0001"},
		{"second CVE", "CVE-2024-0002"},
		{"fix version arrow", "\u2192 2.0.0"},
		{"co-author trailer", "Co-authored-by: Claude <noreply@anthropic.com>"},
	}

	for _, tc := range checks {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(msg, tc.contains) {
				t.Fatalf("commit message missing %q:\n%s", tc.contains, msg)
			}
		})
	}
}

func TestBuildPRBody(t *testing.T) {
	cves := []Vulnerability{
		{
			Package:   "openssl",
			Installed: "1.1.1k",
			FixedIn:   "1.1.1l",
			Type:      "deb",
			CVE:       "CVE-2021-3711",
			Severity:  SeverityCritical,
		},
	}

	body := buildPRBody(cves, nil, agentcli.Claude)

	checks := []struct {
		name     string
		contains string
	}{
		{"header", "Automated CVE Remediation"},
		{"count", "1 CVEs"},
		{"table header", "| CVE | Severity |"},
		{"CVE in table", "CVE-2021-3711"},
		{"severity in table", "Critical"},
		{"package in table", "openssl"},
		{"section title", "Vulnerabilities Targeted"},
	}

	for _, tc := range checks {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(body, tc.contains) {
				t.Fatalf("PR body missing %q:\n%s", tc.contains, body)
			}
		})
	}

	// No verification section when delta is nil.
	if strings.Contains(body, "Verification Scan Results") {
		t.Fatal("unexpected verification section when delta is nil")
	}
}

func TestBuildPRBodyWithDelta(t *testing.T) {
	cves := []Vulnerability{
		{
			Package: "openssl", Installed: "1.1.1k", FixedIn: "1.1.1l",
			Type: "deb", CVE: "CVE-2021-3711", Severity: SeverityCritical,
		},
		{
			Package: "curl", Installed: "7.68.0", FixedIn: "7.68.1",
			Type: "deb", CVE: "CVE-2021-2222", Severity: SeverityHigh,
		},
	}

	delta := &VerifyDelta{Before: 2, After: 1, Fixed: 1, Remaining: 1}
	body := buildPRBody(cves, delta, agentcli.Copilot)

	checks := []struct {
		name     string
		contains string
	}{
		{"verification header", "Verification Scan Results"},
		{"before count", "| 2"},
		{"after count", "| 1"},
		{"section title", "Vulnerabilities Targeted"},
		{"CVE entry", "CVE-2021-3711"},
	}

	for _, tc := range checks {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(body, tc.contains) {
				t.Fatalf("PR body missing %q:\n%s", tc.contains, body)
			}
		})
	}
}

func TestExtractPRURL(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "standard gh output",
			input: "https://github.com/user/repo/pull/42\n",
			want:  "https://github.com/user/repo/pull/42",
		},
		{
			name:  "multi-line with url",
			input: "Creating pull request...\nhttps://github.com/user/repo/pull/99\n",
			want:  "https://github.com/user/repo/pull/99",
		},
		{
			name:  "no url",
			input: "some output without a url",
			want:  "some output without a url",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := extractPRURL(tc.input)
			if got != tc.want {
				t.Fatalf("extractPRURL: got %q, want %q", got, tc.want)
			}
		})
	}
}
