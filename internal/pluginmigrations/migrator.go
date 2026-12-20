// SPDX-License-Identifier: Apache-2.0

// Package pluginmigrations versions each plugin's migration files and gives the plugin host a migrator that runs them.
package pluginmigrations

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/gopherium/framework/pluginkit"

	"github.com/gopherium/gophenberg/sdk"
	"github.com/gopherium/gophenberg/sdk/rules"
)

// migrationRunLine is the line the site logs for each plugin whose migration files ran.
const migrationRunLine = "plugin migrations ran"

// olderFilesLine is the warning the site logs for each plugin whose migration files are older than its record.
const olderFilesLine = "plugin migration files older than the recorded version"

// fileMigrator meets the migrator contract.
var _ pluginkit.Migrator = (*fileMigrator)(nil)

// fileMigrator meets the migration versioner contract, so a host with a store can skip it.
var _ pluginkit.MigrationVersioner = (*fileMigrator)(nil)

// Runner applies one plugin's migration files under the version table it names, answering what a failed run applied.
type Runner func(ctx context.Context, versionTable string, files fs.FS) (highestAppliedNumber int64, err error)

// Locker takes the site's plugin migration lock, waiting while another process holds it, and returns what releases it.
type Locker func(ctx context.Context) (unlock func() error, err error)

// Options are what the site runs every plugin's migration files with.
type Options struct {
	// Versions holds the version of each plugin's migration files the site last applied.
	Versions *RecordedVersions
	// Engine is the engine the site runs on.
	Engine sdk.Engine
	// EnginesByPlugin holds the engines each plugin's manifest lists, by plugin id.
	EnginesByPlugin map[string][]string
	// Lock takes the site's plugin migration lock around the check, the run and the record of each plugin's files.
	Lock Locker
	// Run applies one plugin's migration files on the site's database.
	Run Runner
	// Timeout is how long one plugin may wait for the plugin migration lock and run its migration files.
	Timeout time.Duration
	// Logger receives a line for each plugin whose files ran and each plugin whose files are older than its record.
	Logger *slog.Logger
}

// fileMigrator is the migrator of one plugin: the files its site's engine runs and their version, or its rejection.
type fileMigrator struct {
	id           string
	files        fs.FS
	filesInOrder []migrationFile
	filesVersion migrationVersion
	rejection    error
	options      Options
}

// MigratorOf returns the host's lookup of a migrator for each plugin with migration files or one the site pauses.
func MigratorOf(options Options) pluginkit.MigratorOf {
	return func(plugin pluginkit.Plugin) (pluginkit.Migrator, bool) {
		migrator := &fileMigrator{id: plugin.ID(), options: options}
		engines := options.EnginesByPlugin[migrator.id]
		migrator.rejection = rules.CheckMigrations(plugin, engines)
		if len(engines) > 0 && !slices.Contains(engines, string(options.Engine)) {
			migrator.rejection = errors.Join(migrator.rejection, errEngineNotListed(engines, options.Engine))
		}
		provider, isProvider := plugin.(sdk.MigrationProvider)
		switch {
		case migrator.rejection != nil:
			return migrator, true
		case !isProvider:
			return nil, false
		}
		migrator.files, migrator.filesInOrder, migrator.rejection = engineFilesOf(provider, options.Engine)
		migrator.filesVersion = versionOf(migrator.filesInOrder)
		return migrator, true
	}
}

// engineFilesOf returns the migration files of provider that engine runs, at one root and read in number order.
func engineFilesOf(provider sdk.MigrationProvider, engine sdk.Engine) (fs.FS, []migrationFile, error) {
	files, err := rules.EngineMigrations(provider.Migrations(), engine)
	if err != nil {
		return nil, nil, err
	}
	filesInOrder, err := migrationFilesOf(files)
	return files, filesInOrder, err
}

// errEngineNotListed returns the rejection of a plugin whose engines leave out the engine the site runs on.
func errEngineNotListed(engines []string, engine sdk.Engine) error {
	return fmt.Errorf("lists the engines %s, but this site runs on %s", strings.Join(engines, " and "), engine)
}

// errAppliedFileChanged returns the rejection of files numbered up to highestNumber that changed after they ran.
func errAppliedFileChanged(highestNumber int64) error {
	return fmt.Errorf("the files numbered up to %[1]d changed after the site applied them, add each change as a new "+
		"file numbered above %[1]d", highestNumber)
}

// MigrationVersion returns the version the host compares with the plugin's record, or why the plugin cannot migrate.
func (m *fileMigrator) MigrationVersion() (string, error) {
	if m.rejection != nil {
		return "", m.rejection
	}
	recordedVersion, isReadable := recordedVersionOf(m.options.Versions.VersionOf(m.id))
	switch {
	case !isReadable, recordedVersion == m.filesVersion:
		return m.filesVersion.String(), nil
	case recordedVersion.highestNumber > m.filesVersion.highestNumber:
		m.options.Logger.Warn(olderFilesLine, "plugin", m.id, "version", recordedVersion.String(),
			"files_version", m.filesVersion.String())
		return recordedVersion.String(), nil
	case versionUpTo(m.filesInOrder, recordedVersion.highestNumber) != recordedVersion:
		return "", errAppliedFileChanged(recordedVersion.highestNumber)
	}
	return m.filesVersion.String(), nil
}

// Migrate checks, runs and records the plugin's files under the plugin migration lock, all within the timeout.
func (m *fileMigrator) Migrate(ctx context.Context) (err error) {
	runCtx, cancel := context.WithTimeout(ctx, m.options.Timeout)
	defer cancel()
	unlock, err := m.options.Lock(runCtx)
	if err != nil {
		return fmt.Errorf("taking the plugin migration lock: %w", err)
	}
	defer func() {
		if unlockErr := unlock(); unlockErr != nil {
			err = errors.Join(err, fmt.Errorf("releasing the plugin migration lock: %w", unlockErr))
		}
	}()
	return m.migrateUnlessRecorded(ctx, runCtx)
}

// migrateUnlessRecorded reads the record again and, unless it covers the files, runs them and tries to record them.
func (m *fileMigrator) migrateUnlessRecorded(ctx, runCtx context.Context) error {
	if _, err := m.options.Versions.Versions(runCtx); err != nil {
		return fmt.Errorf("reading the recorded migration versions: %w", err)
	}
	version, err := m.MigrationVersion()
	if err != nil || version == m.options.Versions.VersionOf(m.id) {
		return err
	}
	highestAppliedNumber, err := m.options.Run(runCtx, rules.MigrationVersionTable(m.id), m.files)
	if err != nil {
		if recordErr := m.recordAppliedFiles(ctx, highestAppliedNumber); recordErr != nil {
			return errors.Join(err, recordErr)
		}
		return err
	}
	_ = m.recordVersion(ctx, m.filesVersion)
	m.options.Logger.Info(migrationRunLine, "plugin", m.id, "version", m.filesVersion.String())
	return nil
}

// recordAppliedFiles records the version of the files up to highestAppliedNumber when that number passes the record.
func (m *fileMigrator) recordAppliedFiles(ctx context.Context, highestAppliedNumber int64) error {
	if highestAppliedNumber == 0 {
		return nil
	}
	recordedVersion, isReadable := recordedVersionOf(m.options.Versions.VersionOf(m.id))
	if isReadable && highestAppliedNumber <= recordedVersion.highestNumber {
		return nil
	}
	if err := m.recordVersion(ctx, versionUpTo(m.filesInOrder, highestAppliedNumber)); err != nil {
		return fmt.Errorf("recording the version of the files the failed run applied: %w", err)
	}
	return nil
}

// recordVersion records version for the plugin under a context that outlives the end of ctx, within the timeout.
func (m *fileMigrator) recordVersion(ctx context.Context, version migrationVersion) error {
	recordCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), m.options.Timeout)
	defer cancel()
	return m.options.Versions.Record(recordCtx, m.id, version.String())
}
