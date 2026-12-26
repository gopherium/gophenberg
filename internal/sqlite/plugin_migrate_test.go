// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package sqlite_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"testing/fstest"
	"time"

	"github.com/gopherium/framework/dbkit"
	"github.com/gopherium/framework/pluginkit"

	"github.com/gopherium/gophenberg/internal/pluginmigrations"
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

const (
	// lockTakePrefix starts every error of a plugin migration lock that could not be taken.
	lockTakePrefix = "sqlite: take the plugin migration lock: "
	// lockReleasePrefix starts every error of a plugin migration lock that could not be released.
	lockReleasePrefix = "sqlite: release the plugin migration lock: "
	// shortLockWait is how long a take waits behind a held plugin migration lock before it gives up.
	shortLockWait = 100 * time.Millisecond
)

var (
	// createItemsFile is a migration file that creates the items table of the plugin notes.
	createItemsFile = migrationFile("CREATE TABLE plugin_notes__items (title TEXT NOT NULL);")
	// createTagsFile is a migration file that creates the tags table of the plugin notes.
	createTagsFile = migrationFile("CREATE TABLE plugin_notes__tags (name TEXT NOT NULL);")
	// insertIntoMissingTableFile is a migration file that fails at its insert into a table no file creates.
	insertIntoMissingTableFile = migrationFile("INSERT INTO plugin_notes__missing (title) VALUES ('Shopping list');")
)

// shortWaitOptions are the lock settings of a take that gives up after shortLockWait.
var shortWaitOptions = sqlite.MigrateOptions{LockWait: shortLockWait, LockPoll: 10 * time.Millisecond}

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

// checkNotesVersion checks that the record of the plugin notes in database holds wantVersion, none when that is empty.
func checkNotesVersion(t *testing.T, database *sql.DB, wantVersion string) {
	t.Helper()
	var version string
	query := "SELECT coalesce((SELECT migration_version FROM core_plugins WHERE id = 'notes'), '')"
	if err := database.QueryRowContext(t.Context(), query).Scan(&version); err != nil {
		t.Fatalf("reading the migration version of the plugin notes: %v", err)
	}
	if version != wantVersion {
		t.Errorf("the record of the plugin notes holds the migration version %q, want %q", version, wantVersion)
	}
}

// recordedFileNumbers returns the file numbers the version table of the plugin notes records as applied, in run order.
func recordedFileNumbers(t *testing.T, database *sql.DB) []int64 {
	t.Helper()
	rows, err := database.QueryContext(t.Context(), "SELECT version_id FROM plugin_notes__goose_db_version "+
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

// hasTable reports whether database holds the table name.
func hasTable(t *testing.T, database *sql.DB, name string) bool {
	t.Helper()
	return count(t, database, tableLookup, name) == 1
}

// emptyFileDB returns a handle on a new empty database file in a folder of its own, closed when t ends.
func emptyFileDB(t *testing.T) *sql.DB {
	t.Helper()
	address, _ := emptyFile(t)
	return open(t, address, testSettings())
}

// takePluginMigrationLock takes the plugin migration lock of database under opts and fails t when it cannot.
func takePluginMigrationLock(t *testing.T, database *sql.DB, opts sqlite.MigrateOptions) func() error {
	t.Helper()
	unlock, err := sqlite.LockPluginMigrations(t.Context(), database, opts)
	if err != nil {
		t.Fatalf("LockPluginMigrations() error = %v, want the lock taken", err)
	}
	return unlock
}

func TestMigratePluginAppliesEachFileOnce(t *testing.T) {
	t.Parallel()

	database := migrated(t)

	err := sqlite.MigratePlugin(t.Context(), database, notesRun(t, fstest.MapFS{
		"00001_create_items.sql": createItemsFile,
		"00002_create_tags.sql":  createTagsFile,
	}), testMigrate)

	if err != nil {
		t.Fatalf("MigratePlugin() error = %v, want nil", err)
	}
	if got := recordedFileNumbers(t, database); !slices.Equal(got, []int64{1, 2}) {
		t.Errorf("the plugin version table records the files %v, want 1 and 2 once each", got)
	}
	if !hasTable(t, database, "plugin_notes__items") || !hasTable(t, database, "plugin_notes__tags") {
		t.Errorf("the schema is %s, want the items and tags tables of the plugin notes", schemaText(t, database))
	}
	checkNotesVersion(t, database, versionText(2, "a"))
}

func TestMigratePluginRunsTheFilesInNumberOrder(t *testing.T) {
	t.Parallel()

	database := migrated(t)

	err := sqlite.MigratePlugin(t.Context(), database, notesRun(t, fstest.MapFS{
		"1_create_items.sql": createItemsFile,
		"2_create_tags.sql":  createTagsFile,
		"10_add_item.sql":    migrationFile("INSERT INTO plugin_notes__items (title) VALUES ('Shopping list');"),
	}), testMigrate)

	if err != nil {
		t.Fatalf("MigratePlugin() error = %v, want nil with file 10 run after files 1 and 2", err)
	}
	if got := recordedFileNumbers(t, database); !slices.Equal(got, []int64{1, 2, 10}) {
		t.Errorf("the plugin version table records the files in the order %v, want 1, 2 and 10", got)
	}
	checkNotesVersion(t, database, versionText(10, "a"))
}

func TestMigratePluginAppliesNothingOnASecondRun(t *testing.T) {
	t.Parallel()

	database := migrated(t)
	itemsRun := notesRun(t, fstest.MapFS{"00001_create_items.sql": createItemsFile})
	if err := sqlite.MigratePlugin(t.Context(), database, itemsRun, testMigrate); err != nil {
		t.Fatalf("a first MigratePlugin() error = %v, want nil", err)
	}

	err := sqlite.MigratePlugin(t.Context(), database, itemsRun, testMigrate)

	if err != nil {
		t.Fatalf("a second MigratePlugin() error = %v, want nil with file 1 not run again", err)
	}
	if got := recordedFileNumbers(t, database); !slices.Equal(got, []int64{1}) {
		t.Errorf("the plugin version table records the files %v after a second run, want file 1 once", got)
	}
}

func TestMigratePluginRunsANewFileAlone(t *testing.T) {
	t.Parallel()

	database := migrated(t)
	firstReleaseRun := notesRun(t, fstest.MapFS{"00001_create_items.sql": createItemsFile})
	if err := sqlite.MigratePlugin(t.Context(), database, firstReleaseRun, testMigrate); err != nil {
		t.Fatalf("MigratePlugin() of the first release error = %v, want nil", err)
	}
	mustExec(t, database, "INSERT INTO plugin_notes__items (title) VALUES ('Shopping list')")
	nextReleaseFiles := fstest.MapFS{"00001_create_items.sql": createItemsFile, "00002_create_tags.sql": createTagsFile}

	err := sqlite.MigratePlugin(t.Context(), database, notesRun(t, nextReleaseFiles), testMigrate)

	if err != nil {
		t.Fatalf("MigratePlugin() of the next release error = %v, want nil with file 1 not run again", err)
	}
	if got := recordedFileNumbers(t, database); !slices.Equal(got, []int64{1, 2}) {
		t.Errorf("the plugin version table records the files %v, want file 2 added after file 1", got)
	}
	itemCount := count(t, database, "SELECT count(*) FROM plugin_notes__items")
	if itemCount != 1 || !hasTable(t, database, "plugin_notes__tags") {
		t.Errorf("the next release left %d items, want the one stored before it and the tags table beside it", itemCount)
	}
}

func TestMigratePluginKeepsTheFilesBeforeAFailingOneAndNamesIt(t *testing.T) {
	t.Parallel()

	database := migrated(t)

	err := sqlite.MigratePlugin(t.Context(), database, notesRun(t, fstest.MapFS{
		"00001_create_items.sql":              createItemsFile,
		"00002_insert_into_missing_table.sql": insertIntoMissingTableFile,
		"00003_create_tags.sql":               createTagsFile,
	}), testMigrate)

	if err == nil || !strings.HasPrefix(err.Error(), pluginRunPrefix) || !strings.Contains(err.Error(), "version:2") {
		t.Errorf("MigratePlugin() error = %v, want file 2 named under %q", err, pluginRunPrefix)
	}
	if got := recordedFileNumbers(t, database); !slices.Equal(got, []int64{1}) {
		t.Errorf("the plugin version table records the files %v, want file 1 alone", got)
	}
	if !hasTable(t, database, "plugin_notes__items") || hasTable(t, database, "plugin_notes__tags") {
		t.Errorf("the schema is %s, want the items table of file 1 and no tags table of file 3", schemaText(t, database))
	}
}

func TestMigratePluginRecordsTheVersionOfTheLastFileAFailedRunApplied(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		earlierReleaseFiles, files fstest.MapFS
		wantVersion                string
	}{
		"the first file fails": {
			files: fstest.MapFS{"00001_insert_into_missing_table.sql": insertIntoMissingTableFile},
		},
		"the second file fails": {
			files: fstest.MapFS{
				"00001_create_items.sql":              createItemsFile,
				"00002_insert_into_missing_table.sql": insertIntoMissingTableFile,
			},
			wantVersion: versionText(1, "a"),
		},
		"a new release fails at its second new file": {
			earlierReleaseFiles: fstest.MapFS{"00001_create_items.sql": createItemsFile},
			files: fstest.MapFS{
				"00001_create_items.sql":              createItemsFile,
				"00002_create_tags.sql":               createTagsFile,
				"00003_insert_into_missing_table.sql": insertIntoMissingTableFile,
			},
			wantVersion: versionText(2, "a"),
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			database := migrated(t)
			if testCase.earlierReleaseFiles != nil {
				earlierReleaseRun := notesRun(t, testCase.earlierReleaseFiles)
				if err := sqlite.MigratePlugin(t.Context(), database, earlierReleaseRun, testMigrate); err != nil {
					t.Fatalf("MigratePlugin() of the earlier release error = %v, want nil", err)
				}
			}

			err := sqlite.MigratePlugin(t.Context(), database, notesRun(t, testCase.files), testMigrate)

			if err == nil {
				t.Error("MigratePlugin() error = nil, want the error of the failing file")
			}
			checkNotesVersion(t, database, testCase.wantVersion)
		})
	}
}

func TestMigratePluginRollsBackAFileWhoseVersionItCannotRecord(t *testing.T) {
	t.Parallel()

	database := migrated(t)
	mustExec(t, database, "CREATE TRIGGER reject_each_plugin_record BEFORE INSERT ON core_plugins "+
		"BEGIN SELECT RAISE(ABORT, 'the plugin record is rejected'); END")

	err := sqlite.MigratePlugin(t.Context(), database,
		notesRun(t, fstest.MapFS{"00001_create_items.sql": createItemsFile}), testMigrate)

	if err == nil || !strings.Contains(err.Error(), "run the statement of version 1") {
		t.Errorf("MigratePlugin() with each plugin record rejected error = %v, want the record of file 1 named", err)
	}
	if got := recordedFileNumbers(t, database); len(got) != 0 || hasTable(t, database, "plugin_notes__items") {
		t.Errorf("the plugin version table records the files %v in the schema %s, want file 1 rolled back", got,
			schemaText(t, database))
	}
}

func TestMigratePluginRollsBackTheFileRunningWhenItsContextEnds(t *testing.T) {
	t.Parallel()

	database := migrated(t)
	slowFile := migrationFile("CREATE TABLE plugin_notes__items (title TEXT NOT NULL);\n" +
		"WITH RECURSIVE counter(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM counter WHERE n < 100000000) " +
		"SELECT count(*) FROM counter;")
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()

	err := sqlite.MigratePlugin(ctx, database, notesRun(t, fstest.MapFS{"00001_create_items.sql": slowFile}), testMigrate)

	if err == nil || hasTable(t, database, "plugin_notes__items") {
		t.Errorf("MigratePlugin() past its context error = %v with the schema %s, want its running file rolled back",
			err, schemaText(t, database))
	}
	checkNotesVersion(t, database, "")
}

func TestMigratePluginRecordsItsVersionAndLeavesAPauseAlone(t *testing.T) {
	t.Parallel()

	database := migrated(t)
	store := sqlite.NewPluginStore(database)
	if err := store.Pause(t.Context(), "notes", pluginkit.StepMigrate, "the items table is missing"); err != nil {
		t.Fatalf("Pause() error = %v, want the record paused", err)
	}

	err := sqlite.MigratePlugin(t.Context(), database,
		notesRun(t, fstest.MapFS{"00001_create_items.sql": createItemsFile}), testMigrate)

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

	database := migrated(t)
	store := sqlite.NewPluginStore(database)
	higherVersion := versionText(3, "a")
	if err := store.Record(t.Context(), "notes", higherVersion); err != nil {
		t.Fatalf("Record() error = %v, want the version kept", err)
	}

	err := sqlite.MigratePlugin(t.Context(), database,
		notesRun(t, fstest.MapFS{"00001_create_items.sql": createItemsFile}), testMigrate)

	if err != nil {
		t.Fatalf("MigratePlugin() error = %v, want nil", err)
	}
	activeRecord := pluginkit.PluginRecord{ID: "notes", State: pluginkit.PluginActive}
	checkStoreHolds(t, store, activeRecord, map[string]string{"notes": higherVersion})
}

func TestMigratePluginKeepsItsVersionsInATableNamedForThePlugin(t *testing.T) {
	t.Parallel()

	database := migrated(t)
	coreRowCount := count(t, database, "SELECT count(*) FROM core_goose_db_version")

	err := sqlite.MigratePlugin(t.Context(), database,
		notesRun(t, fstest.MapFS{"00001_create_items.sql": createItemsFile}), testMigrate)

	if err != nil {
		t.Fatalf("MigratePlugin() error = %v, want nil", err)
	}
	if !hasTable(t, database, notesVersionTable) {
		t.Errorf("the schema is %s, want %s", schemaText(t, database), notesVersionTable)
	}
	if got := count(t, database, "SELECT count(*) FROM core_goose_db_version"); got != coreRowCount {
		t.Errorf("core_goose_db_version holds %d rows after a plugin run, want the %d core rows alone", got, coreRowCount)
	}
}

func TestMigratePluginGivesUpOnAMigrationLockHeldPastItsWait(t *testing.T) {
	t.Parallel()

	database := migrated(t)
	migrationLock(t, database)

	startTime := time.Now()
	err := sqlite.MigratePlugin(t.Context(), database,
		notesRun(t, fstest.MapFS{"00001_create_items.sql": createItemsFile}),
		sqlite.MigrateOptions{LockWait: 100 * time.Millisecond, LockPoll: 10 * time.Millisecond})
	waitTime := time.Since(startTime)

	isLockNamed := err != nil && strings.HasPrefix(err.Error(), pluginRunPrefix) &&
		strings.Contains(err.Error(), "migration lock")
	if !isLockNamed {
		t.Errorf("MigratePlugin() behind a held lock error = %v, want the migration lock named under %q",
			err, pluginRunPrefix)
	}
	if hasTable(t, database, "plugin_notes__items") {
		t.Error("MigratePlugin() behind a held lock created the items table, want nothing applied")
	}
	if waitTime < 100*time.Millisecond {
		t.Errorf("MigratePlugin() gave up after %v, want it to wait out the lock wait of 100ms", waitTime)
	}
}

func TestMigratePluginReportsAFileAnotherWriterHoldsAsBusy(t *testing.T) {
	t.Parallel()

	database := migrated(t)
	writer, err := database.Conn(t.Context())
	if err != nil {
		t.Fatalf("Conn() error = %v, want nil", err)
	}
	t.Cleanup(func() { _ = writer.Close() })
	if _, err := writer.ExecContext(t.Context(), "BEGIN IMMEDIATE"); err != nil {
		t.Fatalf("BEGIN IMMEDIATE error = %v, want nil", err)
	}
	shortBusyTimeoutSettings := testSettings()
	shortBusyTimeoutSettings.BusyTimeout, shortBusyTimeoutSettings.BusyPoll = time.Millisecond, time.Millisecond
	shortBusyTimeoutDB := open(t, "sqlite:"+mainFile(t, database), shortBusyTimeoutSettings)

	err = sqlite.MigratePlugin(t.Context(), shortBusyTimeoutDB,
		notesRun(t, fstest.MapFS{"00001_create_items.sql": createItemsFile}), testMigrate)

	if !errors.Is(err, dbkit.ErrBusy) || !strings.HasPrefix(err.Error(), pluginRunPrefix) {
		t.Errorf("MigratePlugin() behind another writer error = %v, want dbkit.ErrBusy under %q", err, pluginRunPrefix)
	}
}

func TestLockPluginMigrationsMakesASecondTakeWaitUntilTheFirstUnlocks(t *testing.T) {
	t.Parallel()

	database := emptyFileDB(t)
	firstUnlock := takePluginMigrationLock(t, database, testMigrate)
	secondTakeError := make(chan error, 1)
	var secondUnlock func() error
	go func() {
		unlock, err := sqlite.LockPluginMigrations(t.Context(), database, testMigrate)
		secondUnlock = unlock
		secondTakeError <- err
	}()

	select {
	case err := <-secondTakeError:
		t.Fatalf("a second LockPluginMigrations() ended with %v while the first holds the lock, want it to wait", err)
	case <-time.After(shortLockWait):
	}
	if err := firstUnlock(); err != nil {
		t.Fatalf("the first unlock error = %v, want nil", err)
	}
	if err := <-secondTakeError; err != nil {
		t.Fatalf("a second LockPluginMigrations() after the first unlocked error = %v, want the lock taken", err)
	}
	if err := secondUnlock(); err != nil {
		t.Errorf("the second unlock error = %v, want nil", err)
	}
}

func TestLockPluginMigrationsMakesASecondTakeGiveUpAfterTheLockWaitUntilTheFirstUnlocks(t *testing.T) {
	t.Parallel()

	database := emptyFileDB(t)
	firstUnlock := takePluginMigrationLock(t, database, testMigrate)

	startTime := time.Now()
	_, err := sqlite.LockPluginMigrations(t.Context(), database, shortWaitOptions)
	waitTime := time.Since(startTime)

	isWaitNamed := err != nil && strings.HasPrefix(err.Error(), lockTakePrefix) &&
		strings.Contains(err.Error(), "stayed locked past the lock wait of 100ms")
	if !isWaitNamed {
		t.Errorf("a second LockPluginMigrations() error = %v, want the lock wait named under %q", err, lockTakePrefix)
	}
	if waitTime < shortLockWait {
		t.Errorf("a second LockPluginMigrations() gave up after %v, want it to wait out the lock wait of %v",
			waitTime, shortLockWait)
	}
	if err := firstUnlock(); err != nil {
		t.Fatalf("the first unlock error = %v, want nil", err)
	}
	thirdUnlock := takePluginMigrationLock(t, database, shortWaitOptions)
	if err := thirdUnlock(); err != nil {
		t.Errorf("the unlock of a take after the first unlocked error = %v, want nil", err)
	}
}

func TestLockPluginMigrationsWaitsForTheLockAnotherBuildHolds(t *testing.T) {
	t.Parallel()

	address, path := emptyFile(t)
	folder, err := os.Open(filepath.Dir(path))
	if err != nil {
		t.Fatalf("opening the folder of the database file: %v", err)
	}
	defer func() { _ = folder.Close() }()
	if err := syscall.Flock(int(folder.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatalf("taking the plugin migration lock as another build: %v", err)
	}

	_, err = sqlite.LockPluginMigrations(t.Context(), open(t, address, testSettings()), shortWaitOptions)

	if err == nil || !strings.Contains(err.Error(), "stayed locked past the lock wait of 100ms") {
		t.Errorf("LockPluginMigrations() while another build holds the lock error = %v, want the lock wait named", err)
	}
}

func TestLockPluginMigrationsEndsAWaitWithItsContext(t *testing.T) {
	t.Parallel()

	database := emptyFileDB(t)
	firstUnlock := takePluginMigrationLock(t, database, testMigrate)
	defer func() { _ = firstUnlock() }()
	ctx, cancel := context.WithTimeout(t.Context(), shortLockWait)
	defer cancel()

	startTime := time.Now()
	_, err := sqlite.LockPluginMigrations(ctx, database, testMigrate)
	waitTime := time.Since(startTime)

	if !errors.Is(err, context.DeadlineExceeded) || !strings.HasPrefix(err.Error(), lockTakePrefix) {
		t.Errorf("LockPluginMigrations() past its context error = %v, want the deadline under %q", err, lockTakePrefix)
	}
	if waitTime >= testMigrate.LockWait {
		t.Errorf("LockPluginMigrations() gave up after %v, want its context to end the wait before the lock wait of %v",
			waitTime, testMigrate.LockWait)
	}
}

func TestLockPluginMigrationsRejectsLockSettingsAtZero(t *testing.T) {
	t.Parallel()

	database := emptyFileDB(t)

	for name, opts := range map[string]sqlite.MigrateOptions{
		"no lock settings": {},
		"no lock poll":     {LockWait: time.Second},
		"no lock wait":     {LockPoll: 10 * time.Millisecond},
	} {
		_, err := sqlite.LockPluginMigrations(t.Context(), database, opts)

		if err == nil || !strings.HasPrefix(err.Error(), lockTakePrefix) || !strings.Contains(err.Error(), "above zero") {
			t.Errorf("LockPluginMigrations() with %s error = %v, want the settings rejected under %q",
				name, err, lockTakePrefix)
		}
	}
}

func TestLockPluginMigrationsReportsAHandleItCannotRead(t *testing.T) {
	t.Parallel()

	database := emptyFileDB(t)
	if err := database.Close(); err != nil {
		t.Fatalf("Close() error = %v, want nil", err)
	}

	_, err := sqlite.LockPluginMigrations(t.Context(), database, testMigrate)

	if err == nil || !strings.HasPrefix(err.Error(), lockTakePrefix) {
		t.Errorf("LockPluginMigrations() on a closed handle error = %v, want the failed read under %q", err, lockTakePrefix)
	}
}

func TestLockPluginMigrationsReportsASecondUnlock(t *testing.T) {
	t.Parallel()

	unlock := takePluginMigrationLock(t, emptyFileDB(t), testMigrate)
	if err := unlock(); err != nil {
		t.Fatalf("the first unlock error = %v, want nil", err)
	}

	err := unlock()

	if !errors.Is(err, os.ErrClosed) || !strings.HasPrefix(err.Error(), lockReleasePrefix) {
		t.Errorf("a second unlock error = %v, want the closed folder under %q", err, lockReleasePrefix)
	}
}
