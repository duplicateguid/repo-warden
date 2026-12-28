package plugin

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// managerOps is what a kindManager does to the plugins of its kind. T is a
// discovered plugin and M its manifest.
type managerOps[T, M any] struct {
	noun       string // names the kind in errors
	name       func(*T) string
	discover   func(dir string) ([]*T, error)
	install    func(ctx context.Context, source, dir string, opts InstallOpts) (*M, error)
	setEnabled func(dir, name string, enabled bool) error
	update     func(ctx context.Context, name, dir string) (*UpdateResult, error)
}

// kindManager is the thread-safe management that runes and aspects share.
type kindManager[T, M any] struct {
	ops   managerOps[T, M]
	dir   string
	items map[string]*T
	mu    sync.RWMutex // guards items
	opMu  sync.Mutex   // serialises changes to the installed plugins
}

func newKindManager[T, M any](dir string, ops managerOps[T, M]) *kindManager[T, M] {
	m := &kindManager[T, M]{ops: ops, dir: dir}
	_ = m.Refresh()
	return m
}

// Refresh re-scans the directory.
func (m *kindManager[T, M]) Refresh() error {
	found, err := m.ops.discover(m.dir)
	if err != nil {
		return err
	}
	items := make(map[string]*T, len(found))
	for _, item := range found {
		items[m.ops.name(item)] = item
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.items = items
	return nil
}

// List returns everything the last scan found, sorted by name.
func (m *kindManager[T, M]) List() []*T {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make([]*T, 0, len(m.items))
	for _, item := range m.items {
		result = append(result, item)
	}
	slices.SortFunc(result, func(a, b *T) int {
		return strings.Compare(m.ops.name(a), m.ops.name(b))
	})
	return result
}

// Get returns the plugin the last scan found under name.
func (m *kindManager[T, M]) Get(name string) (*T, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	item, ok := m.items[name]
	if !ok {
		return nil, fmt.Errorf("%s %q not found", m.ops.noun, name)
	}
	return item, nil
}

// Install installs from source and refreshes the list.
func (m *kindManager[T, M]) Install(ctx context.Context, source string, opts InstallOpts) (*M, error) {
	return changed(m, func() (*M, error) { return m.ops.install(ctx, source, m.dir, opts) })
}

// Remove removes the named plugin and refreshes the list.
func (m *kindManager[T, M]) Remove(name string) error {
	_, err := changed(m, func() (*T, error) { return nil, Remove(name, m.dir) })
	return err
}

// SetEnabled toggles the named plugin's enabled state and refreshes the list.
func (m *kindManager[T, M]) SetEnabled(name string, enabled bool) error {
	_, err := changed(m, func() (*T, error) { return nil, m.ops.setEnabled(m.dir, name, enabled) })
	return err
}

// Update updates the named plugin and refreshes the list.
func (m *kindManager[T, M]) Update(ctx context.Context, name string) (*UpdateResult, error) {
	return changed(m, func() (*UpdateResult, error) { return m.ops.update(ctx, name, m.dir) })
}

// changed runs one change with no other in progress, and refreshes the list if
// it succeeds. A failed change returns nil.
func changed[R, T, M any](m *kindManager[T, M], change func() (*R, error)) (*R, error) {
	m.opMu.Lock()
	defer m.opMu.Unlock()

	result, err := change()
	if err != nil {
		return nil, err
	}
	_ = m.Refresh()
	return result, nil
}
