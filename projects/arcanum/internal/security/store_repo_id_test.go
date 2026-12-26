package security

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"udit.ca/arcanum/internal/safepath"
)

// storeOps lists every Store method that takes a repo ID.
var storeOps = map[string]func(s *Store, id string) error{
	"Save":       func(s *Store, id string) error { return s.Save(&ScanResult{RepoID: id}) },
	"Get":        func(s *Store, id string) error { _, err := s.Get(id); return err },
	"GetSummary": func(s *Store, id string) error { _, _, err := s.GetSummary(id); return err },
	"Delete":     func(s *Store, id string) error { return s.Delete(id) },
	"SaveFixState": func(s *Store, id string) error {
		return s.SaveFixState(&FixJobState{RepoID: id})
	},
	"GetFixState":    func(s *Store, id string) error { _, err := s.GetFixState(id); return err },
	"DeleteFixState": func(s *Store, id string) error { return s.DeleteFixState(id) },
}

func TestStoreRejectsUnsafeRepoIDs(t *testing.T) {
	ids := map[string]string{
		"empty":            "",
		"current dir":      ".",
		"parent dir":       "..",
		"separator":        "a/b",
		"traversal":        "../victim",
		"hidden by prefix": "x/../../victim",
	}
	for op, call := range storeOps {
		for desc, id := range ids {
			t.Run(op+"/"+desc, func(t *testing.T) {
				root := t.TempDir()
				victim := filepath.Join(root, "victim.json")
				const content = `{"repoId":"victim"}`
				if err := os.WriteFile(victim, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
				dir := filepath.Join(root, "store")

				if err := call(NewStoreWithDir(dir), id); !errors.Is(err, safepath.ErrInvalidName) {
					t.Errorf("error = %v, want ErrInvalidName", err)
				}
				if got, err := os.ReadFile(victim); err != nil || string(got) != content {
					t.Errorf("file outside the store = %q, %v; want it untouched", got, err)
				}
				if _, err := os.Stat(dir); !os.IsNotExist(err) {
					t.Errorf("store dir stat error = %v, want nothing created", err)
				}
			})
		}
	}
}

func TestStoreAcceptsNormalRepoID(t *testing.T) {
	for op, call := range storeOps {
		t.Run(op, func(t *testing.T) {
			if err := call(NewStoreWithDir(t.TempDir()), "home-user-repo"); err != nil {
				t.Errorf("error = %v, want nil", err)
			}
		})
	}
}
