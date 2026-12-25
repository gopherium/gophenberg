// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"context"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gopherium/gophenberg/sdk"
)

// createItemsSQL is the text of a migration file that creates one table.
const createItemsSQL = "-- +goose Up\nCREATE TABLE plugin_notes__items (title TEXT NOT NULL);\n"

// noTransactionSQL is the text of a migration file that goose would run outside a transaction.
const noTransactionSQL = "-- +goose NO TRANSACTION\n" + createItemsSQL

// envsubSQL is the text of a migration file that goose would fill from the site's environment before it runs.
const envsubSQL = "-- +goose Up\n-- +goose ENVSUB ON\n" +
	"INSERT INTO plugin_notes__items (title) VALUES ('${GOPHENBERG_DATABASE_URL}');\n"

// bothEngines lists both engines, as the manifest of a plugin that runs on either does.
var bothEngines = []string{"postgres", "sqlite"}

var _ sdk.MigrationProvider = filesPlugin{}

// filesPlugin is a plugin under an id of its own that hands the site its migration files.
type filesPlugin struct {
	hooklessPlugin
	id    string
	files fs.FS
}

// ID returns the plugin's id.
func (f filesPlugin) ID() string { return f.id }

// Migrations returns the plugin's migration files.
func (f filesPlugin) Migrations() fs.FS { return f.files }

// migrateMethodPlugin is a plugin with a Migrate method and no migration files.
type migrateMethodPlugin struct{ hooklessPlugin }

// Migrate applies nothing.
func (migrateMethodPlugin) Migrate(context.Context) error { return nil }

// filesAndMigrateMethodPlugin is a plugin with migration files and a Migrate method.
type filesAndMigrateMethodPlugin struct{ filesPlugin }

// Migrate applies nothing.
func (filesAndMigrateMethodPlugin) Migrate(context.Context) error { return nil }

// unreadableFiles is a file system whose file or folder at unreadablePath fails to open.
type unreadableFiles struct {
	fs.FS
	unreadablePath string
}

// Open fails for the unreadable path and opens every other name in the embedded file system.
func (u unreadableFiles) Open(name string) (fs.File, error) {
	if name == u.unreadablePath {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
	}
	return u.FS.Open(name)
}

// migrationFiles returns a migration file that creates a table at each path under the migrations folder.
func migrationFiles(paths ...string) fstest.MapFS {
	files := fstest.MapFS{}
	for _, filePath := range paths {
		files[MigrationsFolder+"/"+filePath] = &fstest.MapFile{Data: []byte(createItemsSQL)}
	}
	return files
}

// notesPlugin returns the plugin notes handing the site files.
func notesPlugin(files fs.FS) filesPlugin {
	return filesPlugin{id: "notes", files: files}
}

func TestTablePrefixAndMigrationVersionTableNameThePluginsTables(t *testing.T) {
	t.Parallel()

	for id, wantNames := range map[string]struct{ prefix, versionTable string }{
		"events":    {prefix: "plugin_events__", versionTable: "plugin_events__goose_db_version"},
		"seat-maps": {prefix: "plugin_seat_maps__", versionTable: "plugin_seat_maps__goose_db_version"},
	} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()

			if prefix := TablePrefix(id); prefix != wantNames.prefix {
				t.Errorf("TablePrefix(%q) = %q, want %q", id, prefix, wantNames.prefix)
			}
			if versionTable := MigrationVersionTable(id); versionTable != wantNames.versionTable {
				t.Errorf("MigrationVersionTable(%q) = %q, want %q", id, versionTable, wantNames.versionTable)
			}
		})
	}
}

func TestTheLongestIDOfAPluginWithTablesKeepsItsVersionTableToAPostgreSQLName(t *testing.T) {
	t.Parallel()

	const maxPostgresNameBytes = 63
	versionTable := MigrationVersionTable(strings.Repeat("a", maxIDBytesWithTables))

	if len(versionTable) != maxPostgresNameBytes {
		t.Errorf("MigrationVersionTable of a %d byte id takes %d bytes, want %d", maxIDBytesWithTables,
			len(versionTable), maxPostgresNameBytes)
	}
}

func TestMigrationsFolderAndSharedMigrationsFolderNameTheFoldersAPluginShips(t *testing.T) {
	t.Parallel()

	if MigrationsFolder != "migrations" || SharedMigrationsFolder != "shared" {
		t.Errorf("MigrationsFolder, SharedMigrationsFolder = %q, %q, want migrations, shared",
			MigrationsFolder, SharedMigrationsFolder)
	}
}

func TestCheckMigrationsPassesAPluginTheSiteCanRun(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		plugin  sdk.Plugin
		engines []string
	}{
		"no migration files and no Migrate method": {plugin: hooklessPlugin{}},
		"no migration files and an engines list":   {plugin: hooklessPlugin{}, engines: []string{"sqlite"}},
		"a shared file on both engines": {
			plugin: notesPlugin(migrationFiles("shared/00001_create_items.sql")), engines: bothEngines,
		},
		"an engine's own file after a shared one": {
			plugin:  notesPlugin(migrationFiles("shared/00001_create_items.sql", "postgres/00002_index_titles.sql")),
			engines: []string{"postgres"},
		},
		"one number in each engine's own folder": {
			plugin:  notesPlugin(migrationFiles("postgres/00001_create_items.sql", "sqlite/00001_create_items.sql")),
			engines: bothEngines,
		},
		"a name of digits, underscores and hyphens": {
			plugin: notesPlugin(migrationFiles("shared/1_add_seats-2.sql")), engines: bothEngines,
		},
		"an annotation other than NO TRANSACTION": {
			plugin: notesPlugin(fstest.MapFS{"migrations/shared/00001_create_items.sql": {
				Data: []byte("-- +goose Up\n-- +goose StatementBegin\nSELECT 1;\n-- +goose StatementEnd\n"),
			}}),
			engines: bothEngines,
		},
		"ENVSUB OFF, which goose reads with no setting filled in": {
			plugin: notesPlugin(fstest.MapFS{"migrations/shared/00001_create_items.sql": {
				Data: []byte("-- +goose ENVSUB OFF\n" + createItemsSQL),
			}}),
			engines: bothEngines,
		},
		"an id of 38 bytes with no two hyphens in a row": {
			plugin:  filesPlugin{id: strings.Repeat("a", 36) + "-b", files: migrationFiles("shared/00001_create_items.sql")},
			engines: bothEngines,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if err := CheckMigrations(testCase.plugin, testCase.engines); err != nil {
				t.Errorf("CheckMigrations() = %v, want no error", err)
			}
		})
	}
}

func TestCheckMigrationsRejectsEachRuleAPluginBreaks(t *testing.T) {
	t.Parallel()

	sharedFile := migrationFiles("shared/00001_create_items.sql")
	for name, testCase := range map[string]struct {
		plugin      sdk.Plugin
		engines     []string
		wantErrText string
	}{
		"a Migrate method alone": {
			plugin:      migrateMethodPlugin{},
			wantErrText: "has a Migrate method, ship migration files instead",
		},
		"a Migrate method beside migration files": {
			plugin:      filesAndMigrateMethodPlugin{notesPlugin(sharedFile)},
			engines:     bothEngines,
			wantErrText: "has a Migrate method, ship migration files instead",
		},
		"two hyphens in a row": {
			plugin: filesPlugin{id: "notes--archive", files: sharedFile}, engines: bothEngines,
			wantErrText: "the id notes--archive must not hold two hyphens in a row or end with one " +
				"when the plugin has migration files",
		},
		"a hyphen at the end": {
			plugin: filesPlugin{id: "notes-", files: sharedFile}, engines: bothEngines,
			wantErrText: "the id notes- must not hold two hyphens in a row or end with one when the plugin has migration files",
		},
		"an id of 39 bytes": {
			plugin: filesPlugin{id: strings.Repeat("a", 39), files: sharedFile}, engines: bothEngines,
			wantErrText: "the id " + strings.Repeat("a", 39) + " takes 39 bytes, " +
				"but the id of a plugin with migration files may take at most 38",
		},
		"no engines": {
			plugin:      notesPlugin(sharedFile),
			wantErrText: "lists no engines, but a plugin with migration files must list each engine it runs on",
		},
		"an engine no site runs on": {
			plugin: notesPlugin(sharedFile), engines: []string{"postgres", "mysql"},
			wantErrText: "lists the engine mysql, but a site runs only on postgres or sqlite",
		},
		"a folder other than the three": {
			plugin:      notesPlugin(migrationFiles("shared/00001_create_items.sql", "mysql/00002_create_tags.sql")),
			engines:     bothEngines,
			wantErrText: "migrations/mysql is not one of the folders shared, postgres and sqlite",
		},
		"a file beside the three folders": {
			plugin:      notesPlugin(migrationFiles("shared/00001_create_items.sql", "00002_create_tags.sql")),
			engines:     bothEngines,
			wantErrText: "migrations/00002_create_tags.sql is not one of the folders shared, postgres and sqlite",
		},
		"the folder of an engine the plugin does not list": {
			plugin:      notesPlugin(migrationFiles("shared/00001_create_items.sql", "sqlite/00002_index_titles.sql")),
			engines:     []string{"postgres"},
			wantErrText: "migrations/sqlite holds files for an engine the plugin does not list",
		},
		"a listed engine with no file": {
			plugin:  notesPlugin(migrationFiles("postgres/00001_create_items.sql")),
			engines: bothEngines,
			wantErrText: "lists the engine sqlite, but neither migrations/sqlite nor migrations/shared " +
				"holds a migration file for it",
		},
		"a folder inside the shared folder": {
			plugin:      notesPlugin(migrationFiles("shared/00001_create_items.sql", "shared/old/00002_create_tags.sql")),
			engines:     bothEngines,
			wantErrText: "migrations/shared/old is a folder, but shared, postgres and sqlite hold only files",
		},
		"a file with no number": {
			plugin:  notesPlugin(migrationFiles("shared/00001_create_items.sql", "shared/create_tags.sql")),
			engines: bothEngines,
			wantErrText: "migrations/shared/create_tags.sql must be named as a number above zero, an underscore, " +
				"lowercase letters, digits, underscores or hyphens, then .sql",
		},
		"a file numbered zero": {
			plugin:  notesPlugin(migrationFiles("shared/00001_create_items.sql", "shared/00000_create_tags.sql")),
			engines: bothEngines,
			wantErrText: "migrations/shared/00000_create_tags.sql must be named as a number above zero, an underscore, " +
				"lowercase letters, digits, underscores or hyphens, then .sql",
		},
		"a number past what goose reads": {
			plugin: notesPlugin(migrationFiles("shared/00001_create_items.sql",
				"shared/99999999999999999999_create_tags.sql")),
			engines: bothEngines,
			wantErrText: "migrations/shared/99999999999999999999_create_tags.sql must be named as a number above zero, " +
				"an underscore, lowercase letters, digits, underscores or hyphens, then .sql",
		},
		"a capital letter in a name": {
			plugin:  notesPlugin(migrationFiles("shared/00001_create_items.sql", "shared/00002_Create_tags.sql")),
			engines: bothEngines,
			wantErrText: "migrations/shared/00002_Create_tags.sql must be named as a number above zero, an underscore, " +
				"lowercase letters, digits, underscores or hyphens, then .sql",
		},
		"a letter before the number": {
			plugin:  notesPlugin(migrationFiles("shared/00001_create_items.sql", "shared/v00002_create_tags.sql")),
			engines: bothEngines,
			wantErrText: "migrations/shared/v00002_create_tags.sql must be named as a number above zero, an underscore, " +
				"lowercase letters, digits, underscores or hyphens, then .sql",
		},
		"an ending other than .sql": {
			plugin:  notesPlugin(migrationFiles("shared/00001_create_items.sql", "shared/00002_create_tags.txt")),
			engines: bothEngines,
			wantErrText: "migrations/shared/00002_create_tags.txt must be named as a number above zero, an underscore, " +
				"lowercase letters, digits, underscores or hyphens, then .sql",
		},
		"an ending after .sql": {
			plugin:  notesPlugin(migrationFiles("shared/00001_create_items.sql", "shared/00002_create_tags.sql.bak")),
			engines: bothEngines,
			wantErrText: "migrations/shared/00002_create_tags.sql.bak must be named as a number above zero, an underscore, " +
				"lowercase letters, digits, underscores or hyphens, then .sql",
		},
		"a number in the shared folder and an engine folder": {
			plugin:  notesPlugin(migrationFiles("shared/00001_create_items.sql", "postgres/00001_index_titles.sql")),
			engines: bothEngines,
			wantErrText: "migrations/shared/00001_create_items.sql and migrations/postgres/00001_index_titles.sql " +
				"share the number 1, but each file one engine runs needs a number of its own",
		},
		"a number twice in the shared folder": {
			plugin:  notesPlugin(migrationFiles("shared/00001_create_items.sql", "shared/1_create_tags.sql")),
			engines: bothEngines,
			wantErrText: "migrations/shared/00001_create_items.sql and migrations/shared/1_create_tags.sql " +
				"share the number 1, but each file one engine runs needs a number of its own",
		},
		"a file marked NO TRANSACTION": {
			plugin: notesPlugin(fstest.MapFS{
				"migrations/shared/00001_create_items.sql": {Data: []byte(createItemsSQL)},
				"migrations/shared/00002_create_tags.sql":  {Data: []byte(noTransactionSQL)},
			}),
			engines: bothEngines,
			wantErrText: "migrations/shared/00002_create_tags.sql is marked NO TRANSACTION, " +
				"but each migration file runs in one transaction",
		},
		"NO TRANSACTION in another case and spacing": {
			plugin: notesPlugin(fstest.MapFS{"migrations/shared/00001_create_items.sql": {
				Data: []byte("--  +goose   no transaction  \n" + createItemsSQL),
			}}),
			engines: bothEngines,
			wantErrText: "migrations/shared/00001_create_items.sql is marked NO TRANSACTION, " +
				"but each migration file runs in one transaction",
		},
		"a file marked ENVSUB ON": {
			plugin: notesPlugin(fstest.MapFS{
				"migrations/shared/00001_create_items.sql": {Data: []byte(createItemsSQL)},
				"migrations/shared/00002_copy_address.sql": {Data: []byte(envsubSQL)},
			}),
			engines: bothEngines,
			wantErrText: "migrations/shared/00002_copy_address.sql is marked ENVSUB ON, but a migration file runs as it is " +
				"written, with nothing taken from the site's environment",
		},
		"ENVSUB ON in another case and spacing": {
			plugin: notesPlugin(fstest.MapFS{"migrations/shared/00001_create_items.sql": {
				Data: []byte("--  +goose   envsub on  \n" + createItemsSQL),
			}}),
			engines: bothEngines,
			wantErrText: "migrations/shared/00001_create_items.sql is marked ENVSUB ON, but a migration file runs as it is " +
				"written, with nothing taken from the site's environment",
		},
		"a file marked NO TRANSACTION and ENVSUB ON": {
			plugin: notesPlugin(fstest.MapFS{"migrations/shared/00001_create_items.sql": {
				Data: []byte("-- +goose NO TRANSACTION\n" + envsubSQL),
			}}),
			engines: bothEngines,
			wantErrText: "migrations/shared/00001_create_items.sql is marked NO TRANSACTION, " +
				"but each migration file runs in one transaction\n" +
				"migrations/shared/00001_create_items.sql is marked ENVSUB ON, but a migration file runs as it is " +
				"written, with nothing taken from the site's environment",
		},
		"no file system from Migrations": {
			plugin: notesPlugin(nil), engines: bothEngines,
			wantErrText: "returns nil from Migrations instead of its migration files",
		},
		"no migrations folder": {
			plugin: notesPlugin(fstest.MapFS{}), engines: bothEngines,
			wantErrText: "reading the folder migrations: open migrations: file does not exist",
		},
		"a migrations folder the site cannot read": {
			plugin:      notesPlugin(unreadableFiles{FS: sharedFile, unreadablePath: "migrations"}),
			engines:     bothEngines,
			wantErrText: "reading the folder migrations: open migrations: permission denied",
		},
		"a shared folder the site cannot read": {
			plugin:      notesPlugin(unreadableFiles{FS: sharedFile, unreadablePath: "migrations/shared"}),
			engines:     bothEngines,
			wantErrText: "reading the folder migrations/shared: open migrations/shared: permission denied",
		},
		"a file the site cannot read": {
			plugin: notesPlugin(unreadableFiles{
				FS: sharedFile, unreadablePath: "migrations/shared/00001_create_items.sql",
			}),
			engines: bothEngines,
			wantErrText: "reading migrations/shared/00001_create_items.sql: " +
				"open migrations/shared/00001_create_items.sql: permission denied",
		},
		"every rule at once": {
			plugin: filesAndMigrateMethodPlugin{filesPlugin{id: "notes--", files: fstest.MapFS{
				"migrations/00001_create_items.sql":        {Data: []byte(createItemsSQL)},
				"migrations/shared/create_tags.sql":        {Data: []byte(createItemsSQL)},
				"migrations/sqlite/00001_create_items.sql": {Data: []byte(noTransactionSQL)},
				"migrations/sqlite/1_create_tags.sql":      {Data: []byte(createItemsSQL)},
			}}},
			engines: []string{"postgres", "mysql"},
			wantErrText: "has a Migrate method, ship migration files instead\n" +
				"the id notes-- must not hold two hyphens in a row or end with one when the plugin has migration files\n" +
				"lists the engine mysql, but a site runs only on postgres or sqlite\n" +
				"migrations/00001_create_items.sql is not one of the folders shared, postgres and sqlite\n" +
				"migrations/sqlite holds files for an engine the plugin does not list\n" +
				"migrations/shared/create_tags.sql must be named as a number above zero, an underscore, " +
				"lowercase letters, digits, underscores or hyphens, then .sql\n" +
				"migrations/sqlite/00001_create_items.sql is marked NO TRANSACTION, " +
				"but each migration file runs in one transaction\n" +
				"migrations/sqlite/00001_create_items.sql and migrations/sqlite/1_create_tags.sql " +
				"share the number 1, but each file one engine runs needs a number of its own\n" +
				"lists the engine postgres, but neither migrations/postgres nor migrations/shared " +
				"holds a migration file for it",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := CheckMigrations(testCase.plugin, testCase.engines)
			if err == nil || err.Error() != testCase.wantErrText {
				t.Errorf("CheckMigrations() = %v, want %q", err, testCase.wantErrText)
			}
		})
	}
}
