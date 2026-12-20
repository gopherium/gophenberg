// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"database/sql"
	"io/fs"
	"log/slog"
	"time"

	"github.com/gopherium/framework/gonsole"

	"github.com/gopherium/gophenberg/internal/pluginmigrations"
	"github.com/gopherium/gophenberg/internal/postgres"
	"github.com/gopherium/gophenberg/internal/sqlite"
)

// pluginMigrationTimeoutFrom reads how long one plugin's migration files may run, ten minutes by default.
func pluginMigrationTimeoutFrom(getenv func(string) string) (time.Duration, error) {
	return settingsEnv(getenv).Duration("PLUGIN_MIGRATION_TIMEOUT", 10*time.Minute)
}

// pluginMigrationOptions returns what the site runs each plugin's migration files with, its lines going to logger.
func (s site) pluginMigrationOptions(logger *slog.Logger) pluginmigrations.Options {
	return pluginmigrations.Options{
		Versions: s.migrationVersions, Engine: s.lane.Engine(), EnginesByPlugin: s.pluginEngines,
		Lock: s.lockPluginMigrations, Run: s.runPluginMigrations, Timeout: s.pluginMigrationTimeout, Logger: logger,
	}
}

// postgresPluginMigrationLocker returns what takes the plugin migration lock on the site's handle db.
func postgresPluginMigrationLocker(db *sql.DB) pluginmigrations.Locker {
	return func(ctx context.Context) (func() error, error) {
		return postgres.LockPluginMigrations(ctx, db)
	}
}

// sqlitePluginMigrationLocker returns what takes db's plugin migration lock, reading env's lock settings each take.
func sqlitePluginMigrationLocker(env gonsole.Env, db *sql.DB) pluginmigrations.Locker {
	return func(ctx context.Context) (func() error, error) {
		opts, err := sqlite.MigrateOptionsFrom(env)
		if err != nil {
			return nil, err
		}
		return sqlite.LockPluginMigrations(ctx, db, opts)
	}
}

// postgresPluginMigrationRunner returns the runner of plugin migration files on the site's handle db.
func postgresPluginMigrationRunner(db *sql.DB) pluginmigrations.Runner {
	return func(ctx context.Context, versionTable string, files fs.FS) (int64, error) {
		return postgres.MigratePlugin(ctx, db, versionTable, files)
	}
}

// sqlitePluginMigrationRunner returns the runner of plugin migration files on db, reading env's lock settings each run.
func sqlitePluginMigrationRunner(env gonsole.Env, db *sql.DB) pluginmigrations.Runner {
	return func(ctx context.Context, versionTable string, files fs.FS) (int64, error) {
		opts, err := sqlite.MigrateOptionsFrom(env)
		if err != nil {
			return 0, err
		}
		return sqlite.MigratePlugin(ctx, db, versionTable, files, opts)
	}
}
