// SPDX-License-Identifier: Apache-2.0

package app

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gopherium/gophenberg/internal/sqlite"
	"github.com/gopherium/gophenberg/internal/sqlite/backupfiles"
)

const (
	// fileFingerprint is the fingerprint a stubbed read answers for the data of the file as it stands.
	fileFingerprint = "9f2c4e1a7b3d5c60" + "0123456789abcdef0123456789abcdef0123456789abcdef"
	// olderFingerprint is the fingerprint of an older state of the data of the file.
	olderFingerprint = "1a2b3c4d5e6f7081" + "fedcba9876543210fedcba9876543210fedcba9876543210"
)

var (
	// newestCopyTime is the time of the newest backup a skip test plants.
	newestCopyTime = time.Date(2026, time.November, 9, 3, 15, 0, 0, time.UTC)
	// newestCopyRunStart is the start of the run that took the newest copy, a few seconds before the time its name keeps.
	newestCopyRunStart = newestCopyTime.Add(-3 * time.Second)
	// updateBackupName names an update backup taken a day before newestCopyTime.
	updateBackupName = backupfiles.Backup{
		Version: olderVersion, At: newestCopyTime.Add(-24 * time.Hour), Kind: backupfiles.Update,
	}.Name()
	// manualBackupName names a manual backup taken at newestCopyTime.
	manualBackupName = backupfiles.Backup{Version: olderVersion, At: newestCopyTime, Kind: backupfiles.Manual}.Name()
	// errCheckpointPastDeadline is the failure of the checkpoint after a copy that its deadline cut, as dbkit wraps it.
	errCheckpointPastDeadline = fmt.Errorf("dbkit: checkpoint the write-ahead log after the snapshot: %w",
		context.DeadlineExceeded)
)

// fingerprintStub returns a fingerprint read that answers fingerprint and err.
func fingerprintStub(fingerprint string, err error) func(context.Context, *sql.DB) (string, error) {
	return func(context.Context, *sql.DB) (string, error) { return fingerprint, err }
}

// fingerprintUntilContextEnds is a fingerprint read that waits until its context ends, then fails as dbkit wraps it.
func fingerprintUntilContextEnds(ctx context.Context, _ *sql.DB) (string, error) {
	<-ctx.Done()
	return "", fmt.Errorf("dbkit: begin the fingerprint read: %w", ctx.Err())
}

// scheduledBackupName returns the name of a scheduled backup taken at copyTime that keeps the start of fingerprint.
func scheduledBackupName(copyTime time.Time, fingerprint string) string {
	return backupfiles.Backup{
		Version: olderVersion, At: copyTime, Kind: backupfiles.Scheduled, Fingerprint: fingerprint,
	}.Name()
}

// scheduledRequest returns the request the default schedule of the site at sitePath hands its copy, with fingerprint.
func scheduledRequest(sitePath, fingerprint string) sqlite.BackupRequest {
	return sqlite.BackupRequest{
		Folder: backupsBeside(sitePath), Kind: backupfiles.Scheduled, Kept: 3, Fingerprint: fingerprint,
	}
}

// scheduledBackupWith returns a scheduled backup that reads through dataFingerprint, its copy requests and its log.
func scheduledBackupWith(
	dataFingerprint func(context.Context, *sql.DB) (string, error),
) (scheduledBackup, *[]sqlite.BackupRequest, *bytes.Buffer) {
	take, requests := recordedTake()
	logs := &bytes.Buffer{}
	return scheduledBackup{
		take: take, dataFingerprint: dataFingerprint, logger: slog.New(slog.NewTextHandler(logs, nil)),
	}, requests, logs
}

func TestTheBackupJobSkipsTheCopyWhenTheNewestScheduledBackupMatchesTheFingerprint(t *testing.T) {
	t.Parallel()

	sitePath := filepath.Join(t.TempDir(), "site.db")
	matchingBackupName := scheduledBackupName(newestCopyTime, fileFingerprint)
	plantBackups(t, sitePath, matchingBackupName)
	backup, requests, logs := scheduledBackupWith(fingerprintStub(fileFingerprint, nil))

	err := backup.backUpIfChanged(t.Context(), scheduleBeside(t, sitePath, nil), newestCopyTime.Add(time.Hour))

	want := `level=INFO msg="backup skipped, nothing changed" path=` +
		filepath.Join(backupsBeside(sitePath), matchingBackupName) + "\n"
	if err != nil || len(*requests) != 0 || !strings.Contains(logs.String(), want) {
		t.Errorf("a run over a newest scheduled backup that matches = %v with the copies %+v and the log %q, "+
			"want nil, no copy and %q", err, *requests, logs.String(), want)
	}
}

func TestTheBackupJobNamesTheCopyWithTheFingerprintWhenTheDataChanged(t *testing.T) {
	t.Parallel()

	sitePath := filepath.Join(t.TempDir(), "site.db")
	plantBackups(t, sitePath, scheduledBackupName(newestCopyTime, olderFingerprint))
	backup, requests, _ := scheduledBackupWith(fingerprintStub(fileFingerprint, nil))

	err := backup.backUpIfChanged(t.Context(), scheduleBeside(t, sitePath, nil), newestCopyTime.Add(time.Hour))

	want := []sqlite.BackupRequest{scheduledRequest(sitePath, fileFingerprint)}
	if err != nil || !slices.Equal(*requests, want) {
		t.Errorf("a run over a newest scheduled backup of older data = %v with the copies %+v, want nil and %+v",
			err, *requests, want)
	}
}

func TestTheBackupJobNamesItsFirstScheduledCopyWithTheFingerprint(t *testing.T) {
	t.Parallel()

	for name, backupNames := range map[string][]string{
		"no backups folder":                          nil,
		"a folder of update and manual backups only": {updateBackupName, manualBackupName},
	} {
		sitePath := filepath.Join(t.TempDir(), "site.db")
		if len(backupNames) > 0 {
			plantBackups(t, sitePath, backupNames...)
		}
		backup, requests, _ := scheduledBackupWith(fingerprintStub(fileFingerprint, nil))

		err := backup.backUpIfChanged(t.Context(), scheduleBeside(t, sitePath, nil), newestCopyTime.Add(time.Hour))

		want := []sqlite.BackupRequest{scheduledRequest(sitePath, fileFingerprint)}
		if err != nil || !slices.Equal(*requests, want) {
			t.Errorf("a run with %s = %v with the copies %+v, want nil and %+v", name, err, *requests, want)
		}
	}
}

func TestTheBackupJobComparesOnlyWithTheNewestScheduledBackup(t *testing.T) {
	t.Parallel()

	matchingBackupName := scheduledBackupName(newestCopyTime.Add(-48*time.Hour), fileFingerprint)
	for name, tc := range map[string]struct {
		backupNames []string
		copyCount   int
	}{
		"a matching scheduled backup under a newer update and a newer manual backup": {
			[]string{matchingBackupName, updateBackupName, manualBackupName}, 0,
		},
		"a matching scheduled backup under a newer scheduled backup of older data": {
			[]string{matchingBackupName, scheduledBackupName(newestCopyTime, olderFingerprint)}, 1,
		},
	} {
		sitePath := filepath.Join(t.TempDir(), "site.db")
		plantBackups(t, sitePath, tc.backupNames...)
		backup, requests, _ := scheduledBackupWith(fingerprintStub(fileFingerprint, nil))

		err := backup.backUpIfChanged(t.Context(), scheduleBeside(t, sitePath, nil), newestCopyTime.Add(time.Hour))

		want := slices.Repeat([]sqlite.BackupRequest{scheduledRequest(sitePath, fileFingerprint)}, tc.copyCount)
		if err != nil || !slices.Equal(*requests, want) {
			t.Errorf("a run with %s = %v with the copies %+v, want nil and %+v", name, err, *requests, want)
		}
	}
}

func TestTheBackupJobCopiesWithNoFingerprintAndWarnsWhenTheReadFails(t *testing.T) {
	t.Parallel()

	sitePath := filepath.Join(t.TempDir(), "site.db")
	plantBackups(t, sitePath, scheduledBackupName(newestCopyTime, fileFingerprint))
	backup, requests, logs := scheduledBackupWith(fingerprintStub("", errRead))

	err := backup.backUpIfChanged(t.Context(), scheduleBeside(t, sitePath, nil), newestCopyTime.Add(time.Hour))

	want := []sqlite.BackupRequest{scheduledRequest(sitePath, "")}
	if err != nil || !slices.Equal(*requests, want) {
		t.Errorf("a run whose fingerprint read failed = %v with the copies %+v, want nil and %+v", err, *requests, want)
	}
	warningLine, backupTakenLine := `level=WARN msg="backup fingerprint failed" error="read failure"`,
		`level=INFO msg="backup taken"`
	warningIndex := strings.Index(logs.String(), warningLine)
	backupTakenIndex := strings.Index(logs.String(), backupTakenLine)
	if warningIndex < 0 || backupTakenIndex < warningIndex {
		t.Errorf("a run whose fingerprint read failed logged %q, want %q and then %q", logs.String(), warningLine,
			backupTakenLine)
	}
}

func TestTheBackupJobTakesNoCopyOnceItsContextEndsDuringTheFingerprintRead(t *testing.T) {
	t.Parallel()

	sitePath := filepath.Join(t.TempDir(), "site.db")
	backup, requests, logs := scheduledBackupWith(fingerprintUntilContextEnds)

	err := backup.backUpIfChanged(contextPastDeadline(t), scheduleBeside(t, sitePath, nil),
		newestCopyTime.Add(time.Hour))

	if !errors.Is(err, context.DeadlineExceeded) || len(*requests) != 0 || logs.Len() != 0 {
		t.Errorf("a run whose context ended during the fingerprint read = %v with the copies %+v and the log %q, "+
			"want the deadline error, no copy and no log line", err, *requests, logs.String())
	}
}

func TestTheBackupJobCopiesOnceTheMatchingBackupReachesTheMaxBackupAge(t *testing.T) {
	t.Parallel()

	sitePath := filepath.Join(t.TempDir(), "site.db")
	plantBackups(t, sitePath, scheduledBackupName(newestCopyTime, fileFingerprint))
	schedule := scheduleBeside(t, sitePath, map[string]string{
		"GOPHENBERG_SQLITE_BACKUP_INTERVAL": "24h", "GOPHENBERG_SQLITE_BACKUPS_KEEP": "3",
	})
	backup, requests, _ := scheduledBackupWith(fingerprintStub(fileFingerprint, nil))

	err := backup.backUpIfChanged(t.Context(), schedule, newestCopyTime.Add(60*time.Hour))

	want := []sqlite.BackupRequest{scheduledRequest(sitePath, fileFingerprint)}
	if err != nil || !slices.Equal(*requests, want) {
		t.Errorf("a run 60h after a matching backup, every 24h and keeping 3 = %v with the copies %+v, want nil "+
			"and %+v", err, *requests, want)
	}
}

func TestTheBackupJobSkipsWhileTheMatchingBackupIsYoungerThanTheMaxBackupAge(t *testing.T) {
	t.Parallel()

	sitePath := filepath.Join(t.TempDir(), "site.db")
	plantBackups(t, sitePath, scheduledBackupName(newestCopyTime, fileFingerprint))
	schedule := scheduleBeside(t, sitePath, map[string]string{
		"GOPHENBERG_SQLITE_BACKUP_INTERVAL": "24h", "GOPHENBERG_SQLITE_BACKUPS_KEEP": "3",
	})
	backup, requests, _ := scheduledBackupWith(fingerprintStub(fileFingerprint, nil))

	err := backup.backUpIfChanged(t.Context(), schedule, newestCopyTime.Add(60*time.Hour-time.Second))

	if err != nil || len(*requests) != 0 {
		t.Errorf("a run one second under 60h after a matching backup, every 24h and keeping 3 = %v with the copies "+
			"%+v, want nil and no copy", err, *requests)
	}
}

func TestTheBackupJobCopiesAgainThreeIntervalsAfterTheRunThatTookTheMatchingBackup(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		runStart  time.Time
		copyCount int
	}{
		"two intervals":   {newestCopyRunStart.Add(48 * time.Hour), 0},
		"three intervals": {newestCopyRunStart.Add(72 * time.Hour), 1},
	} {
		sitePath := filepath.Join(t.TempDir(), "site.db")
		plantBackups(t, sitePath, scheduledBackupName(newestCopyTime, fileFingerprint))
		backup, requests, _ := scheduledBackupWith(fingerprintStub(fileFingerprint, nil))

		err := backup.backUpIfChanged(t.Context(), scheduleBeside(t, sitePath, nil), tc.runStart)

		want := slices.Repeat([]sqlite.BackupRequest{scheduledRequest(sitePath, fileFingerprint)}, tc.copyCount)
		if err != nil || !slices.Equal(*requests, want) {
			t.Errorf("a run %s after the run that took a matching backup named 3s after its start, under the "+
				"defaults = %v with the copies %+v, want nil and %+v", name, err, *requests, want)
		}
	}
}

func TestTheBackupJobCopiesTheSameDataOnTheNextRunWhenItKeepsOneBackup(t *testing.T) {
	t.Parallel()

	sitePath := filepath.Join(t.TempDir(), "site.db")
	plantBackups(t, sitePath, scheduledBackupName(newestCopyTime, fileFingerprint))
	schedule := scheduleBeside(t, sitePath, map[string]string{
		"GOPHENBERG_SQLITE_BACKUP_INTERVAL": "24h", "GOPHENBERG_SQLITE_BACKUPS_KEEP": "1",
	})
	backup, requests, _ := scheduledBackupWith(fingerprintStub(fileFingerprint, nil))

	err := backup.backUpIfChanged(t.Context(), schedule, newestCopyRunStart.Add(24*time.Hour))

	want := []sqlite.BackupRequest{{
		Folder: backupsBeside(sitePath), Kind: backupfiles.Scheduled, Kept: 1, Fingerprint: fileFingerprint,
	}}
	if err != nil || !slices.Equal(*requests, want) {
		t.Errorf("a run 24h after the run that took a matching backup named 3s after its start, every 24h and "+
			"keeping 1 = %v with the copies %+v, want nil and %+v", err, *requests, want)
	}
}

func TestTheMaxBackupAgeIsHalfAnIntervalShortOfTheIntervalTimesTheKeepCount(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		interval  time.Duration
		keepCount int
		want      time.Duration
	}{
		{24 * time.Hour, 3, 60 * time.Hour},
		{24 * time.Hour, 1, 12 * time.Hour},
		{time.Hour, 1, 30 * time.Minute},
	} {
		schedule := backupSchedule{every: tc.interval, request: sqlite.BackupRequest{Kept: tc.keepCount}}

		if got := schedule.maxBackupAge(); got != tc.want {
			t.Errorf("maxBackupAge() every %s and keeping %d = %s, want %s", tc.interval, tc.keepCount, got, tc.want)
		}
	}
}

func TestTheBackupJobNamesItsTimeLimitWhenARunPassesIt(t *testing.T) {
	t.Parallel()

	backup, requests, _ := scheduledBackupWith(fingerprintUntilContextEnds)
	job := onlyJob(t, backup.jobs(scheduleBeside(t, filepath.Join(t.TempDir(), "site.db"), nil)))

	err := job.Run(contextPastDeadline(t), newestCopyTime.Add(time.Hour))

	want := timeLimitErrorPrefix + errReadPastDeadline.Error()
	if fmt.Sprint(err) != want || !errors.Is(err, context.DeadlineExceeded) || len(*requests) != 0 {
		t.Errorf("the backup job error past its deadline = %v with the copies %+v, want %q that still wraps the "+
			"deadline error and no copy", err, *requests, want)
	}
}

func TestTheBackupJobNamesItsTimeLimitWhenTheStepAfterTheCopyRunsPastIt(t *testing.T) {
	t.Parallel()

	sitePath := filepath.Join(t.TempDir(), "site.db")
	copyPath := filepath.Join(backupsBeside(sitePath), "copy.sqlite")
	take, calls := stubbedTake(sqlite.TakenBackup{Path: copyPath, AfterCopy: errCheckpointPastDeadline}, nil)
	backup, _, logs := scheduledBackupWith(fingerprintStub(fileFingerprint, nil))
	backup.take = take
	job := onlyJob(t, backup.jobs(scheduleBeside(t, sitePath, nil)))

	err := job.Run(contextPastDeadline(t), newestCopyTime.Add(time.Hour))

	want := timeLimitErrorPrefix + context.DeadlineExceeded.Error()
	backupTakenLine := `level=INFO msg="backup taken" path=` + copyPath
	if fmt.Sprint(err) != want || !errors.Is(err, context.DeadlineExceeded) || *calls != 1 ||
		!strings.Contains(logs.String(), backupTakenLine) {
		t.Errorf("the backup job error once the step after its copy ran past the deadline = %v with %d copies and "+
			"the log %q, want %q that still wraps the deadline error, one copy and %q", err, *calls, logs.String(),
			want, backupTakenLine)
	}
}

func TestTheBackupJobNamesTheServerStopInARunItCutShort(t *testing.T) {
	t.Parallel()

	backup, requests, _ := scheduledBackupWith(fingerprintUntilContextEnds)
	job := onlyJob(t, backup.jobs(scheduleBeside(t, filepath.Join(t.TempDir(), "site.db"), nil)))

	err := job.Run(canceledContext(t), newestCopyTime.Add(time.Hour))

	want := serverStopErrorPrefix + errReadCanceled.Error()
	if fmt.Sprint(err) != want || !errors.Is(err, context.Canceled) || len(*requests) != 0 {
		t.Errorf("the backup job error under a canceled context = %v with the copies %+v, want %q that still wraps "+
			"the cancel error, and no copy", err, *requests, want)
	}
}
