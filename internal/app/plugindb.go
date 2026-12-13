// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/gopherium/framework/dbkit"
	dbkitpg "github.com/gopherium/framework/dbkit/postgres"
	"github.com/gopherium/framework/gonsole"

	"github.com/gopherium/gophenberg/sdk"
)

// errShareUnopened rejects a statement a plugin runs before every plugin registered and each one while describing.
var errShareUnopened = errors.New("the plugin database share opens once every plugin registered")

// errShareOnSQLite rejects every statement a plugin runs on a SQLite database, where the share stays closed.
var errShareOnSQLite = errors.New("the plugin database share is closed while GOPHENBERG_DATABASE_URL names " +
	"a SQLite database")

// maxPluginDBConns is the most slots one plugin may be given in the share.
const maxPluginDBConns = 1000

// shareSettings is how the plugins' database share is sized and timed, and what of the pool it leaves the core.
type shareSettings struct {
	conns        int
	reserve      int
	queryTimeout time.Duration
	txTimeout    time.Duration
}

// shareSettingsFrom reads the plugins' database share settings, each with its default.
func shareSettingsFrom(getenv func(string) string) (shareSettings, error) {
	env := settingsEnv(getenv)
	conns, err := env.Count("PLUGIN_DB_CONNS", 4, gonsole.AtMost(maxPluginDBConns))
	if err != nil {
		return shareSettings{}, err
	}
	reserve, err := env.Count("PLUGIN_DB_RESERVE", 2, gonsole.AtMost(maxPluginDBConns))
	if err != nil {
		return shareSettings{}, err
	}
	queryTimeout, err := env.Duration("PLUGIN_QUERY_TIMEOUT", 5*time.Second)
	if err != nil {
		return shareSettings{}, err
	}
	txTimeout, err := env.Duration("PLUGIN_TX_TIMEOUT", 30*time.Second)
	if err != nil {
		return shareSettings{}, err
	}
	return shareSettings{conns: conns, reserve: reserve, queryTimeout: queryTimeout, txTimeout: txTimeout}, nil
}

// pluginShare is the one database share every plugin draws from, opened once every plugin registered, never on SQLite.
type pluginShare struct {
	sdk.HostOnly
	isSQLite bool
	share    atomic.Pointer[dbkit.Share]
}

// open lends the share over the handle's view, with the setting's slots for each plugin, leaving the reserve free.
func (p *pluginShare) open(handle *dbkitpg.Handle, plugins int, settings shareSettings) error {
	maxConns := int(handle.Pool.Config().MaxConns)
	connsAfterReserve := maxConns - settings.reserve
	if connsAfterReserve < 1 {
		return fmt.Errorf("GOPHENBERG_PLUGIN_DB_RESERVE=%d leaves plugins no connection in a pool of %d, "+
			"raise GOPHENBERG_DATABASE_MAX_CONNS or lower the reserve", settings.reserve, maxConns)
	}
	share, err := dbkit.NewShare(handle.DB, dbkit.Postgres, dbkit.ShareOptions{
		ID: "plugins", Slots: min(settings.conns*max(plugins, 1), connsAfterReserve),
		StatementTimeout: settings.queryTimeout, TransactionTimeout: settings.txTimeout,
	})
	if err != nil {
		return err
	}
	p.share.Store(share)
	return nil
}

// dbkitShare returns the share, rejecting while the plugins register and on a SQLite database.
func (p *pluginShare) dbkitShare() (*dbkit.Share, error) {
	if p.isSQLite {
		return nil, errShareOnSQLite
	}
	if share := p.share.Load(); share != nil {
		return share, nil
	}
	return nil, errShareUnopened
}

// Exec runs a statement that returns no rows.
func (p *pluginShare) Exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	share, err := p.dbkitShare()
	if err != nil {
		return nil, err
	}
	return share.Exec(ctx, query, args...)
}

// Query runs a query that returns rows.
func (p *pluginShare) Query(ctx context.Context, query string, args ...any) (sdk.Rows, error) {
	share, err := p.dbkitShare()
	if err != nil {
		return nil, err
	}
	return rowsOf(share.Query(ctx, query, args...))
}

// QueryRow runs a query that returns at most one row.
func (p *pluginShare) QueryRow(ctx context.Context, query string, args ...any) sdk.Row {
	share, err := p.dbkitShare()
	if err != nil {
		return errorRow{err: err}
	}
	return share.QueryRow(ctx, query, args...)
}

// Engine names the engine the share runs on.
func (p *pluginShare) Engine() sdk.Engine {
	if p.isSQLite {
		return sdk.SQLite
	}
	return sdk.Postgres
}

// Begin starts a transaction on the share.
func (p *pluginShare) Begin(ctx context.Context) (sdk.Tx, error) {
	share, err := p.dbkitShare()
	if err != nil {
		return nil, err
	}
	tx, err := share.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return shareTx{tx: tx}, nil
}

// rowsOf returns the rows a query answered as the SDK's, a nil Rows when the query failed.
func rowsOf(rows *dbkit.Rows, err error) (sdk.Rows, error) {
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// shareTx is a plugin's transaction on the share, answering the SDK's rows.
type shareTx struct {
	tx *dbkit.Tx
}

// Exec runs a statement in the transaction that returns no rows.
func (t shareTx) Exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return t.tx.Exec(ctx, query, args...)
}

// Query runs a query in the transaction that returns rows.
func (t shareTx) Query(ctx context.Context, query string, args ...any) (sdk.Rows, error) {
	return rowsOf(t.tx.Query(ctx, query, args...))
}

// QueryRow runs a query in the transaction that returns at most one row.
func (t shareTx) QueryRow(ctx context.Context, query string, args ...any) sdk.Row {
	return t.tx.QueryRow(ctx, query, args...)
}

// Commit ends the transaction, keeping its writes.
func (t shareTx) Commit() error {
	return t.tx.Commit()
}

// Rollback ends the transaction, dropping its writes.
func (t shareTx) Rollback() error {
	return t.tx.Rollback()
}

// errorRow is the row a rejected query answers.
type errorRow struct {
	err error
}

// Scan answers the error the query was rejected with.
func (r errorRow) Scan(...any) error {
	return r.err
}

// Err answers the error the query was rejected with.
func (r errorRow) Err() error {
	return r.err
}
