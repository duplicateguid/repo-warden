package terminal

import (
	"testing"
	"time"
)

func TestManagerCreateAndGet(t *testing.T) {
	m := NewManager(30 * time.Minute)
	defer m.CloseAll()

	dir := t.TempDir()
	sess, err := m.Create(dir, 80, 24)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if m.Get(sess.ID) != sess {
		t.Error("Get should return the created session")
	}
	if m.Count() != 1 {
		t.Errorf("Count = %d, want 1", m.Count())
	}
}

func TestManagerRemove(t *testing.T) {
	m := NewManager(30 * time.Minute)
	defer m.CloseAll()

	dir := t.TempDir()
	sess, err := m.Create(dir, 80, 24)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	m.Remove(sess.ID)
	if m.Get(sess.ID) != nil {
		t.Error("session should be removed")
	}
	if m.Count() != 0 {
		t.Errorf("Count = %d, want 0", m.Count())
	}
}

func TestManagerCloseAll(t *testing.T) {
	m := NewManager(30 * time.Minute)

	dir := t.TempDir()
	_, err := m.Create(dir, 80, 24)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	_, err = m.Create(dir, 80, 24)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	m.CloseAll()
	if m.Count() != 0 {
		t.Errorf("Count after CloseAll = %d, want 0", m.Count())
	}
}

func TestManagerGetNonexistent(t *testing.T) {
	m := NewManager(30 * time.Minute)
	defer m.CloseAll()

	if m.Get("nonexistent") != nil {
		t.Error("Get nonexistent should return nil")
	}
}

func TestManagerRemoveNonexistent(t *testing.T) {
	m := NewManager(30 * time.Minute)
	defer m.CloseAll()

	// Should not panic
	m.Remove("nonexistent")
}
