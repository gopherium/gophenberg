// SPDX-License-Identifier: Apache-2.0

package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"

	dbsqlite "github.com/gopherium/framework/dbkit/sqlite"
	"github.com/gopherium/framework/gonsole"

	"github.com/gopherium/gophenberg/internal/pluginmigrations"
)

const (
	// versionTable is the goose version table of the core tables, beside the version tables of the other owners.
	versionTable = "core_goose_db_version"
	// accountsLookup reports whether the database holds the account table the core tables point at.
	accountsLookup = "SELECT EXISTS (SELECT 1 FROM sqlite_schema WHERE type = 'table' AND name = 'auth_users')"
)

// migrationSource holds the core migration files at its root.
var migrationSource = mustSub(migrations, "migrations")

// ErrNoAccounts reports that the core tables were to be migrated before the account tables they point at.
var ErrNoAccounts = errors.New("sqlite: the core tables need the account tables, so migrate the accounts first")

// errNoDatabaseFile rejects a handle whose main database has no file, such as an in-memory one.
var errNoDatabaseFile = errors.New("the handle has no database file, so it has no folder to lock")

// MigrateOptions sets how long to wait for a migration lock and how often to try to take it.
type MigrateOptions struct {
	LockWait time.Duration
	LockPoll time.Duration
}

// MigrateOptionsFrom reads the migration lock settings from env, each one left unset taking its documented default.
func MigrateOptionsFrom(env gonsole.Env) (MigrateOptions, error) {
	wait, err := env.Duration("SQLITE_MIGRATE_LOCK_WAIT", 30*time.Second)
	if err != nil {
		return MigrateOptions{}, err
	}
	poll, err := env.Duration("SQLITE_MIGRATE_LOCK_POLL", 250*time.Millisecond)
	if err != nil {
		return MigrateOptions{}, err
	}
	return MigrateOptions{LockWait: wait, LockPoll: poll}, nil
}

// Migrate applies the core table migrations to db under the migration lock of its file, after the account tables.
func Migrate(ctx context.Context, db *sql.DB, opts MigrateOptions) error {
	if err := checkAccounts(ctx, db); err != nil {
		return err
	}
	err := dbsqlite.Migrate(ctx, db, dbsqlite.Migrations{
		Table: versionTable, FS: migrationSource, Go: goMigrations(), LockWait: opts.LockWait, LockPoll: opts.LockPoll,
	})
	if err != nil {
		return fmt.Errorf("sqlite: apply migrations: %w", dbsqlite.Classify(err))
	}
	return nil
}

// MigratePlugin applies a plugin's files under db's file lock, recording each file's version in the file's transaction.
func MigratePlugin(
	ctx context.Context, db *sql.DB, migrationRun pluginmigrations.MigrationRun, opts MigrateOptions,
) error {
	err := dbsqlite.Migrate(ctx, db, dbsqlite.Migrations{
		Table: migrationRun.VersionTable, FS: migrationRun.Files, StatementsByVersion: versionStatementsOf(migrationRun),
		LockWait: opts.LockWait, LockPoll: opts.LockPoll,
	})
	if err != nil {
		return fmt.Errorf("sqlite: apply plugin migrations: %w", dbsqlite.Classify(err))
	}
	return nil
}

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

// lockedFolderOf returns the folder of the database file at path, open read-only and locked, and rejects an empty path.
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

// checkAccounts returns ErrNoAccounts when db holds no account table for the core tables to point at.
func checkAccounts(ctx context.Context, db *sql.DB) error {
	var found bool
	if err := db.QueryRowContext(ctx, accountsLookup).Scan(&found); err != nil {
		return fmt.Errorf("sqlite: look for the account tables: %w", err)
	}
	if !found {
		return ErrNoAccounts
	}
	return nil
}

// mustSub returns the subtree of fsys at dir, and panics when dir is not a valid path.
func mustSub(fsys fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		panic(err)
	}
	return sub
}
