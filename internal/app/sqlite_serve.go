// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/gopherium/framework/gonsole"
)

// sqliteHandle returns the run's one handle that openHandle opens on a sqlite: address, nil on any other address.
func sqliteHandle(
	ctx context.Context, address string, openHandle func(context.Context) (*sql.DB, error),
) (*sql.DB, error) {
	if !onSQLite(address) {
		return nil, nil
	}
	return openHandle(ctx)
}

// reachSQLite pings the SQLite handle, marks the database reached for the boot guard, then migrates the file.
func (b boot) reachSQLite(ctx context.Context) error {
	if err := b.siteStores.sqliteDB.PingContext(ctx); err != nil {
		return fmt.Errorf("open the database: %w", err)
	}
	if err := b.guard.MarkDatabaseReached(); err != nil {
		return err
	}
	return applyMigrations(ctx, b.settings.databaseURL, b.siteStores.sqliteDB, sqliteMigrations(b.env))
}

// applyMigrations applies each schema step on db in order, naming the step a failure stopped at.
func applyMigrations(ctx context.Context, address string, db *sql.DB, steps []gonsole.Step) error {
	for _, step := range steps {
		if err := step.Apply(ctx, address, db); err != nil {
			return fmt.Errorf("migrate %s: %w", step.Name, err)
		}
	}
	return nil
}
