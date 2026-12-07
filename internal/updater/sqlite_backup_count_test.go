// SPDX-License-Identifier: Apache-2.0

package updater_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/gopherium/gophenberg/internal/updater"
)

// folderWithFiles returns a new folder that holds an empty file under each of names, failing t when it cannot.
func folderWithFiles(t *testing.T, names ...string) string {
	t.Helper()
	folder := t.TempDir()
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(folder, name), nil, 0o600); err != nil {
			t.Fatalf("writing %s: %v", name, err)
		}
	}
	return folder
}

func TestSQLiteBackupCountOfCountsTheUpdateAndScheduledBackupsAgainstTheLimit(t *testing.T) {
	t.Parallel()

	folder := folderWithFiles(t,
		"0.20.0-20261204T091500Z-update.sqlite",
		"0.21.0-20261205T031500Z-scheduled-9c41f0e27d3b8a65.sqlite",
		"0.21.0-20261206T031500Z-scheduled-0123456789abcdef.sqlite",
	)

	count := updater.SQLiteBackupCountOf(folder, 5)

	if count.UpdateAndScheduledCount != 3 || count.Limit != 5 {
		t.Errorf("SQLiteBackupCountOf() = %+v, want 3 update and scheduled backups against the limit 5", count)
	}
}

func TestSQLiteBackupCountOfCountsTheManualBackupsApart(t *testing.T) {
	t.Parallel()

	folder := folderWithFiles(t,
		"0.20.0-20261204T091500Z-update.sqlite",
		"0.21.0-20261205T101500Z-manual.sqlite",
		"0.21.0-20261206T101500Z-manual.sqlite",
	)

	count := updater.SQLiteBackupCountOf(folder, 3)

	if count.UpdateAndScheduledCount != 1 || count.ManualCount != 2 {
		t.Errorf("SQLiteBackupCountOf() = %+v, want 1 update backup and the 2 manual backups apart", count)
	}
}

func TestSQLiteBackupCountOfNamesTheNewestOfEachGroup(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		names                     []string
		newestUpdateOrScheduledAt time.Time
		newestManualAt            time.Time
	}{
		{
			names: []string{
				"0.20.0-20261204T091500Z-update.sqlite",
				"0.21.0-20261205T031500Z-scheduled-9c41f0e27d3b8a65.sqlite",
				"0.21.0-20261206T031500Z-scheduled-0123456789abcdef.sqlite",
				"0.21.0-20261205T101500Z-manual.sqlite",
				"0.21.0-20261206T101500Z-manual.sqlite",
			},
			newestUpdateOrScheduledAt: time.Date(2026, time.December, 6, 3, 15, 0, 0, time.UTC),
			newestManualAt:            time.Date(2026, time.December, 6, 10, 15, 0, 0, time.UTC),
		},
		{
			names: []string{
				"0.21.0-20261201T101500Z-manual.sqlite",
				"0.21.0-20261205T031500Z-scheduled-9c41f0e27d3b8a65.sqlite",
				"0.21.1-20261207T091500Z-update.sqlite",
			},
			newestUpdateOrScheduledAt: time.Date(2026, time.December, 7, 9, 15, 0, 0, time.UTC),
			newestManualAt:            time.Date(2026, time.December, 1, 10, 15, 0, 0, time.UTC),
		},
	} {
		count := updater.SQLiteBackupCountOf(folderWithFiles(t, testCase.names...), 3)

		if !reflect.DeepEqual(count.NewestUpdateOrScheduledAt, &testCase.newestUpdateOrScheduledAt) ||
			!reflect.DeepEqual(count.NewestManualAt, &testCase.newestManualAt) {
			t.Errorf("SQLiteBackupCountOf() over %q = %+v, want the newest update or scheduled backup at %v and the "+
				"newest manual one at %v", testCase.names, count, testCase.newestUpdateOrScheduledAt,
				testCase.newestManualAt)
		}
	}
}

func TestSQLiteBackupCountOfCountsScheduledNamesWithAndWithoutAFingerprint(t *testing.T) {
	t.Parallel()

	folder := folderWithFiles(t,
		"0.20.0-20261205T031500Z-scheduled.sqlite",
		"0.21.0-20261206T031500Z-scheduled-0123456789abcdef.sqlite",
	)

	count := updater.SQLiteBackupCountOf(folder, 3)

	newestScheduledAt := time.Date(2026, time.December, 6, 3, 15, 0, 0, time.UTC)
	want := updater.SQLiteBackupCount{UpdateAndScheduledCount: 2, Limit: 3, NewestUpdateOrScheduledAt: &newestScheduledAt}
	if !reflect.DeepEqual(count, want) {
		t.Errorf("SQLiteBackupCountOf() = %+v, want %+v, both scheduled names counted", count, want)
	}
}

func TestSQLiteBackupCountOfLeavesOutDumpsPartialCopiesAndTheLock(t *testing.T) {
	t.Parallel()

	folder := folderWithFiles(t,
		"0.19.0-20261201T091500Z.dump",
		"0.20.0-20261204T091500Z-update.sqlite",
		"0.21.0-20261205T101500Z-manual.sqlite",
		"0.21.0-20261207T091500Z-update.sqlite.dbkit-snapshot.partial",
		"0.21.0-20261207T101500Z-manual.sqlite.dbkit-snapshot.partial",
		".dbkit-snapshot.lock",
	)

	count := updater.SQLiteBackupCountOf(folder, 3)

	updateBackupAt := time.Date(2026, time.December, 4, 9, 15, 0, 0, time.UTC)
	manualBackupAt := time.Date(2026, time.December, 5, 10, 15, 0, 0, time.UTC)
	want := updater.SQLiteBackupCount{
		UpdateAndScheduledCount: 1, Limit: 3, NewestUpdateOrScheduledAt: &updateBackupAt,
		ManualCount: 1, NewestManualAt: &manualBackupAt,
	}
	if !reflect.DeepEqual(count, want) {
		t.Errorf("SQLiteBackupCountOf() = %+v, want %+v, only the two backups counted", count, want)
	}
}

func TestSQLiteBackupCountOfAMissingFolderCountsNone(t *testing.T) {
	t.Parallel()

	count := updater.SQLiteBackupCountOf(filepath.Join(t.TempDir(), "backups"), 3)

	if want := (updater.SQLiteBackupCount{Limit: 3}); count != want {
		t.Errorf("SQLiteBackupCountOf() of a missing folder = %+v, want %+v", count, want)
	}
}

func TestSQLiteBackupCountOfAFolderItCannotListCountsNone(t *testing.T) {
	t.Parallel()

	file := filepath.Join(folderWithFiles(t, "backups"), "backups")

	count := updater.SQLiteBackupCountOf(file, 3)

	if want := (updater.SQLiteBackupCount{Limit: 3}); count != want {
		t.Errorf("SQLiteBackupCountOf() over a file = %+v, want %+v", count, want)
	}
}
