// SPDX-License-Identifier: Apache-2.0

package postgres

import (
	"cmp"
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io/fs"

	dbkitpg "github.com/gopherium/framework/dbkit/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/gopherium/gophenberg/internal/pluginmigrations"
)

// versionTable is goose's default version table, which records the core migrations.
const versionTable = "goose_db_version"

const (
	// sessionTimeoutsOffQuery turns off the idle session, lock, statement and transaction timeouts of the session.
	sessionTimeoutsOffQuery = "SELECT set_config(name, '0', false) FROM pg_settings " +
		"WHERE name IN ('idle_session_timeout', 'lock_timeout', 'statement_timeout', 'transaction_timeout')"
	// pluginMigrationLockQuery takes the plugin migration lock for the session, waiting while another session holds it.
	pluginMigrationLockQuery = "SELECT pg_advisory_lock(hashtext('core.plugin_migrations'))"
	// pluginMigrationUnlockQuery releases the plugin migration lock of the session, answering false when it holds none.
	pluginMigrationUnlockQuery = "SELECT pg_advisory_unlock(hashtext('core.plugin_migrations'))"
)

var migrationSource = mustSub(Migrations, "migrations")

// errSessionHasNoPluginMigrationLock reports an unlock on a session that did not hold the plugin migration lock.
var errSessionHasNoPluginMigrationLock = errors.New("the session did not hold the plugin migration lock")

// Migrate applies the core schema migrations on db under goose's advisory lock, opening nothing itself.
func Migrate(ctx context.Context, db *sql.DB) error {
	if err := dbkitpg.Migrate(ctx, db, dbkitpg.Migrations{Table: versionTable, FS: migrationSource}); err != nil {
		return fmt.Errorf("postgres: apply migrations: %w", dbkitpg.Classify(err))
	}
	return nil
}

// runContextTracer is a pgx tracer that gives every connect and query of a plugin run the context of the run.
type runContextTracer struct{ runCtx context.Context }

// TraceConnectStart returns the context of the run in place of the connect's own.
func (tracer runContextTracer) TraceConnectStart(context.Context, pgx.TraceConnectStartData) context.Context {
	return tracer.runCtx
}

// TraceConnectEnd does nothing.
func (runContextTracer) TraceConnectEnd(context.Context, pgx.TraceConnectEndData) {}

// TraceQueryStart returns the context of the run in place of the query's own.
func (tracer runContextTracer) TraceQueryStart(
	context.Context, *pgx.Conn, pgx.TraceQueryStartData,
) context.Context {
	return tracer.runCtx
}

// TraceQueryEnd does nothing.
func (runContextTracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// isPingNeeded reports that no session of a plugin run needs a ping before its next use.
func isPingNeeded(context.Context, stdlib.ShouldPingParams) bool { return false }

// MigratePlugin applies a plugin's files on a session of its own, recording each file's version in its transaction.
func MigratePlugin(ctx context.Context, config *pgx.ConnConfig, migrationRun pluginmigrations.MigrationRun) error {
	runConfig := *config
	runConfig.Tracer = runContextTracer{runCtx: ctx}
	var sessions []*pgx.Conn
	db := stdlib.OpenDB(runConfig, stdlib.OptionShouldPing(isPingNeeded),
		stdlib.OptionAfterConnect(func(_ context.Context, session *pgx.Conn) error {
			sessions = append(sessions, session)
			return nil
		}))
	defer func() { closeSessions(db, sessions) }()
	err := dbkitpg.Migrate(context.WithoutCancel(ctx), db, dbkitpg.Migrations{
		Table: migrationRun.VersionTable, FS: migrationRun.Files, StatementsByVersion: versionStatementsOf(migrationRun),
	})
	if err != nil {
		return fmt.Errorf("postgres: apply plugin migrations: %w", dbkitpg.Classify(err))
	}
	return nil
}

// closeSessions closes db and waits until each of its sessions is closed, one whose query was cut included.
func closeSessions(db *sql.DB, sessions []*pgx.Conn) {
	_ = db.Close()
	for _, session := range sessions {
		<-session.PgConn().CleanupDone()
	}
}

// LockPluginMigrations takes the plugin migration lock on a connection of its own from db and returns what releases it.
func LockPluginMigrations(ctx context.Context, db *sql.DB) (unlock func() error, err error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("postgres: take the plugin migration lock: %w", err)
	}
	for _, query := range []string{sessionTimeoutsOffQuery, pluginMigrationLockQuery} {
		err := runOnPgxConn(conn, func(pgxConn *pgx.Conn) error {
			_, err := pgxConn.Exec(ctx, query)
			return err
		})
		if err != nil {
			discardConnection(ctx, conn)
			return nil, fmt.Errorf("postgres: take the plugin migration lock: %w", err)
		}
	}
	return func() error { return releasePluginMigrationLock(ctx, conn) }, nil
}

// releasePluginMigrationLock unlocks the plugin migration lock of conn while ctx lasts, then ends the session of conn.
func releasePluginMigrationLock(ctx context.Context, conn *sql.Conn) error {
	defer discardConnection(ctx, conn)
	if ctx.Err() != nil {
		return nil
	}
	var isReleased bool
	err := runOnPgxConn(conn, func(pgxConn *pgx.Conn) error {
		return pgxConn.QueryRow(ctx, pluginMigrationUnlockQuery).Scan(&isReleased)
	})
	if err == nil && isReleased {
		return nil
	}
	return fmt.Errorf("postgres: release the plugin migration lock: %w", cmp.Or(err, errSessionHasNoPluginMigrationLock))
}

// discardConnection ends the session of conn and marks conn bad.
func discardConnection(ctx context.Context, conn *sql.Conn) {
	_ = runOnPgxConn(conn, func(pgxConn *pgx.Conn) error {
		_ = pgxConn.Close(ctx)
		return driver.ErrBadConn
	})
}

// runOnPgxConn calls run with the pgx connection of conn and returns its error.
func runOnPgxConn(conn *sql.Conn, run func(pgxConn *pgx.Conn) error) error {
	return conn.Raw(func(driverConn any) error { return run(driverConn.(*stdlib.Conn).Conn()) })
}

// mustSub returns the dir subtree of fsys and panics if it cannot be created.
func mustSub(fsys fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		panic(err)
	}
	return sub
}
