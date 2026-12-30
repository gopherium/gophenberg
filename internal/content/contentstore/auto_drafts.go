// SPDX-License-Identifier: Apache-2.0

package contentstore

import (
	"context"
	"fmt"
	"time"
)

// DeleteAutoDrafts deletes the auto-drafts created before the given time and returns how many.
func (s *Store) DeleteAutoDrafts(ctx context.Context, createdBefore time.Time) (int, error) {
	deleted, err := s.backend.Pool.DeleteAutoDrafts(ctx, createdBefore)
	if err != nil {
		return 0, fmt.Errorf("%s: delete auto-drafts: %w", s.backend.Engine, err)
	}
	return int(deleted), nil
}
