package security

import (
	"testing"
)

func TestParseGrypeOutput(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantLen  int
		validate func(t *testing.T, vulns []Vulnerability)
	}{
		{
			name: "standard multi-vulnerability output",
			input: `NAME                          INSTALLED              FIXED-IN   TYPE        VULNERABILITY     SEVERITY
github.com/opencontainers     1.0.2-dev              1.1.0      go-module   CVE-2024-21626    Critical
golang.org/x/crypto           v0.0.0-20210921155107   0.17.0     go-module   CVE-2023-48795    High
libssl1.1                     1.1.1f-1ubuntu2.16                 deb         CVE-2023-0286     Medium`,
			wantLen: 3,
			validate: func(t *testing.T, vulns []Vulnerability) {
				t.Helper()
				assertVuln(t, vulns[0], "github.com/opencontainers", "1.0.2-dev", "1.1.0", "go-module", "CVE-2024-21626", SeverityCritical)
				assertVuln(t, vulns[1], "golang.org/x/crypto", "v0.0.0-20210921155107", "0.17.0", "go-module", "CVE-2023-48795", SeverityHigh)
				assertVuln(t, vulns[2], "libssl1.1", "1.1.1f-1ubuntu2.16", "", "deb", "CVE-2023-0286", SeverityMedium)
			},
		},
		{
			name:    "empty output",
			input:   "",
			wantLen: 0,
		},
		{
			name: "header only, no vulnerabilities",
			input: `NAME                          INSTALLED              FIXED-IN   TYPE        VULNERABILITY     SEVERITY
`,
			wantLen: 0,
		},
		{
			name: "missing fixed-in column value",
			input: `NAME          INSTALLED   FIXED-IN   TYPE   VULNERABILITY   SEVERITY
libcurl       7.68.0                 deb    CVE-2022-1234   Low`,
			wantLen: 1,
			validate: func(t *testing.T, vulns []Vulnerability) {
				t.Helper()
				if vulns[0].FixedIn != "" {
					t.Fatalf("expected empty FixedIn, got %q", vulns[0].FixedIn)
				}
				if vulns[0].Severity != SeverityLow {
					t.Fatalf("expected Low severity, got %q", vulns[0].Severity)
				}
			},
		},
		{
			name: "mixed stderr noise around table",
			input: `[0000] WARN some grype warning
checking for updates...
NAME          INSTALLED   FIXED-IN   TYPE   VULNERABILITY   SEVERITY
zlib          1.2.11                 deb    CVE-2022-9999   High
Report written to output.json
[0001] INFO scan complete`,
			wantLen: 1,
			validate: func(t *testing.T, vulns []Vulnerability) {
				t.Helper()
				if vulns[0].Package != "zlib" {
					t.Fatalf("expected package 'zlib', got %q", vulns[0].Package)
				}
			},
		},
		{
			name: "single vulnerability",
			input: `NAME     INSTALLED   FIXED-IN   TYPE        VULNERABILITY    SEVERITY
openssl  1.1.1k      1.1.1l     deb         CVE-2021-3711    Critical`,
			wantLen: 1,
			validate: func(t *testing.T, vulns []Vulnerability) {
				t.Helper()
				assertVuln(t, vulns[0], "openssl", "1.1.1k", "1.1.1l", "deb", "CVE-2021-3711", SeverityCritical)
			},
		},
		{
			name: "all severity levels",
			input: `NAME    INSTALLED   FIXED-IN   TYPE   VULNERABILITY    SEVERITY
pkg-a   1.0         2.0        deb    CVE-0001         Critical
pkg-b   1.0         2.0        deb    CVE-0002         High
pkg-c   1.0         2.0        deb    CVE-0003         Medium
pkg-d   1.0         2.0        deb    CVE-0004         Low
pkg-e   1.0         2.0        deb    CVE-0005         Negligible`,
			wantLen: 5,
			validate: func(t *testing.T, vulns []Vulnerability) {
				t.Helper()
				expected := []Severity{SeverityCritical, SeverityHigh, SeverityMedium, SeverityLow, SeverityNegligible}
				for i, want := range expected {
					if vulns[i].Severity != want {
						t.Fatalf("vuln[%d]: expected severity %q, got %q", i, want, vulns[i].Severity)
					}
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			vulns, err := ParseGrypeOutput(tc.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(vulns) != tc.wantLen {
				t.Fatalf("expected %d vulnerabilities, got %d", tc.wantLen, len(vulns))
			}
			if tc.validate != nil {
				tc.validate(t, vulns)
			}
		})
	}
}

func TestParseSeverity(t *testing.T) {
	tests := []struct {
		input string
		want  Severity
	}{
		{"Critical", SeverityCritical},
		{"critical", SeverityCritical},
		{"CRITICAL", SeverityCritical},
		{"High", SeverityHigh},
		{"medium", SeverityMedium},
		{"LOW", SeverityLow},
		{"Negligible", SeverityNegligible},
		{"  High  ", SeverityHigh},
		{"banana", SeverityUnknown},
		{"", SeverityUnknown},
	}

	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			got := parseSeverity(tc.input)
			if got != tc.want {
				t.Fatalf("parseSeverity(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func assertVuln(t *testing.T, v Vulnerability, pkg, installed, fixedIn, typ, cve string, sev Severity) {
	t.Helper()
	if v.Package != pkg {
		t.Fatalf("Package: got %q, want %q", v.Package, pkg)
	}
	if v.Installed != installed {
		t.Fatalf("Installed: got %q, want %q", v.Installed, installed)
	}
	if v.FixedIn != fixedIn {
		t.Fatalf("FixedIn: got %q, want %q", v.FixedIn, fixedIn)
	}
	if v.Type != typ {
		t.Fatalf("Type: got %q, want %q", v.Type, typ)
	}
	if v.CVE != cve {
		t.Fatalf("CVE: got %q, want %q", v.CVE, cve)
	}
	if v.Severity != sev {
		t.Fatalf("Severity: got %q, want %q", v.Severity, sev)
	}
}
