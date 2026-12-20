// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package sqlite_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gopherium/gophenberg/internal/sqlite"
)

const (
	// lockTakePrefix starts every error of a plugin migration lock that could not be taken.
	lockTakePrefix = "sqlite: take the plugin migration lock: "
	// lockReleasePrefix starts every error of a plugin migration lock that could not be released.
	lockReleasePrefix = "sqlite: release the plugin migration lock: "
	// shortLockWait is how long a take waits behind a held plugin migration lock before it gives up.
	shortLockWait = 100 * time.Millisecond
)

// shortWaitOptions are the lock settings of a take that gives up after shortLockWait.
var shortWaitOptions = sqlite.MigrateOptions{LockWait: shortLockWait, LockPoll: 10 * time.Millisecond}

// emptyFileDB returns a handle on a new empty database file in a folder of its own, closed when t ends.
func emptyFileDB(t *testing.T) *sql.DB {
	t.Helper()
	address, _ := emptyFile(t)
	return open(t, address, testSettings())
}

// takePluginMigrationLock takes the plugin migration lock of db under opts and fails t when it cannot.
func takePluginMigrationLock(t *testing.T, db *sql.DB, opts sqlite.MigrateOptions) func() error {
	t.Helper()
	unlock, err := sqlite.LockPluginMigrations(t.Context(), db, opts)
	if err != nil {
		t.Fatalf("LockPluginMigrations() error = %v, want the lock taken", err)
	}
	return unlock
}

func TestLockPluginMigrationsMakesASecondTakeGiveUpAfterTheLockWaitUntilTheFirstUnlocks(t *testing.T) {
	t.Parallel()

	db := emptyFileDB(t)
	firstUnlock := takePluginMigrationLock(t, db, testMigrate)

	startTime := time.Now()
	_, err := sqlite.LockPluginMigrations(t.Context(), db, shortWaitOptions)
	waitTime := time.Since(startTime)

	isWaitNamed := err != nil && strings.HasPrefix(err.Error(), lockTakePrefix) &&
		strings.Contains(err.Error(), "stayed locked past the lock wait of 100ms")
	if !isWaitNamed {
		t.Errorf("a second LockPluginMigrations() error = %v, want the lock wait named under %q", err, lockTakePrefix)
	}
	if waitTime < shortLockWait {
		t.Errorf("a second LockPluginMigrations() gave up after %v, want it to wait out the lock wait of %v",
			waitTime, shortLockWait)
	}
	if err := firstUnlock(); err != nil {
		t.Fatalf("the first unlock error = %v, want nil", err)
	}
	thirdUnlock := takePluginMigrationLock(t, db, shortWaitOptions)
	if err := thirdUnlock(); err != nil {
		t.Errorf("the unlock of a take after the first unlocked error = %v, want nil", err)
	}
}

func TestLockPluginMigrationsEndsAWaitWithItsContext(t *testing.T) {
	t.Parallel()

	db := emptyFileDB(t)
	firstUnlock := takePluginMigrationLock(t, db, testMigrate)
	defer func() { _ = firstUnlock() }()
	ctx, cancel := context.WithTimeout(t.Context(), shortLockWait)
	defer cancel()

	startTime := time.Now()
	_, err := sqlite.LockPluginMigrations(ctx, db, testMigrate)
	waitTime := time.Since(startTime)

	if !errors.Is(err, context.DeadlineExceeded) || !strings.HasPrefix(err.Error(), lockTakePrefix) {
		t.Errorf("LockPluginMigrations() past its context error = %v, want the deadline under %q", err, lockTakePrefix)
	}
	if waitTime >= testMigrate.LockWait {
		t.Errorf("LockPluginMigrations() gave up after %v, want its context to end the wait before the lock wait of %v",
			waitTime, testMigrate.LockWait)
	}
}

func TestLockPluginMigrationsRejectsLockSettingsAtZero(t *testing.T) {
	t.Parallel()

	db := emptyFileDB(t)

	for name, opts := range map[string]sqlite.MigrateOptions{
		"no lock settings": {},
		"no lock poll":     {LockWait: time.Second},
		"no lock wait":     {LockPoll: 10 * time.Millisecond},
	} {
		_, err := sqlite.LockPluginMigrations(t.Context(), db, opts)

		if err == nil || !strings.HasPrefix(err.Error(), lockTakePrefix) || !strings.Contains(err.Error(), "above zero") {
			t.Errorf("LockPluginMigrations() with %s error = %v, want the settings rejected under %q",
				name, err, lockTakePrefix)
		}
	}
}

func TestLockPluginMigrationsReportsAHandleItCannotRead(t *testing.T) {
	t.Parallel()

	db := emptyFileDB(t)
	if err := db.Close(); err != nil {
		t.Fatalf("Close() error = %v, want nil", err)
	}

	_, err := sqlite.LockPluginMigrations(t.Context(), db, testMigrate)

	if err == nil || !strings.HasPrefix(err.Error(), lockTakePrefix) {
		t.Errorf("LockPluginMigrations() on a closed handle error = %v, want the failed read under %q", err, lockTakePrefix)
	}
}

func TestLockPluginMigrationsReportsASecondUnlock(t *testing.T) {
	t.Parallel()

	unlock := takePluginMigrationLock(t, emptyFileDB(t), testMigrate)
	if err := unlock(); err != nil {
		t.Fatalf("the first unlock error = %v, want nil", err)
	}

	err := unlock()

	if !errors.Is(err, os.ErrClosed) || !strings.HasPrefix(err.Error(), lockReleasePrefix) {
		t.Errorf("a second unlock error = %v, want the closed folder under %q", err, lockReleasePrefix)
	}
}
