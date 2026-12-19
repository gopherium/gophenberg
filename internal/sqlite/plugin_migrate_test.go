// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package sqlite_test

import (
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/gopherium/framework/dbkit"

	"github.com/gopherium/gophenberg/internal/sqlite"
)

const (
	// notesVersionTable is the version table of the plugin notes, named with the plugin's table prefix.
	notesVersionTable = "plugin_notes__goose_db_version"
	// pluginRunPrefix starts every error of a plugin run.
	pluginRunPrefix = "sqlite: apply plugin migrations: "
	// tableLookup counts the tables its one argument names.
	tableLookup = "SELECT count(*) FROM sqlite_schema WHERE type = 'table' AND name = ?"
)

var (
	// createItemsFile is a migration file that creates the items table of the plugin notes.
	createItemsFile = migrationFile("CREATE TABLE plugin_notes__items (title TEXT NOT NULL);")
	// createTagsFile is a migration file that creates the tags table of the plugin notes.
	createTagsFile = migrationFile("CREATE TABLE plugin_notes__tags (name TEXT NOT NULL);")
	// insertIntoMissingTableFile is a migration file that fails, since it writes to a table no file creates.
	insertIntoMissingTableFile = migrationFile("INSERT INTO plugin_notes__missing (title) VALUES ('Shopping list');")
)

// migrationFile returns a migration file whose Up part runs statement.
func migrationFile(statement string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte("-- +goose Up\n" + statement + "\n")}
}

// recordedFileNumbers returns the file numbers the version table of the plugin notes records as applied, in run order.
func recordedFileNumbers(t *testing.T, db *sql.DB) []int64 {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), "SELECT version_id FROM plugin_notes__goose_db_version "+
		"WHERE version_id > 0 AND is_applied ORDER BY id")
	if err != nil {
		t.Fatalf("reading the version table of the plugin notes: %v", err)
	}
	defer func() { _ = rows.Close() }()
	var numbers []int64
	for rows.Next() {
		var number int64
		if err := rows.Scan(&number); err != nil {
			t.Fatalf("scanning a file number: %v", err)
		}
		numbers = append(numbers, number)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("reading the version table of the plugin notes: %v", err)
	}
	return numbers
}

// hasTable reports whether db holds the table name.
func hasTable(t *testing.T, db *sql.DB, name string) bool {
	t.Helper()
	return count(t, db, tableLookup, name) == 1
}

func TestMigratePluginAppliesEachFileOnce(t *testing.T) {
	t.Parallel()

	db := migrated(t)

	_, err := sqlite.MigratePlugin(t.Context(), db, notesVersionTable, fstest.MapFS{
		"00001_create_items.sql": createItemsFile,
		"00002_create_tags.sql":  createTagsFile,
	}, testMigrate)

	if err != nil {
		t.Fatalf("MigratePlugin() error = %v, want nil", err)
	}
	if got := recordedFileNumbers(t, db); !slices.Equal(got, []int64{1, 2}) {
		t.Errorf("the plugin version table records the files %v, want 1 and 2 once each", got)
	}
	if !hasTable(t, db, "plugin_notes__items") || !hasTable(t, db, "plugin_notes__tags") {
		t.Errorf("the schema is %s, want the items and tags tables of the plugin notes", schemaText(t, db))
	}
}

func TestMigratePluginAppliesNothingOnASecondRun(t *testing.T) {
	t.Parallel()

	db := migrated(t)
	files := fstest.MapFS{"00001_create_items.sql": createItemsFile}
	if _, err := sqlite.MigratePlugin(t.Context(), db, notesVersionTable, files, testMigrate); err != nil {
		t.Fatalf("a first MigratePlugin() error = %v, want nil", err)
	}

	_, err := sqlite.MigratePlugin(t.Context(), db, notesVersionTable, files, testMigrate)

	if err != nil {
		t.Fatalf("a second MigratePlugin() error = %v, want nil with file 1 not run again", err)
	}
	if got := recordedFileNumbers(t, db); !slices.Equal(got, []int64{1}) {
		t.Errorf("the plugin version table records the files %v after a second run, want file 1 once", got)
	}
}

func TestMigratePluginRunsANewFileAlone(t *testing.T) {
	t.Parallel()

	db := migrated(t)
	firstReleaseFiles := fstest.MapFS{"00001_create_items.sql": createItemsFile}
	if _, err := sqlite.MigratePlugin(t.Context(), db, notesVersionTable, firstReleaseFiles, testMigrate); err != nil {
		t.Fatalf("MigratePlugin() of the first release error = %v, want nil", err)
	}
	mustExec(t, db, "INSERT INTO plugin_notes__items (title) VALUES ('Shopping list')")
	nextReleaseFiles := fstest.MapFS{"00001_create_items.sql": createItemsFile, "00002_create_tags.sql": createTagsFile}

	_, err := sqlite.MigratePlugin(t.Context(), db, notesVersionTable, nextReleaseFiles, testMigrate)

	if err != nil {
		t.Fatalf("MigratePlugin() of the next release error = %v, want nil with file 1 not run again", err)
	}
	if got := recordedFileNumbers(t, db); !slices.Equal(got, []int64{1, 2}) {
		t.Errorf("the plugin version table records the files %v, want file 2 added after file 1", got)
	}
	itemCount := count(t, db, "SELECT count(*) FROM plugin_notes__items")
	if itemCount != 1 || !hasTable(t, db, "plugin_notes__tags") {
		t.Errorf("the next release left %d items, want the one stored before it and the tags table beside it", itemCount)
	}
}

func TestMigratePluginKeepsTheFilesBeforeAFailingOneAndNamesIt(t *testing.T) {
	t.Parallel()

	db := migrated(t)

	_, err := sqlite.MigratePlugin(t.Context(), db, notesVersionTable, fstest.MapFS{
		"00001_create_items.sql":              createItemsFile,
		"00002_insert_into_missing_table.sql": insertIntoMissingTableFile,
		"00003_create_tags.sql":               createTagsFile,
	}, testMigrate)

	if err == nil || !strings.HasPrefix(err.Error(), pluginRunPrefix) || !strings.Contains(err.Error(), "version:2") {
		t.Errorf("MigratePlugin() error = %v, want file 2 named under %q", err, pluginRunPrefix)
	}
	if got := recordedFileNumbers(t, db); !slices.Equal(got, []int64{1}) {
		t.Errorf("the plugin version table records the files %v, want file 1 alone", got)
	}
	if !hasTable(t, db, "plugin_notes__items") || hasTable(t, db, "plugin_notes__tags") {
		t.Errorf("the schema is %s, want the items table of file 1 and no tags table of file 3", schemaText(t, db))
	}
}

func TestMigratePluginAnswersTheHighestNumberAFailedRunApplied(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		earlierReleaseFiles, files fstest.MapFS
		want                       int64
	}{
		"the first file fails": {
			files: fstest.MapFS{"00001_insert_into_missing_table.sql": insertIntoMissingTableFile},
		},
		"the second file fails": {
			files: fstest.MapFS{
				"00001_create_items.sql":              createItemsFile,
				"00002_insert_into_missing_table.sql": insertIntoMissingTableFile,
			},
			want: 1,
		},
		"a new release fails at its second new file": {
			earlierReleaseFiles: fstest.MapFS{"00001_create_items.sql": createItemsFile},
			files: fstest.MapFS{
				"00001_create_items.sql":              createItemsFile,
				"00002_create_tags.sql":               createTagsFile,
				"00003_insert_into_missing_table.sql": insertIntoMissingTableFile,
			},
			want: 2,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			db := migrated(t)
			if tc.earlierReleaseFiles != nil {
				_, err := sqlite.MigratePlugin(t.Context(), db, notesVersionTable, tc.earlierReleaseFiles, testMigrate)
				if err != nil {
					t.Fatalf("MigratePlugin() of the earlier release error = %v, want nil", err)
				}
			}

			highestAppliedNumber, err := sqlite.MigratePlugin(t.Context(), db, notesVersionTable, tc.files, testMigrate)

			if err == nil || highestAppliedNumber != tc.want {
				t.Errorf("MigratePlugin() = %d, %v, want %d and the error of the failing file", highestAppliedNumber, err, tc.want)
			}
		})
	}
}

func TestMigratePluginKeepsItsVersionsInATableNamedForThePlugin(t *testing.T) {
	t.Parallel()

	db := migrated(t)
	coreRowCount := count(t, db, "SELECT count(*) FROM core_goose_db_version")

	_, err := sqlite.MigratePlugin(t.Context(), db, notesVersionTable,
		fstest.MapFS{"00001_create_items.sql": createItemsFile}, testMigrate)

	if err != nil {
		t.Fatalf("MigratePlugin() error = %v, want nil", err)
	}
	if !hasTable(t, db, notesVersionTable) {
		t.Errorf("the schema is %s, want %s", schemaText(t, db), notesVersionTable)
	}
	if got := count(t, db, "SELECT count(*) FROM core_goose_db_version"); got != coreRowCount {
		t.Errorf("core_goose_db_version holds %d rows after a plugin run, want the %d core rows alone", got, coreRowCount)
	}
}

func TestMigratePluginGivesUpOnAMigrationLockHeldPastItsWait(t *testing.T) {
	t.Parallel()

	db := migrated(t)
	migrationLock(t, db)

	startTime := time.Now()
	highestAppliedNumber, err := sqlite.MigratePlugin(t.Context(), db, notesVersionTable, fstest.MapFS{
		"00001_create_items.sql": createItemsFile,
	}, sqlite.MigrateOptions{LockWait: 100 * time.Millisecond, LockPoll: 10 * time.Millisecond})
	waitTime := time.Since(startTime)

	isLockNamed := err != nil && strings.HasPrefix(err.Error(), pluginRunPrefix) &&
		strings.Contains(err.Error(), "migration lock")
	if !isLockNamed || highestAppliedNumber != 0 {
		t.Errorf("MigratePlugin() behind a held lock = %d, %v, want 0 and the migration lock named under %q",
			highestAppliedNumber, err, pluginRunPrefix)
	}
	if hasTable(t, db, "plugin_notes__items") {
		t.Error("MigratePlugin() behind a held lock created the items table, want nothing applied")
	}
	if waitTime < 100*time.Millisecond {
		t.Errorf("MigratePlugin() gave up after %v, want it to wait out the lock wait of 100ms", waitTime)
	}
}

func TestMigratePluginReportsAFileAnotherWriterHoldsAsBusy(t *testing.T) {
	t.Parallel()

	db := migrated(t)
	writer, err := db.Conn(t.Context())
	if err != nil {
		t.Fatalf("Conn() error = %v, want nil", err)
	}
	t.Cleanup(func() { _ = writer.Close() })
	if _, err := writer.ExecContext(t.Context(), "BEGIN IMMEDIATE"); err != nil {
		t.Fatalf("BEGIN IMMEDIATE error = %v, want nil", err)
	}
	shortBusyTimeoutSettings := testSettings()
	shortBusyTimeoutSettings.BusyTimeout, shortBusyTimeoutSettings.BusyPoll = time.Millisecond, time.Millisecond
	shortBusyTimeoutDB := open(t, "sqlite:"+mainFile(t, db), shortBusyTimeoutSettings)

	_, err = sqlite.MigratePlugin(t.Context(), shortBusyTimeoutDB, notesVersionTable,
		fstest.MapFS{"00001_create_items.sql": createItemsFile}, testMigrate)

	if !errors.Is(err, dbkit.ErrBusy) || !strings.HasPrefix(err.Error(), pluginRunPrefix) {
		t.Errorf("MigratePlugin() behind another writer error = %v, want dbkit.ErrBusy under %q", err, pluginRunPrefix)
	}
}
