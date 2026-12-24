// SPDX-License-Identifier: Apache-2.0

package app

import (
	"reflect"
	"testing"
	"time"

	"github.com/gopherium/framework/gonsole/testkit"

	"github.com/gopherium/gophenberg/internal/cron"
	"github.com/gopherium/gophenberg/internal/server"
)

// updatesAfterScheduledBackup returns the updates of the site at databaseURL, its last backup run ended with outcome.
func updatesAfterScheduledBackup(
	t *testing.T, databaseURL, backupInterval string, outcome cron.Outcome,
) siteUpdates {
	t.Helper()
	settings, err := loadRunConfig(testkit.Getenv(map[string]string{
		"GOPHENBERG_DATABASE_URL": databaseURL, "GOPHENBERG_SQLITE_BACKUP_INTERVAL": backupInterval,
		installRootSetting: t.TempDir(),
	}))
	if err != nil {
		t.Fatalf("loadRunConfig() error = %v, want nil", err)
	}
	siteStores := site{settings: &heldSettings{values: map[string]string{}}, major: noMajor,
		cronStore: cronStoreAfterRun(t, sqliteBackupJob, outcome)}
	updates := siteUpdatesOf(settings, siteStores, officialStamp)
	updates.isUpdateRunning = updateRunningCheck(&adminUpdates{}, nil)
	return updates
}

func TestTheOverviewOfASQLiteSiteNamesWhenItsScheduledBackupFailedAndWhy(t *testing.T) {
	t.Parallel()

	failedAt := time.Date(2026, 12, 21, 3, 15, 12, 345678000, time.UTC)
	updates := updatesAfterScheduledBackup(t, emptySQLiteAddress(t), "24h", cron.Outcome{
		NextRun: failedAt.Add(24 * time.Hour), Finished: failedAt.In(time.FixedZone("UTC+2", 2*60*60)),
		Failure: "the disk is full",
	})

	overview, err := updates.Overview(t.Context())

	want := &server.ScheduledBackupFailure{FailedAt: failedAt, Error: "the disk is full"}
	if err != nil || !reflect.DeepEqual(overview.ScheduledBackupFailure, want) {
		t.Errorf("Overview() of a SQLite site whose scheduled backup failed names the failure %+v, %v, want %+v",
			overview.ScheduledBackupFailure, err, want)
	}
}

func TestSiteUpdatesOverviewNamesNoScheduledBackupFailureAfterAGoodRunOrWithNoSchedule(t *testing.T) {
	t.Parallel()

	finishedAt := time.Date(2026, 12, 21, 3, 15, 0, 0, time.UTC)
	goodRun := cron.Outcome{NextRun: finishedAt.Add(24 * time.Hour), Finished: finishedAt}
	failedRun := cron.Outcome{NextRun: goodRun.NextRun, Finished: finishedAt, Failure: "the disk is full"}
	for name, testCase := range map[string]struct {
		databaseURL, backupInterval string
		lastRun                     cron.Outcome
	}{
		"a SQLite site whose last scheduled backup ran well": {
			databaseURL: emptySQLiteAddress(t), backupInterval: "24h", lastRun: goodRun,
		},
		"a SQLite site that turned its schedule off after a failure": {
			databaseURL: emptySQLiteAddress(t), backupInterval: "0", lastRun: failedRun,
		},
		"a PostgreSQL site holding the failed run of a SQLite site": {
			databaseURL: unreachableDatabaseURL, backupInterval: "24h", lastRun: failedRun,
		},
	} {
		updates := updatesAfterScheduledBackup(t, testCase.databaseURL, testCase.backupInterval, testCase.lastRun)

		overview, err := updates.Overview(t.Context())

		if err != nil || overview.ScheduledBackupFailure != nil {
			t.Errorf("Overview() of %s names the failure %+v, %v, want none", name, overview.ScheduledBackupFailure, err)
		}
	}
}
