// SPDX-License-Identifier: Apache-2.0

package postgres

import (
	"cmp"
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

const (
	// sessionTimeoutsOffQuery turns off the idle session, lock, statement and transaction timeouts of the session.
	sessionTimeoutsOffQuery = "SELECT set_config(name, '0', false) FROM pg_settings " +
		"WHERE name IN ('idle_session_timeout', 'lock_timeout', 'statement_timeout', 'transaction_timeout')"
	// pluginMigrationLockQuery takes the plugin migration lock for the session, waiting while another session holds it.
	pluginMigrationLockQuery = "SELECT pg_advisory_lock(hashtext('core.plugin_migrations'))"
	// pluginMigrationUnlockQuery releases the plugin migration lock of the session, answering false when it holds none.
	pluginMigrationUnlockQuery = "SELECT pg_advisory_unlock(hashtext('core.plugin_migrations'))"
)

// errSessionHasNoPluginMigrationLock reports an unlock on a session that did not hold the plugin migration lock.
var errSessionHasNoPluginMigrationLock = errors.New("the session did not hold the plugin migration lock")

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

// runOnPgxConn hands run the pgx connection of conn, so database/sql never pools a session whose context ended.
func runOnPgxConn(conn *sql.Conn, run func(pgxConn *pgx.Conn) error) error {
	return conn.Raw(func(driverConn any) error { return run(driverConn.(*stdlib.Conn).Conn()) })
}
