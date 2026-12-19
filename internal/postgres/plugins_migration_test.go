// SPDX-License-Identifier: Apache-2.0

package postgres_test

import (
	"database/sql"
	"testing"

	authkitpg "github.com/gopherium/gouncer/authkit/postgres"
	"github.com/peterldowns/pgtestdb"
	"github.com/pressly/goose/v3"

	"github.com/gopherium/gophenberg/internal/testdb"
)

// pauseStepVersion is the migration that keeps the step a paused plugin failed at apart from its error.
const pauseStepVersion = 29

// migrationVersionColumnVersion is the migration that keeps on each plugin record the migration version it applied.
const migrationVersionColumnVersion = 31

// pluginRow is one plugin record as the table holds it, each column read as text.
type pluginRow struct {
	state, lastError, step, migrationVersion string
}

// beforePauseSteps returns a database migrated to the shape before pause steps and the provider that carries it on.
func beforePauseSteps(t *testing.T) (*sql.DB, *goose.Provider) {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping database test in short mode")
	}
	databaseURL := testdb.New(t, pgtestdb.NoopMigrator{})
	if err := authkitpg.Migrate(t.Context(), databaseURL); err != nil {
		t.Fatalf("auth Migrate() error = %v, want nil", err)
	}
	db := testdb.Open(t, databaseURL)
	provider := coreProvider(t, db)
	if _, err := provider.UpTo(t.Context(), pauseStepVersion-1); err != nil {
		t.Fatalf("migrating to the shape before pause steps: %v", err)
	}
	return db, provider
}

func TestPauseStepMigrationKeepsAPausedRecordAsItWasWithAnEmptyStep(t *testing.T) {
	t.Parallel()

	db, provider := beforePauseSteps(t)
	const pauseError = "pluginkit: notes register: the title is too long"
	if _, err := db.Exec(
		`INSERT INTO core.plugins (id, state, last_error) VALUES ('notes', 'paused', $1)`, pauseError,
	); err != nil {
		t.Fatalf("storing a paused plugin before the migration: %v", err)
	}

	if _, err := provider.Up(t.Context()); err != nil {
		t.Fatalf("migrating the stored plugin: %v, want nil", err)
	}

	var row pluginRow
	err := db.QueryRow(`SELECT state, last_error, step FROM core.plugins WHERE id = 'notes'`).
		Scan(&row.state, &row.lastError, &row.step)
	if want := (pluginRow{state: "paused", lastError: pauseError}); err != nil || row != want {
		t.Errorf("the notes record = %+v (%v), want %+v, its old error kept and its step empty", row, err, want)
	}
}

// beforeMigrationVersions returns a database before migration versions and the provider that carries it on.
func beforeMigrationVersions(t *testing.T) (*sql.DB, *goose.Provider) {
	t.Helper()
	db, provider := beforePauseSteps(t)
	if _, err := provider.UpTo(t.Context(), migrationVersionColumnVersion-1); err != nil {
		t.Fatalf("migrating to the shape before migration versions: %v", err)
	}
	return db, provider
}

func TestMigrationVersionMigrationKeepsEachRecordAsItWasWithAnEmptyVersion(t *testing.T) {
	t.Parallel()

	db, provider := beforeMigrationVersions(t)
	const pauseError = "pluginkit: notes migrate: the items table is missing"
	if _, err := db.Exec(`INSERT INTO core.plugins (id, state, last_error, step)
		VALUES ('feed', 'active', '', ''), ('notes', 'paused', $1, 'migrate')`, pauseError,
	); err != nil {
		t.Fatalf("storing an active and a paused plugin before the migration: %v", err)
	}

	if _, err := provider.Up(t.Context()); err != nil {
		t.Fatalf("migrating the stored plugins: %v, want nil", err)
	}

	for id, want := range map[string]pluginRow{
		"feed":  {state: "active"},
		"notes": {state: "paused", lastError: pauseError, step: "migrate"},
	} {
		var row pluginRow
		err := db.QueryRow(`SELECT state, last_error, step, migration_version FROM core.plugins WHERE id = $1`, id).
			Scan(&row.state, &row.lastError, &row.step, &row.migrationVersion)
		if err != nil || row != want {
			t.Errorf("the %s record = %+v (%v), want %+v, kept as it was with an empty migration version", id, row, err, want)
		}
	}
}
