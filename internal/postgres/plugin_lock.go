// SPDX-License-Identifier: Apache-2.0

package postgres

import (
	"cmp"
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"time"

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
	openUnlockContext := unlockContextOpener(ctx)
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("postgres: take the plugin migration lock: %w", err)
	}
	for _, query := range []string{sessionTimeoutsOffQuery, pluginMigrationLockQuery} {
		if _, err := conn.ExecContext(ctx, query); err != nil {
			discardConnection(ctx, conn)
			return nil, fmt.Errorf("postgres: take the plugin migration lock: %w", err)
		}
	}
	return func() error {
		unlockCtx, cancel := openUnlockContext()
		defer cancel()
		return releasePluginMigrationLock(unlockCtx, conn)
	}, nil
}

// unlockContextOpener returns what opens an unlock context that keeps ctx's values and lasts the time ctx has left now.
func unlockContextOpener(ctx context.Context) func() (context.Context, context.CancelFunc) {
	detachedCtx := context.WithoutCancel(ctx)
	deadline, hasDeadline := ctx.Deadline()
	if !hasDeadline {
		return func() (context.Context, context.CancelFunc) { return context.WithCancel(detachedCtx) }
	}
	timeLeft := time.Until(deadline)
	return func() (context.Context, context.CancelFunc) { return context.WithTimeout(detachedCtx, timeLeft) }
}

// releasePluginMigrationLock releases the plugin migration lock of conn and discards conn.
func releasePluginMigrationLock(ctx context.Context, conn *sql.Conn) error {
	var isReleased bool
	err := conn.QueryRowContext(ctx, pluginMigrationUnlockQuery).Scan(&isReleased)
	discardConnection(ctx, conn)
	if err == nil && isReleased {
		return nil
	}
	return fmt.Errorf("postgres: release the plugin migration lock: %w", cmp.Or(err, errSessionHasNoPluginMigrationLock))
}

// discardConnection ends the session of conn and marks conn bad.
func discardConnection(ctx context.Context, conn *sql.Conn) {
	_ = conn.Raw(func(driverConn any) error {
		if pgxConn, isPgx := driverConn.(*stdlib.Conn); isPgx {
			_ = pgxConn.Conn().Close(ctx)
		}
		return driver.ErrBadConn
	})
}
