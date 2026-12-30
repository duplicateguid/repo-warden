package git

import (
	"errors"
	"testing"
)

func TestSyncResult_PushFailed(t *testing.T) {
	t.Parallel()
	refused := errors.New("refused")
	tests := []struct {
		name   string
		status string
		detail string
		want   bool
	}{
		{name: "reverted", status: SyncStatusFailed, detail: pushFailedDetail(refused, nil), want: true},
		{name: "not reverted", status: SyncStatusFailed, detail: pushFailedDetail(refused, refused), want: true},
		{name: "another failure", status: SyncStatusFailed, detail: "rebased onto origin/main, but submodules"},
		{name: "synced", status: SyncStatusSynced, detail: detailPushFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result := &SyncResult{Status: tt.status, Detail: tt.detail}
			if got := result.PushFailed(); got != tt.want {
				t.Errorf("PushFailed() = %v for %+v, want %v", got, result, tt.want)
			}
		})
	}
}
