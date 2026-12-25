// SPDX-License-Identifier: Apache-2.0

package pluginmigrations

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/gopherium/framework/pluginkit"
	"github.com/gopherium/framework/pluginkit/migrationstoretest"

	"github.com/gopherium/gophenberg/sdk"
)

// errRunFailed is the error of a run whose second migration file failed.
var errRunFailed = errors.New("partial migration error (type:sql,version:2)")

// errLockUnreachable is the error of a plugin migration lock the site cannot reach.
var errLockUnreachable = errors.New("the plugin migration lock is unreachable")

// errUnlockFailed is the error of a plugin migration lock that the site could not release.
var errUnlockFailed = errors.New("the plugin migration lock did not release")

// bothEngines lists both engines, as the manifest of a plugin that runs on either does.
var bothEngines = []string{"postgres", "sqlite"}

// idPlugin is a plugin under its own id that starts and stops with nothing to do.
type idPlugin string

// ID returns the plugin's id.
func (p idPlugin) ID() string { return string(p) }

// Start readies nothing.
func (idPlugin) Start(context.Context) error { return nil }

// Stop stops nothing.
func (idPlugin) Stop(context.Context) error { return nil }

// filesPlugin is a plugin that hands the site its migration files.
type filesPlugin struct {
	idPlugin
	files fs.FS
}

// Migrations returns the plugin's migration files.
func (f filesPlugin) Migrations() fs.FS { return f.files }

// migrateMethodPlugin is a plugin with a Migrate method of its own.
type migrateMethodPlugin struct{ idPlugin }

// Migrate applies nothing.
func (migrateMethodPlugin) Migrate(context.Context) error { return nil }

// migrationsPanicPlugin is a plugin whose Migrations method panics.
type migrationsPanicPlugin struct{ idPlugin }

// Migrations panics.
func (migrationsPanicPlugin) Migrations() fs.FS { panic("the migration files are out of reach") }

// versionedMigrator is a migrator that reports the version of what it applies.
type versionedMigrator interface {
	pluginkit.Migrator
	pluginkit.MigrationVersioner
}

// runCall is one call of a test site's runner: the plugin, its version table, its file names and their versions.
type runCall struct {
	pluginID             string
	versionTable         string
	fileNames            []string
	versionsByFileNumber map[int64]string
}

// testSite is a site in a test: its migration store, the options it runs plugin migrations with, its runs and its log.
type testSite struct {
	store   *migrationstoretest.Memory
	options Options
	runs    []runCall
	logs    bytes.Buffer
}

// newTestSite returns a site on engine whose plugins list the engines enginesByPlugin holds and whose runs work.
func newTestSite(engine sdk.Engine, enginesByPlugin map[string][]string) *testSite {
	site := &testSite{store: migrationstoretest.NewMemory(nil)}
	site.options = Options{
		Versions: NewRecordedVersions(site.store), Engine: engine, EnginesByPlugin: enginesByPlugin,
		Lock: takeNoLock, Run: site.run, Timeout: time.Minute, Logger: slog.New(slog.NewTextHandler(&site.logs, nil)),
	}
	return site
}

// takeNoLock takes no lock and returns an unlock that does nothing.
func takeNoLock(context.Context) (func() error, error) {
	return func() error { return nil }, nil
}

// testLock is a plugin migration lock in a test that may fail, let another server record first or fail to release.
type testLock struct {
	store                *migrationstoretest.Memory
	takeErr              error
	otherServerVersion   string
	unlockErr            error
	unlockCount          int
	notesVersionAtUnlock string
}

// take answers takeErr, or records otherServerVersion for the plugin notes as another server would and answers unlock.
func (l *testLock) take(ctx context.Context) (func() error, error) {
	if l.takeErr != nil {
		return nil, l.takeErr
	}
	if l.otherServerVersion != "" {
		if err := l.store.Record(ctx, "notes", l.otherServerVersion); err != nil {
			return nil, err
		}
	}
	return l.unlock, nil
}

// unlock counts the call and keeps the version the store holds for the plugin notes, then answers unlockErr.
func (l *testLock) unlock() error {
	versions, err := l.store.Versions(context.Background())
	l.unlockCount++
	l.notesVersionAtUnlock = versions["notes"]
	return errors.Join(err, l.unlockErr)
}

// waitForTheContextEnd is a plugin migration lock that another process holds until ctx ends.
func waitForTheContextEnd(ctx context.Context) (func() error, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// run keeps the call and records the version of every file, as the transaction of each file does on an engine.
func (s *testSite) run(ctx context.Context, migrationRun MigrationRun) error {
	return s.runUpTo(ctx, migrationRun, math.MaxInt64)
}

// runUpTo keeps the call and records the versions of the files numbered up to maxNumber, in number order.
func (s *testSite) runUpTo(ctx context.Context, migrationRun MigrationRun, maxNumber int64) error {
	fileNames, err := fs.Glob(migrationRun.Files, "*.sql")
	if err != nil {
		return err
	}
	s.runs = append(s.runs, runCall{
		pluginID: migrationRun.PluginID, versionTable: migrationRun.VersionTable, fileNames: fileNames,
		versionsByFileNumber: migrationRun.VersionsByFileNumber,
	})
	for _, number := range slices.Sorted(maps.Keys(migrationRun.VersionsByFileNumber)) {
		if number > maxNumber {
			break
		}
		if err := s.store.Record(ctx, migrationRun.PluginID, migrationRun.VersionsByFileNumber[number]); err != nil {
			return err
		}
	}
	return nil
}

// runFile1ThenFail keeps the call and records the version of file 1 alone, then answers errRunFailed.
func (s *testSite) runFile1ThenFail(ctx context.Context, migrationRun MigrationRun) error {
	if err := s.runUpTo(ctx, migrationRun, 1); err != nil {
		return err
	}
	return errRunFailed
}

// recordNotesVersion has the site's store hold version as the one the plugin notes last applied.
func (s *testSite) recordNotesVersion(t *testing.T, version string) {
	t.Helper()
	if err := s.store.Record(t.Context(), "notes", version); err != nil {
		t.Fatalf("Record on the store: %v", err)
	}
}

// notesVersionInStore returns the version the site's store holds for the plugin notes.
func (s *testSite) notesVersionInStore(t *testing.T) string {
	t.Helper()
	versions, err := s.store.Versions(t.Context())
	if err != nil {
		t.Fatalf("Versions on the store: %v", err)
	}
	return versions["notes"]
}

// migratorOf returns the migrator the site's lookup answers for plugin once the site read its records.
func (s *testSite) migratorOf(t *testing.T, plugin pluginkit.Plugin) versionedMigrator {
	t.Helper()
	if _, err := s.options.Versions.Versions(t.Context()); err != nil {
		t.Fatalf("Versions: %v", err)
	}
	migrator, isAnswered := MigratorOf(s.options)(plugin)
	migratorWithVersion, hasVersion := migrator.(versionedMigrator)
	if !isAnswered || !hasVersion {
		t.Fatalf("MigratorOf(%s) = %v, %v, want a migrator with a version", plugin.ID(), migrator, isAnswered)
	}
	return migratorWithVersion
}

// migrationVersionOf returns the migration version the site's lookup answers for plugin, stopping t on an error.
func (s *testSite) migrationVersionOf(t *testing.T, plugin pluginkit.Plugin) string {
	t.Helper()
	version, err := s.migratorOf(t, plugin).MigrationVersion()
	if err != nil {
		t.Fatalf("MigrationVersion of %s: %v", plugin.ID(), err)
	}
	return version
}

// startEach returns what a host over the site's lookup and records does when it starts each of plugins.
func (s *testSite) startEach(t *testing.T, plugins ...pluginkit.Plugin) pluginkit.StartOutcome {
	t.Helper()
	host, err := pluginkit.NewHostWithMigrationStore(s.options.Versions, MigratorOf(s.options), plugins...)
	if err != nil {
		t.Fatalf("NewHostWithMigrationStore: %v", err)
	}
	outcome, err := host.StartEach(t.Context())
	if err != nil {
		t.Fatalf("StartEach: %v", err)
	}
	return outcome
}

// hasLogged reports whether the site's log holds line.
func (s *testSite) hasLogged(line string) bool {
	return strings.Contains(s.logs.String(), line)
}

// pluginFiles returns migration files holding each text at its path under the migrations folder.
func pluginFiles(textByPath map[string]string) fstest.MapFS {
	files := fstest.MapFS{}
	for filePath, text := range textByPath {
		files["migrations/"+filePath] = &fstest.MapFile{Data: []byte(text)}
	}
	return files
}

// notesPlugin returns the plugin notes shipping each text at its path under the migrations folder.
func notesPlugin(textByPath map[string]string) filesPlugin {
	return filesPlugin{idPlugin: "notes", files: pluginFiles(textByPath)}
}

// runLineOf returns the line the site logs when the migration files of the plugin id ran up to version.
func runLineOf(id, version string) string {
	return fmt.Sprintf("level=INFO msg=\"plugin migrations ran\" plugin=%s version=%s\n", id, version)
}

// startedIDs returns the ids of the plugins outcome started, in order.
func startedIDs(outcome pluginkit.StartOutcome) []string {
	ids := make([]string, 0, len(outcome.Started))
	for _, startedPlugin := range outcome.Started {
		ids = append(ids, startedPlugin.ID)
	}
	return ids
}

func TestMigratorOfAnswersNoneForAPluginThatKeepsNoTablesAndRunsOnTheSitesEngine(t *testing.T) {
	t.Parallel()

	for name, engines := range map[string][]string{
		"no engines listed":        nil,
		"the site's engine listed": {"postgres"},
		"both engines listed":      bothEngines,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			site := newTestSite(sdk.Postgres, map[string][]string{"links": engines})
			if migrator, isAnswered := MigratorOf(site.options)(idPlugin("links")); isAnswered || migrator != nil {
				t.Errorf("MigratorOf(links) = %v, %v, want nil, false", migrator, isAnswered)
			}
		})
	}
}

func TestMigratorOfRejectsAPluginWhoseEnginesLeaveOutTheSitesEngine(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		plugin      pluginkit.Plugin
		engine      sdk.Engine
		engines     []string
		wantErrText string
	}{
		"no tables and the other engine on PostgreSQL": {
			plugin: idPlugin("notes"), engine: sdk.Postgres, engines: []string{"sqlite"},
			wantErrText: "lists the engines sqlite, but this site runs on postgres",
		},
		"no tables and the other engine on SQLite": {
			plugin: idPlugin("notes"), engine: sdk.SQLite, engines: []string{"postgres"},
			wantErrText: "lists the engines postgres, but this site runs on sqlite",
		},
		"no tables and two engines the site does not run on": {
			plugin: idPlugin("notes"), engine: sdk.Postgres, engines: []string{"mysql", "sqlite"},
			wantErrText: "lists the engines mysql and sqlite, but this site runs on postgres",
		},
		"shared migration files and the other engine": {
			plugin: notesPlugin(map[string]string{"shared/00001_create_items.sql": createItemsSQL}),
			engine: sdk.Postgres, engines: []string{"sqlite"},
			wantErrText: "lists the engines sqlite, but this site runs on postgres",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			site := newTestSite(testCase.engine, map[string][]string{"notes": testCase.engines})
			version, err := site.migratorOf(t, testCase.plugin).MigrationVersion()
			if err == nil || err.Error() != testCase.wantErrText || version != "" {
				t.Errorf("MigrationVersion = %q, %v, want the error %q", version, err, testCase.wantErrText)
			}
		})
	}
}

func TestMigratorOfRejectsWhatTheMigrationRulesReject(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		plugin      pluginkit.Plugin
		engines     []string
		wantErrText string
	}{
		"a Migrate method": {
			plugin: migrateMethodPlugin{idPlugin: "notes"}, engines: bothEngines,
			wantErrText: "has a Migrate method, ship migration files instead",
		},
		"migration files and no engines": {
			plugin:      notesPlugin(map[string]string{"shared/00001_create_items.sql": createItemsSQL}),
			wantErrText: "lists no engines, but a plugin with migration files must list each engine it runs on",
		},
		"a Migrate method and only the other engine": {
			plugin: migrateMethodPlugin{idPlugin: "notes"}, engines: []string{"sqlite"},
			wantErrText: "has a Migrate method, ship migration files instead\n" +
				"lists the engines sqlite, but this site runs on postgres",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			site := newTestSite(sdk.Postgres, map[string][]string{"notes": testCase.engines})
			version, err := site.migratorOf(t, testCase.plugin).MigrationVersion()
			if err == nil || err.Error() != testCase.wantErrText || version != "" {
				t.Errorf("MigrationVersion = %q, %v, want the error %q", version, err, testCase.wantErrText)
			}
		})
	}
}

func TestMigratorOfTurnsAMigrationsMethodThatPanicsIntoAPauseAtMigrate(t *testing.T) {
	t.Parallel()

	site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})

	outcome := site.startEach(t, migrationsPanicPlugin{idPlugin: "notes"}, idPlugin("links"))

	if len(outcome.Failed) != 1 {
		t.Fatalf("StartEach failed %v, want notes alone", outcome.Failed)
	}
	failure := outcome.Failed[0]
	if failure.ID != "notes" || failure.Step != pluginkit.StepMigrate || !failure.Panicked ||
		!strings.Contains(failure.Reason, "the migration files are out of reach") {
		t.Errorf("StartEach failure = %+v, want notes panicking at migrate", failure)
	}
	if got := startedIDs(outcome); !slices.Equal(got, []string{"links"}) {
		t.Errorf("StartEach started %v, want [links]", got)
	}
}

func TestEngineFilesOfRejectsFilesItCannotReadAtOneRoot(t *testing.T) {
	t.Parallel()

	files := pluginFiles(map[string]string{"shared/00001_create_items.sql": createItemsSQL})
	for name, testCase := range map[string]struct {
		files       fs.FS
		wantErrText string
	}{
		"a folder it cannot list": {
			files:       unreadableFiles{FS: files, unreadablePath: "migrations/shared"},
			wantErrText: "reading the folder migrations/shared: open migrations/shared: permission denied",
		},
		"a file it cannot read": {
			files: unreadableFiles{FS: files, unreadablePath: "migrations/shared/00001_create_items.sql"},
			wantErrText: "reading 00001_create_items.sql: open migrations/shared/00001_create_items.sql: " +
				"permission denied",
		},
		"a name with no number": {
			files:       pluginFiles(map[string]string{"shared/create_items.sql": createItemsSQL}),
			wantErrText: "create_items.sql does not start with a migration number",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, _, err := engineFilesOf(filesPlugin{idPlugin: "notes", files: testCase.files}, sdk.Postgres)
			if err == nil || err.Error() != testCase.wantErrText {
				t.Errorf("engineFilesOf error = %v, want %q", err, testCase.wantErrText)
			}
		})
	}
}

func TestMigrationVersionAnswersTheVersionOfTheSitesEngineFilesWithNoRecordItCanRead(t *testing.T) {
	t.Parallel()

	plugin := notesPlugin(map[string]string{
		"shared/00001_create_items.sql":   createItemsSQL,
		"postgres/00002_index_titles.sql": indexTitlesSQL,
		"sqlite/00002_index_titles.sql":   indexTitlesSQL,
		"sqlite/00003_create_tags.sql":    createTagsSQL,
	})
	for name, recordText := range map[string]string{
		"no record":                      "",
		"a record no version writes":     "a version from another program",
		"a record of a hash in capitals": strings.ToUpper(indexTitlesVersion),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
			if recordText != "" {
				site.recordNotesVersion(t, recordText)
			}
			if got := site.migrationVersionOf(t, plugin); got != indexTitlesVersion {
				t.Errorf("MigrationVersion = %q, want %q", got, indexTitlesVersion)
			}
		})
	}
}

func TestMigrationVersionAnswersARecordOfTheSameFilesSoTheHostRunsNone(t *testing.T) {
	t.Parallel()

	site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
	site.recordNotesVersion(t, indexTitlesVersion)
	plugin := notesPlugin(map[string]string{
		"shared/00001_create_items.sql":   createItemsSQL,
		"postgres/00002_index_titles.sql": indexTitlesSQL,
	})

	if got := site.migrationVersionOf(t, plugin); got != indexTitlesVersion {
		t.Errorf("MigrationVersion = %q, want %q", got, indexTitlesVersion)
	}
	outcome := site.startEach(t, plugin)
	if len(outcome.Failed) != 0 || !slices.Equal(startedIDs(outcome), []string{"notes"}) || len(site.runs) != 0 {
		t.Errorf("StartEach started %v, failed %v and ran %v, want notes started with no run", startedIDs(outcome),
			outcome.Failed, site.runs)
	}
	if site.hasLogged(`msg="plugin migrations ran"`) {
		t.Errorf("the log holds a run:\n%s", site.logs.String())
	}
}

func TestMigrationVersionKeepsANewerRecordForOlderFilesAndLogsThem(t *testing.T) {
	t.Parallel()

	site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
	site.recordNotesVersion(t, indexTitlesVersion)
	plugin := notesPlugin(map[string]string{"shared/00001_create_items.sql": createItemsSQL})

	if got := site.migrationVersionOf(t, plugin); got != indexTitlesVersion {
		t.Errorf("MigrationVersion = %q, want the record %q", got, indexTitlesVersion)
	}
	wantLine := fmt.Sprintf("level=WARN msg=\"plugin migration files older than the recorded version\" "+
		"plugin=notes version=%s files_version=%s\n", indexTitlesVersion, createItemsVersion)
	if !site.hasLogged(wantLine) {
		t.Errorf("the log lacks %q:\n%s", wantLine, site.logs.String())
	}
	outcome := site.startEach(t, plugin)
	if len(outcome.Failed) != 0 || !slices.Equal(startedIDs(outcome), []string{"notes"}) || len(site.runs) != 0 {
		t.Errorf("StartEach started %v, failed %v and ran %v, want notes started with no run", startedIDs(outcome),
			outcome.Failed, site.runs)
	}
	if got := site.notesVersionInStore(t); got != indexTitlesVersion {
		t.Errorf("the store holds %q, want the newer record %q", got, indexTitlesVersion)
	}
}

func TestMigrationVersionPausesAPluginWhoseFilesChangedAfterTheSiteAppliedThem(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		appliedFiles, shippedFiles map[string]string
		wantReason                 string
	}{
		"the text of an applied file": {
			appliedFiles: map[string]string{"shared/00001_create_items.sql": createItemsSQL},
			shippedFiles: map[string]string{"shared/00001_create_items.sql": createItemsSQL + "\n"},
			wantReason: "the files numbered up to 1 changed after the site applied them, add each change as a new file " +
				"numbered above 1",
		},
		"the text of an applied file, with a new file after it": {
			appliedFiles: map[string]string{"shared/00001_create_items.sql": createItemsSQL},
			shippedFiles: map[string]string{
				"shared/00001_create_items.sql": createTagsSQL, "shared/00002_index_titles.sql": indexTitlesSQL,
			},
			wantReason: "the files numbered up to 1 changed after the site applied them, add each change as a new file " +
				"numbered above 1",
		},
		"an applied file left out": {
			appliedFiles: map[string]string{
				"shared/00001_create_items.sql": createItemsSQL, "shared/00002_index_titles.sql": indexTitlesSQL,
			},
			shippedFiles: map[string]string{
				"shared/00001_create_items.sql": createItemsSQL, "shared/00003_create_tags.sql": createTagsSQL,
			},
			wantReason: "the files numbered up to 2 changed after the site applied them, add each change as a new file " +
				"numbered above 2",
		},
		"a new file below the highest applied one": {
			appliedFiles: map[string]string{
				"shared/00001_create_items.sql": createItemsSQL, "shared/00003_create_tags.sql": createTagsSQL,
			},
			shippedFiles: map[string]string{
				"shared/00001_create_items.sql": createItemsSQL, "shared/00002_index_titles.sql": indexTitlesSQL,
				"shared/00003_create_tags.sql": createTagsSQL,
			},
			wantReason: "the files numbered up to 3 changed after the site applied them, add each change as a new file " +
				"numbered above 3",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			engines := map[string][]string{"notes": bothEngines}
			appliedPlugin := notesPlugin(testCase.appliedFiles)
			appliedVersion := newTestSite(sdk.Postgres, engines).migrationVersionOf(t, appliedPlugin)
			site := newTestSite(sdk.Postgres, engines)
			site.recordNotesVersion(t, appliedVersion)

			outcome := site.startEach(t, notesPlugin(testCase.shippedFiles), idPlugin("links"))

			if len(outcome.Failed) != 1 || outcome.Failed[0].Step != pluginkit.StepMigrate ||
				outcome.Failed[0].Reason != testCase.wantReason {
				t.Errorf("StartEach failed %+v, want notes at migrate with %q", outcome.Failed, testCase.wantReason)
			}
			if got := startedIDs(outcome); !slices.Equal(got, []string{"links"}) || len(site.runs) != 0 {
				t.Errorf("StartEach started %v and ran %v, want links started with no run", got, site.runs)
			}
			if got := site.notesVersionInStore(t); got != appliedVersion {
				t.Errorf("the store holds %q, want the applied version %q", got, appliedVersion)
			}
		})
	}
}

func TestMigrationVersionPassesFilesThatMovedBetweenFoldersOrChangedName(t *testing.T) {
	t.Parallel()

	site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
	site.recordNotesVersion(t, indexTitlesVersion)
	plugin := notesPlugin(map[string]string{
		"postgres/00001_create_reservations.sql": createItemsSQL,
		"sqlite/00001_create_reservations.sql":   createItemsSQL,
		"shared/00002_index_titles.sql":          indexTitlesSQL,
	})

	if got := site.migrationVersionOf(t, plugin); got != indexTitlesVersion {
		t.Errorf("MigrationVersion = %q, want the record %q", got, indexTitlesVersion)
	}
}

func TestAHostRunsAPluginsFilesOnceAndAgainOnlyWhenANewFileFollows(t *testing.T) {
	t.Parallel()

	site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
	firstReleasePlugin := notesPlugin(map[string]string{"shared/00001_create_items.sql": createItemsSQL})
	nextReleasePlugin := notesPlugin(map[string]string{
		"shared/00001_create_items.sql": createItemsSQL, "shared/00002_index_titles.sql": indexTitlesSQL,
	})

	for _, siteStart := range []struct {
		plugin   filesPlugin
		runCount int
		version  string
	}{
		{plugin: firstReleasePlugin, runCount: 1, version: createItemsVersion},
		{plugin: firstReleasePlugin, runCount: 1, version: createItemsVersion},
		{plugin: nextReleasePlugin, runCount: 2, version: indexTitlesVersion},
		{plugin: nextReleasePlugin, runCount: 2, version: indexTitlesVersion},
	} {
		outcome := site.startEach(t, siteStart.plugin)
		if len(outcome.Failed) != 0 || len(site.runs) != siteStart.runCount {
			t.Fatalf("StartEach failed %v and ran %d times in all, want no failure and %d runs", outcome.Failed,
				len(site.runs), siteStart.runCount)
		}
		if got := site.notesVersionInStore(t); got != siteStart.version {
			t.Errorf("the store holds %q, want %q", got, siteStart.version)
		}
	}
	for _, version := range []string{createItemsVersion, indexTitlesVersion} {
		if line := runLineOf("notes", version); strings.Count(site.logs.String(), line) != 1 {
			t.Errorf("the log holds %q other than once:\n%s", line, site.logs.String())
		}
	}
}

func TestMigrateRunsTheSitesEngineFilesUnderThePluginsVersionTable(t *testing.T) {
	t.Parallel()

	files := pluginFiles(map[string]string{
		"shared/00001_create_items.sql":   createItemsSQL,
		"postgres/00002_index_titles.sql": indexTitlesSQL,
		"sqlite/00002_index_titles.sql":   indexTitlesSQL,
		"sqlite/00003_create_tags.sql":    createTagsSQL,
	})
	for engine, wantRun := range map[sdk.Engine]runCall{
		sdk.Postgres: {
			pluginID: "seat-maps", versionTable: "plugin_seat_maps__goose_db_version",
			fileNames:            []string{"00001_create_items.sql", "00002_index_titles.sql"},
			versionsByFileNumber: map[int64]string{1: createItemsVersion, 2: indexTitlesVersion},
		},
		sdk.SQLite: {
			pluginID: "seat-maps", versionTable: "plugin_seat_maps__goose_db_version",
			fileNames:            []string{"00001_create_items.sql", "00002_index_titles.sql", "00003_create_tags.sql"},
			versionsByFileNumber: map[int64]string{1: createItemsVersion, 2: indexTitlesVersion, 3: createTagsVersion},
		},
	} {
		t.Run(string(engine), func(t *testing.T) {
			t.Parallel()

			site := newTestSite(engine, map[string][]string{"seat-maps": bothEngines})
			migrator := site.migratorOf(t, filesPlugin{idPlugin: "seat-maps", files: files})
			version, err := migrator.MigrationVersion()
			if err != nil {
				t.Fatalf("MigrationVersion: %v", err)
			}

			if err := migrator.Migrate(t.Context()); err != nil {
				t.Fatalf("Migrate: %v", err)
			}

			if !reflect.DeepEqual(site.runs, []runCall{wantRun}) {
				t.Errorf("Migrate ran %v, want %v once", site.runs, wantRun)
			}
			if line := runLineOf("seat-maps", version); !site.hasLogged(line) {
				t.Errorf("the log lacks %q:\n%s", line, site.logs.String())
			}
		})
	}
}

func TestMigrateEndsARunPastTheTimeout(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		runErr      error
		wantErrText string
	}{
		"with an error that names the deadline": {
			runErr: context.DeadlineExceeded, wantErrText: "context deadline exceeded",
		},
		"with an error that leaves the deadline out": {
			runErr:      sql.ErrTxDone,
			wantErrText: "context deadline exceeded: sql: transaction has already been committed or rolled back",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
			site.options.Timeout = time.Millisecond
			site.options.Run = func(ctx context.Context, _ MigrationRun) error {
				<-ctx.Done()
				return testCase.runErr
			}
			plugin := notesPlugin(map[string]string{"shared/00001_create_items.sql": createItemsSQL})

			err := site.migratorOf(t, plugin).Migrate(t.Context())

			if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, testCase.runErr) ||
				err.Error() != testCase.wantErrText {
				t.Errorf("Migrate error = %v, want %q, wrapping the deadline and the run's own error", err,
					testCase.wantErrText)
			}
			if site.hasLogged(`msg="plugin migrations ran"`) {
				t.Errorf("the log holds a run:\n%s", site.logs.String())
			}
		})
	}
}

func TestMigrateCountsTheWaitForTheLockTowardTheTimeoutOfTheRun(t *testing.T) {
	t.Parallel()

	site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
	var lockDeadline, runDeadline time.Time
	site.options.Lock = func(ctx context.Context) (func() error, error) {
		lockDeadline, _ = ctx.Deadline()
		return takeNoLock(ctx)
	}
	site.options.Run = func(ctx context.Context, _ MigrationRun) error {
		runDeadline, _ = ctx.Deadline()
		return nil
	}
	plugin := notesPlugin(map[string]string{"shared/00001_create_items.sql": createItemsSQL})

	if err := site.migratorOf(t, plugin).Migrate(t.Context()); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	if lockDeadline.IsZero() || !runDeadline.Equal(lockDeadline) {
		t.Errorf("the run ends at %v, want the deadline of the wait for the lock, %v", runDeadline, lockDeadline)
	}
}

func TestMigrateEndsARunWhenTheContextOfTheHostEnds(t *testing.T) {
	t.Parallel()

	site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
	hostCtx, endHostCtx := context.WithCancel(t.Context())
	defer endHostCtx()
	site.options.Run = func(runCtx context.Context, _ MigrationRun) error {
		endHostCtx()
		return runCtx.Err()
	}
	plugin := notesPlugin(map[string]string{"shared/00001_create_items.sql": createItemsSQL})

	err := site.migratorOf(t, plugin).Migrate(hostCtx)

	if !errors.Is(err, context.Canceled) {
		t.Errorf("Migrate error = %v, want %v since the context of the host ended during the run", err, context.Canceled)
	}
}

func TestMigratePausesAPluginWhoseRunFailsAndLeavesTheRecordOfItsLastAppliedFile(t *testing.T) {
	t.Parallel()

	site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
	site.options.Run = site.runFile1ThenFail
	plugin := notesPlugin(map[string]string{
		"shared/00001_create_items.sql": createItemsSQL, "shared/00002_index_titles.sql": indexTitlesSQL,
	})

	outcome := site.startEach(t, plugin)

	if len(outcome.Failed) != 1 || outcome.Failed[0].Step != pluginkit.StepMigrate ||
		outcome.Failed[0].Reason != errRunFailed.Error() {
		t.Errorf("StartEach failed %+v, want notes at migrate with %v alone", outcome.Failed, errRunFailed)
	}
	if got := site.notesVersionInStore(t); got != createItemsVersion {
		t.Errorf("the store holds %q, want the version of file 1, %q", got, createItemsVersion)
	}
	if site.hasLogged(`msg="plugin migrations ran"`) {
		t.Errorf("the log holds a run:\n%s", site.logs.String())
	}
}

func TestAHostRecordsTheVersionOfTheFilesAfterARunWithNothingLeftToApply(t *testing.T) {
	t.Parallel()

	site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
	site.recordNotesVersion(t, createItemsVersion)
	site.options.Run = func(context.Context, MigrationRun) error { return nil }
	plugin := notesPlugin(map[string]string{
		"shared/00001_create_items.sql": createItemsSQL, "shared/00002_index_titles.sql": indexTitlesSQL,
	})

	outcome := site.startEach(t, plugin)

	if len(outcome.Failed) != 0 || !slices.Equal(startedIDs(outcome), []string{"notes"}) {
		t.Errorf("StartEach started %v and failed %v, want notes started", startedIDs(outcome), outcome.Failed)
	}
	if got := site.notesVersionInStore(t); got != indexTitlesVersion {
		t.Errorf("the store holds %q, want the version of both files, %q", got, indexTitlesVersion)
	}
}

func TestMigrationVersionPausesAPluginWhoseFileChangedAfterAFailedRunAppliedIt(t *testing.T) {
	t.Parallel()

	site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
	site.options.Run = site.runFile1ThenFail
	failedOutcome := site.startEach(t, notesPlugin(map[string]string{
		"shared/00001_create_items.sql": createItemsSQL, "shared/00002_index_titles.sql": indexTitlesSQL,
	}))
	if len(failedOutcome.Failed) != 1 {
		t.Fatalf("the first StartEach failed %+v, want notes at migrate", failedOutcome.Failed)
	}
	site.options.Run = site.run

	outcome := site.startEach(t, notesPlugin(map[string]string{
		"shared/00001_create_items.sql": createTagsSQL, "shared/00002_index_titles.sql": indexTitlesSQL,
	}))

	wantReason := "the files numbered up to 1 changed after the site applied them, add each change as a new file " +
		"numbered above 1"
	if len(outcome.Failed) != 1 || outcome.Failed[0].Step != pluginkit.StepMigrate ||
		outcome.Failed[0].Reason != wantReason {
		t.Errorf("StartEach failed %+v, want notes at migrate with %q", outcome.Failed, wantReason)
	}
	if len(site.runs) != 1 {
		t.Errorf("the site ran %v, want the failed run alone", site.runs)
	}
}

func TestMigrateRejectsFilesThatDifferFromWhatAnotherServerAppliedFirst(t *testing.T) {
	t.Parallel()

	site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
	site.recordNotesVersion(t, createItemsVersion)
	site.options.Lock = (&testLock{store: site.store, otherServerVersion: indexTitlesVersion}).take
	plugin := notesPlugin(map[string]string{
		"shared/00001_create_items.sql": createItemsSQL,
		"shared/00002_create_tags.sql":  createTagsSQL,
		"shared/00003_index_titles.sql": indexTitlesSQL,
	})

	outcome := site.startEach(t, plugin, idPlugin("links"))

	wantReason := "the files numbered up to 2 changed after the site applied them, add each change as a new file " +
		"numbered above 2"
	if len(outcome.Failed) != 1 || outcome.Failed[0].Step != pluginkit.StepMigrate ||
		outcome.Failed[0].Reason != wantReason {
		t.Errorf("StartEach failed %+v, want notes at migrate with %q", outcome.Failed, wantReason)
	}
	if got := startedIDs(outcome); !slices.Equal(got, []string{"links"}) || len(site.runs) != 0 {
		t.Errorf("StartEach started %v and ran %v, want links started with no run", got, site.runs)
	}
	if got := site.notesVersionInStore(t); got != indexTitlesVersion {
		t.Errorf("the store holds %q, want the other server's version %q", got, indexTitlesVersion)
	}
}

func TestMigrateRunsNothingWhenAnotherServerAppliedTheSameFilesFirst(t *testing.T) {
	t.Parallel()

	site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
	site.options.Lock = (&testLock{store: site.store, otherServerVersion: indexTitlesVersion}).take
	plugin := notesPlugin(map[string]string{
		"shared/00001_create_items.sql": createItemsSQL, "shared/00002_index_titles.sql": indexTitlesSQL,
	})

	outcome := site.startEach(t, plugin)

	if len(outcome.Failed) != 0 || !slices.Equal(startedIDs(outcome), []string{"notes"}) || len(site.runs) != 0 {
		t.Errorf("StartEach started %v, failed %v and ran %v, want notes started with no run", startedIDs(outcome),
			outcome.Failed, site.runs)
	}
	if site.hasLogged(`msg="plugin migrations ran"`) {
		t.Errorf("the log holds a run:\n%s", site.logs.String())
	}
	if got := site.notesVersionInStore(t); got != indexTitlesVersion {
		t.Errorf("the store holds %q, want %q", got, indexTitlesVersion)
	}
}

func TestMigrateRunsNothingForOlderFilesWhenAnotherServerAppliedNewerOnesFirst(t *testing.T) {
	t.Parallel()

	site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
	site.options.Lock = (&testLock{store: site.store, otherServerVersion: indexTitlesVersion}).take
	plugin := notesPlugin(map[string]string{"shared/00001_create_items.sql": createItemsSQL})

	outcome := site.startEach(t, plugin)

	if len(outcome.Failed) != 0 || !slices.Equal(startedIDs(outcome), []string{"notes"}) || len(site.runs) != 0 {
		t.Errorf("StartEach started %v, failed %v and ran %v, want notes started with no run", startedIDs(outcome),
			outcome.Failed, site.runs)
	}
	wantLine := fmt.Sprintf("level=WARN msg=\"plugin migration files older than the recorded version\" "+
		"plugin=notes version=%s files_version=%s\n", indexTitlesVersion, createItemsVersion)
	if !site.hasLogged(wantLine) {
		t.Errorf("the log lacks %q:\n%s", wantLine, site.logs.String())
	}
	if got := site.notesVersionInStore(t); got != indexTitlesVersion {
		t.Errorf("the store holds %q, want the newer version %q", got, indexTitlesVersion)
	}
	checkVersionOf(t, site.options.Versions, "notes", indexTitlesVersion)
}

func TestMigrateRunsNothingWhenItCannotTakeTheLock(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		lock    Locker
		timeout time.Duration
		wantErr error
	}{
		"a lock that fails": {lock: (&testLock{takeErr: errLockUnreachable}).take, wantErr: errLockUnreachable},
		"a lock held past the timeout": {
			lock: waitForTheContextEnd, timeout: time.Millisecond, wantErr: context.DeadlineExceeded,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
			site.options.Lock = testCase.lock
			if testCase.timeout != 0 {
				site.options.Timeout = testCase.timeout
			}
			plugin := notesPlugin(map[string]string{"shared/00001_create_items.sql": createItemsSQL})

			err := site.migratorOf(t, plugin).Migrate(t.Context())

			wantErrText := "taking the plugin migration lock: " + testCase.wantErr.Error()
			if !errors.Is(err, testCase.wantErr) || err.Error() != wantErrText {
				t.Errorf("Migrate error = %v, want %q", err, wantErrText)
			}
			if len(site.runs) != 0 || site.notesVersionInStore(t) != "" {
				t.Errorf("Migrate ran %v and recorded %q, want no run and no record", site.runs, site.notesVersionInStore(t))
			}
		})
	}
}

func TestMigrateRunsNothingWhenItCannotReadTheRecordUnderTheLock(t *testing.T) {
	t.Parallel()

	site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
	lock := &testLock{store: site.store}
	site.options.Lock = lock.take
	site.options.Versions = NewRecordedVersions(storeFailingEachRead{MigrationStore: site.store})
	migrator, isAnswered := MigratorOf(site.options)(notesPlugin(map[string]string{
		"shared/00001_create_items.sql": createItemsSQL,
	}))
	if !isAnswered {
		t.Fatal("MigratorOf(notes) answered no migrator, want one")
	}

	err := migrator.Migrate(t.Context())

	wantErrText := "reading the recorded migration versions: the migration store is unreachable"
	if !errors.Is(err, errStoreUnreachable) || err.Error() != wantErrText {
		t.Errorf("Migrate error = %v, want %q", err, wantErrText)
	}
	if len(site.runs) != 0 || lock.unlockCount != 1 {
		t.Errorf("Migrate ran %v and unlocked %d times, want no run and one unlock", site.runs, lock.unlockCount)
	}
}

func TestMigrateRunsTheFilesBeforeItUnlocks(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		runnerOf    func(site *testSite) Runner
		wantErr     error
		wantVersion string
	}{
		"a run that works": {
			runnerOf: func(site *testSite) Runner { return site.run }, wantVersion: indexTitlesVersion,
		},
		"a run that fails after file 1": {
			runnerOf: func(site *testSite) Runner { return site.runFile1ThenFail },
			wantErr:  errRunFailed, wantVersion: createItemsVersion,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
			lock := &testLock{store: site.store}
			site.options.Lock = lock.take
			site.options.Run = testCase.runnerOf(site)
			plugin := notesPlugin(map[string]string{
				"shared/00001_create_items.sql": createItemsSQL, "shared/00002_index_titles.sql": indexTitlesSQL,
			})

			if err := site.migratorOf(t, plugin).Migrate(t.Context()); !errors.Is(err, testCase.wantErr) {
				t.Errorf("Migrate error = %v, want %v", err, testCase.wantErr)
			}
			if lock.unlockCount != 1 || lock.notesVersionAtUnlock != testCase.wantVersion {
				t.Errorf("Migrate unlocked %d times with %q recorded, want one unlock with %q recorded",
					lock.unlockCount, lock.notesVersionAtUnlock, testCase.wantVersion)
			}
		})
	}
}

func TestMigrateAddsAnUnlockErrorToItsError(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		runnerOf    func(site *testSite) Runner
		wantErrs    []error
		wantErrText string
	}{
		"a run that works": {
			runnerOf:    func(site *testSite) Runner { return site.run },
			wantErrs:    []error{errUnlockFailed},
			wantErrText: "releasing the plugin migration lock: the plugin migration lock did not release",
		},
		"a run that fails": {
			runnerOf: func(site *testSite) Runner { return site.runFile1ThenFail },
			wantErrs: []error{errRunFailed, errUnlockFailed},
			wantErrText: "partial migration error (type:sql,version:2)\n" +
				"releasing the plugin migration lock: the plugin migration lock did not release",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
			site.options.Lock = (&testLock{store: site.store, unlockErr: errUnlockFailed}).take
			site.options.Run = testCase.runnerOf(site)
			plugin := notesPlugin(map[string]string{
				"shared/00001_create_items.sql": createItemsSQL, "shared/00002_index_titles.sql": indexTitlesSQL,
			})

			err := site.migratorOf(t, plugin).Migrate(t.Context())

			for _, wantErr := range testCase.wantErrs {
				if !errors.Is(err, wantErr) {
					t.Errorf("Migrate error = %v, want it to hold %v", err, wantErr)
				}
			}
			if err == nil || err.Error() != testCase.wantErrText {
				t.Errorf("Migrate error = %v, want %q", err, testCase.wantErrText)
			}
		})
	}
}

func TestMigrateUnlocksAfterARunThatPanics(t *testing.T) {
	t.Parallel()

	site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
	lock := &testLock{store: site.store}
	site.options.Lock = lock.take
	site.options.Run = func(context.Context, MigrationRun) error {
		panic("the database connection dropped")
	}

	outcome := site.startEach(t, notesPlugin(map[string]string{"shared/00001_create_items.sql": createItemsSQL}))

	if len(outcome.Failed) != 1 || outcome.Failed[0].Step != pluginkit.StepMigrate || !outcome.Failed[0].Panicked {
		t.Errorf("StartEach failed %+v, want notes panicking at migrate", outcome.Failed)
	}
	if lock.unlockCount != 1 {
		t.Errorf("Migrate unlocked %d times, want once", lock.unlockCount)
	}
}
