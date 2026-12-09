// SPDX-License-Identifier: Apache-2.0

package pluginsettingstest

import (
	"context"
	"maps"
	"sync"

	"github.com/gopherium/gophenberg/internal/pluginsettings"
)

var _ pluginsettings.Store = (*MemoryStore)(nil)

// MemoryStore keeps plugin records and the values saved for each plugin in memory.
type MemoryStore struct {
	mu      sync.Mutex
	records map[string]map[string]string
}

// NewMemoryStore returns an in-memory plugin settings store holding no record.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{records: make(map[string]map[string]string)}
}

// AddRecord adds a record for plugin id, keeping any values already saved for it.
func (m *MemoryStore) AddRecord(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	values := make(map[string]string, len(m.records[id]))
	maps.Copy(values, m.records[id])
	m.records[id] = values
	return nil
}

// Saved returns a copy of every saved value, leaving out each plugin with none.
func (m *MemoryStore) Saved(context.Context) (map[string]map[string]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	saved := make(map[string]map[string]string, len(m.records))
	for id, values := range m.records {
		if len(values) > 0 {
			saved[id] = maps.Clone(values)
		}
	}
	return saved, nil
}

// Change hands change a copy of plugin id's values and saves each value it answers, rejecting an id with no record.
func (m *MemoryStore) Change(
	_ context.Context, id string, change func(held map[string]string) (map[string]string, error),
) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	values, recorded := m.records[id]
	if !recorded {
		return pluginsettings.ErrNoRecord
	}
	answer, err := change(maps.Clone(values))
	if err != nil {
		return err
	}
	maps.Copy(values, answer)
	return nil
}
