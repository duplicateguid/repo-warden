package security

import "testing"

func TestSeverityRank(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		severity Severity
		want     int
	}{
		{name: "critical", severity: SeverityCritical, want: 0},
		{name: "high", severity: SeverityHigh, want: 1},
		{name: "medium", severity: SeverityMedium, want: 2},
		{name: "low", severity: SeverityLow, want: 3},
		{name: "negligible", severity: SeverityNegligible, want: 4},
		{name: "unknown", severity: SeverityUnknown, want: 5},
		{name: "default", severity: Severity("custom"), want: 6},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := SeverityRank(tc.severity); got != tc.want {
				t.Fatalf("SeverityRank(%q) = %d, want %d", tc.severity, got, tc.want)
			}
		})
	}
}

func TestCompletedTotal(t *testing.T) {
	tests := []struct {
		name   string
		result *ScanResult
		want   int
	}{
		{name: "no result"},
		{name: "completed", result: &ScanResult{Status: StatusComplete, Summary: ScanSummary{Total: 2}}, want: 2},
		{name: "failed", result: &ScanResult{Status: StatusFailed, LastCompletedTotal: 3}, want: 3},
		{name: "failed, none completed", result: &ScanResult{Status: StatusFailed}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.result.completedTotal(); got != tt.want {
				t.Errorf("completedTotal() = %d, want %d", got, tt.want)
			}
		})
	}
}
