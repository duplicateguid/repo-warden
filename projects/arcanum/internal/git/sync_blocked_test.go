package git

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestNewSyncBlock(t *testing.T) {
	many := make([]string, MaxBlockedFiles+2)
	for i := range many {
		many[i] = strconv.Itoa(i)
	}
	tests := []struct {
		name  string
		files []string
		want  []string
	}{
		{name: "none", want: []string{}},
		{name: "few", files: []string{"a", "b"}, want: []string{"a", "b"}},
		{name: "more than are listed", files: many, want: many[:MaxBlockedFiles]},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			block := NewSyncBlock(SyncBlockHidden, "work", "why", tt.files)
			if block.Reason != SyncBlockHidden || block.Branch != "work" || block.Detail != "why" {
				t.Errorf("NewSyncBlock() = %+v", block)
			}
			if block.Files == nil || !slices.Equal(block.Files, tt.want) || block.FileCount != len(tt.files) {
				t.Errorf("files = %v (%d), want %v (%d)", block.Files, block.FileCount, tt.want, len(tt.files))
			}
		})
	}
}

func TestSyncBlockIsLeftOutWhenNil(t *testing.T) {
	for name, value := range map[string]any{"result": SyncResult{}, "info": RepoInfo{}} {
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.ToLower(string(data)), "blocked") {
			t.Errorf("%s = %s, want no block", name, data)
		}
	}
}
