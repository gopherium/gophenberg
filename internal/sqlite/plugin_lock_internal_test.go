// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package sqlite

import (
	"errors"
	"io/fs"
	"path/filepath"
	"testing"
	"time"
)

// lockOptions are the lock settings of a take that has no other take to wait for.
var lockOptions = MigrateOptions{LockWait: time.Second, LockPoll: 10 * time.Millisecond}

func TestLockedFolderOfRejectsTheEmptyPathOfAnInMemoryDatabase(t *testing.T) {
	t.Parallel()

	folder, err := lockedFolderOf(t.Context(), "", lockOptions)

	if !errors.Is(err, errNoDatabaseFile) || folder != nil {
		t.Errorf("lockedFolderOf() with no database path = %v, %v, want no folder and errNoDatabaseFile", folder, err)
	}
}

func TestLockedFolderOfReportsAFolderItCannotOpen(t *testing.T) {
	t.Parallel()

	missingFolderFile := filepath.Join(t.TempDir(), "missing", "site.db")

	folder, err := lockedFolderOf(t.Context(), missingFolderFile, lockOptions)

	if !errors.Is(err, fs.ErrNotExist) || folder != nil {
		t.Errorf("lockedFolderOf() in a missing folder = %v, %v, want no folder and fs.ErrNotExist", folder, err)
	}
}
