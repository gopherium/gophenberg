// SPDX-License-Identifier: Apache-2.0

package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"

	dbkitpg "github.com/gopherium/framework/dbkit/postgres"
	"github.com/pressly/goose/v3"
)

// versionTable is goose's default version table, which records the core migrations.
const versionTable = "goose_db_version"

var migrationSource = mustSub(Migrations, "migrations")

// Migrate applies the core schema migrations on db under goose's advisory lock, opening nothing itself.
func Migrate(ctx context.Context, db *sql.DB) error {
	if err := dbkitpg.Migrate(ctx, db, dbkitpg.Migrations{Table: versionTable, FS: migrationSource}); err != nil {
		return fmt.Errorf("postgres: apply migrations: %w", dbkitpg.Classify(err))
	}
	return nil
}

// MigratePlugin applies a plugin's files under its version table and goose's lock, answering what a failed run applied.
func MigratePlugin(ctx context.Context, db *sql.DB, pluginVersionTable string, files fs.FS) (int64, error) {
	if err := dbkitpg.Migrate(ctx, db, dbkitpg.Migrations{Table: pluginVersionTable, FS: files}); err != nil {
		return highestAppliedNumber(err), fmt.Errorf("postgres: apply plugin migrations: %w", dbkitpg.Classify(err))
	}
	return 0, nil
}

// highestAppliedNumber returns the highest file number a failed run applied before err, or zero.
func highestAppliedNumber(err error) int64 {
	var partialErr *goose.PartialError
	if !errors.As(err, &partialErr) {
		return 0
	}
	var highestNumber int64
	for _, result := range partialErr.Applied {
		highestNumber = max(highestNumber, result.Source.Version)
	}
	return highestNumber
}

// mustSub returns the dir subtree of fsys and panics if it cannot be created.
func mustSub(fsys fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		panic(err)
	}
	return sub
}
