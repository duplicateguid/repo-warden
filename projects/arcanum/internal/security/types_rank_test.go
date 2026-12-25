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
