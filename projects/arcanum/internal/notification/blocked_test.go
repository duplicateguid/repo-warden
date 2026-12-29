package notification

import (
	"strconv"
	"testing"
)

func TestBlocked(t *testing.T) {
	const detail = "uncommitted changes"
	many := make([]string, 10)
	for i := range many {
		many[i] = "f" + strconv.Itoa(i)
	}
	tests := []struct {
		name       string
		detail     string
		files      []string
		count      int
		wantTitle  string
		wantDetail string
	}{
		{
			name: "no files", detail: detail,
			wantTitle: "app cannot be synced", wantDetail: detail,
		},
		{
			name: "two files", detail: detail, files: []string{"a", "b"}, count: 2,
			wantTitle: "app cannot be synced: a, b", wantDetail: detail + "\nFiles in app: a, b",
		},
		{
			name: "more than are listed", files: many, count: 12,
			wantTitle:  "app cannot be synced: f0, f1, f2 and 9 more",
			wantDetail: "Files in app: f0, f1, f2, f3, f4, f5, f6, f7, f8, f9 and 2 more",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := Blocked("home-app", "app", tt.detail, tt.files, tt.count)
			if n.Type != EventRefreshBlocked || n.Severity != SeverityError || n.RepoID != "home-app" {
				t.Errorf("Blocked() = %+v", n)
			}
			if n.Title != tt.wantTitle || n.Detail != tt.wantDetail {
				t.Errorf("title = %q, detail = %q", n.Title, n.Detail)
			}
		})
	}
}
