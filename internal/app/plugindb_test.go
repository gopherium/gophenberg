// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gopherium/framework/dbkit"
	dbkitpg "github.com/gopherium/framework/dbkit/postgres"
	"github.com/gopherium/framework/gonsole"
	"github.com/gopherium/framework/gonsole/testkit"

	"github.com/gopherium/gophenberg/sdk"
)

// depsKeeper is a plugin that keeps the dependencies it was given and what its database answered while it registered.
type depsKeeper struct {
	id          string
	deps        sdk.Deps
	registering error
}

// ID returns the plugin's identifier.
func (k *depsKeeper) ID() string {
	return k.id
}

// Start readies nothing.
func (*depsKeeper) Start(context.Context) error {
	return nil
}

// Stop stops nothing.
func (*depsKeeper) Stop(context.Context) error {
	return nil
}

// registrationsOf returns one registration per keeper, which keeps its dependencies and tries its database.
func registrationsOf(keepers ...*depsKeeper) registrations {
	list := make(registrations, 0, len(keepers))
	for _, k := range keepers {
		list = append(list, listedAs(k.id, func(deps sdk.Deps) (sdk.Plugin, error) {
			k.deps = deps
			_, k.registering = deps.DB.Exec(context.Background(), "SELECT 1")
			return k, nil
		})...)
	}
	return list
}

// getenvWithMaxConns returns the reader of settings with the database connection cap set to maxConns.
func getenvWithMaxConns(settings map[string]string, maxConns int) func(string) string {
	settingsWithMaxConns := map[string]string{"GOPHENBERG_DATABASE_MAX_CONNS": strconv.Itoa(maxConns)}
	maps.Copy(settingsWithMaxConns, settings)
	return testkit.Getenv(settingsWithMaxConns)
}

// siteWithDepsKeepers returns a site opened over an empty database with a pool of 16, lending the plugins their share.
func siteWithDepsKeepers(t *testing.T, settings map[string]string, keepers ...*depsKeeper) site {
	t.Helper()
	siteStores, err := openSiteWithPlugins(siteConfig{
		databaseURL: emptyDatabaseURL(t), fieldDepth: 4, getenv: getenvWithMaxConns(settings, 16),
	}, registrationsOf(keepers...))
	if err != nil {
		t.Fatalf("openSiteWithPlugins() error = %v, want the plugins lent their share", err)
	}
	t.Cleanup(siteStores.close)
	return siteStores
}

// occupySlots opens count result sets on the share, each holding a slot until the test ends.
func occupySlots(t *testing.T, db sdk.DB, count int) {
	t.Helper()
	for range count {
		rows, err := db.Query(t.Context(), "SELECT 1")
		if err != nil {
			t.Fatalf("Query() error = %v, want a free slot", err)
		}
		t.Cleanup(func() { _ = rows.Close() })
	}
}

// contextWithin100ms returns a context with a 100 millisecond deadline.
func contextWithin100ms(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	t.Cleanup(cancel)
	return ctx
}

// contextWithin5s returns a context with a five second deadline.
func contextWithin5s(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func TestAPluginReachesTheSiteDatabaseThroughItsShare(t *testing.T) {
	t.Parallel()

	notes := &depsKeeper{id: "notes"}
	siteWithDepsKeepers(t, nil, notes)
	pluginDB := notes.deps.DB

	_, createErr := pluginDB.Exec(t.Context(), "CREATE TABLE plugin_notes__notes (body text)")
	_, insertErr := pluginDB.Exec(t.Context(), "INSERT INTO plugin_notes__notes (body) VALUES ($1)", "bread at six")
	var body string
	readErr := pluginDB.QueryRow(t.Context(), "SELECT body FROM plugin_notes__notes").Scan(&body)

	if createErr != nil || insertErr != nil || readErr != nil || body != "bread at six" {
		t.Errorf("create %v, insert %v, read %q with %v, want the plugin's own table written and read",
			createErr, insertErr, body, readErr)
	}
	if pluginDB.Engine() != sdk.Postgres {
		t.Errorf("Engine() = %q, want postgres", pluginDB.Engine())
	}
}

func TestAPluginReadsBackTheWholeNumbersItStoredThroughItsShare(t *testing.T) {
	t.Parallel()

	for name, openSite := range map[string]func(*testing.T, map[string]string, ...*depsKeeper) site{
		"postgres": siteWithDepsKeepers, "sqlite": sqliteSiteWithDepsKeepers,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			notes := &depsKeeper{id: "notes"}
			openSite(t, nil, notes)
			pluginDB := notes.deps.DB
			savedAt := time.Date(2040, time.March, 4, 10, 15, 30, 0, time.UTC).Unix()

			_, createErr := pluginDB.Exec(t.Context(),
				"CREATE TABLE plugin_notes__notes (pages INTEGER NOT NULL, saved_at BIGINT NOT NULL)")
			_, insertErr := pluginDB.Exec(t.Context(),
				"INSERT INTO plugin_notes__notes (pages, saved_at) VALUES ($1, $2), ($3, $4)", 3, savedAt, 2, savedAt)
			var pageCount int
			var lastSavedAt int64
			readErr := pluginDB.QueryRow(t.Context(),
				"SELECT COALESCE(SUM(pages), 0), MAX(saved_at) FROM plugin_notes__notes").Scan(&pageCount, &lastSavedAt)

			if err := errors.Join(createErr, insertErr, readErr); err != nil || pageCount != 5 || lastSavedAt != savedAt {
				t.Errorf("read %d pages and the time %d with %v, want 5 pages and the time %d", pageCount, lastSavedAt,
					err, savedAt)
			}
		})
	}
}

func TestAPluginShareRejectsUseWhileThePluginsRegister(t *testing.T) {
	t.Parallel()

	notes := &depsKeeper{id: "notes"}

	siteWithDepsKeepers(t, nil, notes)

	if notes.registering == nil || !strings.Contains(notes.registering.Error(), "registered") {
		t.Errorf("Exec() during Register = %v, want an error saying the share opens once every plugin registered",
			notes.registering)
	}
}

func TestAnUnopenedShareRefusesEveryStatement(t *testing.T) {
	t.Parallel()

	share := &pluginShare{}
	var scanTarget int

	_, execErr := share.Exec(t.Context(), "SELECT 1")
	rows, queryErr := share.Query(t.Context(), "SELECT 1")
	row := share.QueryRow(t.Context(), "SELECT 1")
	tx, beginErr := share.Begin(t.Context())

	if execErr == nil || queryErr == nil || rows != nil || row.Err() == nil || row.Scan(&scanTarget) == nil ||
		beginErr == nil || tx != nil {
		t.Errorf("an unopened share answered exec %v, query %v %v, row %v, begin %v %v, want every one refused",
			execErr, rows, queryErr, row.Err(), tx, beginErr)
	}
}

func TestAPostgreSQLShareNamesPostgresAsItsEngine(t *testing.T) {
	t.Parallel()

	share := &pluginShare{}

	if share.Engine() != sdk.Postgres {
		t.Errorf("Engine() = %q, want postgres", share.Engine())
	}
}

func TestASQLiteShareNamesSQLiteAsItsEngine(t *testing.T) {
	t.Parallel()

	share := &pluginShare{isSQLite: true}

	if share.Engine() != sdk.SQLite {
		t.Errorf("Engine() = %q, want sqlite", share.Engine())
	}
}

func TestOpeningAShareTheOptionsRefuseReturnsTheShareError(t *testing.T) {
	t.Parallel()

	handle, err := dbkitpg.Open(unreachableDatabaseURL, dbkitpg.Options{MaxConns: 4})
	if err != nil {
		t.Fatalf("dbkitpg.Open() error = %v, want a handle", err)
	}
	t.Cleanup(func() { _ = handle.Close() })
	share := &pluginShare{}

	err = share.open(handle.DB, 4, 1, shareSettings{})

	if err == nil || !strings.Contains(err.Error(), "Slots") {
		t.Errorf("open() with no slots = %v, want the share's own error naming Slots", err)
	}
}

func TestThePluginShareLeavesTheReserveToTheCore(t *testing.T) {
	t.Parallel()

	notes := &depsKeeper{id: "notes"}
	siteStores, err := openSiteWithPlugins(siteConfig{
		databaseURL: emptyDatabaseURL(t), fieldDepth: 4,
		getenv: getenvWithMaxConns(map[string]string{"GOPHENBERG_PLUGIN_QUERY_TIMEOUT": "1m"}, 4),
	}, registrationsOf(notes))
	if err != nil {
		t.Fatalf("openSiteWithPlugins() error = %v, want the plugins lent their share", err)
	}
	t.Cleanup(siteStores.close)
	pluginDB := notes.deps.DB

	occupySlots(t, pluginDB, 2)
	_, pluginErr := pluginDB.Exec(contextWithin100ms(t), "SELECT 1")
	var one int
	coreErr := siteStores.pgHandle.Pool.QueryRow(contextWithin5s(t), "SELECT 1").Scan(&one)

	if !errors.Is(pluginErr, dbkit.ErrShareFull) || coreErr != nil {
		t.Errorf("a third plugin statement = %v and a core query = %v, want the share full at two and the core served",
			pluginErr, coreErr)
	}
}

func TestOpenSiteWithPluginsRejectsAReserveThatLeavesPluginsNoConnection(t *testing.T) {
	t.Parallel()

	_, err := openSiteWithPlugins(siteConfig{
		databaseURL: unreachableDatabaseURL, fieldDepth: 4,
		getenv: getenvWithMaxConns(map[string]string{"GOPHENBERG_PLUGIN_DB_RESERVE": "3"}, 2),
	}, registrationsOf(&depsKeeper{id: "notes"}))

	want := "GOPHENBERG_PLUGIN_DB_RESERVE=3 leaves plugins no connection in a pool of 2, " +
		"raise GOPHENBERG_DATABASE_MAX_CONNS or lower the reserve"
	if fmt.Sprint(err) != want {
		t.Errorf("openSiteWithPlugins() over a pool of 2 with a reserve of 3 = %v, want %q", err, want)
	}
}

func TestAPluginQueryThatFailsAnswersNoRows(t *testing.T) {
	t.Parallel()

	notes := &depsKeeper{id: "notes"}
	siteWithDepsKeepers(t, nil, notes)

	rows, err := notes.deps.DB.Query(t.Context(), "SELEC 1")

	if err == nil || rows != nil {
		t.Errorf("Query() = %v, %v, want a nil Rows and the error", rows, err)
	}
}

func TestThePluginShareHoldsFourSlotsForAPluginByDefault(t *testing.T) {
	t.Parallel()

	notes := &depsKeeper{id: "notes"}
	siteWithDepsKeepers(t, nil, notes)
	pluginDB := notes.deps.DB

	occupySlots(t, pluginDB, 4)
	_, err := pluginDB.Exec(contextWithin100ms(t), "SELECT 1")

	if !errors.Is(err, dbkit.ErrShareFull) {
		t.Errorf("a fifth statement = %v, want the share full after the four slots one plugin adds by default", err)
	}
}

func TestThePluginShareHoldsTheSettingsSlotsForEachRegisteredPlugin(t *testing.T) {
	t.Parallel()

	notes, calendar := &depsKeeper{id: "notes"}, &depsKeeper{id: "calendar"}
	siteWithDepsKeepers(t, map[string]string{"GOPHENBERG_PLUGIN_DB_CONNS": "1"}, notes, calendar)
	pluginDB := notes.deps.DB

	occupySlots(t, pluginDB, 2)
	_, err := pluginDB.Exec(contextWithin100ms(t), "SELECT 1")

	if !errors.Is(err, dbkit.ErrShareFull) {
		t.Errorf("a third statement = %v, want the share full after one slot for each of two plugins", err)
	}
}

func TestAPluginTransactionWaitsForAFreeSlot(t *testing.T) {
	t.Parallel()

	notes := &depsKeeper{id: "notes"}
	siteWithDepsKeepers(t, map[string]string{"GOPHENBERG_PLUGIN_DB_CONNS": "1"}, notes)
	pluginDB := notes.deps.DB

	occupySlots(t, pluginDB, 1)
	tx, err := pluginDB.Begin(contextWithin100ms(t))

	if !errors.Is(err, dbkit.ErrShareFull) || tx != nil {
		t.Errorf("Begin() on a full share = %v, %v, want a nil Tx and the share full", tx, err)
	}
}

func TestAPluginTransactionCommitsAndRollsBack(t *testing.T) {
	t.Parallel()

	notes := &depsKeeper{id: "notes"}
	siteWithDepsKeepers(t, nil, notes)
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

// writeIn inserts body in a transaction, reads it back inside, and ends the transaction with end.
func writeIn(t *testing.T, db sdk.DB, body string, end func(sdk.Tx) error) error {
	t.Helper()
	tx, err := db.Begin(t.Context())
	if err != nil {
		t.Fatalf("Begin() error = %v, want a transaction", err)
	}
	if _, err := tx.Exec(t.Context(), "INSERT INTO plugin_notes__notes (body) VALUES ($1)", body); err != nil {
		t.Fatalf("inserting %q: %v", body, err)
	}
	var seen string
	inside := tx.QueryRow(t.Context(), "SELECT body FROM plugin_notes__notes WHERE body = $1", body)
	if err := inside.Scan(&seen); err != nil {
		t.Fatalf("reading %q inside the transaction: %v", body, err)
	}
	rows, err := tx.Query(t.Context(), "SELECT body FROM plugin_notes__notes")
	if err != nil {
		t.Fatalf("listing inside the transaction: %v", err)
	}
	if err := rows.Close(); err != nil {
		t.Fatalf("closing the listing: %v", err)
	}
	return end(tx)
}

func TestAPluginTransactionQueryThatFailsAnswersNoRows(t *testing.T) {
	t.Parallel()

	notes := &depsKeeper{id: "notes"}
	siteWithDepsKeepers(t, nil, notes)
	tx, err := notes.deps.DB.Begin(t.Context())
	if err != nil {
		t.Fatalf("Begin() error = %v, want a transaction", err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })

	rows, err := tx.Query(t.Context(), "SELEC 1")

	if err == nil || rows != nil {
		t.Errorf("Query() in a transaction = %v, %v, want a nil Rows and the error", rows, err)
	}
}

func TestAPluginTransactionEndsAtTheTransactionTimeout(t *testing.T) {
	t.Parallel()

	notes := &depsKeeper{id: "notes"}
	siteWithDepsKeepers(t, map[string]string{"GOPHENBERG_PLUGIN_TX_TIMEOUT": "1s"}, notes)
	if _, err := notes.deps.DB.Exec(t.Context(), "SELECT 1"); err != nil {
		t.Fatalf("opening a first connection: %v", err)
	}
	tx, err := notes.deps.DB.Begin(t.Context())
	if err != nil {
		t.Fatalf("Begin() error = %v, want a transaction", err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })

	_, err = tx.Exec(t.Context(), "SELECT pg_sleep(3)")

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a statement past the transaction timeout = %v, want the transaction's deadline", err)
	}
}

func TestOpenSiteWithPluginsRejectsAMalformedPluginDatabaseSetting(t *testing.T) {
	t.Parallel()

	for name, value := range map[string]string{
		"GOPHENBERG_PLUGIN_DB_CONNS":      "0",
		"GOPHENBERG_PLUGIN_DB_RESERVE":    "0",
		"GOPHENBERG_PLUGIN_QUERY_TIMEOUT": "soon",
		"GOPHENBERG_PLUGIN_TX_TIMEOUT":    "-1s",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := openSiteWithPlugins(siteConfig{
				databaseURL: unreachableDatabaseURL, fieldDepth: 4, getenv: testkit.Getenv(map[string]string{name: value}),
			}, noPlugins)

			if err == nil || !strings.Contains(err.Error(), name) {
				t.Errorf("openSiteWithPlugins() with %s=%q = %v, want an error naming the setting", name, value, err)
			}
		})
	}
}

// sqliteShareSettingsFrom returns the share settings of a site on a SQLite file under settings.
func sqliteShareSettingsFrom(settings map[string]string) (shareSettings, error) {
	fileSettings := map[string]string{"GOPHENBERG_DATABASE_URL": sqliteAddress}
	maps.Copy(fileSettings, settings)
	return shareSettingsFrom(testkit.Getenv(fileSettings))
}

func TestShareSettingsFromTimesASQLiteTransactionBelowTheBusyTimeout(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		env  map[string]string
		want time.Duration
	}{
		"unset, half the default busy timeout": {nil, 2500 * time.Millisecond},
		"unset, half a busy timeout of 1500ms": {
			map[string]string{"GOPHENBERG_SQLITE_BUSY_TIMEOUT": "1500ms"}, 750 * time.Millisecond,
		},
		"just below the busy timeout": {
			map[string]string{"GOPHENBERG_PLUGIN_TX_TIMEOUT": "4999ms"}, 4999 * time.Millisecond,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			settings, err := sqliteShareSettingsFrom(testCase.env)

			if err != nil || settings.txTimeout != testCase.want {
				t.Errorf("shareSettingsFrom() on SQLite = %v with %v, want %v", settings.txTimeout, err, testCase.want)
			}
		})
	}
}

func TestShareSettingsFromRejectsASQLiteTransactionTimeoutAtOrAboveTheBusyTimeout(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		env  map[string]string
		want string
	}{
		"equal to the default busy timeout": {
			map[string]string{"GOPHENBERG_PLUGIN_TX_TIMEOUT": "5s"},
			`GOPHENBERG_PLUGIN_TX_TIMEOUT: must stand below the 5s of GOPHENBERG_SQLITE_BUSY_TIMEOUT on a SQLite ` +
				`database, got "5s"`,
		},
		"above the default busy timeout": {
			map[string]string{"GOPHENBERG_PLUGIN_TX_TIMEOUT": "6s"},
			`GOPHENBERG_PLUGIN_TX_TIMEOUT: must stand below the 5s of GOPHENBERG_SQLITE_BUSY_TIMEOUT on a SQLite ` +
				`database, got "6s"`,
		},
		"equal to a busy timeout of 2s": {
			map[string]string{"GOPHENBERG_PLUGIN_TX_TIMEOUT": "2000ms", "GOPHENBERG_SQLITE_BUSY_TIMEOUT": "2s"},
			`GOPHENBERG_PLUGIN_TX_TIMEOUT: must stand below the 2s of GOPHENBERG_SQLITE_BUSY_TIMEOUT on a SQLite ` +
				`database, got "2000ms"`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := sqliteShareSettingsFrom(testCase.env)

			if fmt.Sprint(err) != testCase.want {
				t.Errorf("shareSettingsFrom() on SQLite = %v, want %q", err, testCase.want)
			}
		})
	}
}

func TestShareSettingsFromNamesEachMalformedTimeoutOnSQLite(t *testing.T) {
	t.Parallel()

	for name, value := range map[string]string{
		"GOPHENBERG_SQLITE_BUSY_TIMEOUT": "0s",
		"GOPHENBERG_PLUGIN_TX_TIMEOUT":   "soon",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := sqliteShareSettingsFrom(map[string]string{name: value})

			if err == nil || !strings.HasPrefix(err.Error(), name+": ") {
				t.Errorf("shareSettingsFrom() on SQLite with %s=%q = %v, want an error naming the setting", name, value,
					err)
			}
		})
	}
}

func TestShareSettingsFromLeavesThePostgreSQLTransactionTimeoutUnbound(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		env  map[string]string
		want time.Duration
	}{
		"unset": {map[string]string{"GOPHENBERG_DATABASE_URL": unreachableDatabaseURL}, 30 * time.Second},
		"above a SQLite busy timeout": {
			map[string]string{
				"GOPHENBERG_DATABASE_URL": unreachableDatabaseURL, "GOPHENBERG_PLUGIN_TX_TIMEOUT": "1m",
				"GOPHENBERG_SQLITE_BUSY_TIMEOUT": "1s",
			},
			time.Minute,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			settings, err := shareSettingsFrom(testkit.Getenv(testCase.env))

			if err != nil || settings.txTimeout != testCase.want {
				t.Errorf("shareSettingsFrom() on PostgreSQL = %v with %v, want %v", settings.txTimeout, err,
					testCase.want)
			}
		})
	}
}

func TestOpenSiteWithPluginsTimesAPluginTransactionOnSQLiteAtHalfTheBusyTimeout(t *testing.T) {
	t.Parallel()

	siteStores, err := openSQLiteSiteWithPlugins(t, emptySQLiteAddress(t), nil, 16, noPlugins)
	if err != nil {
		t.Fatalf("openSQLiteSiteWithPlugins() error = %v, want nil", err)
	}
	defer siteStores.close()

	if siteStores.shareSettings.txTimeout != 2500*time.Millisecond {
		t.Errorf("the plugin transaction timeout = %v, want 2.5s, half the default busy timeout",
			siteStores.shareSettings.txTimeout)
	}
}

func TestCheckRejectsAPluginTransactionTimeoutAtTheSQLiteBusyTimeout(t *testing.T) {
	t.Parallel()

	env := testkit.Getenv(map[string]string{
		"GOPHENBERG_DATABASE_URL": emptySQLiteAddress(t), "GOPHENBERG_PLUGIN_TX_TIMEOUT": "5s",
	})

	got := testkit.Run(t, Program(env, keeping(&keeper{})), "", "check")

	want := `gophenberg: GOPHENBERG_PLUGIN_TX_TIMEOUT: must stand below the 5s of GOPHENBERG_SQLITE_BUSY_TIMEOUT ` +
		`on a SQLite database, got "5s"` + "\n"
	if got.Code != gonsole.ExitFailed || got.Stderr != want {
		t.Errorf("check = %d with stderr %q, want %d and %q", got.Code, got.Stderr, gonsole.ExitFailed, want)
	}
}

func TestClosingTheSiteClosesThePluginShare(t *testing.T) {
	t.Parallel()

	notes := &depsKeeper{id: "notes"}
	siteStores, err := openSiteWithPlugins(siteConfig{databaseURL: emptyDatabaseURL(t), fieldDepth: 4},
		registrationsOf(notes))
	if err != nil {
		t.Fatalf("openSiteWithPlugins() error = %v, want nil", err)
	}

	siteStores.close()
	_, err = notes.deps.DB.Exec(t.Context(), "SELECT 1")

	if err == nil {
		t.Error("Exec() after the site closed = nil, want the closed share refused")
	}
}
