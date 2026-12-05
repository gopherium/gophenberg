// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"slices"
	"sync"

	"github.com/gopherium/gophenberg/sdk"
)

var _ sdk.DB = (*DB)(nil)

// errShareUnopened is why the share rejects a use while a plugin registers, the reason the site's share gives.
var errShareUnopened = errors.New("the plugin database share opens once every plugin registered")

// errShareOnSQLite is why the share rejects every use on SQLite, the reason the site's share gives today.
var errShareOnSQLite = errors.New("the plugin database share is closed while GOPHENBERG_DATABASE_URL names " +
	"a SQLite database")

// DB is the site's database share for tests, answering no rows and recording each statement.
type DB struct {
	sdk.HostOnly
	engine          sdk.Engine
	mu              sync.Mutex
	statements      []string
	isClosed        bool
	usesWhileClosed int
}

// NewDB returns an open share on engine, one that rejects every statement on SQLite as the site's share does today.
func NewDB(engine sdk.Engine) *DB {
	return &DB{engine: engine}
}

// Statements returns each statement the share was handed so far, in order, as a new slice on every call.
func (d *DB) Statements() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.statements)
}

// Exec records the statement and answers no rows affected.
func (d *DB) Exec(_ context.Context, query string, _ ...any) (sql.Result, error) {
	if err := d.checkStatement(query); err != nil {
		return nil, err
	}
	return driver.RowsAffected(0), nil
}

// Query records the query and answers no rows.
func (d *DB) Query(_ context.Context, query string, _ ...any) (sdk.Rows, error) {
	if err := d.checkStatement(query); err != nil {
		return nil, err
	}
	return noRows{}, nil
}

// QueryRow records the query and answers a row whose Scan returns sql.ErrNoRows.
func (d *DB) QueryRow(_ context.Context, query string, _ ...any) sdk.Row {
	if err := d.checkStatement(query); err != nil {
		return row{scanErr: err, err: err}
	}
	return row{scanErr: sql.ErrNoRows}
}

// Engine names the engine the share was built on.
func (d *DB) Engine() sdk.Engine {
	return d.engine
}

// Begin starts a transaction that answers as the share does and records its statements with the share's.
func (d *DB) Begin(context.Context) (sdk.Tx, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.checkOpen(); err != nil {
		return nil, err
	}
	return transaction{share: d}, nil
}

// checkStatement records statement and returns why the share rejects it, nil when the share answers it.
func (d *DB) checkStatement(statement string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.statements = append(d.statements, statement)
	return d.checkOpen()
}

// checkOpen returns why the share rejects a use, nil when it answers one, counting each use of a closed share.
func (d *DB) checkOpen() error {
	if d.isClosed {
		d.usesWhileClosed++
	}
	switch {
	case d.engine == sdk.SQLite:
		return errShareOnSQLite
	case d.isClosed:
		return errShareUnopened
	default:
		return nil
	}
}

// close makes the share reject each use, as the site's does while the plugins register.
func (d *DB) close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.isClosed = true
}

// open lets the share answer again, as the site's does once every plugin registered.
func (d *DB) open() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.isClosed = false
}

// wasUsedWhileClosed reports whether a statement or a Begin reached the share while it was closed.
func (d *DB) wasUsedWhileClosed() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.usesWhileClosed > 0
}

// transaction is a transaction on the share for tests, answering as the share does.
type transaction struct {
	share *DB
}

// Exec records the statement with the share's and answers no rows affected.
func (t transaction) Exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return t.share.Exec(ctx, query, args...)
}

// Query records the query with the share's statements and answers no rows.
func (t transaction) Query(ctx context.Context, query string, args ...any) (sdk.Rows, error) {
	return t.share.Query(ctx, query, args...)
}

// QueryRow records the query with the share's statements and answers a row whose Scan returns sql.ErrNoRows.
func (t transaction) QueryRow(ctx context.Context, query string, args ...any) sdk.Row {
	return t.share.QueryRow(ctx, query, args...)
}

// Commit ends the transaction with no error.
func (transaction) Commit() error {
	return nil
}

// Rollback ends the transaction with no error.
func (transaction) Rollback() error {
	return nil
}

// noRows is the answer of a query on the share, which holds no row.
type noRows struct{}

// Next reports that no row follows.
func (noRows) Next() bool {
	return false
}

// NextResultSet reports that no result set follows.
func (noRows) NextResultSet() bool {
	return false
}

// Scan returns sql.ErrNoRows.
func (noRows) Scan(...any) error {
	return sql.ErrNoRows
}

// Close closes the rows with no error.
func (noRows) Close() error {
	return nil
}

// Err returns nil.
func (noRows) Err() error {
	return nil
}

// row is the answer of a query for one row on the share: what Scan returns and what Err returns.
type row struct {
	scanErr error
	err     error
}

// Scan returns sql.ErrNoRows, or why the share rejected the query.
func (r row) Scan(...any) error {
	return r.scanErr
}

// Err returns nil, or why the share rejected the query.
func (r row) Err() error {
	return r.err
}
