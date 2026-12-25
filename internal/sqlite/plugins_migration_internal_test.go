// SPDX-License-Identifier: Apache-2.0

package sqlite

import (
	"database/sql"
	"testing"
	"time"

	dbsqlite "github.com/gopherium/framework/dbkit/sqlite"
	"github.com/gopherium/framework/dbkit/sqlite/sqlitetest"
	authkitsqlite "github.com/gopherium/gouncer/authkit/sqlite"
	"github.com/pressly/goose/v3"
)

// pauseStepVersion is the migration that keeps the step a paused plugin failed at apart from its error.
const pauseStepVersion = 29

// migrationVersionColumnVersion is the migration that keeps on each plugin record the migration version it applied.
const migrationVersionColumnVersion = 31

// pluginRow is one plugin record as the table holds it, each column read as text.
type pluginRow struct {
	state, lastError, step, migrationVersion string
}

// databaseBeforePauseSteps returns a database before pause steps and its migration provider.
func databaseBeforePauseSteps(t *testing.T) (*sql.DB, *goose.Provider) {
	t.Helper()
	settings := Settings{
		BusyTimeout: 5 * time.Second, BusyPoll: 10 * time.Millisecond, CacheSize: 2048, MaxConns: 4,
		Synchronous: dbsqlite.SynchronousFull,
	}
	database := sqlitetest.Open(t, settings.Options())
	opts := authkitsqlite.MigrateOptions{LockWait: 5 * time.Second, LockPoll: 10 * time.Millisecond}
	if err := authkitsqlite.Migrate(t.Context(), database, opts); err != nil {
		t.Fatalf("migrating the account tables: %v", err)
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, database, migrationSource,
		goose.WithTableName(versionTable), goose.WithDisableGlobalRegistry(true))
	if err != nil {
		t.Fatalf("building the migration runner: %v", err)
	}
	if _, err := provider.UpTo(t.Context(), pauseStepVersion-1); err != nil {
		t.Fatalf("migrating to the shape before pause steps: %v", err)
	}
	return database, provider
}

func TestPauseStepMigrationKeepsAPausedRecordAsItWasWithAnEmptyStep(t *testing.T) {
	t.Parallel()

	database, provider := databaseBeforePauseSteps(t)
	const pauseError = "pluginkit: notes register: the title is too long"
	if _, err := database.ExecContext(t.Context(),
		"INSERT INTO core_plugins (id, state, last_error) VALUES ('notes', 'paused', ?)", pauseError,
	); err != nil {
		t.Fatalf("storing a paused plugin before the migration: %v", err)
	}

	if _, err := provider.Up(t.Context()); err != nil {
		t.Fatalf("migrating the stored plugin: %v, want nil", err)
	}

	var row pluginRow
	err := database.QueryRowContext(t.Context(), "SELECT state, last_error, step FROM core_plugins WHERE id = 'notes'").
		Scan(&row.state, &row.lastError, &row.step)
	if wantRow := (pluginRow{state: "paused", lastError: pauseError}); err != nil || row != wantRow {
		t.Errorf("the notes record = %+v (%v), want %+v, its old error kept and its step empty", row, err, wantRow)
	}
}

// databaseBeforeMigrationVersions returns a database before migration versions and its migration provider.
func databaseBeforeMigrationVersions(t *testing.T) (*sql.DB, *goose.Provider) {
	t.Helper()
	database, provider := databaseBeforePauseSteps(t)
	if _, err := provider.UpTo(t.Context(), migrationVersionColumnVersion-1); err != nil {
		t.Fatalf("migrating to the shape before migration versions: %v", err)
	}
	return database, provider
}

func TestMigrationVersionMigrationKeepsEachRecordAsItWasWithAnEmptyVersion(t *testing.T) {
	t.Parallel()

	database, provider := databaseBeforeMigrationVersions(t)
	const pauseError = "pluginkit: notes migrate: the items table is missing"
	if _, err := database.ExecContext(t.Context(), `INSERT INTO core_plugins (id, state, last_error, step)
		VALUES ('feed', 'active', '', ''), ('notes', 'paused', ?, 'migrate')`, pauseError,
	); err != nil {
		t.Fatalf("storing an active and a paused plugin before the migration: %v", err)
	}

	if _, err := provider.Up(t.Context()); err != nil {
		t.Fatalf("migrating the stored plugins: %v, want nil", err)
	}

	for id, wantRow := range map[string]pluginRow{
		"feed":  {state: "active"},
		"notes": {state: "paused", lastError: pauseError, step: "migrate"},
	} {
		var row pluginRow
		err := database.QueryRowContext(t.Context(),
			"SELECT state, last_error, step, migration_version FROM core_plugins WHERE id = ?", id,
		).Scan(&row.state, &row.lastError, &row.step, &row.migrationVersion)
		if err != nil || row != wantRow {
			t.Errorf("the %s record = %+v (%v), want %+v, kept as it was with an empty migration version", id, row, err,
				wantRow)
		}
	}
}
