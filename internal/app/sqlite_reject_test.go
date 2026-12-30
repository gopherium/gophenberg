// SPDX-License-Identifier: Apache-2.0

package app

import (
	"errors"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/gopherium/framework/gonsole"
	"github.com/gopherium/framework/gonsole/testkit"
	"github.com/gopherium/framework/pluginkit/wire"

	"github.com/gopherium/gophenberg/internal/sqlite"
	"github.com/gopherium/gophenberg/sdk"
)

// errInputRead is what standard input answers every command that reads it.
var errInputRead = errors.New("standard input was read")

// migratedSQLiteFile returns the path of a SQLite file migrate built every owner's schema in.
func migratedSQLiteFile(t *testing.T) string {
	t.Helper()
	path := emptySQLiteFile(t)
	if got := testkit.Run(t, Program(migratingSQLite(path), noPlugins), "", "migrate"); got.Code != gonsole.ExitDone {
		t.Fatalf("migrate = %d with stderr %q, want 0", got.Code, got.Stderr)
	}
	return path
}

// runUnread runs args through program over a standard input that fails every read.
func runUnread(t *testing.T, program gonsole.Program, args ...string) testkit.Result {
	t.Helper()
	var stdout, stderr strings.Builder
	code := program.Run(t.Context(), args, iotest.ErrReader(errInputRead), &stdout, &stderr)
	return testkit.Result{Code: code, Stdout: stdout.String(), Stderr: stderr.String()}
}

func TestEveryCommandThatNeedsPostgreSQLNamesTheSQLiteError(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		args        []string
		commandName string
	}{
		"database:create-owner": {[]string{"database:create-owner", "-yes"}, "database:create-owner"},
		"update:apply":          {[]string{"update:apply"}, "update:apply"},
	}
	for testName, testCase := range tests {
		t.Run(testName, func(t *testing.T) {
			t.Parallel()

			program := Program(migratingSQLite(migratedSQLiteFile(t)), noPlugins)

			result := runUnread(t, program, testCase.args...)

			want := "gophenberg: " + testCase.commandName + ": this command runs only on a PostgreSQL database, " +
				"so GOPHENBERG_DATABASE_URL must name one\n"
			if result.Code != gonsole.ExitFailed || result.Stdout != "" || !strings.HasSuffix(result.Stderr, want) {
				t.Errorf("%q = %d, stdout %q, stderr %q, want 1 and %q last",
					testCase.args, result.Code, result.Stdout, result.Stderr, want)
			}
		})
	}
}

func TestAccountCommandsNameWhatStopsThemOnASQLiteFile(t *testing.T) {
	t.Parallel()

	roleArgs := []string{"account:role", "author@example.com", "editor", "-yes", "-as", "admin@example.com"}
	missingRecordsStderr := stderrForAnyPath("the command records are missing, run migrate first")
	tests := map[string]struct {
		args       []string
		makeFile   func(*testing.T) string
		settings   map[string]string
		wantStderr func(path string) string
	}{
		"account:role on a missing file": {roleArgs, missingSQLiteFile, nil, namingTheMissingFile},
		"account:disable on a missing file": {
			[]string{"account:disable", "author@example.com", "-yes", "-as", "admin@example.com"},
			missingSQLiteFile, nil, namingTheMissingFile,
		},
		"account:grant-role on a missing file under a bad SQLite setting": {
			[]string{"account:grant-role", "-role", "editor", "-yes", "-as", "admin@example.com"},
			missingSQLiteFile, map[string]string{"GOPHENBERG_SQLITE_SYNCHRONOUS": "off"},
			stderrForAnyPath("GOPHENBERG_SQLITE_SYNCHRONOUS"),
		},
		"account:records on a file never migrated": {[]string{"account:records"}, emptySQLiteFile, nil, missingRecordsStderr},
		"account:role on a file never migrated":    {roleArgs, emptySQLiteFile, nil, missingRecordsStderr},
		"account:list on a file never migrated":    {[]string{"account:list"}, emptySQLiteFile, nil, stderrForAnyPath("")},
	}
	for testName, testCase := range tests {
		t.Run(testName, func(t *testing.T) {
			t.Parallel()

			path := testCase.makeFile(t)
			_, statErrBefore := os.Stat(path)
			settings := map[string]string{"GOPHENBERG_DATABASE_URL": sqlitePrefix + path}
			maps.Copy(settings, testCase.settings)

			result := runUnread(t, Program(testkit.Getenv(settings), noPlugins), testCase.args...)

			want := testCase.wantStderr(path)
			if result.Code != gonsole.ExitFailed || result.Stdout != "" || !strings.Contains(result.Stderr, want) ||
				strings.Contains(result.Stderr, errPostgresOnly.Error()) {
				t.Errorf("%q = %d, stdout %q, stderr %q, want 1, %q and never %q",
					testCase.args, result.Code, result.Stdout, result.Stderr, want, errPostgresOnly.Error())
			}
			_, statErrAfter := os.Stat(path)
			if errors.Is(statErrAfter, fs.ErrNotExist) != errors.Is(statErrBefore, fs.ErrNotExist) {
				t.Errorf("the file after %q: %v, want it as it was before the command (%v)",
					testCase.args, statErrAfter, statErrBefore)
			}
		})
	}
}

// missingSQLiteFile returns the path of a SQLite file that does not exist, in a folder of its own.
func missingSQLiteFile(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "site.db")
}

// namingTheMissingFile returns the line naming the missing SQLite file at path.
func namingTheMissingFile(path string) string {
	return sqlite.ErrNoFile.Error() + ": " + path
}

// stderrForAnyPath returns the stderr a case wants, text whatever the file's path.
func stderrForAnyPath(text string) func(string) string {
	return func(string) string { return text }
}

func TestAPaddedSQLiteAddressPicksSQLiteForEveryCommand(t *testing.T) {
	t.Parallel()

	paddedGetenv := func(path string) func(string) string {
		return testkit.Getenv(map[string]string{"GOPHENBERG_DATABASE_URL": "  " + sqlitePrefix + path + "  "})
	}
	missingPath := missingSQLiteFile(t)
	emptyFileGetenv, missingFileGetenv := paddedGetenv(emptySQLiteFile(t)), paddedGetenv(missingPath)

	migrateResult := testkit.Run(t, Program(emptyFileGetenv, noPlugins), "", "migrate")

	if migrateResult.Code != gonsole.ExitDone || migrateResult.Stdout != migratedLines {
		t.Errorf("migrate = %d, stdout %q, stderr %q, want 0 and %q",
			migrateResult.Code, migrateResult.Stdout, migrateResult.Stderr, migratedLines)
	}
	for _, testCase := range []struct {
		getenv     func(string) string
		args       []string
		code       int
		wantStderr string
	}{
		{emptyFileGetenv, []string{"update:apply"}, gonsole.ExitFailed, "update:apply: " + errPostgresOnly.Error()},
		{emptyFileGetenv, []string{"plugin:install", "events"}, gonsole.ExitFailed,
			"plugin:install: " + errPostgresOnly.Error()},
		{emptyFileGetenv, []string{"plugin:list"}, gonsole.ExitFailed, "plugin:list: " + errPostgresOnly.Error()},
		{emptyFileGetenv, []string{"account:list"}, gonsole.ExitDone, ""},
		{missingFileGetenv, []string{"account:role", "author@example.com", "editor", "-yes", "-as", "admin@example.com"},
			gonsole.ExitFailed, namingTheMissingFile(missingPath)},
	} {
		result := runUnread(t, Program(testCase.getenv, noPlugins), testCase.args...)
		if result.Code != testCase.code || !strings.Contains(result.Stderr, testCase.wantStderr) {
			t.Errorf("%q = %d with stderr %q, want %d and %q",
				testCase.args, result.Code, result.Stderr, testCase.code, testCase.wantStderr)
		}
	}
}

func TestServeOnSQLiteMigratesTheFileAndServesTheSite(t *testing.T) {
	t.Parallel()

	path := emptySQLiteFile(t)
	isRegistered := false
	plugins := listedAs("probe", func(sdk.Deps) (sdk.Plugin, error) {
		isRegistered = true
		return idle("probe"), nil
	})
	runningSite := startSiteOverPlugins(t, sqliteSiteSettings(path), plugins)

	localeResponse, err := siteResponseOf(runningSite.client.Get(runningSite.base + "/api/locale"))

	if err != nil || localeResponse.status != http.StatusOK {
		t.Errorf("/api/locale answered %d and %s (%v), want 200", localeResponse.status, localeResponse.body, err)
	}
	if code := exitCodeAfterStop(runningSite); code != gonsole.ExitDone {
		t.Errorf("serve stopped with %d and stderr %q, want a clean stop", code, runningSite.stderr.String())
	}
	if !isRegistered {
		t.Error("the plugins never registered, want serve to build the site")
	}
	if _, err := os.Stat(path + ".migrate.lock"); err != nil {
		t.Errorf("the migration lock file beside the site: %v, want serve to have migrated the file under it", err)
	}
}

// notADatabaseFile returns the path of a file that holds text and no SQLite database, alone in a folder of its own.
func notADatabaseFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "site.db")
	if err := os.WriteFile(path, []byte("this file holds no database, only text\n"), 0o600); err != nil {
		t.Fatalf("writing the text file: %v", err)
	}
	return path
}

func TestServeOnSQLiteNamesWhatStopsIt(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		makeFile   func(*testing.T) string
		wantStderr func(path string) string
	}{
		"a missing file": {missingSQLiteFile, namingTheMissingFile},
		"a file that holds no database": {
			notADatabaseFile, stderrForAnyPath("gophenberg: open the database: file is not a database"),
		},
	}
	for testName, testCase := range tests {
		t.Run(testName, func(t *testing.T) {
			t.Parallel()

			path := testCase.makeFile(t)

			result := runServe(t, sqliteSiteSettings(path))

			if want := testCase.wantStderr(path); result.Code != gonsole.ExitFailed || !strings.Contains(result.Stderr, want) {
				t.Errorf("serve = %d with stderr %q, want 1 and %q", result.Code, result.Stderr, want)
			}
		})
	}
}

func TestServeOnSQLiteLeavesNoWriteAheadLogOnceStopped(t *testing.T) {
	t.Parallel()

	path := emptySQLiteFile(t)
	runningSite := startSiteOverPlugins(t, sqliteSiteSettings(path), noPlugins)

	code := exitCodeAfterStop(runningSite)

	fileNames := folderNames(t, filepath.Dir(path))
	if code != gonsole.ExitDone || slices.Contains(fileNames, "site.db-wal") {
		t.Errorf("serve stopped with %d and left %v, want a clean stop and no site.db-wal once its handle closed",
			code, fileNames)
	}
}

func TestSeedOnSQLiteMigratesTheFileThenStoresTheDemoData(t *testing.T) {
	t.Parallel()

	path := emptySQLiteFile(t)
	keeperPlugin := &keeper{}
	notesIndex := indexOver(t, wire.Manifest{ID: "notes", Name: "notes", Engines: bothEnginesOfNotes()["notes"]})
	plugins := append(keeping(keeperPlugin), listOf(notesWithItemsFile()...)...)

	got := testkit.Run(t, ProgramWithIndex(migratingSQLite(path), plugins, notesIndex), "", "seed", "-yes")

	if want := seedLines("created"); got.Code != gonsole.ExitDone || got.Stdout != want {
		t.Errorf("seed -yes = %d, stdout %q, stderr %q, want 0 and %q", got.Code, got.Stdout, got.Stderr, want)
	}
	if want := []string{"seed", "stop"}; !slices.Equal(keeperPlugin.steps(), want) {
		t.Errorf("the plugin was asked %v, want %v with the demo data stored before its own", keeperPlugin.steps(), want)
	}
	handle := openSQLiteFile(t, path)
	for table, versions := range appliedVersions(t, handle) {
		if !appliedOne(versions) {
			t.Errorf("%s holds the versions %v after seed -yes, want the file migrated first", table, versions)
		}
	}
	versionsByID, err := sqlite.NewPluginStore(handle).Versions(t.Context())
	if !hasTable(t, handle, "plugin_notes__items") || err != nil || !strings.HasPrefix(versionsByID["notes"], "1:") {
		t.Errorf("after seed -yes the plugin records hold the versions %v (%v), want plugin_notes__items made and "+
			"the version of the files of notes up to 1", versionsByID, err)
	}
}

func TestAccountReadsOnAnAddressPgxCannotParseHoldNoPartOfTheAddress(t *testing.T) {
	t.Parallel()

	env := testkit.Getenv(map[string]string{
		"GOPHENBERG_DATABASE_URL": "postgres://postgres:secretword@localhost:notaport/postgres",
	})
	want := "gophenberg: postgres: open the database: pgx cannot parse the address or one of its settings\n"

	for _, command := range []string{"account:list", "account:records"} {
		t.Run(command, func(t *testing.T) {
			t.Parallel()

			got := testkit.Run(t, Program(env, noPlugins), "", command)

			if got.Code != gonsole.ExitFailed || got.Stdout != "" || got.Stderr != want {
				t.Errorf("%s = %d, stdout %q, stderr %q, want 1 and only %q",
					command, got.Code, got.Stdout, got.Stderr, want)
			}
		})
	}
}

func TestAccountRecordsOnAPostgreSQLDatabaseWithNoRecordsTableSaysToMigrate(t *testing.T) {
	t.Parallel()

	getenv := testkit.Getenv(map[string]string{"GOPHENBERG_DATABASE_URL": emptyDatabaseURL(t)})

	got := testkit.Run(t, Program(getenv, noPlugins), "", "account:records")

	want := "gophenberg: the command records are missing, run migrate first\n"
	if got.Code != gonsole.ExitFailed || got.Stderr != want {
		t.Errorf("account:records = %d, stderr %q, want 1 and %q", got.Code, got.Stderr, want)
	}
}

func TestAPostgreSQLAccountChangeStillReadsTheRolesOfTheRegisteredPlugins(t *testing.T) {
	t.Parallel()

	env := testkit.Getenv(map[string]string{"GOPHENBERG_DATABASE_URL": unreachableDatabaseURL})
	failing := listedAs("teams", func(sdk.Deps) (sdk.Plugin, error) { return nil, errors.New("a setting is missing") })

	got := testkit.Run(t, Program(env, failing), "",
		"account:role", "author@example.com", "editor", "-yes", "-as", "admin@example.com")

	if want := "register plugins: pluginkit: teams register: a setting is missing"; got.Code != gonsole.ExitFailed ||
		!strings.Contains(got.Stderr, want) {
		t.Errorf("account:role on PostgreSQL = %d with stderr %q, want 1 and %q", got.Code, got.Stderr, want)
	}
}

func TestTheSQLiteAccountStoresRunOnTheHandleOfTheRun(t *testing.T) {
	t.Parallel()

	runs := openSQLiteFile(t, migratedSQLiteFile(t))
	elsewhere := testkit.Getenv(map[string]string{
		"GOPHENBERG_DATABASE_URL": sqlitePrefix + filepath.Join(t.TempDir(), "site.db"),
	})

	stores, release, err := accountStores(elsewhere)(t.Context(), gonsole.Call{}.WithDB(runs))

	if err != nil || release != nil {
		t.Fatalf("accountStores() = a release %v and %v, want the run's handle and nothing to release", release != nil, err)
	}
	if held, err := stores.Records.Held(t.Context()); err != nil || !held {
		t.Errorf("the records are held %v (%v), want the stores over the run's migrated handle", held, err)
	}
}
