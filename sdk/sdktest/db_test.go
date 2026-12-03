// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/gopherium/gophenberg/sdk"
)

const (
	// unopenedReason is the reason the site's share gives for a statement run while the plugins register.
	unopenedReason = "the plugin database share opens once every plugin registered"
	// sqliteReason is the reason the site's share gives for every statement on a SQLite database.
	sqliteReason = "the plugin database share is closed while GOPHENBERG_DATABASE_URL names a SQLite database"
)

// shareUses holds the four ways a plugin uses the share, each answering the error the use ended in.
var shareUses = map[string]func(ctx context.Context, share *DB) error{
	"Exec": func(ctx context.Context, share *DB) error {
		_, err := share.Exec(ctx, "DELETE FROM events WHERE id = $1", 7)
		return err
	},
	"Query": func(ctx context.Context, share *DB) error {
		_, err := share.Query(ctx, "SELECT title FROM events")
		return err
	},
	"QueryRow": func(ctx context.Context, share *DB) error {
		return share.QueryRow(ctx, "SELECT count(*) FROM events").Scan(new(int))
	},
	"Begin": func(ctx context.Context, share *DB) error {
		_, err := share.Begin(ctx)
		return err
	},
}

func TestExecAnswersNoRowsAffected(t *testing.T) {
	t.Parallel()

	result, err := NewDB(sdk.Postgres).Exec(t.Context(), "DELETE FROM events WHERE id = $1", 7)

	if err != nil {
		t.Fatalf("Exec() error = %v, want nil", err)
	}
	if affected, err := result.RowsAffected(); affected != 0 || err != nil {
		t.Errorf("RowsAffected() = %d, %v, want 0 and no error", affected, err)
	}
}

func TestQueryAnswersNoRows(t *testing.T) {
	t.Parallel()

	rows, err := NewDB(sdk.Postgres).Query(t.Context(), "SELECT title FROM events WHERE day = $1", "2026-07-20")

	if err != nil {
		t.Fatalf("Query() error = %v, want nil", err)
	}
	if rows.Next() || rows.NextResultSet() {
		t.Error("Next() or NextResultSet() = true, want rows that hold no row and no other result set")
	}
	if err := rows.Scan(new(string)); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("Scan() = %v, want %v", err, sql.ErrNoRows)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		t.Errorf("Err() and Close() = %v, want nil from both", err)
	}
}

func TestQueryRowAnswersARowThatScansAsNoRows(t *testing.T) {
	t.Parallel()

	row := NewDB(sdk.Postgres).QueryRow(t.Context(), "SELECT title FROM events WHERE id = $1", 7)

	if err := row.Scan(new(string)); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("Scan() = %v, want %v", err, sql.ErrNoRows)
	}
	if err := row.Err(); err != nil {
		t.Errorf("Err() = %v, want nil, as database/sql keeps the missing row for Scan", err)
	}
}

func TestATransactionAnswersAsTheShareDoes(t *testing.T) {
	t.Parallel()

	tx, err := NewDB(sdk.Postgres).Begin(t.Context())
	if err != nil {
		t.Fatalf("Begin() error = %v, want nil", err)
	}

	result, execErr := tx.Exec(t.Context(), "UPDATE events SET seats = $1", 40)
	rows, queryErr := tx.Query(t.Context(), "SELECT title FROM events")
	scanErr := tx.QueryRow(t.Context(), "SELECT count(*) FROM events").Scan(new(int))

	if err := errors.Join(execErr, queryErr); err != nil {
		t.Fatalf("Exec() and Query() in a transaction = %v, want nil from both", err)
	}
	if affected, err := result.RowsAffected(); affected != 0 || err != nil {
		t.Errorf("RowsAffected() in a transaction = %d, %v, want 0 and no error", affected, err)
	}
	if rows.Next() || !errors.Is(scanErr, sql.ErrNoRows) {
		t.Errorf("Next() = true or QueryRow().Scan() = %v, want no rows and %v", scanErr, sql.ErrNoRows)
	}
	if err := errors.Join(tx.Commit(), tx.Rollback()); err != nil {
		t.Errorf("Commit() and Rollback() = %v, want nil from both", err)
	}
}

func TestTheShareRecordsEachStatementInOrder(t *testing.T) {
	t.Parallel()

	share := NewDB(sdk.Postgres)
	if statements := share.Statements(); len(statements) != 0 {
		t.Fatalf("Statements() = %q before any statement, want none", statements)
	}

	_, _ = share.Exec(t.Context(), "DELETE FROM events")
	_, _ = share.Query(t.Context(), "SELECT title FROM events")
	_ = share.QueryRow(t.Context(), "SELECT count(*) FROM events")
	tx, _ := share.Begin(t.Context())
	_, _ = tx.Exec(t.Context(), "UPDATE events SET seats = 40")
	_, _ = tx.Query(t.Context(), "SELECT seats FROM events")
	_ = tx.QueryRow(t.Context(), "SELECT max(seats) FROM events")
	_ = tx.Commit()

	want := []string{
		"DELETE FROM events", "SELECT title FROM events", "SELECT count(*) FROM events",
		"UPDATE events SET seats = 40", "SELECT seats FROM events", "SELECT max(seats) FROM events",
	}
	if got := share.Statements(); !slices.Equal(got, want) {
		t.Errorf("Statements() = %q, want %q", got, want)
	}
}

func TestStatementsAnswersANewSliceOnEveryCall(t *testing.T) {
	t.Parallel()

	share := NewDB(sdk.Postgres)
	_, _ = share.Exec(t.Context(), "DELETE FROM events")

	earlierStatements := share.Statements()
	for i := range earlierStatements {
		earlierStatements[i] = "changed by the caller"
	}

	if got, want := share.Statements(), []string{"DELETE FROM events"}; !slices.Equal(got, want) {
		t.Errorf("Statements() = %q, want %q, untouched by a change to an earlier answer", got, want)
	}
}

func TestTheShareNamesTheEngineItWasBuiltOn(t *testing.T) {
	t.Parallel()

	for _, engine := range []sdk.Engine{sdk.Postgres, sdk.SQLite} {
		if got := NewDB(engine).Engine(); got != engine {
			t.Errorf("NewDB(%s).Engine() = %s, want %s", engine, got, engine)
		}
	}
}

func TestTheShareOnSQLiteRejectsEveryUseWithTheSitesReason(t *testing.T) {
	t.Parallel()

	for name, use := range shareUses {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			share := NewDB(sdk.SQLite)

			err := use(t.Context(), share)

			if !errors.Is(err, errShareOnSQLite) || errorText(err) != sqliteReason {
				t.Errorf("%s on SQLite = %v, want the site's reason %q", name, err, sqliteReason)
			}
			if share.wasUsedWhileClosed() {
				t.Errorf("wasUsedWhileClosed() = true after %s on an open share, want false", name)
			}
		})
	}
}

func TestARejectedQueryAnswersNoRowsAndARowHoldingTheReason(t *testing.T) {
	t.Parallel()

	share := NewDB(sdk.SQLite)

	result, execErr := share.Exec(t.Context(), "DELETE FROM events")
	rows, queryErr := share.Query(t.Context(), "SELECT title FROM events")
	row := share.QueryRow(t.Context(), "SELECT count(*) FROM events")
	tx, beginErr := share.Begin(t.Context())

	if result != nil || rows != nil || tx != nil {
		t.Errorf("Exec, Query and Begin on SQLite = %v, %v, %v, want nil from each", result, rows, tx)
	}
	if err := errors.Join(execErr, queryErr, beginErr); !errors.Is(err, errShareOnSQLite) {
		t.Errorf("Exec, Query and Begin on SQLite errors = %v, want %v", err, errShareOnSQLite)
	}
	if !errors.Is(row.Err(), errShareOnSQLite) || !errors.Is(row.Scan(new(int)), errShareOnSQLite) {
		t.Errorf("QueryRow on SQLite: Err() = %v, want %v from Err and from Scan", row.Err(), errShareOnSQLite)
	}
}

func TestTheShareOnSQLiteStillRecordsEachStatement(t *testing.T) {
	t.Parallel()

	share := NewDB(sdk.SQLite)

	_, _ = share.Exec(t.Context(), "DELETE FROM events")
	_, _ = share.Query(t.Context(), "SELECT title FROM events")

	want := []string{"DELETE FROM events", "SELECT title FROM events"}
	if got := share.Statements(); !slices.Equal(got, want) {
		t.Errorf("Statements() on SQLite = %q, want the rejected statements too, %q", got, want)
	}
}

func TestTheShareIsOpenInAnAuthorsOwnTest(t *testing.T) {
	t.Parallel()

	for name, use := range shareUses {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			share := NewDB(sdk.Postgres)

			err := use(t.Context(), share)

			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				t.Errorf("%s on a new share = %v, want an open share", name, err)
			}
			if share.wasUsedWhileClosed() {
				t.Errorf("wasUsedWhileClosed() = true after %s on a new share, want false", name)
			}
		})
	}
}

func TestAClosedShareRejectsEveryUseWithTheSitesReasonAndTellsTheKit(t *testing.T) {
	t.Parallel()

	for name, use := range shareUses {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			share := NewDB(sdk.Postgres)
			share.close()

			err := use(t.Context(), share)

			if !errors.Is(err, errShareUnopened) || errorText(err) != unopenedReason {
				t.Errorf("%s on a closed share = %v, want the site's reason %q", name, err, unopenedReason)
			}
			if !share.wasUsedWhileClosed() {
				t.Errorf("wasUsedWhileClosed() = false after %s on a closed share, want true", name)
			}
		})
	}
}

func TestAClosedShareNoOneUsedWasNotUsedWhileClosed(t *testing.T) {
	t.Parallel()

	share := NewDB(sdk.Postgres)
	share.close()

	if engine := share.Engine(); engine != sdk.Postgres || share.wasUsedWhileClosed() {
		t.Errorf("Engine() = %s, used while closed = %t, want postgres and no use counted for reading the engine",
			engine, share.wasUsedWhileClosed())
	}
}

func TestAClosedShareOnSQLiteGivesTheSQLiteReasonAndTellsTheKit(t *testing.T) {
	t.Parallel()

	share := NewDB(sdk.SQLite)
	share.close()

	_, err := share.Exec(t.Context(), "DELETE FROM events")

	if !errors.Is(err, errShareOnSQLite) || !share.wasUsedWhileClosed() {
		t.Errorf("Exec() on a closed SQLite share = %v, used while closed = %t, want %v and true",
			err, share.wasUsedWhileClosed(), errShareOnSQLite)
	}
}

func TestAnOpenedShareAnswersAgainAndStillTellsOfTheUseWhileClosed(t *testing.T) {
	t.Parallel()

	share := NewDB(sdk.Postgres)
	share.close()
	_, _ = share.Exec(t.Context(), "DELETE FROM events")
	share.open()

	_, err := share.Exec(t.Context(), "DELETE FROM events")

	if err != nil || !share.wasUsedWhileClosed() {
		t.Errorf("Exec() on an opened share = %v, used while closed = %t, want nil and the earlier use kept",
			err, share.wasUsedWhileClosed())
	}
}

func TestTheShareRecordsStatementsFromManyGoroutines(t *testing.T) {
	t.Parallel()

	share := NewDB(sdk.Postgres)
	var goroutines sync.WaitGroup
	for range 20 {
		goroutines.Go(func() {
			share.close()
			_, _ = share.Exec(t.Context(), "DELETE FROM events")
			share.open()
			_, _ = share.Statements(), share.wasUsedWhileClosed()
		})
	}
	goroutines.Wait()

	if statements := share.Statements(); len(statements) != 20 {
		t.Errorf("Statements() holds %d statements, want 20", len(statements))
	}
}
