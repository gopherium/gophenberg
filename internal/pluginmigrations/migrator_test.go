// SPDX-License-Identifier: Apache-2.0

package pluginmigrations

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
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

// versionedMigrator is a migrator that reports the version of what it applies, as the host needs to skip it.
type versionedMigrator interface {
	pluginkit.Migrator
	pluginkit.MigrationVersioner
}

// runCall is one call of a test site's runner: the version table it named and the names at the root of its files.
type runCall struct {
	versionTable string
	names        []string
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

// run keeps the call and applies nothing.
func (s *testSite) run(_ context.Context, versionTable string, files fs.FS) (int64, error) {
	names, err := fs.Glob(files, "*.sql")
	s.runs = append(s.runs, runCall{versionTable: versionTable, names: names})
	return 0, err
}

// failingRun returns a runner that keeps each call as run does, then fails having applied up to highestAppliedNumber.
func (s *testSite) failingRun(highestAppliedNumber int64) Runner {
	return func(ctx context.Context, versionTable string, files fs.FS) (int64, error) {
		if _, err := s.run(ctx, versionTable, files); err != nil {
			return 0, err
		}
		return highestAppliedNumber, errRunFailed
	}
}

// storeFailingEachRecord is a migration store in memory whose every Record fails.
type storeFailingEachRecord struct{ *migrationstoretest.Memory }

// Record answers errStoreUnreachable and records nothing.
func (storeFailingEachRecord) Record(context.Context, string, string) error {
	return errStoreUnreachable
}

// contextCheckingStore is a migration store in memory that rejects a record under a context that ended.
type contextCheckingStore struct{ *migrationstoretest.Memory }

// Record keeps version as the one the plugin id has now applied, unless ctx ended.
func (s contextCheckingStore) Record(ctx context.Context, id, version string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.Memory.Record(ctx, id, version)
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

	for name, tc := range map[string]struct {
		plugin  pluginkit.Plugin
		engine  sdk.Engine
		engines []string
		want    string
	}{
		"no tables and the other engine on PostgreSQL": {
			plugin: idPlugin("notes"), engine: sdk.Postgres, engines: []string{"sqlite"},
			want: "lists the engines sqlite, but this site runs on postgres",
		},
		"no tables and the other engine on SQLite": {
			plugin: idPlugin("notes"), engine: sdk.SQLite, engines: []string{"postgres"},
			want: "lists the engines postgres, but this site runs on sqlite",
		},
		"no tables and two engines the site does not run on": {
			plugin: idPlugin("notes"), engine: sdk.Postgres, engines: []string{"mysql", "sqlite"},
			want: "lists the engines mysql and sqlite, but this site runs on postgres",
		},
		"shared migration files and the other engine": {
			plugin: notesPlugin(map[string]string{"shared/00001_create_items.sql": createItemsSQL}),
			engine: sdk.Postgres, engines: []string{"sqlite"},
			want: "lists the engines sqlite, but this site runs on postgres",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			site := newTestSite(tc.engine, map[string][]string{"notes": tc.engines})
			version, err := site.migratorOf(t, tc.plugin).MigrationVersion()
			if err == nil || err.Error() != tc.want || version != "" {
				t.Errorf("MigrationVersion = %q, %v, want the error %q", version, err, tc.want)
			}
		})
	}
}

func TestMigratorOfRejectsWhatTheMigrationRulesReject(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		plugin  pluginkit.Plugin
		engines []string
		want    string
	}{
		"a Migrate method": {
			plugin: migrateMethodPlugin{idPlugin: "notes"}, engines: bothEngines,
			want: "has a Migrate method, ship migration files instead",
		},
		"migration files and no engines": {
			plugin: notesPlugin(map[string]string{"shared/00001_create_items.sql": createItemsSQL}),
			want:   "lists no engines, but a plugin with migration files must list each engine it runs on",
		},
		"a Migrate method and only the other engine": {
			plugin: migrateMethodPlugin{idPlugin: "notes"}, engines: []string{"sqlite"},
			want: "has a Migrate method, ship migration files instead\n" +
				"lists the engines sqlite, but this site runs on postgres",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			site := newTestSite(sdk.Postgres, map[string][]string{"notes": tc.engines})
			version, err := site.migratorOf(t, tc.plugin).MigrationVersion()
			if err == nil || err.Error() != tc.want || version != "" {
				t.Errorf("MigrationVersion = %q, %v, want the error %q", version, err, tc.want)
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
	for name, tc := range map[string]struct {
		files fs.FS
		want  string
	}{
		"a folder it cannot list": {
			files: unreadableFiles{FS: files, unreadablePath: "migrations/shared"},
			want:  "reading the folder migrations/shared: open migrations/shared: permission denied",
		},
		"a file it cannot read": {
			files: unreadableFiles{FS: files, unreadablePath: "migrations/shared/00001_create_items.sql"},
			want:  "reading 00001_create_items.sql: open migrations/shared/00001_create_items.sql: permission denied",
		},
		"a name with no number": {
			files: pluginFiles(map[string]string{"shared/create_items.sql": createItemsSQL}),
			want:  "create_items.sql does not start with a migration number",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, _, err := engineFilesOf(filesPlugin{idPlugin: "notes", files: tc.files}, sdk.Postgres)
			if err == nil || err.Error() != tc.want {
				t.Errorf("engineFilesOf error = %v, want %q", err, tc.want)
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

	for name, tc := range map[string]struct {
		appliedFiles, shippedFiles map[string]string
		want                       string
	}{
		"the text of an applied file": {
			appliedFiles: map[string]string{"shared/00001_create_items.sql": createItemsSQL},
			shippedFiles: map[string]string{"shared/00001_create_items.sql": createItemsSQL + "\n"},
			want: "the files numbered up to 1 changed after the site applied them, add each change as a new file " +
				"numbered above 1",
		},
		"the text of an applied file, with a new file after it": {
			appliedFiles: map[string]string{"shared/00001_create_items.sql": createItemsSQL},
			shippedFiles: map[string]string{
				"shared/00001_create_items.sql": createTagsSQL, "shared/00002_index_titles.sql": indexTitlesSQL,
			},
			want: "the files numbered up to 1 changed after the site applied them, add each change as a new file " +
				"numbered above 1",
		},
		"an applied file left out": {
			appliedFiles: map[string]string{
				"shared/00001_create_items.sql": createItemsSQL, "shared/00002_index_titles.sql": indexTitlesSQL,
			},
			shippedFiles: map[string]string{
				"shared/00001_create_items.sql": createItemsSQL, "shared/00003_create_tags.sql": createTagsSQL,
			},
			want: "the files numbered up to 2 changed after the site applied them, add each change as a new file " +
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
			want: "the files numbered up to 3 changed after the site applied them, add each change as a new file " +
				"numbered above 3",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			engines := map[string][]string{"notes": bothEngines}
			appliedVersion := newTestSite(sdk.Postgres, engines).migrationVersionOf(t, notesPlugin(tc.appliedFiles))
			site := newTestSite(sdk.Postgres, engines)
			site.recordNotesVersion(t, appliedVersion)

			outcome := site.startEach(t, notesPlugin(tc.shippedFiles), idPlugin("links"))

			if len(outcome.Failed) != 1 || outcome.Failed[0].Step != pluginkit.StepMigrate ||
				outcome.Failed[0].Reason != tc.want {
				t.Errorf("StartEach failed %+v, want notes at migrate with %q", outcome.Failed, tc.want)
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
	for engine, wantNames := range map[sdk.Engine][]string{
		sdk.Postgres: {"00001_create_items.sql", "00002_index_titles.sql"},
		sdk.SQLite:   {"00001_create_items.sql", "00002_index_titles.sql", "00003_create_tags.sql"},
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

			want := []runCall{{versionTable: "plugin_seat_maps__goose_db_version", names: wantNames}}
			if !slices.EqualFunc(site.runs, want, func(a, b runCall) bool {
				return a.versionTable == b.versionTable && slices.Equal(a.names, b.names)
			}) {
				t.Errorf("Migrate ran %v, want %v", site.runs, want)
			}
			if line := runLineOf("seat-maps", version); !site.hasLogged(line) {
				t.Errorf("the log lacks %q:\n%s", line, site.logs.String())
			}
		})
	}
}

func TestMigrateEndsARunPastTheTimeoutAndRecordsTheFilesItApplied(t *testing.T) {
	t.Parallel()

	site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
	site.options.Timeout = time.Millisecond
	site.options.Run = func(ctx context.Context, _ string, _ fs.FS) (int64, error) {
		<-ctx.Done()
		return 1, ctx.Err()
	}
	plugin := notesPlugin(map[string]string{
		"shared/00001_create_items.sql": createItemsSQL, "shared/00002_index_titles.sql": indexTitlesSQL,
	})

	err := site.migratorOf(t, plugin).Migrate(t.Context())

	if !errors.Is(err, context.DeadlineExceeded) || err.Error() != context.DeadlineExceeded.Error() {
		t.Errorf("Migrate error = %v, want %v alone", err, context.DeadlineExceeded)
	}
	if got := site.notesVersionInStore(t); got != createItemsVersion {
		t.Errorf("the store holds %q, want the version of file 1, %q", got, createItemsVersion)
	}
	if site.hasLogged(`msg="plugin migrations ran"`) {
		t.Errorf("the log holds a run:\n%s", site.logs.String())
	}
}

func TestMigrateRecordsTheFilesARunAppliedBeforeTheSiteStopped(t *testing.T) {
	t.Parallel()

	site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
	site.options.Versions = NewRecordedVersions(contextCheckingStore{Memory: site.store})
	siteCtx, stopSite := context.WithCancel(t.Context())
	site.options.Run = func(context.Context, string, fs.FS) (int64, error) {
		stopSite()
		return 1, context.Canceled
	}
	plugin := notesPlugin(map[string]string{
		"shared/00001_create_items.sql": createItemsSQL, "shared/00002_index_titles.sql": indexTitlesSQL,
	})

	err := site.migratorOf(t, plugin).Migrate(siteCtx)

	if !errors.Is(err, context.Canceled) || err.Error() != context.Canceled.Error() {
		t.Errorf("Migrate error = %v, want %v alone", err, context.Canceled)
	}
	if got := site.notesVersionInStore(t); got != createItemsVersion {
		t.Errorf("the store holds %q, want the version of file 1, %q", got, createItemsVersion)
	}
}

func TestMigratePausesAPluginWhoseRunFailsAndRecordsTheFilesItApplied(t *testing.T) {
	t.Parallel()

	plugin := notesPlugin(map[string]string{
		"shared/00001_create_items.sql": createItemsSQL,
		"shared/00002_index_titles.sql": indexTitlesSQL,
		"shared/00003_create_tags.sql":  createTagsSQL,
	})
	for name, tc := range map[string]struct {
		recordText           string
		highestAppliedNumber int64
		want                 string
	}{
		"no record and no file applied": {},
		"no record and file 1 applied":  {highestAppliedNumber: 1, want: createItemsVersion},
		"a record no version writes and file 1 applied": {
			recordText: "a version from another program", highestAppliedNumber: 1, want: createItemsVersion,
		},
		"a record of the files up to 2 with its hash in capitals and file 1 applied": {
			recordText: strings.ToUpper(indexTitlesVersion), highestAppliedNumber: 1, want: createItemsVersion,
		},
		"a record of file 1 and no file applied": {recordText: createItemsVersion, want: createItemsVersion},
		"a record of file 1 and file 2 applied": {
			recordText: createItemsVersion, highestAppliedNumber: 2, want: indexTitlesVersion,
		},
		"a record of the files up to 2 and file 1 applied": {
			recordText: indexTitlesVersion, highestAppliedNumber: 1, want: indexTitlesVersion,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
			if tc.recordText != "" {
				site.recordNotesVersion(t, tc.recordText)
			}
			site.options.Run = site.failingRun(tc.highestAppliedNumber)

			outcome := site.startEach(t, plugin)

			if len(outcome.Failed) != 1 || outcome.Failed[0].Step != pluginkit.StepMigrate ||
				outcome.Failed[0].Reason != errRunFailed.Error() {
				t.Errorf("StartEach failed %+v, want notes at migrate with %v alone", outcome.Failed, errRunFailed)
			}
			if got := site.notesVersionInStore(t); got != tc.want {
				t.Errorf("the store holds %q, want %q", got, tc.want)
			}
			if site.hasLogged(`msg="plugin migrations ran"`) {
				t.Errorf("the log holds a run:\n%s", site.logs.String())
			}
		})
	}
}

func TestMigrationVersionPausesAPluginWhoseFileChangedAfterAFailedRunAppliedIt(t *testing.T) {
	t.Parallel()

	site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
	site.options.Run = site.failingRun(1)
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

	want := "the files numbered up to 1 changed after the site applied them, add each change as a new file numbered " +
		"above 1"
	if len(outcome.Failed) != 1 || outcome.Failed[0].Step != pluginkit.StepMigrate || outcome.Failed[0].Reason != want {
		t.Errorf("StartEach failed %+v, want notes at migrate with %q", outcome.Failed, want)
	}
	if len(site.runs) != 1 {
		t.Errorf("the site ran %v, want the failed run alone", site.runs)
	}
}

func TestMigrateAddsARejectedRecordOfTheFilesAFailedRunAppliedToItsError(t *testing.T) {
	t.Parallel()

	site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
	site.options.Versions = NewRecordedVersions(storeFailingEachRecord{Memory: site.store})
	site.options.Run = site.failingRun(1)
	plugin := notesPlugin(map[string]string{
		"shared/00001_create_items.sql": createItemsSQL, "shared/00002_index_titles.sql": indexTitlesSQL,
	})

	err := site.migratorOf(t, plugin).Migrate(t.Context())

	want := "partial migration error (type:sql,version:2)\n" +
		"recording the version of the files the failed run applied: the migration store is unreachable"
	if !errors.Is(err, errRunFailed) || !errors.Is(err, errStoreUnreachable) || err.Error() != want {
		t.Errorf("Migrate error = %v, want %q", err, want)
	}
}

func TestMigrateLeavesARejectedRecordOfTheFilesARunAppliedToTheHost(t *testing.T) {
	t.Parallel()

	site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
	site.options.Versions = NewRecordedVersions(storeFailingEachRecord{Memory: site.store})
	plugin := notesPlugin(map[string]string{"shared/00001_create_items.sql": createItemsSQL})

	err := site.migratorOf(t, plugin).Migrate(t.Context())

	if err != nil {
		t.Errorf("Migrate error = %v, want nil so the host records the version again and starts the plugin", err)
	}
	if !site.hasLogged(`msg="plugin migrations ran" plugin=notes`) {
		t.Errorf("the log holds no run of notes:\n%s", site.logs.String())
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

	want := "the files numbered up to 2 changed after the site applied them, add each change as a new file numbered " +
		"above 2"
	if len(outcome.Failed) != 1 || outcome.Failed[0].Step != pluginkit.StepMigrate || outcome.Failed[0].Reason != want {
		t.Errorf("StartEach failed %+v, want notes at migrate with %q", outcome.Failed, want)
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
	site.options.Versions = NewRecordedVersions(higherVersionKeepingStore{Memory: site.store})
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

	for name, tc := range map[string]struct {
		lock    Locker
		timeout time.Duration
		want    error
	}{
		"a lock that fails": {lock: (&testLock{takeErr: errLockUnreachable}).take, want: errLockUnreachable},
		"a lock held past the timeout": {
			lock: waitForTheContextEnd, timeout: time.Millisecond, want: context.DeadlineExceeded,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
			site.options.Lock = tc.lock
			if tc.timeout != 0 {
				site.options.Timeout = tc.timeout
			}
			plugin := notesPlugin(map[string]string{"shared/00001_create_items.sql": createItemsSQL})

			err := site.migratorOf(t, plugin).Migrate(t.Context())

			want := "taking the plugin migration lock: " + tc.want.Error()
			if !errors.Is(err, tc.want) || err.Error() != want {
				t.Errorf("Migrate error = %v, want %q", err, want)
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
	site.options.Versions = NewRecordedVersions(unreachableStore{})
	migrator, isAnswered := MigratorOf(site.options)(notesPlugin(map[string]string{
		"shared/00001_create_items.sql": createItemsSQL,
	}))
	if !isAnswered {
		t.Fatal("MigratorOf(notes) answered no migrator, want one")
	}

	err := migrator.Migrate(t.Context())

	want := "reading the recorded migration versions: the migration store is unreachable"
	if !errors.Is(err, errStoreUnreachable) || err.Error() != want {
		t.Errorf("Migrate error = %v, want %q", err, want)
	}
	if len(site.runs) != 0 || lock.unlockCount != 1 {
		t.Errorf("Migrate ran %v and unlocked %d times, want no run and one unlock", site.runs, lock.unlockCount)
	}
}

func TestMigrateRecordsWhatTheRunAppliedBeforeItUnlocks(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		run     func(site *testSite) Runner
		wantErr error
		want    string
	}{
		"a run that works": {run: func(site *testSite) Runner { return site.run }, want: indexTitlesVersion},
		"a run that fails after file 1": {
			run: func(site *testSite) Runner { return site.failingRun(1) }, wantErr: errRunFailed, want: createItemsVersion,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
			lock := &testLock{store: site.store}
			site.options.Lock = lock.take
			site.options.Run = tc.run(site)
			plugin := notesPlugin(map[string]string{
				"shared/00001_create_items.sql": createItemsSQL, "shared/00002_index_titles.sql": indexTitlesSQL,
			})

			if err := site.migratorOf(t, plugin).Migrate(t.Context()); !errors.Is(err, tc.wantErr) {
				t.Errorf("Migrate error = %v, want %v", err, tc.wantErr)
			}
			if lock.unlockCount != 1 || lock.notesVersionAtUnlock != tc.want {
				t.Errorf("Migrate unlocked %d times with %q recorded, want one unlock with %q recorded",
					lock.unlockCount, lock.notesVersionAtUnlock, tc.want)
			}
		})
	}
}

func TestMigrateAddsAnUnlockErrorToItsError(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		run      func(site *testSite) Runner
		wantErrs []error
		want     string
	}{
		"a run that works": {
			run:      func(site *testSite) Runner { return site.run },
			wantErrs: []error{errUnlockFailed},
			want:     "releasing the plugin migration lock: the plugin migration lock did not release",
		},
		"a run that fails": {
			run:      func(site *testSite) Runner { return site.failingRun(1) },
			wantErrs: []error{errRunFailed, errUnlockFailed},
			want: "partial migration error (type:sql,version:2)\n" +
				"releasing the plugin migration lock: the plugin migration lock did not release",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
			site.options.Lock = (&testLock{store: site.store, unlockErr: errUnlockFailed}).take
			site.options.Run = tc.run(site)
			plugin := notesPlugin(map[string]string{
				"shared/00001_create_items.sql": createItemsSQL, "shared/00002_index_titles.sql": indexTitlesSQL,
			})

			err := site.migratorOf(t, plugin).Migrate(t.Context())

			for _, wantErr := range tc.wantErrs {
				if !errors.Is(err, wantErr) {
					t.Errorf("Migrate error = %v, want it to hold %v", err, wantErr)
				}
			}
			if err == nil || err.Error() != tc.want {
				t.Errorf("Migrate error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestMigrateUnlocksAfterARunThatPanics(t *testing.T) {
	t.Parallel()

	site := newTestSite(sdk.Postgres, map[string][]string{"notes": bothEngines})
	lock := &testLock{store: site.store}
	site.options.Lock = lock.take
	site.options.Run = func(context.Context, string, fs.FS) (int64, error) {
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
