package security

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// testSarifDir mirrors the production sarifDir helper so tests exercise the
// same well-known path in exactly one place.
func testSarifDir(repoPath string) string {
	return sarifDir(repoPath)
}

func sarifFixture(ruleID, cve, severity, pkg, version, fixVersion, typ string) string {
	return `{
		"version": "2.1.0",
		"runs": [{
			"tool": {"driver": {"name": "grype", "rules": [{
				"id": "` + ruleID + `",
				"shortDescription": {"text": "test vuln"},
				"fullDescription": {"text": "test description"},
				"help": {"text": "Vulnerability ` + cve + `\nSeverity: ` + severity + `\nPackage: ` + pkg + `\nVersion: ` + version + `\nFix Version: ` + fixVersion + `\nType: ` + typ + `"},
				"properties": {"purls": [], "security-severity": "9.8"}
			}]}},
			"results": []
		}]
	}`
}

func TestParseSARIF(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantCount int
		wantFirst Vulnerability
		wantErr   bool
	}{
		{
			name: "valid SARIF with multiple rules",
			input: `{
				"version": "2.1.0",
				"runs": [{
					"tool": {
						"driver": {
							"name": "grype",
							"version": "0.110.0",
							"rules": [
								{
									"id": "GHSA-93m4-6634-74q7-vite",
									"shortDescription": {"text": "GHSA-93m4-6634-74q7 medium vulnerability for vite package"},
									"fullDescription": {"text": "vite allows server.fs.deny bypass via backslash on Windows"},
									"help": {
										"text": "Vulnerability GHSA-93m4-6634-74q7\nSeverity: medium\nPackage: vite\nVersion: 6.3.5\nFix Version: 6.4.1\nType: npm\nLocation: /projects/arcanum/pnpm-lock.yaml\nData Namespace: github:language:javascript\nLink: [GHSA-93m4-6634-74q7](https://github.com/advisories/GHSA-93m4-6634-74q7)"
									},
									"properties": {
										"purls": ["pkg:npm/vite@6.3.5"],
										"security-severity": "6.0"
									}
								},
								{
									"id": "CVE-2025-61726-stdlib",
									"shortDescription": {"text": "CVE-2025-61726 high vulnerability for stdlib package"},
									"fullDescription": {"text": "The net/url package does not set a limit on query parameters"},
									"help": {
										"text": "Vulnerability CVE-2025-61726\nSeverity: high\nPackage: stdlib\nVersion: go1.23.12\nFix Version: 1.24.12,1.25.6\nType: go-module\nLocation: /projects/arcanum/node_modules/esbuild/bin/esbuild\nLink: [CVE-2025-61726](https://nvd.nist.gov/vuln/detail/CVE-2025-61726)"
									},
									"properties": {
										"purls": ["pkg:golang/stdlib@1.23.12"],
										"security-severity": "7.5"
									}
								}
							]
						}
					},
					"results": []
				}]
			}`,
			wantCount: 2,
			wantFirst: Vulnerability{
				Package:     "vite",
				Installed:   "6.3.5",
				FixedIn:     "6.4.1",
				Type:        "npm",
				CVE:         "GHSA-93m4-6634-74q7",
				Severity:    SeverityMedium,
				Location:    "/projects/arcanum/pnpm-lock.yaml",
				Description: "vite allows server.fs.deny bypass via backslash on Windows",
				Link:        "https://github.com/advisories/GHSA-93m4-6634-74q7",
			},
		},
		{
			name:      "empty runs",
			input:     `{"version": "2.1.0", "runs": []}`,
			wantCount: 0,
		},
		{
			name:      "empty rules",
			input:     `{"version": "2.1.0", "runs": [{"tool": {"driver": {"name": "grype", "rules": []}}, "results": []}]}`,
			wantCount: 0,
		},
		{
			name:    "invalid JSON",
			input:   `{not json}`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vulns, err := ParseSARIF([]byte(tt.input))
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error but got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(vulns) != tt.wantCount {
				t.Fatalf("got %d vulnerabilities, want %d", len(vulns), tt.wantCount)
			}
			if tt.wantCount > 0 {
				got := vulns[0]
				want := tt.wantFirst
				if got.Package != want.Package {
					t.Errorf("Package = %q, want %q", got.Package, want.Package)
				}
				if got.Installed != want.Installed {
					t.Errorf("Installed = %q, want %q", got.Installed, want.Installed)
				}
				if got.FixedIn != want.FixedIn {
					t.Errorf("FixedIn = %q, want %q", got.FixedIn, want.FixedIn)
				}
				if got.Type != want.Type {
					t.Errorf("Type = %q, want %q", got.Type, want.Type)
				}
				if got.CVE != want.CVE {
					t.Errorf("CVE = %q, want %q", got.CVE, want.CVE)
				}
				if got.Severity != want.Severity {
					t.Errorf("Severity = %q, want %q", got.Severity, want.Severity)
				}
				if got.Location != want.Location {
					t.Errorf("Location = %q, want %q", got.Location, want.Location)
				}
				if got.Description != want.Description {
					t.Errorf("Description = %q, want %q", got.Description, want.Description)
				}
				if got.Link != want.Link {
					t.Errorf("Link = %q, want %q", got.Link, want.Link)
				}
			}
		})
	}
}

func TestExtractVulnID(t *testing.T) {
	tests := []struct {
		ruleID string
		want   string
	}{
		{"CVE-2025-61726-stdlib", "CVE-2025-61726"},
		{"CVE-2026-25679-stdlib", "CVE-2026-25679"},
		{"GHSA-93m4-6634-74q7-vite", "GHSA-93m4-6634-74q7"},
		{"GHSA-r5fr-rjxr-66jc-lodash", "GHSA-r5fr-rjxr-66jc"},
		{"GHSA-cxww-7g56-2vh6-actions/download-artifact", "GHSA-cxww-7g56-2vh6"},
		{"something-else", "something-else"},
	}

	for _, tt := range tests {
		t.Run(tt.ruleID, func(t *testing.T) {
			got := extractVulnID(tt.ruleID)
			if got != tt.want {
				t.Errorf("extractVulnID(%q) = %q, want %q", tt.ruleID, got, tt.want)
			}
		})
	}
}

func TestExtractLink(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"[GHSA-93m4-6634-74q7](https://github.com/advisories/GHSA-93m4-6634-74q7)", "https://github.com/advisories/GHSA-93m4-6634-74q7"},
		{"[CVE-2025-61726](https://nvd.nist.gov/vuln/detail/CVE-2025-61726)", "https://nvd.nist.gov/vuln/detail/CVE-2025-61726"},
		{"https://example.com", "https://example.com"},
		{"", ""},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := extractLink(tt.input)
			if got != tt.want {
				t.Errorf("extractLink(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestParseSARIFFile(t *testing.T) {
	t.Run("valid file", func(t *testing.T) {
		dir := t.TempDir()
		sarifPath := filepath.Join(dir, "test.sarif")
		content := `{
			"version": "2.1.0",
			"runs": [{
				"tool": {
					"driver": {
						"name": "grype",
						"rules": [{
							"id": "CVE-2024-1234-pkg",
							"shortDescription": {"text": "test vuln"},
							"fullDescription": {"text": "test description"},
							"help": {"text": "Vulnerability CVE-2024-1234\nSeverity: critical\nPackage: pkg\nVersion: 1.0.0\nFix Version: 1.0.1\nType: deb"},
							"properties": {"purls": [], "security-severity": "9.8"}
						}]
					}
				},
				"results": []
			}]
		}`
		if err := os.WriteFile(sarifPath, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}

		vulns, err := ParseSARIFFile(sarifPath)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(vulns) != 1 {
			t.Fatalf("got %d vulns, want 1", len(vulns))
		}
		if vulns[0].Severity != SeverityCritical {
			t.Errorf("Severity = %q, want Critical", vulns[0].Severity)
		}
	})

	t.Run("missing file", func(t *testing.T) {
		_, err := ParseSARIFFile("/nonexistent/path.sarif")
		if err == nil {
			t.Fatal("expected error for missing file")
		}
	})
}

func TestFindSARIFFile(t *testing.T) {
	t.Run("finds sarif file", func(t *testing.T) {
		dir := t.TempDir()
		sarifDir := testSarifDir(dir)
		if err := os.MkdirAll(sarifDir, 0755); err != nil {
			t.Fatal(err)
		}
		sarifFile := filepath.Join(sarifDir, "filesystem.sarif")
		if err := os.WriteFile(sarifFile, []byte("{}"), 0644); err != nil {
			t.Fatal(err)
		}

		got := FindSARIFFile(dir)
		if got != sarifFile {
			t.Errorf("FindSARIFFile = %q, want %q", got, sarifFile)
		}
	})

	t.Run("no sarif dir", func(t *testing.T) {
		dir := t.TempDir()
		got := FindSARIFFile(dir)
		if got != "" {
			t.Errorf("FindSARIFFile = %q, want empty", got)
		}
	})

	t.Run("empty sarif dir", func(t *testing.T) {
		dir := t.TempDir()
		sarifDir := testSarifDir(dir)
		if err := os.MkdirAll(sarifDir, 0755); err != nil {
			t.Fatal(err)
		}

		got := FindSARIFFile(dir)
		if got != "" {
			t.Errorf("FindSARIFFile = %q, want empty", got)
		}
	})
}

func TestFindSARIFFiles(t *testing.T) {
	t.Run("multiple files newest-first", func(t *testing.T) {
		dir := t.TempDir()
		sarifDir := testSarifDir(dir)
		if err := os.MkdirAll(sarifDir, 0755); err != nil {
			t.Fatal(err)
		}

		oldest := filepath.Join(sarifDir, "filesystem.sarif")
		middle := filepath.Join(sarifDir, "image-a.sarif")
		newest := filepath.Join(sarifDir, "image-b.sarif")
		for _, p := range []string{oldest, middle, newest} {
			if err := os.WriteFile(p, []byte("{}"), 0644); err != nil {
				t.Fatal(err)
			}
		}

		base := time.Now()
		if err := os.Chtimes(oldest, base, base); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(middle, base.Add(1*time.Minute), base.Add(1*time.Minute)); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(newest, base.Add(2*time.Minute), base.Add(2*time.Minute)); err != nil {
			t.Fatal(err)
		}

		got := FindSARIFFiles(dir)
		want := []string{newest, middle, oldest}
		if len(got) != len(want) {
			t.Fatalf("got %d files, want %d: %v", len(got), len(want), got)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("index %d: got %q, want %q", i, got[i], want[i])
			}
		}
	})

	t.Run("missing dir", func(t *testing.T) {
		dir := t.TempDir()
		got := FindSARIFFiles(dir)
		if len(got) != 0 {
			t.Errorf("got %v, want empty", got)
		}
	})

	t.Run("tie-break on equal mtime uses name order", func(t *testing.T) {
		dir := t.TempDir()
		sarifDir := testSarifDir(dir)
		if err := os.MkdirAll(sarifDir, 0755); err != nil {
			t.Fatal(err)
		}

		fileA := filepath.Join(sarifDir, "image-a.sarif")
		fileB := filepath.Join(sarifDir, "image-b.sarif")
		for _, p := range []string{fileB, fileA} {
			if err := os.WriteFile(p, []byte("{}"), 0644); err != nil {
				t.Fatal(err)
			}
		}

		same := time.Now()
		if err := os.Chtimes(fileA, same, same); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(fileB, same, same); err != nil {
			t.Fatal(err)
		}

		got := FindSARIFFiles(dir)
		want := []string{fileA, fileB}
		if len(got) != len(want) {
			t.Fatalf("got %d files, want %d: %v", len(got), len(want), got)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("index %d: got %q, want %q", i, got[i], want[i])
			}
		}
	})

	t.Run("empty dir", func(t *testing.T) {
		dir := t.TempDir()
		sarifDir := testSarifDir(dir)
		if err := os.MkdirAll(sarifDir, 0755); err != nil {
			t.Fatal(err)
		}
		got := FindSARIFFiles(dir)
		if len(got) != 0 {
			t.Errorf("got %v, want empty", got)
		}
	})

	t.Run("non-sarif files ignored", func(t *testing.T) {
		dir := t.TempDir()
		sarifDir := testSarifDir(dir)
		if err := os.MkdirAll(sarifDir, 0755); err != nil {
			t.Fatal(err)
		}
		sarifFile := filepath.Join(sarifDir, "filesystem.sarif")
		if err := os.WriteFile(sarifFile, []byte("{}"), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(sarifDir, "notes.txt"), []byte("hello"), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(sarifDir, "subdir.sarif"), 0755); err != nil {
			t.Fatal(err)
		}

		got := FindSARIFFiles(dir)
		if len(got) != 1 || got[0] != sarifFile {
			t.Errorf("got %v, want [%q]", got, sarifFile)
		}
	})
}

func TestParseSARIFFiles(t *testing.T) {
	t.Run("merges across files with dedupe", func(t *testing.T) {
		dir := t.TempDir()
		fileA := filepath.Join(dir, "a.sarif")
		fileB := filepath.Join(dir, "b.sarif")

		// fileA has lodash + vite; fileB has lodash (dup) + stdlib (new).
		contentA := `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"grype","rules":[` +
			`{"id":"GHSA-r5fr-rjxr-66jc-lodash","shortDescription":{"text":"t"},"fullDescription":{"text":"d1"},` +
			`"help":{"text":"Vulnerability GHSA-r5fr-rjxr-66jc\nSeverity: high\nPackage: lodash\nVersion: 4.17.23\nFix Version: 4.18.0\nType: npm"},` +
			`"properties":{"purls":[],"security-severity":"8.1"}},` +
			`{"id":"GHSA-93m4-6634-74q7-vite","shortDescription":{"text":"t"},"fullDescription":{"text":"d2"},` +
			`"help":{"text":"Vulnerability GHSA-93m4-6634-74q7\nSeverity: medium\nPackage: vite\nVersion: 6.3.5\nFix Version: 6.4.1\nType: npm"},` +
			`"properties":{"purls":[],"security-severity":"6.0"}}` +
			`]}},"results":[]}]}`
		contentB := `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"grype","rules":[` +
			`{"id":"GHSA-r5fr-rjxr-66jc-lodash","shortDescription":{"text":"t"},"fullDescription":{"text":"d1-dup"},` +
			`"help":{"text":"Vulnerability GHSA-r5fr-rjxr-66jc\nSeverity: high\nPackage: lodash\nVersion: 4.17.23\nFix Version: 4.18.0\nType: npm"},` +
			`"properties":{"purls":[],"security-severity":"8.1"}},` +
			`{"id":"CVE-2025-61726-stdlib","shortDescription":{"text":"t"},"fullDescription":{"text":"d3"},` +
			`"help":{"text":"Vulnerability CVE-2025-61726\nSeverity: high\nPackage: stdlib\nVersion: go1.23.12\nFix Version: 1.24.12\nType: go-module"},` +
			`"properties":{"purls":[],"security-severity":"7.5"}}` +
			`]}},"results":[]}]}`

		if err := os.WriteFile(fileA, []byte(contentA), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(fileB, []byte(contentB), 0644); err != nil {
			t.Fatal(err)
		}

		vulns, err := ParseSARIFFiles([]string{fileA, fileB})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(vulns) != 3 {
			t.Fatalf("got %d vulns, want 3 (deduped): %+v", len(vulns), vulns)
		}

		seenCVEs := make(map[string]bool)
		for _, v := range vulns {
			seenCVEs[v.CVE] = true
		}
		for _, want := range []string{"GHSA-r5fr-rjxr-66jc", "GHSA-93m4-6634-74q7", "CVE-2025-61726"} {
			if !seenCVEs[want] {
				t.Errorf("missing expected CVE %q in merged result", want)
			}
		}
	})

	t.Run("one corrupt one good file", func(t *testing.T) {
		dir := t.TempDir()
		good := filepath.Join(dir, "good.sarif")
		corrupt := filepath.Join(dir, "corrupt.sarif")

		if err := os.WriteFile(good, []byte(sarifFixture(
			"CVE-2024-1234-pkg", "CVE-2024-1234", "critical", "pkg", "1.0.0", "1.0.1", "deb")), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(corrupt, []byte("{not valid json"), 0644); err != nil {
			t.Fatal(err)
		}

		vulns, err := ParseSARIFFiles([]string{good, corrupt})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(vulns) != 1 {
			t.Fatalf("got %d vulns, want 1", len(vulns))
		}
		if vulns[0].CVE != "CVE-2024-1234" {
			t.Errorf("CVE = %q, want CVE-2024-1234", vulns[0].CVE)
		}
	})

	t.Run("all corrupt input errors", func(t *testing.T) {
		dir := t.TempDir()
		corrupt1 := filepath.Join(dir, "corrupt1.sarif")
		corrupt2 := filepath.Join(dir, "corrupt2.sarif")
		if err := os.WriteFile(corrupt1, []byte("{not valid"), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(corrupt2, []byte("also not valid"), 0644); err != nil {
			t.Fatal(err)
		}

		_, err := ParseSARIFFiles([]string{corrupt1, corrupt2})
		if err == nil {
			t.Fatal("expected error when all files fail to parse")
		}
	})

	t.Run("empty paths returns no error", func(t *testing.T) {
		vulns, err := ParseSARIFFiles(nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(vulns) != 0 {
			t.Errorf("got %v, want empty", vulns)
		}
	})
}

func TestParseSARIF_CVESecondVuln(t *testing.T) {
	input := `{
		"version": "2.1.0",
		"runs": [{
			"tool": {
				"driver": {
					"name": "grype",
					"rules": [
						{
							"id": "GHSA-r5fr-rjxr-66jc-lodash",
							"shortDescription": {"text": "GHSA-r5fr-rjxr-66jc high vulnerability for lodash package"},
							"fullDescription": {"text": "lodash vulnerable to Code Injection via _.template imports key names"},
							"help": {"text": "Vulnerability GHSA-r5fr-rjxr-66jc\nSeverity: high\nPackage: lodash\nVersion: 4.17.23\nFix Version: 4.18.0\nType: npm\nLocation: /pnpm-lock.yaml\nLink: [GHSA-r5fr-rjxr-66jc](https://github.com/advisories/GHSA-r5fr-rjxr-66jc)"},
							"properties": {"purls": ["pkg:npm/lodash@4.17.23"], "security-severity": "8.1"}
						}
					]
				}
			},
			"results": []
		}]
	}`

	vulns, err := ParseSARIF([]byte(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(vulns) != 1 {
		t.Fatalf("got %d vulns, want 1", len(vulns))
	}

	v := vulns[0]
	if v.CVE != "GHSA-r5fr-rjxr-66jc" {
		t.Errorf("CVE = %q, want GHSA-r5fr-rjxr-66jc", v.CVE)
	}
	if v.Package != "lodash" {
		t.Errorf("Package = %q, want lodash", v.Package)
	}
	if v.Severity != SeverityHigh {
		t.Errorf("Severity = %q, want High", v.Severity)
	}
	if v.FixedIn != "4.18.0" {
		t.Errorf("FixedIn = %q, want 4.18.0", v.FixedIn)
	}
}
