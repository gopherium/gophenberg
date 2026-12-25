// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/gopherium/framework/gonsole/testkit"
	"github.com/gopherium/framework/pluginkit"
	authkitpg "github.com/gopherium/gouncer/authkit/postgres"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gopherium/gophenberg/internal/pluginmigrations"
	"github.com/gopherium/gophenberg/internal/postgres"
	"github.com/gopherium/gophenberg/internal/sqlite"
	"github.com/gopherium/gophenberg/internal/testdb"
	"github.com/gopherium/gophenberg/sdk"
)

const (
	// notesVersionTable is the table that records which migration files of the plugin notes ran.
	notesVersionTable = "plugin_notes__goose_db_version"
	// createItemsSQL is the text of the migration file that creates the items table of the plugin notes.
	createItemsSQL = "-- +goose Up\nCREATE TABLE plugin_notes__items (title TEXT NOT NULL);\n"
	// createItemsWithTagSQL is the text of that file once its author changed it so the table has a second column.
	createItemsWithTagSQL = "-- +goose Up\nCREATE TABLE plugin_notes__items (title TEXT NOT NULL, tag TEXT NOT NULL);\n"
)

// itemsFileAtRoot returns migration files that hold the file creating the items table at their root, as a runner takes.
func itemsFileAtRoot() fstest.MapFS {
	return fstest.MapFS{"00001_create_items.sql": &fstest.MapFile{Data: []byte(createItemsSQL)}}
}

// itemsFileInShared returns migration files that hold the file creating the items table in the shared folder.
func itemsFileInShared() fstest.MapFS {
	return fstest.MapFS{"migrations/shared/00001_create_items.sql": &fstest.MapFile{Data: []byte(createItemsSQL)}}
}

// notesWithItemsFile returns the plugins of a site with one plugin, notes, which ships the file creating its items.
func notesWithItemsFile() []sdk.Plugin {
	return []sdk.Plugin{filesPlugin{routePlugin: "notes", files: itemsFileInShared()}}
}

// notesWithChangedItemsFile returns the plugins of notesWithItemsFile with the text of the file changed.
func notesWithChangedItemsFile() []sdk.Plugin {
	return []sdk.Plugin{filesPlugin{routePlugin: "notes", files: fstest.MapFS{
		"migrations/shared/00001_create_items.sql": &fstest.MapFile{Data: []byte(createItemsWithTagSQL)},
	}}}
}

// bothEnginesOfNotes returns the engines each plugin lists when the plugin notes lists both.
func bothEnginesOfNotes() map[string][]string {
	return map[string][]string{"notes": {string(sdk.Postgres), string(sdk.SQLite)}}
}

// takeNoPluginMigrationLock takes no lock and returns an unlock that does nothing.
func takeNoPluginMigrationLock(context.Context) (func() error, error) {
	return func() error { return nil }, nil
}

// migrateOnce builds the host of plugins over the site's migration options, then migrates it once.
func migrateOnce(t *testing.T, siteStores site, plugins []sdk.Plugin, logs io.Writer) error {
	t.Helper()
	host, err := hostOf(plugins, siteStores.pluginMigrationOptions(testLogger(logs)))
	if err != nil {
		t.Fatalf("hostOf() error = %v, want a host", err)
	}
	return host.Migrate(t.Context())
}

// migrateTwice builds the host of plugins over the site's migration options, then migrates it twice.
func migrateTwice(t *testing.T, siteStores site, plugins []sdk.Plugin, logs io.Writer) {
	t.Helper()
	host, err := hostOf(plugins, siteStores.pluginMigrationOptions(testLogger(logs)))
	if err != nil {
		t.Fatalf("hostOf() error = %v, want a host", err)
	}
	for range 2 {
		if err := host.Migrate(t.Context()); err != nil {
			t.Fatalf("Migrate() error = %v, want the files run", err)
		}
	}
}

// startEachOn starts each of plugins on a host over the site's migration options, stopping t when it cannot try them.
func startEachOn(t *testing.T, siteStores site, plugins []sdk.Plugin) pluginkit.StartOutcome {
	t.Helper()
	host, err := hostOf(plugins, siteStores.pluginMigrationOptions(testLogger(io.Discard)))
	if err != nil {
		t.Fatalf("hostOf() error = %v, want a host", err)
	}
	outcome, err := host.StartEach(t.Context())
	if err != nil {
		t.Fatalf("StartEach() error = %v, want each plugin tried", err)
	}
	return outcome
}

// lockTimeoutOf returns the lock timeout of a session from pool.
func lockTimeoutOf(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var lockTimeout string
	if err := pool.QueryRow(t.Context(), "SELECT current_setting('lock_timeout')").Scan(&lockTimeout); err != nil {
		t.Fatalf("reading the lock timeout of a session: %v", err)
	}
	return lockTimeout
}

// checkNotesRecordsItsVersionWithItsFile checks that the run of the file of notes also records its version.
func checkNotesRecordsItsVersionWithItsFile(t *testing.T, siteStores site) {
	t.Helper()
	recordedVersions := siteStores.migrationVersions
	siteStores.migrationVersions = pluginmigrations.NewRecordedVersions(
		storeFailingEachRecord{MigrationStore: recordedVersions},
	)
	firstOutcome := startEachOn(t, siteStores, notesWithItemsFile())
	if len(firstOutcome.Started) != 1 || len(firstOutcome.Failed) != 0 {
		t.Fatalf("the first start = %+v, want notes started with no write of its version after its file", firstOutcome)
	}
	siteStores.migrationVersions = recordedVersions

	nextOutcome := startEachOn(t, siteStores, notesWithChangedItemsFile())

	wantReason := "the files numbered up to 1 changed after the site applied them, add each change as a new file " +
		"numbered above 1"
	if len(nextOutcome.Started) != 0 || len(nextOutcome.Failed) != 1 ||
		nextOutcome.Failed[0].Step != pluginkit.StepMigrate || nextOutcome.Failed[0].Reason != wantReason {
		t.Errorf("a start with the applied file changed = %+v, want notes failed at migrate with %q", nextOutcome,
			wantReason)
	}
}

// checkOneRunAndItsRecord checks that logs name one run of the files of notes and versionsByID holds their version.
func checkOneRunAndItsRecord(t *testing.T, logs string, versionsByID map[string]string, err error) {
	t.Helper()
	if runCount := strings.Count(logs, runLineOf("notes")); runCount != 1 {
		t.Errorf("the site logged %d runs of the files of notes, want 1 since the second start skips them: %q",
			runCount, logs)
	}
	if err != nil || !strings.HasPrefix(versionsByID["notes"], "1:") {
		t.Errorf("the plugin records hold the versions %v (%v), want the version of the files of notes up to 1",
			versionsByID, err)
	}
}

func TestEachEngineGivesTheSiteRecordedVersionsALockAndARunnerOfPluginMigrationFiles(t *testing.T) {
	t.Parallel()

	for _, address := range []string{unreachableDatabaseURL, sqliteAddress} {
		siteStores, err := openStores(siteConfig{databaseURL: address, fieldDepth: 4})
		if err != nil {
			t.Fatalf("openStores(%q) error = %v, want nil", address, err)
		}
		siteStores.release()

		if siteStores.migrationVersions == nil || siteStores.lockPluginMigrations == nil ||
			siteStores.runPluginMigrations == nil {
			t.Errorf("openStores(%q) holds the recorded versions %v, a lock %t and a runner %t, want all three",
				address, siteStores.migrationVersions, siteStores.lockPluginMigrations != nil,
				siteStores.runPluginMigrations != nil)
		}
	}
}

func TestAPostgreSQLSiteDescribingItselfHoldsNoRecordedVersions(t *testing.T) {
	t.Parallel()

	siteStores, err := openStores(siteConfig{describe: true, fieldDepth: 4})

	if err != nil || siteStores.migrationVersions != nil || siteStores.lockPluginMigrations != nil ||
		siteStores.runPluginMigrations != nil {
		t.Errorf("openStores() while describing = %v with the recorded versions %v, a lock %t and a runner %t, "+
			"want none", err, siteStores.migrationVersions, siteStores.lockPluginMigrations != nil,
			siteStores.runPluginMigrations != nil)
	}
}

func TestThePostgreSQLSiteRunsAPluginsFilesOnceInItsDatabaseAndRecordsTheirVersion(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	if err := authkitpg.Migrate(t.Context(), databaseURL); err != nil {
		t.Fatalf("migrating the account tables: %v", err)
	}
	if err := postgres.Migrate(t.Context(), testdb.Open(t, databaseURL)); err != nil {
		t.Fatalf("migrating the core tables: %v", err)
	}
	siteStores, err := openSite(siteConfig{databaseURL: databaseURL, fieldDepth: 4, pluginEngines: bothEnginesOfNotes()})
	if err != nil {
		t.Fatalf("openSite() error = %v, want nil", err)
	}
	defer siteStores.close()
	var logs strings.Builder

	migrateTwice(t, siteStores, notesWithItemsFile(), &logs)

	pool, err := pgxpool.New(t.Context(), databaseURL)
	if err != nil {
		t.Fatalf("opening a second pool: %v", err)
	}
	defer pool.Close()
	var hasItems bool
	itemsLookup := "SELECT to_regclass('plugin_notes__items') IS NOT NULL"
	if err := pool.QueryRow(t.Context(), itemsLookup).Scan(&hasItems); err != nil || !hasItems {
		t.Errorf("the database holds plugin_notes__items %v (%v), want the table the file creates", hasItems, err)
	}
	versionsByID, err := postgres.NewPluginStore(pool).Versions(t.Context())
	checkOneRunAndItsRecord(t, logs.String(), versionsByID, err)
}

func TestASettingAPluginsFileChangesStaysOffTheSessionsOfThePostgreSQLSite(t *testing.T) {
	t.Parallel()

	siteStores, err := openSite(siteConfig{databaseURL: testdb.New(t, testdb.Migrator()), fieldDepth: 4})
	if err != nil {
		t.Fatalf("openSite() error = %v, want nil", err)
	}
	defer siteStores.close()
	lockTimeoutBefore := lockTimeoutOf(t, siteStores.pgHandle.Pool)

	err = siteStores.runPluginMigrations(t.Context(), pluginmigrations.MigrationRun{
		PluginID: "notes", VersionTable: notesVersionTable, Files: fstest.MapFS{
			"00001_set_lock_timeout.sql": &fstest.MapFile{Data: []byte("-- +goose Up\nSET lock_timeout = '2s';\n")},
		},
	})

	if err != nil {
		t.Fatalf("runPluginMigrations() error = %v, want nil", err)
	}
	if lockTimeout := lockTimeoutOf(t, siteStores.pgHandle.Pool); lockTimeout != lockTimeoutBefore {
		t.Errorf("a session of the site has the lock timeout %q after the run of the file, want %q as before it",
			lockTimeout, lockTimeoutBefore)
	}
}

func TestTheSQLiteSiteRunsAPluginsFilesOnceInItsFileAndRecordsTheirVersion(t *testing.T) {
	t.Parallel()

	path := migratedSQLiteFile(t)
	siteStores, err := openSite(siteConfig{
		databaseURL: sqlitePrefix + path, handle: openSQLiteFile(t, path), fieldDepth: 4,
		pluginEngines: bothEnginesOfNotes(),
	})
	if err != nil {
		t.Fatalf("openSite() error = %v, want nil", err)
	}
	var logs strings.Builder

	migrateTwice(t, siteStores, notesWithItemsFile(), &logs)

	secondHandle := openSQLiteFile(t, path)
	if !hasTable(t, secondHandle, "plugin_notes__items") {
		t.Error("the file holds no plugin_notes__items, want the table the file creates")
	}
	versionsByID, err := sqlite.NewPluginStore(secondHandle).Versions(t.Context())
	checkOneRunAndItsRecord(t, logs.String(), versionsByID, err)
}

func TestThePostgreSQLSiteRecordsAPluginsVersionWithItsFileAndPausesThePluginWhenTheFileChanges(t *testing.T) {
	t.Parallel()

	siteStores, err := openSite(siteConfig{
		databaseURL: testdb.New(t, testdb.Migrator()), fieldDepth: 4, pluginEngines: bothEnginesOfNotes(),
	})
	if err != nil {
		t.Fatalf("openSite() error = %v, want nil", err)
	}
	defer siteStores.close()

	checkNotesRecordsItsVersionWithItsFile(t, siteStores)
}

func TestTheSQLiteSiteRecordsAPluginsVersionWithItsFileAndPausesThePluginWhenTheFileChanges(t *testing.T) {
	t.Parallel()

	path := migratedSQLiteFile(t)
	siteStores, err := openSite(siteConfig{
		databaseURL: sqlitePrefix + path, handle: openSQLiteFile(t, path), fieldDepth: 4,
		pluginEngines: bothEnginesOfNotes(),
	})
	if err != nil {
		t.Fatalf("openSite() error = %v, want nil", err)
	}

	checkNotesRecordsItsVersionWithItsFile(t, siteStores)
}

func TestTheSQLiteSiteReadsTheMigrationLockSettingsWhenAPluginsFilesRun(t *testing.T) {
	t.Parallel()

	path := emptySQLiteFile(t)
	settings := map[string]string{}
	siteStores := sqliteStores(siteConfig{
		handle: openSQLiteFile(t, path), fieldDepth: 4, getenv: func(name string) string { return settings[name] },
	})
	settings["GOPHENBERG_SQLITE_MIGRATE_LOCK_WAIT"] = "soon"

	err := siteStores.runPluginMigrations(t.Context(), pluginmigrations.MigrationRun{
		PluginID: "notes", VersionTable: notesVersionTable, Files: itemsFileAtRoot(),
	})

	if err == nil || !strings.Contains(err.Error(), "GOPHENBERG_SQLITE_MIGRATE_LOCK_WAIT") {
		t.Errorf("runPluginMigrations() = %v, want the lock wait set after the site opened named", err)
	}
	if hasTable(t, openSQLiteFile(t, path), "plugin_notes__items") {
		t.Error("the file holds plugin_notes__items, want no file run under a lock setting the site cannot read")
	}
}

func TestTheSQLiteSiteReadsTheMigrationLockSettingsWhenItTakesThePluginMigrationLock(t *testing.T) {
	t.Parallel()

	settings := map[string]string{}
	siteStores := sqliteStores(siteConfig{
		handle: openSQLiteFile(t, emptySQLiteFile(t)), fieldDepth: 4,
		getenv: func(name string) string { return settings[name] },
	})
	settings["GOPHENBERG_SQLITE_MIGRATE_LOCK_POLL"] = "often"

	unlock, err := siteStores.lockPluginMigrations(t.Context())

	if err == nil {
		_ = unlock()
	}
	if err == nil || !strings.Contains(err.Error(), "GOPHENBERG_SQLITE_MIGRATE_LOCK_POLL") {
		t.Errorf("lockPluginMigrations() = %v, want the lock poll set after the site opened named", err)
	}
}

func TestTheSQLiteSiteRunsNoPluginFilesWhileAnotherProcessHoldsThePluginMigrationLock(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		settings  map[string]string
		wantCause string
	}{
		"past the lock wait": {
			settings: map[string]string{
				"GOPHENBERG_SQLITE_MIGRATE_LOCK_WAIT": "100ms", "GOPHENBERG_SQLITE_MIGRATE_LOCK_POLL": "10ms",
			},
			wantCause: "stayed locked past the lock wait of 100ms",
		},
		"past the plugin migration timeout": {
			settings:  map[string]string{"GOPHENBERG_PLUGIN_MIGRATION_TIMEOUT": "100ms"},
			wantCause: context.DeadlineExceeded.Error(),
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			path := migratedSQLiteFile(t)
			unlock, err := sqlite.LockPluginMigrations(t.Context(), openSQLiteFile(t, path),
				sqlite.MigrateOptions{LockWait: time.Second, LockPoll: 10 * time.Millisecond})
			if err != nil {
				t.Fatalf("taking the plugin migration lock as another process: %v", err)
			}
			defer func() { _ = unlock() }()
			siteStores, err := openSite(siteConfig{
				databaseURL: sqlitePrefix + path, handle: openSQLiteFile(t, path), fieldDepth: 4,
				pluginEngines: bothEnginesOfNotes(), getenv: testkit.Getenv(testCase.settings),
			})
			if err != nil {
				t.Fatalf("openSite() error = %v, want nil", err)
			}
			var logs strings.Builder

			err = migrateOnce(t, siteStores, notesWithItemsFile(), &logs)

			if err == nil || !strings.Contains(err.Error(), testCase.wantCause) {
				t.Errorf("Migrate() %s = %v, want the wait for the plugin migration lock ended with %q", name, err,
					testCase.wantCause)
			}
			if hasTable(t, openSQLiteFile(t, path), "plugin_notes__items") ||
				strings.Contains(logs.String(), runLineOf("notes")) {
				t.Errorf("the file holds plugin_notes__items or the site logged a run in %q, want no file run",
					logs.String())
			}
		})
	}
}

func TestThePostgreSQLSiteRunsNoPluginFilesWhileAnotherServerHoldsThePluginMigrationLock(t *testing.T) {
	t.Parallel()

	databaseURL := testdb.New(t, testdb.Migrator())
	otherServerDB := testdb.Open(t, databaseURL)
	unlock, err := postgres.LockPluginMigrations(t.Context(), otherServerDB)
	if err != nil {
		t.Fatalf("taking the plugin migration lock as another server: %v", err)
	}
	defer func() { _ = unlock() }()
	siteStores, err := openSite(siteConfig{
		databaseURL: databaseURL, fieldDepth: 4, pluginEngines: bothEnginesOfNotes(),
		getenv: testkit.Getenv(map[string]string{"GOPHENBERG_PLUGIN_MIGRATION_TIMEOUT": "300ms"}),
	})
	if err != nil {
		t.Fatalf("openSite() error = %v, want nil", err)
	}
	defer siteStores.close()
	var logs strings.Builder
	migrateStart := time.Now()

	err = migrateOnce(t, siteStores, notesWithItemsFile(), &logs)

	waitTime := time.Since(migrateStart)
	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "taking the plugin migration lock") ||
		waitTime < 300*time.Millisecond {
		t.Errorf("Migrate() = %v after %v, want the wait for the plugin migration lock ended at the 300ms timeout",
			err, waitTime)
	}
	var hasItems bool
	itemsLookup := "SELECT to_regclass('plugin_notes__items') IS NOT NULL"
	if err := otherServerDB.QueryRowContext(t.Context(), itemsLookup).Scan(&hasItems); err != nil || hasItems ||
		strings.Contains(logs.String(), runLineOf("notes")) {
		t.Errorf("the database holds plugin_notes__items %v (%v) with the logs %q, want no file run",
			hasItems, err, logs.String())
	}
}

func TestAPluginsMigrationFilesStopAtTheTimeoutTheSiteRead(t *testing.T) {
	t.Parallel()

	sqlitePath := migratedSQLiteFile(t)
	for name, testCase := range map[string]struct {
		databaseURL   string
		sqliteHandle  *sql.DB
		slowStatement string
	}{
		"on PostgreSQL": {
			databaseURL:   testdb.New(t, testdb.Migrator()),
			slowStatement: "SELECT pg_sleep(10);",
		},
		"on SQLite": {
			databaseURL:  sqlitePrefix + sqlitePath,
			sqliteHandle: openSQLiteFile(t, sqlitePath),
			slowStatement: "WITH RECURSIVE counter(n) AS " +
				"(SELECT 1 UNION ALL SELECT n + 1 FROM counter WHERE n < 100000000) SELECT count(*) FROM counter;",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			siteStores, err := openSite(siteConfig{
				databaseURL: testCase.databaseURL, handle: testCase.sqliteHandle, fieldDepth: 4,
				pluginEngines: bothEnginesOfNotes(),
				getenv:        testkit.Getenv(map[string]string{"GOPHENBERG_PLUGIN_MIGRATION_TIMEOUT": "300ms"}),
			})
			if err != nil {
				t.Fatalf("openSite() error = %v, want nil", err)
			}
			defer siteStores.close()
			slowFile := &fstest.MapFile{Data: []byte("-- +goose Up\n" + testCase.slowStatement + "\n")}
			slowFiles := fstest.MapFS{"migrations/shared/00001_wait.sql": slowFile}
			notesPlugin := filesPlugin{routePlugin: "notes", files: slowFiles}
			migrateStart := time.Now()

			err = migrateOnce(t, siteStores, []sdk.Plugin{notesPlugin}, io.Discard)

			runTime := time.Since(migrateStart)
			if !errors.Is(err, context.DeadlineExceeded) || runTime < 300*time.Millisecond || runTime >= 10*time.Second {
				t.Errorf("Migrate() %s = %v after %v, want the slow file ended at the timeout of 300ms", name, err, runTime)
			}
		})
	}
}
