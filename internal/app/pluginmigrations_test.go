// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/gopherium/framework/gonsole/testkit"
	"github.com/gopherium/framework/pluginkit/migrationstoretest"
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

// bothEnginesOfNotes returns the engines each plugin lists when the plugin notes lists both.
func bothEnginesOfNotes() map[string][]string {
	return map[string][]string{"notes": {string(sdk.Postgres), string(sdk.SQLite)}}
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

func TestEachEngineGivesTheSiteRecordedVersionsAndARunnerOfPluginMigrationFiles(t *testing.T) {
	t.Parallel()

	for _, address := range []string{unreachableDatabaseURL, sqliteAddress} {
		siteStores, err := openStores(siteConfig{databaseURL: address, fieldDepth: 4})
		if err != nil {
			t.Fatalf("openStores(%q) error = %v, want nil", address, err)
		}
		siteStores.release()

		if siteStores.migrationVersions == nil || siteStores.runPluginMigrations == nil {
			t.Errorf("openStores(%q) holds the recorded versions %v and a runner %t, want both",
				address, siteStores.migrationVersions, siteStores.runPluginMigrations != nil)
		}
	}
}

func TestAPostgreSQLSiteDescribingItselfHoldsNoRecordedVersions(t *testing.T) {
	t.Parallel()

	siteStores, err := openStores(siteConfig{describe: true, fieldDepth: 4})

	if err != nil || siteStores.migrationVersions != nil || siteStores.runPluginMigrations != nil {
		t.Errorf("openStores() while describing = %v with the recorded versions %v and a runner %t, want neither",
			err, siteStores.migrationVersions, siteStores.runPluginMigrations != nil)
	}
}

func TestThePostgreSQLSiteRunsAPluginsFilesOnceOnItsHandleAndRecordsTheirVersion(t *testing.T) {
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

func TestTheSQLiteSiteReadsTheMigrationLockSettingsWhenAPluginsFilesRun(t *testing.T) {
	t.Parallel()

	path := emptySQLiteFile(t)
	settings := map[string]string{}
	siteStores := sqliteStores(siteConfig{
		handle: openSQLiteFile(t, path), fieldDepth: 4, getenv: func(name string) string { return settings[name] },
	})
	settings["GOPHENBERG_SQLITE_MIGRATE_LOCK_WAIT"] = "soon"

	_, err := siteStores.runPluginMigrations(t.Context(), notesVersionTable, itemsFileAtRoot())

	if err == nil || !strings.Contains(err.Error(), "GOPHENBERG_SQLITE_MIGRATE_LOCK_WAIT") {
		t.Errorf("runPluginMigrations() = %v, want the lock wait set after the site opened named", err)
	}
	if hasTable(t, openSQLiteFile(t, path), "plugin_notes__items") {
		t.Error("the file holds plugin_notes__items, want no file run under a lock setting the site cannot read")
	}
}

func TestAPluginsMigrationFilesStopAtTheTimeoutTheSiteRead(t *testing.T) {
	t.Parallel()

	siteStores, err := openSite(siteConfig{
		databaseURL: sqliteAddress, fieldDepth: 4, pluginEngines: bothEnginesOfNotes(),
		getenv: testkit.Getenv(map[string]string{"GOPHENBERG_PLUGIN_MIGRATION_TIMEOUT": "50ms"}),
	})
	if err != nil {
		t.Fatalf("openSite() error = %v, want nil", err)
	}
	siteStores.migrationVersions = pluginmigrations.NewRecordedVersions(migrationstoretest.NewMemory(nil))
	siteStores.runPluginMigrations = func(ctx context.Context, _ string, _ fs.FS) (int64, error) {
		<-ctx.Done()
		return 0, ctx.Err()
	}
	host, err := hostOf(notesWithItemsFile(), siteStores.pluginMigrationOptions(testLogger(io.Discard)))
	if err != nil {
		t.Fatalf("hostOf() error = %v, want a host", err)
	}
	migrateStart := time.Now()

	err = host.Migrate(t.Context())

	runTime := time.Since(migrateStart)
	if !errors.Is(err, context.DeadlineExceeded) || runTime < 50*time.Millisecond || runTime > 5*time.Second {
		t.Errorf("Migrate() = %v after %v, want the run ended at the 50ms the setting names", err, runTime)
	}
}
