// SPDX-License-Identifier: Apache-2.0

package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"net"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/gopherium/framework/dbkit"
	dbkitpg "github.com/gopherium/framework/dbkit/postgres"
	"github.com/gopherium/framework/pluginkit"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/peterldowns/pgtestdb"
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

const (
	// lockTakePrefix starts every error of a plugin migration lock that could not be taken.
	lockTakePrefix = "postgres: take the plugin migration lock: "
	// lockReleasePrefix starts every error of a plugin migration lock that could not be released.
	lockReleasePrefix = "postgres: release the plugin migration lock: "
	// secondTakeWait is how long a test lets a second take wait while the first holds the plugin migration lock.
	secondTakeWait = 300 * time.Millisecond
	// freeLockWait is how long a take may wait for a lock that no live session holds.
	freeLockWait = 5 * time.Second
	// sessionEndWait is how long the server may take to end a session that closed its connection.
	sessionEndWait = 5 * time.Second
	// shortSessionTimeout is the lock, statement, transaction or idle session timeout the sessions of a test handle get.
	shortSessionTimeout = 2 * time.Second
	// waitPastSessionTimeout is how long a test waits for shortSessionTimeout to pass.
	waitPastSessionTimeout = 3 * time.Second
	// slowUnlockNotice is the notice the unlock of slowUnlockDefinition sends before it sleeps.
	slowUnlockNotice = "the slow unlock began"
	// slowUnlockTime is how long the unlock of slowUnlockDefinition sleeps.
	slowUnlockTime = 10 * time.Second
	// slowUnlockDefinition defines a pg_advisory_unlock that sends a notice and sleeps before it answers true.
	slowUnlockDefinition = "LANGUAGE plpgsql AS $$BEGIN RAISE NOTICE '" + slowUnlockNotice + "'; " +
		"PERFORM pg_sleep(10); RETURN true; END$$"
	// secondFailedTryNotice is the notice the lock try of slowSecondTryDefinition sends before it sleeps.
	secondFailedTryNotice = "the migration lock is taken at a second try"
	// slowSecondTryDefinition defines a pg_try_advisory_lock that sends a notice and sleeps when a second try fails.
	slowSecondTryDefinition = "LANGUAGE plpgsql AS $$DECLARE is_locked boolean := pg_catalog.pg_try_advisory_lock(key); " +
		"BEGIN IF NOT is_locked THEN IF current_setting('test.has_failed_try', true) = 'yes' THEN " +
		"RAISE NOTICE '" + secondFailedTryNotice + "'; PERFORM pg_sleep(10); END IF; " +
		"PERFORM set_config('test.has_failed_try', 'yes', false); END IF; RETURN is_locked; END$$"
	// publicFirstSearchPath is the search path of a session that calls a replaced lock function.
	publicFirstSearchPath = "public, pg_catalog"
	// sleepingFileNotice is the notice sleepingFile sends before it sleeps.
	sleepingFileNotice = "the sleeping file began"
	// slowDialTime is how long each connection of a test over a slow network takes to open.
	slowDialTime = 300 * time.Millisecond
	// connectEndWait is how long a connect may go on after the context of its run ended.
	connectEndWait = time.Second
	// cutRunCount is how many plugin runs a test cuts one after the other.
	cutRunCount = 10
)

var (
	// createItemsFile is a migration file that creates the items table of the plugin notes.
	createItemsFile = migrationFile("CREATE TABLE plugin_notes__items (title text NOT NULL);")
	// createTagsFile is a migration file that creates the tags table of the plugin notes.
	createTagsFile = migrationFile("CREATE TABLE plugin_notes__tags (name text NOT NULL);")
	// insertIntoMissingTableFile is a migration file that fails at its insert into a table no file creates.
	insertIntoMissingTableFile = migrationFile("INSERT INTO plugin_notes__missing (title) VALUES ('Shopping list');")
	// sleepingFile is a migration file that creates the items table, sends sleepingFileNotice and sleeps for ten seconds.
	sleepingFile = migrationFile("CREATE TABLE plugin_notes__items (title text NOT NULL);\n" +
		"-- +goose StatementBegin\nDO $$BEGIN RAISE NOTICE '" + sleepingFileNotice + "'; PERFORM pg_sleep(10); END$$;\n" +
		"-- +goose StatementEnd")
)

// sessionStartTimeouts holds timeouts the sessions of a test handle start with, each one other than the server's own.
var sessionStartTimeouts = map[string]string{
	"idle_session_timeout": "7s", "lock_timeout": "5s", "statement_timeout": "6s", "transaction_timeout": "8s",
}

// queryStartTracer is a pgx tracer that is called with the context and the text of each query before pgx sends it.
type queryStartTracer func(ctx context.Context, query string)

// TraceQueryStart calls the tracer with ctx and the text of the query that starts, and returns ctx.
func (tracer queryStartTracer) TraceQueryStart(
	ctx context.Context, _ *pgx.Conn, queryStart pgx.TraceQueryStartData,
) context.Context {
	tracer(ctx, queryStart.SQL)
	return ctx
}

// TraceQueryEnd does nothing.
func (queryStartTracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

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

// connConfigOf returns the config of a connection to the database at address.
func connConfigOf(t *testing.T, address string) *pgx.ConnConfig {
	t.Helper()
	config, err := pgx.ParseConfig(address)
	if err != nil {
		t.Fatalf("parsing the database address: %v", err)
	}
	return config
}

// lockTimedConfig returns the config of a connection to the database at url whose statements give up on a held lock.
func lockTimedConfig(t *testing.T, url string) *pgx.ConnConfig {
	t.Helper()
	config := connConfigOf(t, url)
	config.RuntimeParams["lock_timeout"] = "200ms"
	return config
}

// migratedDatabase returns a connection config and a handle of a new migrated database.
func migratedDatabase(t *testing.T) (*pgx.ConnConfig, *sql.DB) {
	t.Helper()
	address := migratedAddress(t)
	return connConfigOf(t, address), testdb.Open(t, address)
}

// checkNotesVersion checks that the record of the plugin notes in database holds wantVersion, none when that is empty.
func checkNotesVersion(t *testing.T, database *sql.DB, wantVersion string) {
	t.Helper()
	var version string
	query := "SELECT coalesce((SELECT migration_version FROM core.plugins WHERE id = 'notes'), '')"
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
	rows, err := database.QueryContext(t.Context(), "SELECT version_id FROM public.plugin_notes__goose_db_version "+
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

// hasTable reports whether database holds the table name in the default schema.
func hasTable(t *testing.T, database *sql.DB, name string) bool {
	t.Helper()
	return slices.Contains(tables(t, database), "public."+name)
}

// emptyDatabaseAddress returns the address of a new database holding no schema, skipping in short mode.
func emptyDatabaseAddress(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping database test in short mode")
	}
	return testdb.New(t, pgtestdb.NoopMigrator{})
}

// takePluginMigrationLock takes the plugin migration lock of database under ctx and fails t when it cannot.
func takePluginMigrationLock(t *testing.T, ctx context.Context, database *sql.DB) func() error {
	t.Helper()
	unlock, err := lockPluginMigrationsWithUnlockCleanup(t, ctx, database)
	if err != nil {
		t.Fatalf("LockPluginMigrations() error = %v, want the lock taken", err)
	}
	return unlock
}

// lockPluginMigrationsWithUnlockCleanup calls LockPluginMigrations and adds a taken lock's unlock to t's cleanups.
func lockPluginMigrationsWithUnlockCleanup(t *testing.T, ctx context.Context, database *sql.DB) (func() error, error) {
	unlock, err := postgres.LockPluginMigrations(ctx, database)
	if err == nil {
		t.Cleanup(func() { _ = unlock() })
	}
	return unlock, err
}

// checkPluginMigrationLockIsFree fails t unless a session of its own takes the plugin migration lock at address.
func checkPluginMigrationLockIsFree(t *testing.T, address string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), freeLockWait)
	defer cancel()
	unlock, err := postgres.LockPluginMigrations(ctx, testdb.Open(t, address))
	if err != nil {
		t.Fatalf("LockPluginMigrations() on a session of its own error = %v, want the lock free", err)
	}
	if err := unlock(); err != nil {
		t.Errorf("the unlock of a session of its own error = %v, want nil", err)
	}
}

// checkPooledSessionTimeouts fails t unless the pooled session of database has the timeouts of sessionStartTimeouts.
func checkPooledSessionTimeouts(t *testing.T, database *sql.DB) {
	t.Helper()
	for name, startTimeout := range sessionStartTimeouts {
		var timeout string
		err := database.QueryRowContext(t.Context(), "SELECT current_setting($1)", name).Scan(&timeout)
		if err != nil || timeout != startTimeout {
			t.Errorf("the pooled session's %s = %q, %v, want %q as the session started", name, timeout, err, startTimeout)
		}
	}
}

// sessionCountOf returns how many sessions of database are open under applicationName.
func sessionCountOf(t *testing.T, database *sql.DB, applicationName string) int {
	t.Helper()
	query := "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND application_name = $1"
	var sessionCount int
	if err := database.QueryRowContext(t.Context(), query, applicationName).Scan(&sessionCount); err != nil {
		t.Fatalf("counting the sessions of %s: %v", applicationName, err)
	}
	return sessionCount
}

// checkSessionsEnd fails t unless every session of database under applicationName ends within sessionEndWait.
func checkSessionsEnd(t *testing.T, database *sql.DB, applicationName string) {
	t.Helper()
	deadline := time.Now().Add(sessionEndWait)
	for {
		sessionCount := sessionCountOf(t, database, applicationName)
		if sessionCount == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d sessions of %s are open %v after the run, want none", sessionCount, applicationName, sessionEndWait)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// checkMigrationLockIsFree fails t unless a session of database takes goose's migration lock within freeLockWait.
func checkMigrationLockIsFree(t *testing.T, database *sql.DB) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), freeLockWait)
	defer cancel()
	if _, err := database.ExecContext(ctx, "SELECT pg_advisory_lock($1)", lock.DefaultLockID); err != nil {
		t.Errorf("taking the migration lock after the run error = %v, want the lock free", err)
	}
}

// cancelOnNotice makes the sessions of config ask for notices and call cancel at the one whose text is message.
func cancelOnNotice(config *pgx.ConnConfig, message string, cancel context.CancelFunc) {
	config.RuntimeParams["client_min_messages"] = "notice"
	config.OnNotice = func(_ *pgconn.PgConn, notice *pgconn.Notice) {
		if notice.Message == message {
			cancel()
		}
	}
}

// errorOfCutRun returns the error of a plugin run on config whose context ends while its file sleeps.
func errorOfCutRun(t *testing.T, config *pgx.ConnConfig) error {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cancelOnNotice(config, sleepingFileNotice, cancel)
	return postgres.MigratePlugin(ctx, config, notesRun(t, fstest.MapFS{"00001_sleep.sql": sleepingFile}))
}

// replaceLockFunction gives the database at address a public function of definition named as PostgreSQL's own.
func replaceLockFunction(t *testing.T, address, name, definition string) {
	t.Helper()
	statement := "CREATE FUNCTION public." + name + "(key bigint) RETURNS boolean " + definition
	if _, err := testdb.Open(t, address).ExecContext(t.Context(), statement); err != nil {
		t.Fatalf("replacing %s: %v", name, err)
	}
}

// contextAndConfigOfBlockedRun returns the context and config of a run that ends at its second try for goose's lock.
func contextAndConfigOfBlockedRun(t *testing.T, address string) (context.Context, *pgx.ConnConfig) {
	t.Helper()
	lockHolder, err := testdb.Open(t, address).Conn(t.Context())
	if err != nil {
		t.Fatalf("taking a connection: %v", err)
	}
	t.Cleanup(func() { _ = lockHolder.Close() })
	if _, err := lockHolder.ExecContext(t.Context(), "SELECT pg_advisory_lock($1)", lock.DefaultLockID); err != nil {
		t.Fatalf("taking the migration lock: %v", err)
	}
	replaceLockFunction(t, address, "pg_try_advisory_lock", slowSecondTryDefinition)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	config := connConfigOf(t, address)
	config.RuntimeParams["search_path"] = publicFirstSearchPath
	cancelOnNotice(config, secondFailedTryNotice, cancel)
	return ctx, config
}

// handleWithUnlockReplaced returns a handle on address whose sessions call a public pg_advisory_unlock of definition.
func handleWithUnlockReplaced(t *testing.T, address, definition string) *sql.DB {
	t.Helper()
	replaceLockFunction(t, address, "pg_advisory_unlock", definition)
	return handleWithSessionSettings(t, address, map[string]string{"search_path": publicFirstSearchPath})
}

// handleWithSessionSettings returns a handle of one pooled connection on address whose sessions start with settings.
func handleWithSessionSettings(t *testing.T, address string, settings map[string]string) *sql.DB {
	t.Helper()
	return handleOfOneConnection(t, address, func(config *pgxpool.Config) {
		maps.Copy(config.ConnConfig.RuntimeParams, settings)
	})
}

// handleOfOneConnection returns a handle on address over a pool of one connection whose config changeConfig adjusts.
func handleOfOneConnection(t *testing.T, address string, changeConfig func(config *pgxpool.Config)) *sql.DB {
	t.Helper()
	config, err := pgxpool.ParseConfig(address)
	if err != nil {
		t.Fatalf("parsing the handle address: %v", err)
	}
	config.MaxConns = 1
	changeConfig(config)
	pool, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatalf("connecting the pool: %v", err)
	}
	t.Cleanup(pool.Close)
	database := stdlib.OpenDBFromPool(pool)
	t.Cleanup(func() { _ = database.Close() })
	return database
}

func TestMigratePluginAppliesEachFileOnce(t *testing.T) {
	t.Parallel()

	config, database := migratedDatabase(t)

	err := postgres.MigratePlugin(t.Context(), config, notesRun(t, fstest.MapFS{
		"00001_create_items.sql": createItemsFile,
		"00002_create_tags.sql":  createTagsFile,
	}))

	if err != nil {
		t.Fatalf("MigratePlugin() error = %v, want nil", err)
	}
	if got := recordedFileNumbers(t, database); !slices.Equal(got, []int64{1, 2}) {
		t.Errorf("the plugin version table records the files %v, want 1 and 2 once each", got)
	}
	if !hasTable(t, database, "plugin_notes__items") || !hasTable(t, database, "plugin_notes__tags") {
		t.Errorf("tables = %v, want the items and tags tables of the plugin notes", tables(t, database))
	}
	checkNotesVersion(t, database, versionText(2, "a"))
}

func TestMigratePluginRunsTheFilesInNumberOrder(t *testing.T) {
	t.Parallel()

	config, database := migratedDatabase(t)

	err := postgres.MigratePlugin(t.Context(), config, notesRun(t, fstest.MapFS{
		"1_create_items.sql": createItemsFile,
		"2_create_tags.sql":  createTagsFile,
		"10_add_item.sql":    migrationFile("INSERT INTO plugin_notes__items (title) VALUES ('Shopping list');"),
	}))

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

	config, database := migratedDatabase(t)
	itemsRun := notesRun(t, fstest.MapFS{"00001_create_items.sql": createItemsFile})
	if err := postgres.MigratePlugin(t.Context(), config, itemsRun); err != nil {
		t.Fatalf("a first MigratePlugin() error = %v, want nil", err)
	}

	err := postgres.MigratePlugin(t.Context(), config, itemsRun)

	if err != nil {
		t.Fatalf("a second MigratePlugin() error = %v, want nil with file 1 not run again", err)
	}
	if got := recordedFileNumbers(t, database); !slices.Equal(got, []int64{1}) {
		t.Errorf("the plugin version table records the files %v after a second run, want file 1 once", got)
	}
}

func TestMigratePluginRunsANewFileAlone(t *testing.T) {
	t.Parallel()

	config, database := migratedDatabase(t)
	firstReleaseRun := notesRun(t, fstest.MapFS{"00001_create_items.sql": createItemsFile})
	if err := postgres.MigratePlugin(t.Context(), config, firstReleaseRun); err != nil {
		t.Fatalf("MigratePlugin() of the first release error = %v, want nil", err)
	}
	storeItemStatement := "INSERT INTO plugin_notes__items (title) VALUES ('Shopping list')"
	if _, err := database.ExecContext(t.Context(), storeItemStatement); err != nil {
		t.Fatalf("storing an item: %v", err)
	}
	nextReleaseFiles := fstest.MapFS{"00001_create_items.sql": createItemsFile, "00002_create_tags.sql": createTagsFile}

	err := postgres.MigratePlugin(t.Context(), config, notesRun(t, nextReleaseFiles))

	if err != nil {
		t.Fatalf("MigratePlugin() of the next release error = %v, want nil with file 1 not run again", err)
	}
	if got := recordedFileNumbers(t, database); !slices.Equal(got, []int64{1, 2}) {
		t.Errorf("the plugin version table records the files %v, want file 2 added after file 1", got)
	}
	var itemCount int
	itemCountQuery := "SELECT count(*) FROM plugin_notes__items"
	if err := database.QueryRowContext(t.Context(), itemCountQuery).Scan(&itemCount); err != nil {
		t.Fatalf("counting the items: %v", err)
	}
	if itemCount != 1 || !hasTable(t, database, "plugin_notes__tags") {
		t.Errorf("the next release left %d items, want the one stored before it and the tags table beside it", itemCount)
	}
}

func TestMigratePluginKeepsTheFilesBeforeAFailingOneAndNamesIt(t *testing.T) {
	t.Parallel()

	config, database := migratedDatabase(t)

	err := postgres.MigratePlugin(t.Context(), config, notesRun(t, fstest.MapFS{
		"00001_create_items.sql":              createItemsFile,
		"00002_insert_into_missing_table.sql": insertIntoMissingTableFile,
		"00003_create_tags.sql":               createTagsFile,
	}))

	if err == nil || !strings.HasPrefix(err.Error(), pluginRunPrefix) || !strings.Contains(err.Error(), "version:2") {
		t.Errorf("MigratePlugin() error = %v, want file 2 named under %q", err, pluginRunPrefix)
	}
	if got := recordedFileNumbers(t, database); !slices.Equal(got, []int64{1}) {
		t.Errorf("the plugin version table records the files %v, want file 1 alone", got)
	}
	if !hasTable(t, database, "plugin_notes__items") || hasTable(t, database, "plugin_notes__tags") {
		t.Errorf("tables = %v, want the items table of file 1 and no tags table of file 3", tables(t, database))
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

			config, database := migratedDatabase(t)
			if testCase.earlierReleaseFiles != nil {
				earlierReleaseRun := notesRun(t, testCase.earlierReleaseFiles)
				if err := postgres.MigratePlugin(t.Context(), config, earlierReleaseRun); err != nil {
					t.Fatalf("MigratePlugin() of the earlier release error = %v, want nil", err)
				}
			}

			err := postgres.MigratePlugin(t.Context(), config, notesRun(t, testCase.files))

			if err == nil {
				t.Error("MigratePlugin() error = nil, want the error of the failing file")
			}
			checkNotesVersion(t, database, testCase.wantVersion)
		})
	}
}

func TestMigratePluginRollsBackAFileWhoseVersionItCannotRecord(t *testing.T) {
	t.Parallel()

	url := migratedAddress(t)
	holdInRival(t, url, "LOCK TABLE core.plugins IN ACCESS EXCLUSIVE MODE")

	err := postgres.MigratePlugin(t.Context(), lockTimedConfig(t, url),
		notesRun(t, fstest.MapFS{"00001_create_items.sql": createItemsFile}))

	if !errors.Is(err, dbkit.ErrBusy) || !strings.Contains(err.Error(), "run the statement of version 1") {
		t.Errorf("MigratePlugin() behind locked plugin records error = %v, want dbkit.ErrBusy at the record of file 1", err)
	}
	database := testdb.Open(t, url)
	if got := recordedFileNumbers(t, database); len(got) != 0 || hasTable(t, database, "plugin_notes__items") {
		t.Errorf("the plugin version table records the files %v among the tables %v, want file 1 rolled back", got,
			tables(t, database))
	}
}

func TestMigratePluginRollsBackTheFileRunningWhenItsContextEnds(t *testing.T) {
	t.Parallel()

	config, database := migratedDatabase(t)

	err := errorOfCutRun(t, config)

	if err == nil || hasTable(t, database, "plugin_notes__items") {
		t.Errorf("MigratePlugin() past its context error = %v among the tables %v, want its running file rolled back",
			err, tables(t, database))
	}
	checkNotesVersion(t, database, "")
}

func TestMigratePluginRecordsItsVersionAndLeavesAPauseAlone(t *testing.T) {
	t.Parallel()

	store, pool := pluginStoreWithPool(t)
	if err := store.Pause(t.Context(), "notes", pluginkit.StepMigrate, "the items table is missing"); err != nil {
		t.Fatalf("Pause() error = %v, want the record paused", err)
	}

	err := postgres.MigratePlugin(t.Context(), pool.Config().ConnConfig,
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

	err := postgres.MigratePlugin(t.Context(), pool.Config().ConnConfig,
		notesRun(t, fstest.MapFS{"00001_create_items.sql": createItemsFile}))

	if err != nil {
		t.Fatalf("MigratePlugin() error = %v, want nil", err)
	}
	activeRecord := pluginkit.PluginRecord{ID: "notes", State: pluginkit.PluginActive}
	checkStoreHolds(t, store, activeRecord, map[string]string{"notes": higherVersion})
}

func TestMigratePluginKeepsItsVersionsInATableNamedForThePlugin(t *testing.T) {
	t.Parallel()

	config, database := migratedDatabase(t)
	coreRows := versionRows(t, database)

	err := postgres.MigratePlugin(t.Context(), config,
		notesRun(t, fstest.MapFS{"00001_create_items.sql": createItemsFile}))

	if err != nil {
		t.Fatalf("MigratePlugin() error = %v, want nil", err)
	}
	if !hasTable(t, database, notesVersionTable) {
		t.Errorf("tables = %v, want %s in the default schema", tables(t, database), notesVersionTable)
	}
	if got := versionRows(t, database); !slices.Equal(got, coreRows) {
		t.Errorf("goose_db_version = %v after a plugin run, want the core rows alone, %v", got, coreRows)
	}
}

func TestMigratePluginWaitsForTheMigrationLockOfTheCoreRuns(t *testing.T) {
	t.Parallel()

	address := migratedAddress(t)
	ctx, config := contextAndConfigOfBlockedRun(t, address)

	err := postgres.MigratePlugin(ctx, config, notesRun(t, fstest.MapFS{"00001_create_items.sql": createItemsFile}))

	isCreated := hasTable(t, testdb.Open(t, address), "plugin_notes__items")
	if !errors.Is(err, context.Canceled) || isCreated {
		t.Errorf("MigratePlugin() error = %v with the items table created %v, want %v and nothing applied", err, isCreated,
			context.Canceled)
	}
}

func TestMigratePluginBehindALockedVersionTableAnswersDbkitsBusyClass(t *testing.T) {
	t.Parallel()

	url := migratedAddress(t)
	itemsRun := notesRun(t, fstest.MapFS{"00001_create_items.sql": createItemsFile})
	if err := postgres.MigratePlugin(t.Context(), connConfigOf(t, url), itemsRun); err != nil {
		t.Fatalf("a first MigratePlugin() error = %v, want nil", err)
	}
	holdInRival(t, url, "LOCK TABLE plugin_notes__goose_db_version IN ACCESS EXCLUSIVE MODE")

	err := postgres.MigratePlugin(t.Context(), lockTimedConfig(t, url), itemsRun)

	if !errors.Is(err, dbkit.ErrBusy) || !strings.HasPrefix(err.Error(), pluginRunPrefix) {
		t.Errorf("MigratePlugin() behind a locked version table error = %v, want dbkit.ErrBusy under %q",
			err, pluginRunPrefix)
	}
}

func TestMigratePluginLeavesNoSessionBehind(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		file      *fstest.MapFile
		isFailing bool
	}{
		"after a file that runs":  {file: createItemsFile},
		"after a file that fails": {file: insertIntoMissingTableFile, isFailing: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			config, database := migratedDatabase(t)
			config.RuntimeParams["application_name"] = "plugin run"

			err := postgres.MigratePlugin(t.Context(), config, notesRun(t, fstest.MapFS{"00001_file.sql": testCase.file}))

			if (err != nil) != testCase.isFailing {
				t.Errorf("MigratePlugin() error = %v, want an error %t", err, testCase.isFailing)
			}
			checkSessionsEnd(t, database, "plugin run")
		})
	}
}

func TestMigratePluginEndsTheSessionOfACutRunBeforeItReturns(t *testing.T) {
	t.Parallel()

	config, database := migratedDatabase(t)
	config.RuntimeParams["application_name"] = "plugin run"
	dial := config.DialFunc
	config.DialFunc = func(ctx context.Context, network, address string) (net.Conn, error) {
		time.Sleep(slowDialTime)
		return dial(ctx, network, address)
	}

	err := errorOfCutRun(t, config)
	sessionCount := sessionCountOf(t, database, "plugin run")

	if !errors.Is(err, context.Canceled) || sessionCount != 0 {
		t.Errorf("MigratePlugin() cut while its file sleeps error = %v with %d sessions open, want %v with none", err,
			sessionCount, context.Canceled)
	}
}

func TestMigratePluginItselfEndsTheTransactionOfACutFile(t *testing.T) {
	t.Parallel()

	config, _ := migratedDatabase(t)
	for runIndex := range cutRunCount {
		err := errorOfCutRun(t, config)

		if !errors.Is(err, context.Canceled) || errors.Is(err, sql.ErrTxDone) {
			t.Fatalf("MigratePlugin() cut while its file sleeps, run %d of %d, error = %v, want %v without %q", runIndex+1,
				cutRunCount, err, context.Canceled, sql.ErrTxDone)
		}
	}
}

func TestMigratePluginStopsConnectingWhenItsContextEnds(t *testing.T) {
	t.Parallel()

	config := connConfigOf(t, emptyDatabaseAddress(t))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	config.DialFunc = func(connectCtx context.Context, _, _ string) (net.Conn, error) {
		cancel()
		select {
		case <-connectCtx.Done():
			return nil, connectCtx.Err()
		case <-time.After(connectEndWait):
			return nil, errors.New("the connect went on after the context of its run ended")
		}
	}

	err := postgres.MigratePlugin(ctx, config, notesRun(t, fstest.MapFS{"00001_create_items.sql": createItemsFile}))

	if !errors.Is(err, context.Canceled) {
		t.Errorf("MigratePlugin() whose context ends while it connects error = %v, want %v", err, context.Canceled)
	}
}

func TestMigratePluginEndsASlowUnlockOfTheMigrationLockWithItsContext(t *testing.T) {
	t.Parallel()

	address := migratedAddress(t)
	replaceLockFunction(t, address, "pg_advisory_unlock", slowUnlockDefinition)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	config := connConfigOf(t, address)
	config.RuntimeParams["search_path"] = publicFirstSearchPath
	cancelOnNotice(config, slowUnlockNotice, cancel)
	startTime := time.Now()

	err := postgres.MigratePlugin(ctx, config, notesRun(t, fstest.MapFS{"00001_create_items.sql": createItemsFile}))
	runTime := time.Since(startTime)

	if !errors.Is(err, context.Canceled) || !strings.HasPrefix(err.Error(), pluginRunPrefix) {
		t.Errorf("MigratePlugin() whose context ends in the unlock error = %v, want %v under %q", err, context.Canceled,
			pluginRunPrefix)
	}
	if runTime >= slowUnlockTime {
		t.Errorf("MigratePlugin() ended after %v, want it ended with its context before the unlock of %v", runTime,
			slowUnlockTime)
	}
	database := testdb.Open(t, address)
	if !hasTable(t, database, "plugin_notes__items") {
		t.Errorf("tables = %v, want the items table of the file that ran", tables(t, database))
	}
	checkNotesVersion(t, database, versionText(1, "a"))
	checkMigrationLockIsFree(t, database)
}

func TestLockPluginMigrationsMakesASecondTakeWaitUntilTheFirstUnlocks(t *testing.T) {
	t.Parallel()

	database := testdb.Open(t, emptyDatabaseAddress(t))
	firstUnlock := takePluginMigrationLock(t, t.Context(), database)
	secondTakeError := make(chan error, 1)
	var secondUnlock func() error
	go func() {
		unlock, err := lockPluginMigrationsWithUnlockCleanup(t, t.Context(), database)
		secondUnlock = unlock
		secondTakeError <- err
	}()

	select {
	case err := <-secondTakeError:
		t.Fatalf("a second LockPluginMigrations() ended with %v while the first holds the lock, want it to wait", err)
	case <-time.After(secondTakeWait):
	}
	if err := firstUnlock(); err != nil {
		t.Fatalf("the first unlock error = %v, want nil", err)
	}
	select {
	case err := <-secondTakeError:
		if err != nil {
			t.Fatalf("a second LockPluginMigrations() after the first unlocked error = %v, want the lock taken", err)
		}
	case <-time.After(freeLockWait):
		t.Fatalf("a second LockPluginMigrations() still waits %v after the first unlocked", freeLockWait)
	}
	if err := secondUnlock(); err != nil {
		t.Errorf("the second unlock error = %v, want nil", err)
	}
}

func TestLockPluginMigrationsWaitsForTheLockAnotherBuildHolds(t *testing.T) {
	t.Parallel()

	address := emptyDatabaseAddress(t)
	otherBuildConn, err := testdb.Open(t, address).Conn(t.Context())
	if err != nil {
		t.Fatalf("taking a connection: %v", err)
	}
	defer func() { _ = otherBuildConn.Close() }()
	lockQuery := "SELECT pg_advisory_lock(hashtext('core.plugin_migrations'))"
	if _, err := otherBuildConn.ExecContext(t.Context(), lockQuery); err != nil {
		t.Fatalf("taking the plugin migration lock as another build: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), secondTakeWait)
	defer cancel()

	_, err = lockPluginMigrationsWithUnlockCleanup(t, ctx, testdb.Open(t, address))

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("LockPluginMigrations() while another build holds the lock error = %v, want the deadline", err)
	}
}

func TestLockPluginMigrationsEndsAWaitWithItsContext(t *testing.T) {
	t.Parallel()

	address := emptyDatabaseAddress(t)
	database := testdb.Open(t, address)
	firstUnlock := takePluginMigrationLock(t, t.Context(), database)
	startTime := time.Now()
	ctx, cancel := context.WithTimeout(t.Context(), secondTakeWait)
	defer cancel()

	_, err := lockPluginMigrationsWithUnlockCleanup(t, ctx, database)
	waitTime := time.Since(startTime)

	if !errors.Is(err, context.DeadlineExceeded) || !strings.HasPrefix(err.Error(), lockTakePrefix) {
		t.Errorf("LockPluginMigrations() past its context error = %v, want the deadline under %q", err, lockTakePrefix)
	}
	if waitTime < secondTakeWait {
		t.Errorf("LockPluginMigrations() gave up after %v, want it to wait out its context of %v", waitTime, secondTakeWait)
	}
	if err := firstUnlock(); err != nil {
		t.Fatalf("the first unlock error = %v, want nil", err)
	}
	checkPluginMigrationLockIsFree(t, address)
}

func TestLockPluginMigrationsEndsTheSessionOfATakeWhoseContextEndsBeforeAStatementIsSent(t *testing.T) {
	t.Parallel()

	for name, statementPart := range map[string]string{
		"before the session timeouts are turned off": "set_config",
		"before the lock is asked for":               "pg_advisory_lock",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			address := emptyDatabaseAddress(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			database := handleOfOneConnection(t, address, func(config *pgxpool.Config) {
				maps.Copy(config.ConnConfig.RuntimeParams, sessionStartTimeouts)
				config.ConnConfig.Tracer = queryStartTracer(func(_ context.Context, query string) {
					if strings.Contains(query, statementPart) {
						cancel()
					}
				})
			})

			_, err := lockPluginMigrationsWithUnlockCleanup(t, ctx, database)

			if !errors.Is(err, context.Canceled) || !strings.HasPrefix(err.Error(), lockTakePrefix) {
				t.Errorf("LockPluginMigrations() whose context ends %s error = %v, want %v under %q", name, err,
					context.Canceled, lockTakePrefix)
			}
			checkPooledSessionTimeouts(t, database)
			checkPluginMigrationLockIsFree(t, address)
		})
	}
}

func TestLockPluginMigrationsLetsAPluginRunAndItsRecordCompleteOnAPoolOfTwo(t *testing.T) {
	t.Parallel()

	handle, err := dbkitpg.Open(migratedAddress(t), dbkitpg.Options{MaxConns: 2})
	if err != nil {
		t.Fatalf("opening a handle of two connections: %v", err)
	}
	t.Cleanup(func() { _ = handle.Close() })
	store := postgres.NewPluginStore(handle.Pool)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	unlock := takePluginMigrationLock(t, ctx, handle.DB)
	if _, err := store.Versions(ctx); err != nil {
		t.Fatalf("Versions() with the lock held error = %v, want nil", err)
	}
	if err := postgres.MigratePlugin(ctx, handle.Pool.Config().ConnConfig, notesRun(t, fstest.MapFS{
		"00001_create_items.sql": createItemsFile,
		"00002_create_tags.sql":  createTagsFile,
	})); err != nil {
		t.Fatalf("MigratePlugin() with the lock held error = %v, want nil", err)
	}
	if err := unlock(); err != nil {
		t.Fatalf("the unlock error = %v, want nil", err)
	}

	if got := recordedFileNumbers(t, handle.DB); !slices.Equal(got, []int64{1, 2}) {
		t.Errorf("the plugin version table records the files %v, want 1 and 2", got)
	}
	versions, err := store.Versions(t.Context())
	if wantVersions := map[string]string{"notes": versionText(2, "a")}; err != nil || !maps.Equal(versions, wantVersions) {
		t.Errorf("Versions() = %v, %v, want %v", versions, err, wantVersions)
	}
}

func TestLockPluginMigrationsDropsAConnectionWhoseUnlockFails(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct{ unlockDefinition, wantCause string }{
		"the unlock answers false": {
			unlockDefinition: "LANGUAGE sql AS $$SELECT false$$",
			wantCause:        "the session did not hold the plugin migration lock",
		},
		"the unlock fails": {
			unlockDefinition: "LANGUAGE plpgsql AS $$BEGIN RAISE EXCEPTION 'the unlock is rejected'; END$$",
			wantCause:        "ERROR: the unlock is rejected (SQLSTATE P0001)",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			address := emptyDatabaseAddress(t)
			database := handleWithUnlockReplaced(t, address, testCase.unlockDefinition)
			unlock := takePluginMigrationLock(t, t.Context(), database)

			err := unlock()

			if err == nil || err.Error() != lockReleasePrefix+testCase.wantCause {
				t.Errorf("the unlock error = %v when %s, want %q under %q", err, name, testCase.wantCause, lockReleasePrefix)
			}
			checkPluginMigrationLockIsFree(t, address)
		})
	}
}

func TestLockPluginMigrationsUnlocksAfterItsContextEnds(t *testing.T) {
	t.Parallel()

	address := emptyDatabaseAddress(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	unlock := takePluginMigrationLock(t, ctx, testdb.Open(t, address))
	cancel()

	if err := unlock(); err != nil {
		t.Errorf("an unlock after the context of the take ended error = %v, want nil", err)
	}
	checkPluginMigrationLockIsFree(t, address)
}

func TestLockPluginMigrationsEndsASlowUnlockAtTheDeadlineOfTheTake(t *testing.T) {
	t.Parallel()

	address := emptyDatabaseAddress(t)
	database := handleWithUnlockReplaced(t, address, slowUnlockDefinition)
	ctx, cancel := context.WithTimeout(t.Context(), freeLockWait)
	defer cancel()
	unlock := takePluginMigrationLock(t, ctx, database)

	startTime := time.Now()
	err := unlock()
	unlockTime := time.Since(startTime)

	if !errors.Is(err, context.DeadlineExceeded) || !strings.HasPrefix(err.Error(), lockReleasePrefix) {
		t.Errorf("a slow unlock error = %v, want the deadline under %q", err, lockReleasePrefix)
	}
	if unlockTime >= slowUnlockTime {
		t.Errorf("a slow unlock ended after %v, want it ended at the deadline of the take, %v after the take began",
			unlockTime, freeLockWait)
	}
	checkPluginMigrationLockIsFree(t, address)
}

func TestLockPluginMigrationsFreesTheLockWhenTheUnlockStartsPastTheDeadlineOfTheTake(t *testing.T) {
	t.Parallel()

	address := emptyDatabaseAddress(t)
	database := handleWithUnlockReplaced(t, address, slowUnlockDefinition)
	ctx, cancel := context.WithTimeout(t.Context(), freeLockWait)
	defer cancel()
	unlock := takePluginMigrationLock(t, ctx, database)
	<-ctx.Done()

	err := unlock()

	if err != nil {
		t.Errorf("an unlock that starts past the deadline of the take error = %v, want nil", err)
	}
	checkPluginMigrationLockIsFree(t, address)
}

func TestLockPluginMigrationsFreesTheLockWhenTheDeadlineOfTheTakePassesBeforeTheUnlockIsSent(t *testing.T) {
	t.Parallel()

	address := emptyDatabaseAddress(t)
	database := handleOfOneConnection(t, address, func(config *pgxpool.Config) {
		config.ConnConfig.Tracer = queryStartTracer(func(ctx context.Context, query string) {
			if strings.Contains(query, "pg_advisory_unlock") {
				<-ctx.Done()
			}
		})
	})
	ctx, cancel := context.WithTimeout(t.Context(), freeLockWait)
	defer cancel()
	unlock := takePluginMigrationLock(t, ctx, database)

	err := unlock()

	if !errors.Is(err, context.DeadlineExceeded) || !strings.HasPrefix(err.Error(), lockReleasePrefix) {
		t.Errorf("an unlock whose deadline passes before it is sent error = %v, want the deadline under %q", err,
			lockReleasePrefix)
	}
	checkPluginMigrationLockIsFree(t, address)
}

func TestLockPluginMigrationsWaitsPastTheLockStatementAndTransactionTimeoutsOfItsSession(t *testing.T) {
	t.Parallel()

	address := emptyDatabaseAddress(t)
	firstUnlock := takePluginMigrationLock(t, t.Context(), testdb.Open(t, address))
	shortTimeoutsDB := handleWithSessionSettings(t, address, map[string]string{
		"lock_timeout":        shortSessionTimeout.String(),
		"statement_timeout":   shortSessionTimeout.String(),
		"transaction_timeout": shortSessionTimeout.String(),
	})
	startTime := time.Now()
	ctx, cancel := context.WithTimeout(t.Context(), waitPastSessionTimeout)
	defer cancel()

	_, err := lockPluginMigrationsWithUnlockCleanup(t, ctx, shortTimeoutsDB)
	waitTime := time.Since(startTime)

	if !errors.Is(err, context.DeadlineExceeded) || !strings.HasPrefix(err.Error(), lockTakePrefix) {
		t.Errorf("LockPluginMigrations() on sessions with timeouts of %v error = %v, want its own deadline under %q",
			shortSessionTimeout, err, lockTakePrefix)
	}
	if waitTime < waitPastSessionTimeout {
		t.Errorf("LockPluginMigrations() on sessions with timeouts of %v gave up after %v, want it to wait %v",
			shortSessionTimeout, waitTime, waitPastSessionTimeout)
	}
	if err := firstUnlock(); err != nil {
		t.Fatalf("the first unlock error = %v, want nil", err)
	}
	checkPluginMigrationLockIsFree(t, address)
}

func TestLockPluginMigrationsKeepsTheLockPastTheIdleSessionTimeoutOfItsSession(t *testing.T) {
	t.Parallel()

	address := emptyDatabaseAddress(t)
	shortIdleTimeoutDB := handleWithSessionSettings(t, address,
		map[string]string{"idle_session_timeout": shortSessionTimeout.String()})
	unlock := takePluginMigrationLock(t, t.Context(), shortIdleTimeoutDB)
	time.Sleep(waitPastSessionTimeout)

	err := unlock()

	if err != nil {
		t.Errorf("an unlock after %v idle on a session with an idle session timeout of %v error = %v, want nil",
			waitPastSessionTimeout, shortSessionTimeout, err)
	}
	checkPluginMigrationLockIsFree(t, address)
}

func TestLockPluginMigrationsLeavesThePooledSessionsWithTheTimeoutsTheyStartedWith(t *testing.T) {
	t.Parallel()

	database := handleWithSessionSettings(t, emptyDatabaseAddress(t), sessionStartTimeouts)
	unlock := takePluginMigrationLock(t, t.Context(), database)

	if err := unlock(); err != nil {
		t.Fatalf("the unlock error = %v, want nil", err)
	}

	checkPooledSessionTimeouts(t, database)
}

func TestLockPluginMigrationsReportsAHandleItCannotUse(t *testing.T) {
	t.Parallel()

	database := testdb.Open(t, emptyDatabaseAddress(t))
	if err := database.Close(); err != nil {
		t.Fatalf("Close() error = %v, want nil", err)
	}

	_, err := postgres.LockPluginMigrations(t.Context(), database)

	if err == nil || !strings.HasPrefix(err.Error(), lockTakePrefix) {
		t.Errorf("LockPluginMigrations() on a closed handle error = %v, want it reported under %q", err, lockTakePrefix)
	}
}

func TestLockPluginMigrationsReportsASecondUnlock(t *testing.T) {
	t.Parallel()

	unlock := takePluginMigrationLock(t, t.Context(), testdb.Open(t, emptyDatabaseAddress(t)))
	if err := unlock(); err != nil {
		t.Fatalf("the first unlock error = %v, want nil", err)
	}

	err := unlock()

	if !errors.Is(err, sql.ErrConnDone) || !strings.HasPrefix(err.Error(), lockReleasePrefix) {
		t.Errorf("a second unlock error = %v, want the closed connection under %q", err, lockReleasePrefix)
	}
}
