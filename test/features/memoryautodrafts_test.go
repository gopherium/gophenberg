// SPDX-License-Identifier: Apache-2.0

package features_test

import (
	"context"
	"time"

	"github.com/gopherium/gophenberg/internal/content"
)

// DeleteAutoDrafts removes the auto-drafts created before the given time and returns how many.
func (s *memoryContent) DeleteAutoDrafts(_ context.Context, createdBefore time.Time) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	deleted := 0
	for id, stored := range s.items {
		if stored.Status == content.StatusAutoDraft && stored.CreatedAt.Before(createdBefore) {
			s.drop(id)
			deleted++
		}
	}
	return deleted, nil
}

// deleteAutoDraftsOfType removes the auto-drafts of the type.
func (s *memoryContent) deleteAutoDraftsOfType(typeKey string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, stored := range s.items {
		if stored.Status == content.StatusAutoDraft && stored.Type == typeKey {
			s.drop(id)
		}
	}
}
