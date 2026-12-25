// SPDX-License-Identifier: Apache-2.0

package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/gopherium/framework/dbkit"
	"github.com/gopherium/framework/pluginkit"
	"github.com/pressly/goose/v3/lock"

	"github.com/gopherium/gophenberg/internal/pluginmigrations"
	"github.com/gopherium/gophenberg/internal/postgres"
	"github.com/gopherium/gophenberg/internal/testdb"
)

const (
	// notesVersionTable is the version table of the plugin notes, named with the plugin's table prefix.
	notesVersionTable = "plugin_notes__goose_db_version"
	// pluginRunPrefix starts every error of a plugin run.
	pluginRunPrefix = "postgres: apply plugin migrations: "
)

var (
	// createItemsFile is a migration file that creates the items table of the plugin notes.
	createItemsFile = migrationFile("CREATE TABLE plugin_notes__items (title text NOT NULL);")
	// createTagsFile is a migration file that creates the tags table of the plugin notes.
	createTagsFile = migrationFile("CREATE TABLE plugin_notes__tags (name text NOT NULL);")
	// insertIntoMissingTableFile is a migration file that fails, since it writes to a table no file creates.
	insertIntoMissingTableFile = migrationFile("INSERT INTO plugin_notes__missing (title) VALUES ('Shopping list');")
)

// migrationFile returns a migration file whose Up part runs statement.
func migrationFile(statement string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte("-- +goose Up\n" + statement + "\n")}
}

// notesRun returns the run of files for the plugin notes, each file's version its number and a hash of the digit a.
func notesRun(t *testing.T, files fstest.MapFS) pluginmigrations.MigrationRun {
	t.Helper()
	versionsByFileNumber := make(map[int64]string, len(files))
	for name := range files {
		numberText, _, _ := strings.Cut(name, "_")
		number, err := strconv.Atoi(numberText)
		if err != nil {
			t.Fatalf("reading the number of the migration file %s: %v", name, err)
		}
		versionsByFileNumber[int64(number)] = versionText(number, "a")
	}
	return pluginmigrations.MigrationRun{
		PluginID: "notes", VersionTable: notesVersionTable, Files: files, VersionsByFileNumber: versionsByFileNumber,
	}
}

// migratedDB returns a handle on a fresh migrated database, the site's own tables in place as a plugin run finds them.
func migratedDB(t *testing.T) *sql.DB {
	t.Helper()
	return testdb.Open(t, migratedAddress(t))
}

// checkNotesVersion checks that the record of the plugin notes in db holds the migration version want, none when empty.
func checkNotesVersion(t *testing.T, db *sql.DB, want string) {
	t.Helper()
	var version string
	query := "SELECT coalesce((SELECT migration_version FROM core.plugins WHERE id = 'notes'), '')"
	if err := db.QueryRowContext(t.Context(), query).Scan(&version); err != nil {
		t.Fatalf("reading the migration version of the plugin notes: %v", err)
	}
	if version != want {
		t.Errorf("the record of the plugin notes holds the migration version %q, want %q", version, want)
	}
}

// recordedFileNumbers returns the file numbers the version table of the plugin notes records as applied, in run order.
func recordedFileNumbers(t *testing.T, db *sql.DB) []int64 {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), "SELECT version_id FROM public.plugin_notes__goose_db_version "+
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

// hasTable reports whether db holds the table name in the default schema.
func hasTable(t *testing.T, db *sql.DB, name string) bool {
	t.Helper()
	return slices.Contains(tables(t, db), "public."+name)
}

func TestMigratePluginAppliesEachFileOnce(t *testing.T) {
	t.Parallel()

	db := migratedDB(t)

	err := postgres.MigratePlugin(t.Context(), db, notesRun(t, fstest.MapFS{
		"00001_create_items.sql": createItemsFile,
		"00002_create_tags.sql":  createTagsFile,
	}))

	if err != nil {
		t.Fatalf("MigratePlugin() error = %v, want nil", err)
	}
	if got := recordedFileNumbers(t, db); !slices.Equal(got, []int64{1, 2}) {
		t.Errorf("the plugin version table records the files %v, want 1 and 2 once each", got)
	}
	if !hasTable(t, db, "plugin_notes__items") || !hasTable(t, db, "plugin_notes__tags") {
		t.Errorf("tables = %v, want the items and tags tables of the plugin notes", tables(t, db))
	}
	checkNotesVersion(t, db, versionText(2, "a"))
}

func TestMigratePluginAppliesNothingOnASecondRun(t *testing.T) {
	t.Parallel()

	db := migratedDB(t)
	itemsRun := notesRun(t, fstest.MapFS{"00001_create_items.sql": createItemsFile})
	if err := postgres.MigratePlugin(t.Context(), db, itemsRun); err != nil {
		t.Fatalf("a first MigratePlugin() error = %v, want nil", err)
	}

	err := postgres.MigratePlugin(t.Context(), db, itemsRun)

	if err != nil {
		t.Fatalf("a second MigratePlugin() error = %v, want nil with file 1 not run again", err)
	}
	if got := recordedFileNumbers(t, db); !slices.Equal(got, []int64{1}) {
		t.Errorf("the plugin version table records the files %v after a second run, want file 1 once", got)
	}
}

func TestMigratePluginRunsANewFileAlone(t *testing.T) {
	t.Parallel()

	db := migratedDB(t)
	firstReleaseRun := notesRun(t, fstest.MapFS{"00001_create_items.sql": createItemsFile})
	if err := postgres.MigratePlugin(t.Context(), db, firstReleaseRun); err != nil {
		t.Fatalf("MigratePlugin() of the first release error = %v, want nil", err)
	}
	storeItemStatement := "INSERT INTO plugin_notes__items (title) VALUES ('Shopping list')"
	if _, err := db.ExecContext(t.Context(), storeItemStatement); err != nil {
		t.Fatalf("storing an item: %v", err)
	}
	nextReleaseFiles := fstest.MapFS{"00001_create_items.sql": createItemsFile, "00002_create_tags.sql": createTagsFile}

	err := postgres.MigratePlugin(t.Context(), db, notesRun(t, nextReleaseFiles))

	if err != nil {
		t.Fatalf("MigratePlugin() of the next release error = %v, want nil with file 1 not run again", err)
	}
	if got := recordedFileNumbers(t, db); !slices.Equal(got, []int64{1, 2}) {
		t.Errorf("the plugin version table records the files %v, want file 2 added after file 1", got)
	}
	var itemCount int
	if err := db.QueryRowContext(t.Context(), "SELECT count(*) FROM plugin_notes__items").Scan(&itemCount); err != nil {
		t.Fatalf("counting the items: %v", err)
	}
	if itemCount != 1 || !hasTable(t, db, "plugin_notes__tags") {
		t.Errorf("the next release left %d items, want the one stored before it and the tags table beside it", itemCount)
	}
}

func TestMigratePluginKeepsTheFilesBeforeAFailingOneAndNamesIt(t *testing.T) {
	t.Parallel()

	db := migratedDB(t)

	err := postgres.MigratePlugin(t.Context(), db, notesRun(t, fstest.MapFS{
		"00001_create_items.sql":              createItemsFile,
		"00002_insert_into_missing_table.sql": insertIntoMissingTableFile,
		"00003_create_tags.sql":               createTagsFile,
	}))

	if err == nil || !strings.HasPrefix(err.Error(), pluginRunPrefix) || !strings.Contains(err.Error(), "version:2") {
		t.Errorf("MigratePlugin() error = %v, want file 2 named under %q", err, pluginRunPrefix)
	}
	if got := recordedFileNumbers(t, db); !slices.Equal(got, []int64{1}) {
		t.Errorf("the plugin version table records the files %v, want file 1 alone", got)
	}
	if !hasTable(t, db, "plugin_notes__items") || hasTable(t, db, "plugin_notes__tags") {
		t.Errorf("tables = %v, want the items table of file 1 and no tags table of file 3", tables(t, db))
	}
}

func TestMigratePluginRecordsTheVersionOfTheLastFileAFailedRunApplied(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		earlierReleaseFiles, files fstest.MapFS
		want                       string
	}{
		"the first file fails": {
			files: fstest.MapFS{"00001_insert_into_missing_table.sql": insertIntoMissingTableFile},
		},
		"the second file fails": {
			files: fstest.MapFS{
				"00001_create_items.sql":              createItemsFile,
				"00002_insert_into_missing_table.sql": insertIntoMissingTableFile,
			},
			want: versionText(1, "a"),
		},
		"a new release fails at its second new file": {
			earlierReleaseFiles: fstest.MapFS{"00001_create_items.sql": createItemsFile},
			files: fstest.MapFS{
				"00001_create_items.sql":              createItemsFile,
				"00002_create_tags.sql":               createTagsFile,
				"00003_insert_into_missing_table.sql": insertIntoMissingTableFile,
			},
			want: versionText(2, "a"),
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			db := migratedDB(t)
			if tc.earlierReleaseFiles != nil {
				if err := postgres.MigratePlugin(t.Context(), db, notesRun(t, tc.earlierReleaseFiles)); err != nil {
					t.Fatalf("MigratePlugin() of the earlier release error = %v, want nil", err)
				}
			}

			err := postgres.MigratePlugin(t.Context(), db, notesRun(t, tc.files))

			if err == nil {
				t.Error("MigratePlugin() error = nil, want the error of the failing file")
			}
			checkNotesVersion(t, db, tc.want)
		})
	}
}

func TestMigratePluginRollsBackAFileWhoseVersionItCannotRecord(t *testing.T) {
	t.Parallel()

	url := migratedAddress(t)
	holdInRival(t, url, "LOCK TABLE core.plugins IN ACCESS EXCLUSIVE MODE")

	err := postgres.MigratePlugin(t.Context(), lockTimedHandle(t, url),
		notesRun(t, fstest.MapFS{"00001_create_items.sql": createItemsFile}))

	if !errors.Is(err, dbkit.ErrBusy) || !strings.Contains(err.Error(), "run the statement of version 1") {
		t.Errorf("MigratePlugin() behind locked plugin records error = %v, want dbkit.ErrBusy at the record of file 1", err)
	}
	db := testdb.Open(t, url)
	if got := recordedFileNumbers(t, db); len(got) != 0 || hasTable(t, db, "plugin_notes__items") {
		t.Errorf("the plugin version table records the files %v among the tables %v, want file 1 rolled back", got,
			tables(t, db))
	}
}

func TestMigratePluginRollsBackTheFileRunningWhenItsContextEnds(t *testing.T) {
	t.Parallel()

	db := migratedDB(t)
	slowFile := migrationFile("CREATE TABLE plugin_notes__items (title text NOT NULL);\nSELECT pg_sleep(10);")
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()

	err := postgres.MigratePlugin(ctx, db, notesRun(t, fstest.MapFS{"00001_create_items.sql": slowFile}))

	if err == nil || hasTable(t, db, "plugin_notes__items") {
		t.Errorf("MigratePlugin() past its context error = %v among the tables %v, want its running file rolled back",
			err, tables(t, db))
	}
	checkNotesVersion(t, db, "")
}

func TestMigratePluginRecordsItsVersionAndLeavesAPauseAlone(t *testing.T) {
	t.Parallel()

	store, pool := pluginStoreWithPool(t)
	if err := store.Pause(t.Context(), "notes", pluginkit.StepMigrate, "the items table is missing"); err != nil {
		t.Fatalf("Pause() error = %v, want the record paused", err)
	}

	err := postgres.MigratePlugin(t.Context(), testdb.Open(t, pool.Config().ConnString()),
		notesRun(t, fstest.MapFS{"00001_create_items.sql": createItemsFile}))

	if err != nil {
		t.Fatalf("MigratePlugin() error = %v, want nil", err)
	}
	pausedRecord := pluginkit.PluginRecord{
		ID: "notes", State: pluginkit.PluginPaused, Step: pluginkit.StepMigrate, LastError: "the items table is missing",
	}
	checkStoreHolds(t, store, pausedRecord, map[string]string{"notes": versionText(1, "a")})
}

func TestMigratePluginKeepsAHigherRecordedVersion(t *testing.T) {
	t.Parallel()

	store, pool := pluginStoreWithPool(t)
	higherVersion := versionText(3, "a")
	if err := store.Record(t.Context(), "notes", higherVersion); err != nil {
		t.Fatalf("Record() error = %v, want the version kept", err)
	}

	err := postgres.MigratePlugin(t.Context(), testdb.Open(t, pool.Config().ConnString()),
		notesRun(t, fstest.MapFS{"00001_create_items.sql": createItemsFile}))

	if err != nil {
		t.Fatalf("MigratePlugin() error = %v, want nil", err)
	}
	activeRecord := pluginkit.PluginRecord{ID: "notes", State: pluginkit.PluginActive}
	checkStoreHolds(t, store, activeRecord, map[string]string{"notes": higherVersion})
}

func TestMigratePluginKeepsItsVersionsInATableNamedForThePlugin(t *testing.T) {
	t.Parallel()

	db := migratedDB(t)
	coreRows := versionRows(t, db)

	err := postgres.MigratePlugin(t.Context(), db, notesRun(t, fstest.MapFS{"00001_create_items.sql": createItemsFile}))

	if err != nil {
		t.Fatalf("MigratePlugin() error = %v, want nil", err)
	}
	if !hasTable(t, db, notesVersionTable) {
		t.Errorf("tables = %v, want %s in the default schema", tables(t, db), notesVersionTable)
	}
	if got := versionRows(t, db); !slices.Equal(got, coreRows) {
		t.Errorf("goose_db_version = %v after a plugin run, want the core rows alone, %v", got, coreRows)
	}
}

func TestMigratePluginWaitsForTheMigrationLockOfTheCoreRuns(t *testing.T) {
	t.Parallel()

	url := migratedAddress(t)
	db := testdb.Open(t, url)
	lockHolder, err := db.Conn(t.Context())
	if err != nil {
		t.Fatalf("taking a connection: %v", err)
	}
	defer func() { _ = lockHolder.Close() }()
	if _, err := lockHolder.ExecContext(t.Context(), "SELECT pg_advisory_lock($1)", lock.DefaultLockID); err != nil {
		t.Fatalf("holding the migration lock: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()

	err = postgres.MigratePlugin(ctx, testdb.Open(t, url),
		notesRun(t, fstest.MapFS{"00001_create_items.sql": createItemsFile}))

	isCreated := hasTable(t, db, "plugin_notes__items")
	if !errors.Is(err, context.DeadlineExceeded) || isCreated {
		t.Errorf("MigratePlugin() error = %v with the items table created %v, want the deadline and nothing applied",
			err, isCreated)
	}
}

func TestMigratePluginBehindALockedVersionTableAnswersDbkitsBusyClass(t *testing.T) {
	t.Parallel()

	url := migratedAddress(t)
	itemsRun := notesRun(t, fstest.MapFS{"00001_create_items.sql": createItemsFile})
	if err := postgres.MigratePlugin(t.Context(), testdb.Open(t, url), itemsRun); err != nil {
		t.Fatalf("a first MigratePlugin() error = %v, want nil", err)
	}
	holdInRival(t, url, "LOCK TABLE plugin_notes__goose_db_version IN ACCESS EXCLUSIVE MODE")

	err := postgres.MigratePlugin(t.Context(), lockTimedHandle(t, url), itemsRun)

	if !errors.Is(err, dbkit.ErrBusy) || !strings.HasPrefix(err.Error(), pluginRunPrefix) {
		t.Errorf("MigratePlugin() behind a locked version table error = %v, want dbkit.ErrBusy under %q",
			err, pluginRunPrefix)
	}
}
