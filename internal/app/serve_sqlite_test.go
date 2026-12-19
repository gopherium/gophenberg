// SPDX-License-Identifier: Apache-2.0

package app

import (
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gopherium/framework/gonsole"
	"github.com/gopherium/framework/gonsole/testkit"

	"github.com/gopherium/gophenberg/internal/updater"
	"github.com/gopherium/gophenberg/internal/version"
)

// sqliteSiteSettings returns the settings of a site on the SQLite file at path, cron through its address, checks off.
func sqliteSiteSettings(path string) map[string]string {
	return map[string]string{
		"GOPHENBERG_DATABASE_URL":   sqlitePrefix + path,
		"GOPHENBERG_CRON_ON_VISITS": "false",
		"GOPHENBERG_CRON_SECRET":    cronSecret,
		"GOPHENBERG_UPDATE_CHECKS":  "false",
	}
}

// seededSQLiteSettings returns the settings of a site on a new SQLite file that seed -yes filled with the demo data.
func seededSQLiteSettings(t *testing.T) map[string]string {
	t.Helper()
	settings := sqliteSiteSettings(emptySQLiteFile(t))
	seedResult := testkit.Run(t, Program(testkit.Getenv(settings), noPlugins), "", "seed", "-yes")
	if seedResult.Code != gonsole.ExitDone {
		t.Fatalf("seed -yes = %d with stderr %q, want 0", seedResult.Code, seedResult.Stderr)
	}
	return settings
}

// startSiteOverPlugins starts the site over plugins under settings, waits until it listens and stops it as t ends.
func startSiteOverPlugins(t *testing.T, settings map[string]string, plugins registrations) *backgroundSite {
	t.Helper()
	runningSite := startBackgroundSite(t, settings, binary{plugins: plugins, stamp: version.Stamp()})
	t.Cleanup(func() { exitCodeAfterStop(runningSite) })
	if err := awaitListening(runningSite); err != nil {
		t.Fatal(err)
	}
	return runningSite
}

// exitCodeAfterStop stops the site and returns the code its run exited with, keeping that code for a later stop.
func exitCodeAfterStop(runningSite *backgroundSite) int {
	runningSite.cancel()
	code := <-runningSite.done
	runningSite.done <- code
	return code
}

// sqliteBootWithGuard returns a start on the SQLite file at path whose boot guard counted a start on the install root.
func sqliteBootWithGuard(t *testing.T, path, root string) boot {
	t.Helper()
	env := settingsEnv(testkit.Getenv(map[string]string{installRootSetting: root}))
	installSettings, err := updater.SettingsFrom(env)
	if err != nil {
		t.Fatalf("reading the install settings: %v", err)
	}
	guard, err := updater.Start(installSettings, version.Version(), testLogger(io.Discard))
	if err != nil {
		t.Fatalf("Start() = %v, want the start counted", err)
	}
	return boot{
		settings: runConfig{databaseURL: sqlitePrefix + path, install: installSettings}, env: env, guard: guard,
		siteStores: site{sqliteDB: openSQLiteFile(t, path)}, logger: testLogger(io.Discard),
	}
}

func TestServeOnSQLiteStopsBeforeItMigratesWhenItCannotMarkTheDatabaseReached(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("running as root, which writes to a folder whatever its mode says")
	}
	sqliteBoot := sqliteBootWithGuard(t, emptySQLiteFile(t), switchedRoot(t, func(*updater.State) {}))
	stateFolder := filepath.Dir(updater.Layout{Root: sqliteBoot.settings.install.Root}.StateFile())
	if err := os.Chmod(stateFolder, 0o500); err != nil {
		t.Fatalf("locking %q: %v", stateFolder, err)
	}
	t.Cleanup(func() { _ = os.Chmod(stateFolder, 0o755) })

	err := sqliteBoot.reachDatabase(t.Context())

	if err == nil || !strings.Contains(err.Error(), "updater: write the update state") {
		t.Errorf("reachDatabase() = %v, want the mark it could not write", err)
	}
	if hasTable(t, sqliteBoot.siteStores.sqliteDB, "core_goose_db_version") {
		t.Error("the file holds the core schema after reachDatabase, want nothing migrated before the mark")
	}
}

func TestTheAdminOfASQLiteSiteUpdatesByHandWithNoUpdateJob(t *testing.T) {
	t.Parallel()

	path := emptySQLiteFile(t)
	sqliteBoot := boot{
		settings: runConfig{databaseURL: sqlitePrefix + path}, siteStores: site{sqliteDB: openSQLiteFile(t, path)},
		logger: testLogger(io.Discard),
	}

	updates := sqliteBoot.updatesFromAdmin(t.Context(), func(error) {}, settingsEnv(testkit.Getenv(nil)))

	hasUpdateJob := !reflect.DeepEqual(updates.job, updater.Job{})
	if updates.byHandReason != updater.SQLiteSite || hasUpdateJob {
		t.Errorf("updatesFromAdmin() on a SQLite site = by hand %q with an update job %t, want %s with none",
			updates.byHandReason, hasUpdateJob, updater.SQLiteSite)
	}
}

func TestServedPostsOnSQLiteAnswerAnAuthenticatedCaller(t *testing.T) {
	t.Parallel()

	runningSite := startSiteOverPlugins(t, seededSQLiteSettings(t), noPlugins)
	client := loggedInClient(t, runningSite.base)

	assertOK(t, client, runningSite.base+"/api/content?per_page=20&orderby=date&order=desc")
}

func TestServedPublicSiteOnSQLiteAnswersWithoutASession(t *testing.T) {
	t.Parallel()

	settings := seededSQLiteSettings(t)
	settings["GOPHENBERG_SITE_TITLE"] = "Maria's Journal"
	runningSite := startSiteOverPlugins(t, settings, noPlugins)

	body := getBody(t, runningSite.base+"/")

	if !strings.Contains(body, "Maria&#39;s Journal") {
		t.Errorf("body = %q, want the configured site title", body)
	}
	if !strings.Contains(body, "Welcome to Gophenberg") {
		t.Errorf("body = %q, want the seeded published post", body)
	}
}
