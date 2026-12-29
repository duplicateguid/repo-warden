package scheduler

import (
	"testing"
	"time"

	"udit.ca/arcanum/internal/refresh"
)

func TestSchedulerSetLastResult(t *testing.T) {
	s := New(mockRunner{}, nil)
	finished := time.Now().Add(-time.Minute).Truncate(time.Second)
	summary := &refresh.Summary{FinishedAt: finished, TotalRepos: 2}

	s.SetLastResult(summary)

	if !s.LastRefreshed().Equal(finished) {
		t.Fatalf("LastRefreshed() = %v, want %v", s.LastRefreshed(), finished)
	}
	if s.LastResult() != summary {
		t.Fatalf("LastResult() did not return summary")
	}
}
