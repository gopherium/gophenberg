// SPDX-License-Identifier: Apache-2.0

package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// errNoDatabaseFile rejects a handle whose main database has no file, such as an in-memory one.
var errNoDatabaseFile = errors.New("the handle has no database file, so it has no folder to lock")

// LockPluginMigrations takes the plugin migration lock on the folder of db's file and returns what releases it.
func LockPluginMigrations(ctx context.Context, db *sql.DB, opts MigrateOptions) (unlock func() error, err error) {
	if opts.LockWait <= 0 || opts.LockPoll <= 0 {
		return nil, fmt.Errorf("sqlite: take the plugin migration lock: LockWait and LockPoll must stand above zero, "+
			"got %v and %v", opts.LockWait, opts.LockPoll)
	}
	var path string
	err = db.QueryRowContext(ctx, mainFileLookup).Scan(&path)
	var folder *os.File
	if err == nil {
		folder, err = lockedFolderOf(ctx, path, opts)
	}
	if err != nil {
		return nil, fmt.Errorf("sqlite: take the plugin migration lock: %w", err)
	}
	return func() error {
		if err := folder.Close(); err != nil {
			return fmt.Errorf("sqlite: release the plugin migration lock: %w", err)
		}
		return nil
	}, nil
}

// lockedFolderOf returns the folder that holds the database file at path, open read-only and locked, rejecting no path.
func lockedFolderOf(ctx context.Context, path string, opts MigrateOptions) (*os.File, error) {
	if path == "" {
		return nil, errNoDatabaseFile
	}
	folder, err := os.Open(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	if err := lockFolder(ctx, folder, opts); err != nil {
		return nil, errors.Join(err, folder.Close())
	}
	return folder, nil
}

// lockFolder locks folder, trying every LockPoll until it succeeds, LockWait passes or ctx ends.
func lockFolder(ctx context.Context, folder *os.File, opts MigrateOptions) error {
	lockWaitTimer := time.NewTimer(opts.LockWait)
	defer lockWaitTimer.Stop()
	pollTicker := time.NewTicker(opts.LockPoll)
	defer pollTicker.Stop()
	for {
		err := syscall.Flock(int(folder.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return err
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for the folder %s: %w", folder.Name(), context.Cause(ctx))
		case <-lockWaitTimer.C:
			return fmt.Errorf("the folder %s stayed locked past the lock wait of %v", folder.Name(), opts.LockWait)
		case <-pollTicker.C:
		}
	}
}
