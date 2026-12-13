// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"database/sql"
	"log/slog"
	"time"

	"github.com/gopherium/framework/gonsole"
	"github.com/jackc/pgx/v5"

	"github.com/gopherium/gophenberg/internal/pluginmigrations"
	"github.com/gopherium/gophenberg/internal/postgres"
	"github.com/gopherium/gophenberg/internal/sqlite"
)

// pluginMigrationTimeoutFrom reads how long one plugin may wait for the lock and run its files, ten minutes by default.
func pluginMigrationTimeoutFrom(getenv func(string) string) (time.Duration, error) {
	return settingsEnv(getenv).Duration("PLUGIN_MIGRATION_TIMEOUT", 10*time.Minute)
}

// pluginMigrationOptions returns what the site runs each plugin's migration files with, its lines going to logger.
func (s site) pluginMigrationOptions(logger *slog.Logger) pluginmigrations.Options {
	return pluginmigrations.Options{
		Versions: s.migrationVersions, Engine: s.pluginShare.Engine(), EnginesByPlugin: s.pluginEngines,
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

// postgresPluginMigrationRunner returns the runner of plugin migration files, opening a session from config each run.
func postgresPluginMigrationRunner(config *pgx.ConnConfig) pluginmigrations.Runner {
	return func(ctx context.Context, migrationRun pluginmigrations.MigrationRun) error {
		return postgres.MigratePlugin(ctx, config, migrationRun)
	}
}

// sqlitePluginMigrationRunner returns the runner of plugin migration files on db, reading env's lock settings each run.
func sqlitePluginMigrationRunner(env gonsole.Env, db *sql.DB) pluginmigrations.Runner {
	return func(ctx context.Context, migrationRun pluginmigrations.MigrationRun) error {
		opts, err := sqlite.MigrateOptionsFrom(env)
		if err != nil {
			return err
		}
		return sqlite.MigratePlugin(ctx, db, migrationRun, opts)
	}
}
