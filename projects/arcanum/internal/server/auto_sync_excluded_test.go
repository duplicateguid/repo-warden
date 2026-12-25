package server

import (
	"sync"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
)

func TestServerIsAutoSyncExcluded(t *testing.T) {
	repo := t.TempDir()
	id := git.PathToID(repo)
	tests := []struct {
		name     string
		excluded []string
		id       string
		want     bool
	}{
		{"excluded", []string{id}, id, true},
		{"not listed", []string{"other"}, id, false},
		{"empty", nil, id, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &config.Config{AutoSyncExcludedRepos: tt.excluded}
			s := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil })
			if got := s.IsAutoSyncExcluded(tt.id); got != tt.want {
				t.Fatalf("IsAutoSyncExcluded() = %v, want %v", got, tt.want)
			}
		})
	}
}

// Run with -race: toggling the exclusion list under cfgMu while readers use
// the accessor must not race.
func TestServerIsAutoSyncExcluded_ConcurrentToggle(t *testing.T) {
	id := git.PathToID(t.TempDir())
	s := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil })

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 500; i++ {
			list := []string{id}
			if i%2 == 0 {
				list = nil
			}
			s.cfgMu.Lock()
			s.cfg.AutoSyncExcludedRepos = list
			s.cfgMu.Unlock()
		}
	}()
	for r := 0; r < 4; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 500; i++ {
				_ = s.IsAutoSyncExcluded(id)
			}
		}()
	}
	wg.Wait()
}
