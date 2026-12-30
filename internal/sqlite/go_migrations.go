// SPDX-License-Identifier: Apache-2.0

package sqlite

import (
	"context"
	"database/sql"

	"github.com/pressly/goose/v3"
)

// goMigrations returns the core migrations written in Go, each with a statement the SQL files cannot hold.
func goMigrations() []*goose.Migration {
	return []*goose.Migration{
		goose.NewGoMigration(32, &goose.GoFunc{RunTx: allowAutoDrafts}, &goose.GoFunc{RunTx: disallowAutoDrafts}),
	}
}

// allowAutoDrafts makes auto-draft a status a content item may hold.
func allowAutoDrafts(ctx context.Context, tx *sql.Tx) error {
	return execAll(ctx, tx,
		"ALTER TABLE core_content DROP CONSTRAINT content_status_check",
		"ALTER TABLE core_content ADD CONSTRAINT content_status_check CHECK ("+
			"status IN ('draft', 'pending', 'private', 'scheduled', 'published', 'trash', 'auto-draft'))",
	)
}

// disallowAutoDrafts deletes every auto-draft and makes auto-draft a status no content item may hold.
func disallowAutoDrafts(ctx context.Context, tx *sql.Tx) error {
	return execAll(ctx, tx,
		"DELETE FROM core_content WHERE status = 'auto-draft'",
		"ALTER TABLE core_content DROP CONSTRAINT content_status_check",
		"ALTER TABLE core_content ADD CONSTRAINT content_status_check CHECK ("+
			"status IN ('draft', 'pending', 'private', 'scheduled', 'published', 'trash'))",
	)
}

// execAll runs the statements in order and stops at the first that fails.
func execAll(ctx context.Context, tx *sql.Tx, statements ...string) error {
	for _, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
