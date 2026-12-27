// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gopherium/framework/gonsole/testkit"

	"github.com/gopherium/gophenberg/internal/cron"
	"github.com/gopherium/gophenberg/internal/cron/crontest"
	"github.com/gopherium/gophenberg/internal/server"
	"github.com/gopherium/gophenberg/internal/sqlite"
	"github.com/gopherium/gophenberg/internal/update"
	"github.com/gopherium/gophenberg/internal/updater"
	"github.com/gopherium/gophenberg/internal/version"
)

// errMajor is the failure a stubbed read of the server's major answers with.
var errMajor = errors.New("major failure")

// heldSettings is a site setting store in memory.
type heldSettings struct {
	mu     sync.Mutex
	values map[string]string
}

// Lookup returns the value stored under key and whether the key is set at all.
func (h *heldSettings) Lookup(_ context.Context, key string) (string, bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	value, found := h.values[key]
	return value, found, nil
}

// Save stores every given value.
func (h *heldSettings) Save(_ context.Context, values map[string]string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	maps.Copy(h.values, values)
	return nil
}

// Update stores what change makes of the values held under keys, as one write.
func (h *heldSettings) Update(
	_ context.Context, keys []string, change func(held map[string]string) (map[string]string, error),
) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	held := map[string]string{}
	for _, key := range keys {
		if value, found := h.values[key]; found {
			held[key] = value
		}
	}
	values, err := change(held)
	maps.Copy(h.values, values)
	return err
}

// updatesAt returns the update settings for the site, and the store a check keeps its state in.
func updatesAt(t *testing.T, site *updateSite) (updateSettings, *heldSettings) {
	t.Helper()
	settings, err := updateSettingsFrom(settingsEnv(testkit.Getenv(map[string]string{
		"GOPHENBERG_UPDATE_URL": site.address, "GOPHENBERG_TRUSTED_KEYS": site.trustedRoots(),
	})))
	if err != nil {
		t.Fatalf("updateSettingsFrom() error = %v, want nil", err)
	}
	return settings, &heldSettings{values: map[string]string{}}
}

// offeringSite returns an update site whose stable index offers 99.0.0, signed by both roots.
func offeringSite(t *testing.T) *updateSite {
	t.Helper()
	return newOfferingSite(t, "99.0.0", "99.0.0")
}

// major returns a read of the server's major that answers major and err.
func major(major int, err error) func(context.Context) (int, error) {
	return func(context.Context) (int, error) {
		return major, err
	}
}

func TestUpdateSettingsFallBackToTheOfficialSite(t *testing.T) {
	t.Parallel()

	settings, err := updateSettingsFrom(settingsEnv(testkit.Getenv(nil)))

	if err != nil || settings.address.String() != update.DefaultAddress || settings.channel != "stable" ||
		len(settings.roots) != 2 || !settings.checks {
		t.Fatalf("updateSettingsFrom() = %+v, %v, want the official site, stable, its two roots and checks on",
			settings, err)
	}
	if settings.every != 12*time.Hour || settings.screenAge != time.Minute || settings.timeout != 30*time.Second {
		t.Errorf("updateSettingsFrom() times = %v, %v and %v, want 12h, 1m and 30s", settings.every,
			settings.screenAge, settings.timeout)
	}
}

func TestUpdateSettingsTrustMoreRootsOnlyBesideAnotherSite(t *testing.T) {
	t.Parallel()

	site := newUpdateSite(t)
	settings, err := updateSettingsFrom(settingsEnv(testkit.Getenv(map[string]string{
		"GOPHENBERG_UPDATE_URL": "https://mirror.example.com", "GOPHENBERG_TRUSTED_KEYS": site.trustedRoots(),
		"GOPHENBERG_UPDATE_CHANNEL": "beta", "GOPHENBERG_UPDATE_CHECKS": "false",
	})))

	if err != nil || len(settings.roots) != 4 || settings.channel != "beta" || settings.checks {
		t.Errorf("updateSettingsFrom() = %+v, %v, want the built-in roots and the two trusted ones, beta, checks off",
			settings, err)
	}
}

func TestUpdateSettingsRefuseWhatTheyCannotUse(t *testing.T) {
	t.Parallel()

	site := newUpdateSite(t)
	for name, tc := range map[string]struct {
		env  map[string]string
		want string
	}{
		"plain HTTP to another host": {map[string]string{"GOPHENBERG_UPDATE_URL": "http://mirror.example.com"},
			"GOPHENBERG_UPDATE_URL"},
		"trusted roots beside the official site": {map[string]string{"GOPHENBERG_TRUSTED_KEYS": site.trustedRoots()},
			"GOPHENBERG_TRUSTED_KEYS"},
		"a trusted root that is no P-256 key": {map[string]string{
			"GOPHENBERG_UPDATE_URL": "https://mirror.example.com", "GOPHENBERG_TRUSTED_KEYS": "z6Mk"},
			"GOPHENBERG_TRUSTED_KEYS"},
		"a channel that climbs out": {map[string]string{"GOPHENBERG_UPDATE_CHANNEL": "../beta"},
			"GOPHENBERG_UPDATE_CHANNEL"},
		"a channel in capitals":     {map[string]string{"GOPHENBERG_UPDATE_CHANNEL": "Stable"}, "GOPHENBERG_UPDATE_CHANNEL"},
		"an interval of zero":       {map[string]string{"GOPHENBERG_UPDATE_CHECK_INTERVAL": "0s"}, "UPDATE_CHECK_INTERVAL"},
		"a screen age in words":     {map[string]string{"GOPHENBERG_UPDATES_SCREEN_CHECK_AGE": "soon"}, "SCREEN_CHECK_AGE"},
		"a negative timeout":        {map[string]string{"GOPHENBERG_UPDATE_TIMEOUT": "-1s"}, "GOPHENBERG_UPDATE_TIMEOUT"},
		"checks neither on nor off": {map[string]string{"GOPHENBERG_UPDATE_CHECKS": "maybe"}, "GOPHENBERG_UPDATE_CHECKS"},
		"a progress interval of zero": {map[string]string{"GOPHENBERG_UPDATES_SCREEN_PROGRESS_INTERVAL": "0s"},
			"GOPHENBERG_UPDATES_SCREEN_PROGRESS_INTERVAL"},
		"a progress interval under a millisecond": {
			map[string]string{"GOPHENBERG_UPDATES_SCREEN_PROGRESS_INTERVAL": "1500us"}, "whole number of milliseconds"},
		"a restart wait no browser timer holds": {
			map[string]string{"GOPHENBERG_UPDATES_SCREEN_RESTART_WAIT": "2147483648ms"},
			"GOPHENBERG_UPDATES_SCREEN_RESTART_WAIT"},
	} {
		_, err := updateSettingsFrom(settingsEnv(testkit.Getenv(tc.env)))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("updateSettingsFrom() with %s = %v, want a refusal naming %s", name, err, tc.want)
		}
	}
}

func TestUpdateSettingsTellTheUpdatesScreenHowOftenToAskAndHowLongToWait(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		env  map[string]string
		want server.UpdatesScreen
	}{
		"by default": {nil, server.UpdatesScreen{ProgressInterval: 2 * time.Second, RestartWait: 5 * time.Minute}},
		"once set": {map[string]string{
			"GOPHENBERG_UPDATES_SCREEN_PROGRESS_INTERVAL": "500ms", "GOPHENBERG_UPDATES_SCREEN_RESTART_WAIT": "90s",
		}, server.UpdatesScreen{ProgressInterval: 500 * time.Millisecond, RestartWait: 90 * time.Second}},
	} {
		settings, err := updateSettingsFrom(settingsEnv(testkit.Getenv(tc.env)))

		if err != nil || settings.screen != tc.want {
			t.Errorf("updateSettingsFrom() %s tells the Updates screen %+v, %v, want %+v", name, settings.screen, err,
				tc.want)
		}
	}
}

func TestLoadRunConfigRefusesUpdateSettingsItCannotUse(t *testing.T) {
	t.Parallel()

	_, err := loadRunConfig(testkit.Getenv(map[string]string{
		"GOPHENBERG_DATABASE_URL": unreachableDatabaseURL, "GOPHENBERG_UPDATE_CHANNEL": "../beta",
	}))

	if err == nil || !strings.Contains(err.Error(), "GOPHENBERG_UPDATE_CHANNEL") {
		t.Errorf("loadRunConfig() = %v, want the update channel refused", err)
	}
}

func TestUpdateJobsHoldTheCheckOnlyWhileChecksAreOn(t *testing.T) {
	t.Parallel()

	updates := siteUpdates{store: &heldSettings{values: map[string]string{}}, postgresMajor: major(18, nil)}
	jobsWithChecksOn := updateJobs(updateSettings{checks: true, every: time.Hour}, updates)
	jobsWithChecksOff := updateJobs(updateSettings{every: time.Hour}, updates)

	if len(jobsWithChecksOn) != 1 || jobsWithChecksOn[0].Name != updateCheckJob ||
		jobsWithChecksOn[0].Every != time.Hour || len(jobsWithChecksOff) != 0 {
		t.Errorf("updateJobs() = %+v on and %+v off, want the hourly check alone, then nothing", jobsWithChecksOn,
			jobsWithChecksOff)
	}
}

func TestTheUpdateJobStoresWhatTheSiteOffers(t *testing.T) {
	t.Parallel()

	settings, store := updatesAt(t, offeringSite(t))
	settings.checks, settings.every = true, time.Hour
	job := updateJobs(settings, siteUpdates{settings: settings, store: store, postgresMajor: major(18, nil)})[0]

	if err := job.Run(t.Context(), time.Now()); err != nil {
		t.Fatalf("the update job = %v, want nil", err)
	}
	result, err := update.ResultOf(t.Context(), store)
	if err != nil || result.Offer == nil || result.Offer.Version != "99.0.0" {
		t.Errorf("the stored result = %+v, %v, want 99.0.0 offered", result, err)
	}
}

func TestSiteUpdatesRunAndAnswerTheChecks(t *testing.T) {
	t.Parallel()

	settings, store := updatesAt(t, offeringSite(t))
	updates := siteUpdates{settings: settings, store: store, postgresMajor: major(14, nil)}

	checkResult, err := updates.Check(t.Context())
	if err != nil || checkResult.Offer == nil || !checkResult.Offer.NeedsPostgreSQL {
		t.Fatalf("Check() = %+v, %v, want 99.0.0 offered, needing a newer PostgreSQL than 14", checkResult, err)
	}
	storedResult, err := updates.Result(t.Context())
	if err != nil || storedResult.Offer == nil || storedResult.Offer.Version != "99.0.0" {
		t.Errorf("Result() = %+v, %v, want the result Check stored", storedResult, err)
	}
}

func TestSiteUpdatesReportAMajorTheyCannotRead(t *testing.T) {
	t.Parallel()

	settings, store := updatesAt(t, offeringSite(t))
	updates := siteUpdates{settings: settings, store: store, postgresMajor: major(0, errMajor)}

	if result, err := updates.Check(t.Context()); !errors.Is(err, errMajor) || result.FailedAt != nil {
		t.Errorf("Check() = %+v, %v, want the failure to read the major and nothing stored", result, err)
	}
}

// errSettings is the failure a site setting store that cannot be read answers with.
var errSettings = errors.New("setting store failure")

// unreadSettings is a site setting store that cannot be read.
type unreadSettings struct {
	heldSettings
}

// Lookup answers errSettings.
func (*unreadSettings) Lookup(context.Context, string) (string, bool, error) {
	return "", false, errSettings
}

// unreadSlots is a cron store whose slots cannot be read.
type unreadSlots struct {
	cron.Store
}

// Slots answers errSettings.
func (unreadSlots) Slots(context.Context) ([]cron.Slot, error) {
	return nil, errSettings
}

// installAt returns the settings of a server install whose install root is root, empty for none.
func installAt(t *testing.T, root string) updater.Settings {
	t.Helper()
	settings, err := updater.SettingsFrom(settingsEnv(testkit.Getenv(map[string]string{installRootSetting: root})))
	if err != nil {
		t.Fatalf("updater.SettingsFrom() = %v, want nil", err)
	}
	return settings
}

// cronStoreAfterRun returns a cron store holding the job called name, whose last run ended with outcome.
func cronStoreAfterRun(t *testing.T, name string, outcome cron.Outcome) cron.Store {
	t.Helper()
	store := crontest.NewMemoryStore()
	lease, isTaken, err := store.Take(t.Context(), cron.Lease{
		Name: name, Token: "the last run", Taken: outcome.Finished, Until: outcome.Finished.Add(time.Minute),
	})
	if err != nil || !isTaken {
		t.Fatalf("Take() = %v, %v, want the cron job %s taken", isTaken, err, name)
	}
	if err := store.Settle(t.Context(), lease, outcome); err != nil {
		t.Fatalf("Settle() = %v, want nil", err)
	}
	return store
}

// cronStoreAfterCheck returns a cron store holding the check job, due next at nextCheck.
func cronStoreAfterCheck(t *testing.T, nextCheck time.Time) cron.Store {
	t.Helper()
	return cronStoreAfterRun(t, updateCheckJob, cron.Outcome{NextRun: nextCheck, Finished: nextCheck.Add(-time.Hour)})
}

// officialUpdates returns the updates of an official build on a new install root, checking every 12 hours.
func officialUpdates(t *testing.T) siteUpdates {
	t.Helper()
	settings, store := updatesAt(t, offeringSite(t))
	settings.checks, settings.every = true, 12*time.Hour
	return siteUpdates{
		settings: settings, store: store, postgresMajor: major(18, nil), install: installAt(t, t.TempDir()),
		stamp: officialStamp, cronStore: crontest.NewMemoryStore(), isUpdateRunning: updateRunningCheck(&adminUpdates{}, nil),
	}
}

func TestSiteUpdatesOverviewNamesWhatTheChecksStoredBesideThisBinaryAndItsInstall(t *testing.T) {
	t.Parallel()

	updates := officialUpdates(t)
	nextCheck := time.Now().Add(11 * time.Hour).UTC().Truncate(time.Second)
	updates.cronStore = cronStoreAfterCheck(t, nextCheck)
	if _, err := updates.Check(t.Context()); err != nil {
		t.Fatalf("Check() = %v, want nil", err)
	}

	overview, err := updates.Overview(t.Context())

	if err != nil || overview.Offer == nil || overview.Offer.Version != "99.0.0" {
		t.Fatalf("Overview() = %+v, %v, want 99.0.0 offered", overview, err)
	}
	want := updater.Overview{Refused: []string{}, Backups: updater.BackupCount{Limit: 3}}
	if overview.Running != version.Version() || !overview.CanUpdate || overview.CannotUpdate != "" ||
		!reflect.DeepEqual(overview.Overview, want) {
		t.Errorf("Overview() = %+v, want %s running, able to update itself and %+v", overview, version.Version(), want)
	}
	if overview.NextCheck == nil || !overview.NextCheck.Equal(nextCheck) {
		t.Errorf("Overview() names the next check %v, want %v", overview.NextCheck, nextCheck)
	}
}

func TestSiteUpdatesOverviewNamesThePostgreSQLMajorThatRunsAndNoneOnSQLite(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		postgresMajor func(context.Context) (int, error)
		want          int
	}{
		"a PostgreSQL 15 server": {postgresMajor: major(15, nil), want: 15},
		"a PostgreSQL 17 server": {postgresMajor: major(17, nil), want: 17},
		"a site on SQLite":       {postgresMajor: noMajor},
	} {
		updates := officialUpdates(t)
		updates.postgresMajor = testCase.postgresMajor

		overview, err := updates.Overview(t.Context())

		if err != nil || overview.RunningPostgreSQL != testCase.want {
			t.Errorf("Overview() on %s names PostgreSQL %d, %v, want %d", name, overview.RunningPostgreSQL, err,
				testCase.want)
		}
	}
}

func TestSiteUpdatesOverviewComparesTheOfferWithThePostgreSQLServerThatRunsNow(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		checkedOn, runsOn int
		needsPostgreSQL   bool
	}{
		"a server upgraded since the check":   {checkedOn: 14, runsOn: 15},
		"a server downgraded since the check": {checkedOn: 15, runsOn: 14, needsPostgreSQL: true},
		"a server still too old":              {checkedOn: 14, runsOn: 14, needsPostgreSQL: true},
		"a server still new enough":           {checkedOn: 15, runsOn: 15},
		"a result carried onto SQLite":        {checkedOn: 14},
	} {
		updates := officialUpdates(t)
		updates.postgresMajor = major(testCase.checkedOn, nil)
		if _, err := updates.Check(t.Context()); err != nil {
			t.Fatalf("Check() before %s = %v, want nil", name, err)
		}
		updates.postgresMajor = major(testCase.runsOn, nil)

		overview, err := updates.Overview(t.Context())

		if err != nil || overview.Offer == nil || overview.Offer.NeedsPostgreSQL != testCase.needsPostgreSQL {
			t.Errorf("Overview() on %s = %+v, %v, want an offer needing a newer PostgreSQL %v", name, overview.Offer, err,
				testCase.needsPostgreSQL)
		}
	}
}

func TestSiteUpdatesOverviewSaysWhyAnInstallCannotUpdateItself(t *testing.T) {
	t.Parallel()

	for want, change := range map[updater.Reason]func(*siteUpdates){
		updater.CustomBuild:   func(updates *siteUpdates) { updates.stamp = "" },
		updater.NoInstallRoot: func(updates *siteUpdates) { updates.install = installAt(t, "") },
	} {
		updates := officialUpdates(t)
		change(&updates)

		overview, err := updates.Overview(t.Context())

		if err != nil || overview.CanUpdate || overview.CannotUpdate != want {
			t.Errorf("Overview() = %+v, %v, want it unable to update itself, since %s", overview, err, want)
		}
	}
}

func TestSiteUpdatesOverviewListsTheRunningVersionAsRefusedOnlyWhileTheUpdateToItStaysFailed(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		state updater.State
		want  []string
	}{
		"no update": {want: []string{"0.19.5"}},
		"a job that stopped before its switch": {
			state: updater.State{Step: updater.StepBackup, From: version.Version(), To: "99.0.0"}, want: []string{"0.19.5"},
		},
		"an update to another version that stays failed": {
			state: updater.State{Step: updater.StepFailed, From: version.Version(), To: "99.0.0", LongJump: true},
			want:  []string{"0.19.5"},
		},
		"an update to it that stays failed": {
			state: updater.State{Step: updater.StepFailed, From: "0.19.0", To: version.Version(), LongJump: true},
			want:  []string{"0.19.5", version.Version()},
		},
	} {
		updates := officialUpdates(t)
		tc.state.Refused = []string{"0.19.5", version.Version()}
		if err := (updater.Layout{Root: updates.install.Root}).WriteState(tc.state); err != nil {
			t.Fatalf("writing the update state: %v", err)
		}

		overview, err := updates.Overview(t.Context())

		if err != nil || !slices.Equal(overview.Refused, tc.want) {
			t.Errorf("Overview() on %s after %s lists %q as refused, %v, want %q", version.Version(), name,
				overview.Refused, err, tc.want)
		}
	}
}

func TestTheOverviewOfASQLiteSiteNamesItUpdatesByHand(t *testing.T) {
	t.Parallel()

	settings := runConfig{databaseURL: sqlitePrefix + "/srv/site/site.db", install: installAt(t, t.TempDir())}
	siteStores := site{settings: &heldSettings{values: map[string]string{}}, major: noMajor,
		cronStore: crontest.NewMemoryStore()}
	updates := siteUpdatesOf(settings, siteStores, officialStamp)
	updates.isUpdateRunning = updateRunningCheck(&adminUpdates{}, nil)

	overview, err := updates.Overview(t.Context())

	if err != nil || overview.CanUpdate || overview.CannotUpdate != updater.SQLiteSite {
		t.Errorf("Overview() of a SQLite site with an install root and an official stamp = %+v, %v, want it "+
			"unable to update itself, since %s", overview, err, updater.SQLiteSite)
	}
}

func TestTheOverviewOfASQLiteSiteCountsTheBackupsOfItsBackupsFolder(t *testing.T) {
	t.Parallel()

	sqliteFile := filepath.Join(t.TempDir(), "site.db")
	plantBackups(t, sqliteFile, "0.20.0-20261204T091500Z-update.sqlite",
		"0.21.0-20261206T031500Z-scheduled-0123456789abcdef.sqlite", "0.21.0-20261206T101500Z-manual.sqlite")
	settings := runConfig{
		databaseURL: sqlitePrefix + sqliteFile, install: installAt(t, t.TempDir()),
		backups: backupSchedule{request: sqlite.BackupRequest{Folder: backupsBeside(sqliteFile), Kept: 5}},
	}
	siteStores := site{settings: &heldSettings{values: map[string]string{}}, major: noMajor,
		cronStore: crontest.NewMemoryStore()}
	updates := siteUpdatesOf(settings, siteStores, officialStamp)
	updates.isUpdateRunning = updateRunningCheck(&adminUpdates{}, nil)

	overview, err := updates.Overview(t.Context())

	newestUpdateOrScheduledAt := time.Date(2026, 12, 6, 3, 15, 0, 0, time.UTC)
	newestManualAt := time.Date(2026, 12, 6, 10, 15, 0, 0, time.UTC)
	want := &updater.SQLiteBackupCount{
		UpdateAndScheduledCount: 2, Limit: 5, NewestUpdateOrScheduledAt: &newestUpdateOrScheduledAt,
		ManualCount: 1, NewestManualAt: &newestManualAt,
	}
	if err != nil || !reflect.DeepEqual(overview.SQLiteBackupCount, want) {
		t.Errorf("Overview() of a SQLite site counts its SQLite backups as %+v, %v, want %+v",
			overview.SQLiteBackupCount, err, want)
	}
}

func TestSiteUpdatesOverviewNamesNoSQLiteBackupCountOnPostgreSQL(t *testing.T) {
	t.Parallel()

	installRoot := t.TempDir()
	sqliteBackup := filepath.Join(installRoot, "backups", "0.20.0-20261206T101500Z-manual.sqlite")
	err := errors.Join(os.Mkdir(filepath.Dir(sqliteBackup), 0o700), os.WriteFile(sqliteBackup, nil, 0o600))
	if err != nil {
		t.Fatalf("planting a SQLite backup under the install root: %v", err)
	}
	settings, err := loadRunConfig(testkit.Getenv(map[string]string{
		"GOPHENBERG_DATABASE_URL": unreachableDatabaseURL, installRootSetting: installRoot,
	}))
	if err != nil {
		t.Fatalf("loadRunConfig() error = %v, want nil", err)
	}
	siteStores := site{settings: &heldSettings{values: map[string]string{}}, major: major(18, nil),
		cronStore: crontest.NewMemoryStore()}
	updates := siteUpdatesOf(settings, siteStores, officialStamp)
	updates.isUpdateRunning = updateRunningCheck(&adminUpdates{}, nil)

	overview, err := updates.Overview(t.Context())

	if err != nil || overview.SQLiteBackupCount != nil {
		t.Errorf("Overview() of a PostgreSQL site whose install root holds a SQLite backup counts %+v, %v, want no "+
			"SQLite backup count", overview.SQLiteBackupCount, err)
	}
}

func TestSiteUpdatesOverviewNamesTheNextCheckDueNowOrNoneWhileTheChecksAreOff(t *testing.T) {
	t.Parallel()

	overdueCronStore := cronStoreAfterCheck(t, time.Now().Add(-time.Hour))
	for name, testCase := range map[string]struct {
		change func(*siteUpdates)
		isDue  bool
	}{
		"a check job that never ran": {change: func(*siteUpdates) {}, isDue: true},
		"a check job past its time":  {change: func(u *siteUpdates) { u.cronStore = overdueCronStore }, isDue: true},
		"checks turned off":          {change: func(u *siteUpdates) { u.settings.checks = false }},
		"checks off, cron store unread": {
			change: func(u *siteUpdates) { u.settings.checks, u.cronStore = false, unreadSlots{} },
		},
	} {
		updates := officialUpdates(t)
		testCase.change(&updates)
		timeBeforeOverview := time.Now()

		overview, err := updates.Overview(t.Context())

		if err != nil || !dueNowOrNone(overview.NextCheck, testCase.isDue, timeBeforeOverview) {
			t.Errorf("Overview() with %s names the next check %v, %v, want it due now %v", name, overview.NextCheck,
				err, testCase.isDue)
		}
	}
}

// dueNowOrNone reports whether next names a time from before until now when due, and no time at all otherwise.
func dueNowOrNone(next *time.Time, due bool, before time.Time) bool {
	if !due {
		return next == nil
	}
	if next == nil || next.Before(before) {
		return false
	}
	return !next.After(time.Now())
}

func TestSiteUpdatesOverviewReportsWhatItCannotRead(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(*testing.T, *siteUpdates){
		"a setting store it cannot read": func(_ *testing.T, u *siteUpdates) { u.store = &unreadSettings{} },
		"a cron store it cannot read":    func(_ *testing.T, u *siteUpdates) { u.cronStore = unreadSlots{} },
		"a cron store it cannot read for the scheduled backup, with the checks off": func(_ *testing.T, u *siteUpdates) {
			u.settings.checks, u.isSQLiteBackupScheduled, u.cronStore = false, true, unreadSlots{}
		},
		"a server major it cannot read": func(_ *testing.T, u *siteUpdates) { u.postgresMajor = major(0, errMajor) },
		"a state file it cannot read": func(t *testing.T, u *siteUpdates) {
			layout := updater.Layout{Root: u.install.Root}
			if err := errors.Join(layout.WriteState(updater.State{}), os.WriteFile(layout.StateFile(), []byte("{"),
				0o644)); err != nil {
				t.Fatalf("writing a state file it cannot read: %v", err)
			}
		},
	} {
		updates := officialUpdates(t)
		change(t, &updates)

		if _, err := updates.Overview(t.Context()); err == nil {
			t.Errorf("Overview() over %s = nil, want an error", name)
		}
	}
}

func TestSiteUpdatesOverviewDropsAnOfferTheRunningVersionReached(t *testing.T) {
	t.Parallel()

	for running, kept := range map[string]bool{"0.20.0": true, "0.20.1": false, "0.20.2": false} {
		got := withoutReachedOffer(update.Result{Offer: &update.Found{Version: "0.20.1"}}, running)

		if (got.Offer != nil) != kept {
			t.Errorf("withoutReachedOffer() on %s = %+v, want the offer of 0.20.1 kept %v", running, got.Offer, kept)
		}
	}
}

func TestSiteUpdatesOverviewDropsTheFailureOfAnUpdateTheRunningVersionReached(t *testing.T) {
	t.Parallel()

	failure := &updater.JobFailure{From: "0.20.0", To: "0.20.1", Step: updater.StepDownload}
	jobWithFailure := &updater.LastUpdate{Step: updater.StepCommitted, From: "0.19.0", To: "0.20.0", Failure: failure}
	jobWithoutFailure := &updater.LastUpdate{Step: updater.StepCommitted, From: "0.19.0", To: "0.20.0"}
	jobWithLinkedBuildFailure := &updater.LastUpdate{Failure: &updater.JobFailure{
		From: "0.20.0", To: "0.20.1-plugins-3fa9c1d2e4b7", Step: updater.StepDownload,
	}}
	for name, tc := range map[string]struct {
		job            *updater.LastUpdate
		runningVersion string
		want           *updater.LastUpdate
	}{
		"a failure of an update to a newer version": {
			job: jobWithFailure, runningVersion: "0.20.0", want: jobWithFailure,
		},
		"a failure of an update to the running version": {
			job: jobWithFailure, runningVersion: "0.20.1", want: jobWithoutFailure,
		},
		"a failure alone, to the running version": {
			job: &updater.LastUpdate{Failure: failure}, runningVersion: "0.20.1",
		},
		"a failure of a build linked with plugins, on an earlier candidate": {
			job: jobWithLinkedBuildFailure, runningVersion: "0.20.1-rc.1", want: jobWithLinkedBuildFailure,
		},
		"no update at all": {runningVersion: "0.20.1"},
	} {
		got := withoutReachedFailure(updater.Overview{Job: tc.job}, tc.runningVersion)

		if !reflect.DeepEqual(got.Job, tc.want) {
			t.Errorf("withoutReachedFailure() with %s = %+v, want %+v", name, got.Job, tc.want)
		}
	}
}

func TestUpdateSummaryNamesTheVersionOnOffer(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		result update.Result
		want   string
	}{
		{update.Result{Offer: &update.Found{Version: "99.0.0"}},
			"Gophenberg 99.0.0 is available, this is " + version.Version()},
		{update.Result{Offer: &update.Found{Version: "99.0.0", LongJump: true, NeedsPostgreSQL: true, PostgreSQL: 17}},
			"Gophenberg 99.0.0 is available, this is " + version.Version() +
				", it needs PostgreSQL 17 or newer, and going back to this version after it needs the backup"},
		{update.Result{}, "Gophenberg " + version.Version() + " is the newest version the update site offers"},
	} {
		if got := updateSummary(tc.result); got != tc.want {
			t.Errorf("updateSummary(%+v) = %q, want %q", tc.result.Offer, got, tc.want)
		}
	}
}

func TestUpdateCheckPrintsOneLineForPeople(t *testing.T) {
	t.Parallel()

	site := offeringSite(t)
	env := map[string]string{
		"GOPHENBERG_DATABASE_URL": emptySQLiteAddress(t), "GOPHENBERG_UPDATE_URL": site.address,
		"GOPHENBERG_TRUSTED_KEYS": site.trustedRoots(),
	}

	got := testkit.Run(t, Program(testkit.Getenv(env), noPlugins), "", "update:check")

	if got.Code != 0 || !strings.Contains(got.Stdout, "Gophenberg 99.0.0 is available") {
		t.Errorf("update:check = %d, %q, %q, want 0 and the version on offer", got.Code, got.Stdout, got.Stderr)
	}
}

func TestUpdateCheckRefusesSettingsItCannotUse(t *testing.T) {
	t.Parallel()

	env := map[string]string{"GOPHENBERG_DATABASE_URL": emptySQLiteAddress(t), "GOPHENBERG_UPDATE_CHANNEL": "../x"}

	got := testkit.Run(t, Program(testkit.Getenv(env), noPlugins), "", "update:check")

	if got.Code == 0 || !strings.Contains(got.Stderr, "GOPHENBERG_UPDATE_CHANNEL") {
		t.Errorf("update:check = %d, %q, want a refusal naming the channel", got.Code, got.Stderr)
	}
}

func TestUpdateCheckReportsADatabaseItCannotReach(t *testing.T) {
	t.Parallel()

	env := map[string]string{"GOPHENBERG_DATABASE_URL": "postgres://postgres:gophenberg@localhost:9/postgres?pool_x=1"}

	got := testkit.Run(t, Program(testkit.Getenv(env), noPlugins), "", "update:check")

	if got.Code == 0 {
		t.Errorf("update:check on an address it refuses = %d, %q, want a failure", got.Code, got.Stderr)
	}
}
