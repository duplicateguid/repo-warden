package ui

import (
	"strings"
	"testing"
)

func TestStatusBadge(t *testing.T) {
	tests := []struct {
		status   string
		contains string // substring that must appear in output
	}{
		{"clean", "Clean"},
		{"uncommitted", "Uncommitted"},
		{"ahead", "Ahead"},
		{"behind", "Behind"},
		{"diverged", "Diverged"},
		{"conflict", "Conflict"},
		{"anything-else", "Unknown"},
		{"", "Unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.status, func(t *testing.T) {
			result := StatusBadge(tt.status)
			if result == "" {
				t.Error("StatusBadge returned empty string")
			}
			if !strings.Contains(result, tt.contains) {
				t.Errorf("StatusBadge(%q) = %q, want it to contain %q", tt.status, result, tt.contains)
			}
		})
	}
}

func TestStatusBadge_AllStatusesProduceDifferentOutput(t *testing.T) {
	statuses := []string{"clean", "uncommitted", "ahead", "behind", "diverged", "conflict"}
	seen := make(map[string]string)
	for _, s := range statuses {
		result := StatusBadge(s)
		if prev, exists := seen[result]; exists {
			t.Errorf("StatusBadge(%q) and StatusBadge(%q) produce same output", s, prev)
		}
		seen[result] = s
	}
}

func TestBanner(t *testing.T) {
	result := Banner()
	if result == "" {
		t.Error("Banner returned empty string")
	}
	if !strings.Contains(result, "Arcanum") {
		t.Errorf("Banner() = %q, want it to contain 'Arcanum'", result)
	}
}
