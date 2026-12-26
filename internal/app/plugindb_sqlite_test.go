// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/gopherium/framework/dbkit"

	"github.com/gopherium/gophenberg/sdk"
)

// openSQLiteSiteWithPlugins opens plugins over a site on the SQLite file at address under settings and a pool cap.
func openSQLiteSiteWithPlugins(
	t *testing.T, address string, settings map[string]string, maxConns int, plugins registrations,
) (site, error) {
	t.Helper()
	fileSettings := map[string]string{"GOPHENBERG_DATABASE_URL": address}
	maps.Copy(fileSettings, settings)
	getenv := getenvWithMaxConns(fileSettings, maxConns)
	handle, err := handleOpener(getenv)(t.Context(), address)
	if err != nil {
		return site{}, err
	}
	t.Cleanup(func() { _ = handle.Close() })
	return openSiteWithPlugins(siteConfig{databaseURL: address, handle: handle, fieldDepth: 4, getenv: getenv}, plugins)
}

// sqliteSiteWithDepsKeepers returns a site over an empty SQLite file with a pool of 16, lending plugins their share.
func sqliteSiteWithDepsKeepers(t *testing.T, settings map[string]string, keepers ...*depsKeeper) site {
	t.Helper()
	siteStores, err := openSQLiteSiteWithPlugins(t, emptySQLiteAddress(t), settings, 16, registrationsOf(keepers...))
	if err != nil {
		t.Fatalf("openSQLiteSiteWithPlugins() error = %v, want the plugins lent their share", err)
	}
	t.Cleanup(siteStores.close)
	return siteStores
}

func TestAPluginReachesTheSQLiteFileThroughItsShare(t *testing.T) {
	t.Parallel()

	notes := &depsKeeper{id: "notes"}
	sqliteSiteWithDepsKeepers(t, nil, notes)
	pluginDB := notes.deps.DB

	_, createErr := pluginDB.Exec(t.Context(), "CREATE TABLE plugin_notes__notes (body text)")
	_, insertErr := pluginDB.Exec(t.Context(), "INSERT INTO plugin_notes__notes (body) VALUES ($1)", "bread at six")
	var body string
	readErr := pluginDB.QueryRow(t.Context(), "SELECT body FROM plugin_notes__notes WHERE body = $1", "bread at six").
		Scan(&body)

	if createErr != nil || insertErr != nil || readErr != nil || body != "bread at six" {
		t.Errorf("create %v, insert %v, read %q with %v, want the plugin's own table written and read",
			createErr, insertErr, body, readErr)
	}
	if pluginDB.Engine() != sdk.SQLite {
		t.Errorf("Engine() = %q, want sqlite", pluginDB.Engine())
	}
}

func TestAPluginShareOnSQLiteRejectsUseWhileThePluginsRegister(t *testing.T) {
	t.Parallel()

	notes := &depsKeeper{id: "notes"}

	sqliteSiteWithDepsKeepers(t, nil, notes)

	if !errors.Is(notes.registering, errShareUnopened) {
		t.Errorf("Exec() during Register = %v, want %v", notes.registering, errShareUnopened)
	}
}

func TestThePluginShareOnSQLiteLeavesTheReserveToTheCore(t *testing.T) {
	t.Parallel()

	notes := &depsKeeper{id: "notes"}
	siteStores, err := openSQLiteSiteWithPlugins(t, emptySQLiteAddress(t),
		map[string]string{"GOPHENBERG_PLUGIN_QUERY_TIMEOUT": "1m"}, 4, registrationsOf(notes))
	if err != nil {
		t.Fatalf("openSQLiteSiteWithPlugins() error = %v, want the plugins lent their share", err)
	}
	pluginDB := notes.deps.DB

	occupySlots(t, pluginDB, 2)
	_, pluginErr := pluginDB.Exec(contextWithin100ms(t), "SELECT 1")
	var one int
	coreErr := siteStores.sqliteDB.QueryRowContext(contextWithin5s(t), "SELECT 1").Scan(&one)

	if !errors.Is(pluginErr, dbkit.ErrShareFull) || coreErr != nil {
		t.Errorf("a third plugin statement = %v and a core query = %v, want the share full at two and the core served",
			pluginErr, coreErr)
	}
}

func TestOpenSiteWithPluginsRejectsAReserveThatLeavesPluginsNoConnectionOnSQLite(t *testing.T) {
	t.Parallel()

	_, err := openSQLiteSiteWithPlugins(t, emptySQLiteAddress(t), map[string]string{"GOPHENBERG_PLUGIN_DB_RESERVE": "3"},
		2, registrationsOf(&depsKeeper{id: "notes"}))

	want := "GOPHENBERG_PLUGIN_DB_RESERVE=3 leaves plugins no connection in a pool of 2, " +
		"raise GOPHENBERG_DATABASE_MAX_CONNS or lower the reserve"
	if fmt.Sprint(err) != want {
		t.Errorf("openSQLiteSiteWithPlugins() over a pool of 2 with a reserve of 3 = %v, want %q", err, want)
	}
}

func TestServeOnSQLiteStopsWhenThePoolLeavesTheStartedPluginsNoConnection(t *testing.T) {
	t.Parallel()

	settings := sqliteSiteSettings(emptySQLiteFile(t))
	settings["GOPHENBERG_PLUGIN_DB_RESERVE"], settings["GOPHENBERG_ADDR"] = "3", "localhost:0"
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	err := run(ctx, getenvWithMaxConns(settings, 2), cancelOnListen{cancel: cancel},
		registrationsOf(&depsKeeper{id: "notes"}))

	want := "GOPHENBERG_PLUGIN_DB_RESERVE=3 leaves plugins no connection in a pool of 2"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("run() on SQLite = %v, want %q", err, want)
	}
}

func TestAPluginTransactionOnSQLiteWaitsForAFreeSlot(t *testing.T) {
	t.Parallel()

	notes := &depsKeeper{id: "notes"}
	sqliteSiteWithDepsKeepers(t, map[string]string{"GOPHENBERG_PLUGIN_DB_CONNS": "1"}, notes)
	pluginDB := notes.deps.DB

	occupySlots(t, pluginDB, 1)
	tx, err := pluginDB.Begin(contextWithin100ms(t))

	if !errors.Is(err, dbkit.ErrShareFull) || tx != nil {
		t.Errorf("Begin() on a full share = %v, %v, want a nil Tx and the share full", tx, err)
	}
}

func TestAPluginTransactionOnSQLiteCommitsAndRollsBack(t *testing.T) {
	t.Parallel()

	notes := &depsKeeper{id: "notes"}
	sqliteSiteWithDepsKeepers(t, nil, notes)
	pluginDB := notes.deps.DB
	if _, err := pluginDB.Exec(t.Context(), "CREATE TABLE plugin_notes__notes (body text)"); err != nil {
		t.Fatalf("creating the table: %v", err)
	}

	commitErr := writeIn(t, pluginDB, "kept", func(tx sdk.Tx) error { return tx.Commit() })
	rollbackErr := writeIn(t, pluginDB, "dropped", func(tx sdk.Tx) error { return tx.Rollback() })

	var count int
	if err := pluginDB.QueryRow(t.Context(), "SELECT count(*) FROM plugin_notes__notes").Scan(&count); err != nil {
		t.Fatalf("counting the notes: %v", err)
	}
	if commitErr != nil || rollbackErr != nil || count != 1 {
		t.Errorf("commit %v, rollback %v, %d notes left, want the committed note alone", commitErr, rollbackErr, count)
	}
}

func TestAPluginTransactionOnSQLiteEndsAtTheTransactionTimeoutAndFreesTheWriteLock(t *testing.T) {
	t.Parallel()

	notes := &depsKeeper{id: "notes"}
	siteStores := sqliteSiteWithDepsKeepers(t, map[string]string{"GOPHENBERG_PLUGIN_TX_TIMEOUT": "500ms"}, notes)
	pluginDB, siteDB := notes.deps.DB, siteStores.sqliteDB
	if _, err := pluginDB.Exec(t.Context(), "CREATE TABLE plugin_notes__notes (body text)"); err != nil {
		t.Fatalf("creating the table: %v", err)
	}
	beginStart := time.Now()
	tx, err := pluginDB.Begin(t.Context())
	if err != nil {
		t.Fatalf("Begin() error = %v, want a transaction", err)
	}
	if _, err := tx.Exec(t.Context(), "INSERT INTO plugin_notes__notes (body) VALUES ($1)", "dropped"); err != nil {
		t.Fatalf("inserting inside the transaction: %v", err)
	}

	_, siteErr := siteDB.ExecContext(contextWithin5s(t), "INSERT INTO plugin_notes__notes (body) VALUES ('kept')")

	siteWriteEndAfterBegin := time.Since(beginStart)
	commitErr := tx.Commit()
	var bodies string
	if err := siteDB.QueryRowContext(t.Context(), "SELECT group_concat(body) FROM plugin_notes__notes").
		Scan(&bodies); err != nil {
		t.Fatalf("reading the notes: %v", err)
	}
	if siteErr != nil || siteWriteEndAfterBegin < 500*time.Millisecond || siteWriteEndAfterBegin > 3*time.Second {
		t.Errorf("the site's write behind the plugin transaction = %v after %v, want it written once the 500ms "+
			"transaction timeout ended the transaction", siteErr, siteWriteEndAfterBegin)
	}
	if commitErr == nil || bodies != "kept" {
		t.Errorf("Commit() after the timeout = %v with notes %q, want an error and the site's note alone",
			commitErr, bodies)
	}
}

func TestAPluginStatementThatStartsATransactionOnSQLiteIsRejectedAndTheSiteWriteCommits(t *testing.T) {
	t.Parallel()

	path := emptySQLiteFile(t)
	notes := &depsKeeper{id: "notes"}
	siteStores, err := openSQLiteSiteWithPlugins(t, sqlitePrefix+path, nil, 16, registrationsOf(notes))
	if err != nil {
		t.Fatalf("openSQLiteSiteWithPlugins() error = %v, want the plugins lent their share", err)
	}
	pluginDB, siteDB := notes.deps.DB, siteStores.sqliteDB
	if _, err := pluginDB.Exec(t.Context(), "CREATE TABLE plugin_notes__notes (body text)"); err != nil {
		t.Fatalf("creating the table: %v", err)
	}

	_, beginErr := pluginDB.Exec(t.Context(), "BEGIN IMMEDIATE")
	_, siteErr := siteDB.ExecContext(contextWithin5s(t), "INSERT INTO plugin_notes__notes (body) VALUES ('kept')")

	var count int
	countErr := openSQLiteFile(t, path).QueryRowContext(t.Context(), "SELECT count(*) FROM plugin_notes__notes").
		Scan(&count)
	if !errors.Is(beginErr, dbkit.ErrTransactionControl) {
		t.Errorf("Exec(BEGIN IMMEDIATE) through the share = %v, want %v", beginErr, dbkit.ErrTransactionControl)
	}
	if siteErr != nil || countErr != nil || count != 1 {
		t.Errorf("the site's write = %v, and another connection counts %d notes (%v), want the write committed",
			siteErr, count, countErr)
	}
}

func TestAPluginWriteInATransactionSQLiteRolledBackIsRejectedAndNothingIsStored(t *testing.T) {
	t.Parallel()

	notes := &depsKeeper{id: "notes"}
	sqliteSiteWithDepsKeepers(t, nil, notes)
	pluginDB := notes.deps.DB
	createNotes := "CREATE TABLE plugin_notes__notes (id integer PRIMARY KEY, body text)"
	if _, err := pluginDB.Exec(t.Context(), createNotes); err != nil {
		t.Fatalf("creating the table: %v", err)
	}
	tx, err := pluginDB.Begin(t.Context())
	if err != nil {
		t.Fatalf("Begin() error = %v, want a transaction", err)
	}
	insertNote := "INSERT OR ROLLBACK INTO plugin_notes__notes (id, body) VALUES ($1, $2)"
	if _, err := tx.Exec(t.Context(), insertNote, 1, "first"); err != nil {
		t.Fatalf("inserting inside the transaction: %v", err)
	}

	_, repeatedIDErr := tx.Exec(t.Context(), insertNote, 1, "repeated")
	_, laterErr := tx.Exec(t.Context(), insertNote, 2, "second")
	rollbackErr := tx.Rollback()

	var count int
	if err := pluginDB.QueryRow(t.Context(), "SELECT count(*) FROM plugin_notes__notes").Scan(&count); err != nil {
		t.Fatalf("counting the notes: %v", err)
	}
	if !errors.Is(repeatedIDErr, dbkit.ErrTransactionRolledBack) || !errors.Is(laterErr, dbkit.ErrTransactionRolledBack) {
		t.Errorf("the repeated id = %v and the write after it = %v, want %v from both",
			repeatedIDErr, laterErr, dbkit.ErrTransactionRolledBack)
	}
	if rollbackErr != nil || count != 0 {
		t.Errorf("Rollback() = %v with %d notes stored, want no error and no note", rollbackErr, count)
	}
}
