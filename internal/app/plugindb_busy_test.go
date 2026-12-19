// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/gopherium/framework/dbkit"

	"github.com/gopherium/gophenberg/sdk"
)

// busyTimeoutsOnConns returns the busy timeout pragma answers on each of count connections the share uses at once.
func busyTimeoutsOnConns(t *testing.T, share sdk.DB, db *sql.DB, pragma string, count int) []int {
	t.Helper()
	openRows := make([]sdk.Rows, 0, count)
	busyTimeouts := make([]int, 0, count)
	for range count {
		rows := pragmaRows(t, share, pragma)
		openRows = append(openRows, rows)
		busyTimeouts = append(busyTimeouts, busyTimeoutOf(t, rows, pragma))
	}
	if connsInUse := db.Stats().InUse; connsInUse != count {
		t.Fatalf("%d connections in use while the share holds %d result sets, want one for each", connsInUse, count)
	}
	closeEach(t, openRows)
	return busyTimeouts
}

// pragmaRows returns the open result set of pragma on the share, failing the test when no slot is free.
func pragmaRows(t *testing.T, share sdk.DB, pragma string) sdk.Rows {
	t.Helper()
	rows, err := share.Query(t.Context(), pragma)
	if err != nil {
		t.Fatalf("Query(%q) error = %v, want a free slot", pragma, err)
	}
	return rows
}

// busyTimeoutOf returns the busy timeout the first row of rows answers, failing the test when it answers none.
func busyTimeoutOf(t *testing.T, rows sdk.Rows, pragma string) int {
	t.Helper()
	var busyTimeout int
	if !rows.Next() || rows.Scan(&busyTimeout) != nil {
		t.Fatalf("%q answered no busy timeout (%v)", pragma, rows.Err())
	}
	return busyTimeout
}

// closeEach closes every result set of openRows, failing the test at the first error.
func closeEach(t *testing.T, openRows []sdk.Rows) {
	t.Helper()
	for _, rows := range openRows {
		if err := rows.Close(); err != nil {
			t.Fatalf("closing a result set: %v", err)
		}
	}
}

func TestAPluginsOwnBusyTimeoutOnSQLiteStillEndsAtThePluginQueryTimeout(t *testing.T) {
	t.Parallel()

	path := emptySQLiteFile(t)
	notes := &depsKeeper{id: "notes"}
	siteStores, err := openSQLiteSiteWithPlugins(t, sqlitePrefix+path,
		map[string]string{"GOPHENBERG_PLUGIN_QUERY_TIMEOUT": "1s"}, 16, registrationsOf(notes))
	if err != nil {
		t.Fatalf("openSQLiteSiteWithPlugins() error = %v, want the plugins lent their share", err)
	}
	pluginDB, siteDB := notes.deps.DB, siteStores.sqliteDB
	if _, err := pluginDB.Exec(t.Context(), "CREATE TABLE plugin_notes__notes (body text)"); err != nil {
		t.Fatalf("creating the table: %v", err)
	}
	busyTimeoutsOnConns(t, pluginDB, siteDB, "PRAGMA busy_timeout = 60000", 4)
	if busyTimeouts := busyTimeoutsOnConns(t, pluginDB, siteDB, "PRAGMA busy_timeout", 4); !slices.Equal(
		busyTimeouts, []int{60000, 60000, 60000, 60000}) || siteDB.Stats().OpenConnections != 4 {
		t.Fatalf("the share's connections answer busy timeouts %v among %d open, want 60000 on each of the 4",
			busyTimeouts, siteDB.Stats().OpenConnections)
	}
	releaseWriteLock := holdWriteLock(t, path)
	defer releaseWriteLock()
	insertStart := time.Now()

	_, err = pluginDB.Exec(t.Context(), "INSERT INTO plugin_notes__notes (body) VALUES ($1)", "bread at six")

	insertDuration := time.Since(insertStart)
	if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, dbkit.ErrShareFull) {
		t.Errorf("the insert behind the write lock = %v, want its wait on the lock to end at context.DeadlineExceeded",
			err)
	}
	if insertDuration > 3*time.Second {
		t.Errorf("the insert answered after %v, want under 3s, at the 1s query timeout and before the 5s default",
			insertDuration)
	}
	if openConns := siteDB.Stats().OpenConnections; openConns > 4 {
		t.Errorf("%d connections open after the insert, want no connection beyond the 4 the plugin set", openConns)
	}
}
