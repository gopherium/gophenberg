// SPDX-License-Identifier: Apache-2.0

package contentstore

import (
	"context"
	"fmt"
	"time"

	"github.com/gopherium/gophenberg/internal/content"
)

// DeleteAutoDrafts deletes the auto-drafts created before the given time and returns how many.
func (s *Store) DeleteAutoDrafts(ctx context.Context, createdBefore time.Time) (int, error) {
	deleted, err := s.backend.Pool.DeleteAutoDrafts(ctx, createdBefore)
	if err != nil {
		return 0, fmt.Errorf("%s: delete auto-drafts: %w", s.backend.Engine, err)
	}
	return int(deleted), nil
}

// saveAutoDraftAsDraft stores an auto-draft as a draft, all else unchanged, and leaves any other item as it is.
func saveAutoDraftAsDraft(ctx context.Context, queries Queries, stored ContentRow) error {
	if stored.Status != string(content.StatusAutoDraft) {
		return nil
	}
	stored.Status = string(content.StatusDraft)
	_, err := queries.UpdateContent(ctx, stored, stored.UpdatedAt)
	return err
}
