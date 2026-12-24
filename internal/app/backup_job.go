// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"database/sql"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/gopherium/framework/gonsole"

	"github.com/gopherium/gophenberg/internal/cron"
	"github.com/gopherium/gophenberg/internal/sqlite"
	"github.com/gopherium/gophenberg/internal/sqlite/backupfiles"
	"github.com/gopherium/gophenberg/internal/updater"
)

// sqliteBackupJob names the core job that backs up the file of a SQLite site each interval.
const sqliteBackupJob = "core/sqlite-backup"

// backupSchedule is how often a SQLite site backs its file up, how long one backup may run, its backup and settings.
type backupSchedule struct {
	every     time.Duration
	timeLimit time.Duration
	request   sqlite.BackupRequest
	names     gonsole.Env
}

// backupScheduleFrom reads the backup schedule of the sqlite: address env names into the folder and margin of backups.
func backupScheduleFrom(env gonsole.Env, backups updater.BackupSettings) (backupSchedule, error) {
	address := env.Value("DATABASE_URL")
	if !onSQLite(address) {
		return backupSchedule{}, nil
	}
	settings, err := sqlite.BackupSettingsFrom(env)
	if err != nil {
		return backupSchedule{}, err
	}
	request := sqlite.BackupRequest{
		Folder: backupsFolder(backups.Layout, address), Kind: backupfiles.Scheduled, Kept: settings.Kept,
		Margin: backups.DiskMargin,
	}
	return backupSchedule{every: settings.Interval, timeLimit: settings.TimeLimit, request: request, names: env}, nil
}

// maxBackupAge returns the backup age under which a run skips, the interval times the keep count less half an interval.
func (s backupSchedule) maxBackupAge() time.Duration {
	return s.every*time.Duration(s.request.Kept) - s.every/2
}

// backupJobs returns the job that backs up the SQLite file behind db as schedule says, none while it names no interval.
func backupJobs(schedule backupSchedule, db *sql.DB, logger *slog.Logger) []cron.Job {
	backup := scheduledBackup{take: sqlite.TakeBackup, dataFingerprint: sqlite.DataFingerprint, db: db, logger: logger}
	return backup.jobs(schedule)
}

// scheduledBackup backs up one SQLite file on a schedule, skips the copy of data that did not change and logs each run.
type scheduledBackup struct {
	take            func(context.Context, *sql.DB, sqlite.BackupRequest) (sqlite.TakenBackup, error)
	dataFingerprint func(context.Context, *sql.DB) (string, error)
	db              *sql.DB
	logger          *slog.Logger
}

// jobs returns the cron job that runs backUpIfChanged for schedule each interval, none while it names no interval.
func (s scheduledBackup) jobs(schedule backupSchedule) []cron.Job {
	if schedule.every == 0 {
		return nil
	}
	return []cron.Job{{
		Name: sqliteBackupJob, Every: schedule.every, TimeLimit: schedule.timeLimit,
		Run: func(ctx context.Context, runStart time.Time) error {
			names := schedule.names
			return needsLocalDisk(names, shortOfSpace(names,
				timeLimitError(ctx, names, serverStopError(ctx, s.backUpIfChanged(ctx, schedule, runStart)))))
		},
	}}
}

// backUpIfChanged copies the file unless the newest scheduled backup holds the same data and is under maxBackupAge.
func (s scheduledBackup) backUpIfChanged(ctx context.Context, schedule backupSchedule, runStart time.Time) error {
	fingerprint, err := s.dataFingerprint(ctx, s.db)
	if err != nil {
		if ctx.Err() != nil {
			return err
		}
		s.logger.Warn("backup fingerprint failed", "error", err)
	}
	request := schedule.request
	newestScheduledBackup, _ := backupfiles.Folder(request.Folder).NewestBackupOfKind(backupfiles.Scheduled)
	if newestScheduledBackup.MatchesFingerprint(fingerprint) &&
		runStart.Sub(newestScheduledBackup.At) < schedule.maxBackupAge() {
		s.logger.Info("backup skipped, nothing changed", "path",
			filepath.Join(request.Folder, newestScheduledBackup.Name()))
		return nil
	}
	request.Fingerprint = fingerprint
	return s.backUp(ctx, request)
}

// backUp takes the backup request names, then logs where it went and each error that left the copy standing.
func (s scheduledBackup) backUp(ctx context.Context, request sqlite.BackupRequest) error {
	taken, err := s.take(ctx, s.db, request)
	if err != nil {
		return err
	}
	s.logger.Info("backup taken", "path", taken.Path)
	if taken.AfterCopy != nil {
		s.logger.Warn("backup step after the copy failed", "path", taken.Path, "error", taken.AfterCopy)
	}
	if taken.Prune != nil {
		s.logger.Warn("backup prune failed", "folder", request.Folder, "error", taken.Prune)
	}
	return nil
}
