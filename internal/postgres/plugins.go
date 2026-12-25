// SPDX-License-Identifier: Apache-2.0

package postgres

import (
	"context"
	"fmt"

	dbkitpg "github.com/gopherium/framework/dbkit/postgres"
	"github.com/gopherium/framework/pluginkit"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gopherium/gophenberg/internal/pluginmigrations"
	"github.com/gopherium/gophenberg/internal/postgres/db"
)

// recordPluginMigrationVersionQuery records $2 as the migration version of the plugin $1 unless it holds a higher one.
const recordPluginMigrationVersionQuery = `INSERT INTO core.plugins AS recorded
    (id, state, last_error, step, migration_version)
VALUES ($1, 'active', '', '', $2)
ON CONFLICT (id) DO UPDATE
SET migration_version = excluded.migration_version
WHERE CASE
    WHEN recorded.migration_version ~ '^[1-9][0-9]{0,18}:[0-9a-f]{64}$'
        AND excluded.migration_version ~ '^[1-9][0-9]{0,18}:[0-9a-f]{64}$'
        THEN split_part(recorded.migration_version, ':', 1)::numeric > 9223372036854775807
            OR split_part(recorded.migration_version, ':', 1)::numeric
                <= split_part(excluded.migration_version, ':', 1)::numeric
    ELSE true
END`

// PluginStore meets the plugin record store contract.
var _ pluginkit.PluginStore = (*PluginStore)(nil)

// PluginStore meets the migration store contract.
var _ pluginkit.MigrationStore = (*PluginStore)(nil)

// PluginStore keeps each plugin's state, the step and error of a pause and its migration version, in the core schema.
type PluginStore struct {
	queries *db.Queries
	conn    db.DBTX
}

// NewPluginStore returns a [PluginStore] backed by pool.
func NewPluginStore(pool *pgxpool.Pool) *PluginStore {
	conn := classified{conn: pool}
	return &PluginStore{queries: db.New(conn), conn: conn}
}

// Records returns every plugin record, keyed by plugin id, in one read.
func (s *PluginStore) Records(ctx context.Context) (map[string]pluginkit.PluginRecord, error) {
	rows, err := s.queries.ListPlugins(ctx)
	if err != nil {
		return nil, fmt.Errorf("postgres: reading the plugin records: %w", err)
	}
	records := make(map[string]pluginkit.PluginRecord, len(rows))
	for _, row := range rows {
		records[row.ID] = pluginkit.PluginRecord{
			ID: row.ID, State: pluginkit.PluginState(row.State), Step: pluginkit.Step(row.Step), LastError: row.LastError,
		}
	}
	return records, nil
}

// Activate marks the plugin id active and clears its step and its error, adding its record when it has none.
func (s *PluginStore) Activate(ctx context.Context, id string) error {
	if err := s.queries.ActivatePlugin(ctx, id); err != nil {
		return fmt.Errorf("postgres: activating the plugin %q: %w", id, err)
	}
	return nil
}

// Pause marks the plugin id paused at step with reason, its own error, adding its record when it has none.
func (s *PluginStore) Pause(ctx context.Context, id string, step pluginkit.Step, reason string) error {
	paused := db.PausePluginParams{ID: id, LastError: reason, Step: string(step)}
	if err := s.queries.PausePlugin(ctx, paused); err != nil {
		return fmt.Errorf("postgres: pausing the plugin %q: %w", id, err)
	}
	return nil
}

// Versions returns the migration version each plugin last applied, keyed by plugin id, in one read.
func (s *PluginStore) Versions(ctx context.Context) (map[string]string, error) {
	rows, err := s.queries.ListPluginMigrationVersions(ctx)
	if err != nil {
		return nil, fmt.Errorf("postgres: reading the plugin migration versions: %w", err)
	}
	versions := make(map[string]string, len(rows))
	for _, row := range rows {
		versions[row.ID] = row.MigrationVersion
	}
	return versions, nil
}

// Record keeps version as the migration version the plugin id applied, adding an active record when it has none.
func (s *PluginStore) Record(ctx context.Context, id, version string) error {
	if _, err := s.conn.Exec(ctx, recordPluginMigrationVersionQuery, id, version); err != nil {
		return fmt.Errorf("postgres: recording the migration version of the plugin %q: %w", id, err)
	}
	return nil
}

// versionStatementsOf returns the statements that record the versions of migrationRun, each under its file number.
func versionStatementsOf(migrationRun pluginmigrations.MigrationRun) map[int64]dbkitpg.VersionStatement {
	statements := make(map[int64]dbkitpg.VersionStatement, len(migrationRun.VersionsByFileNumber))
	for fileNumber, version := range migrationRun.VersionsByFileNumber {
		statements[fileNumber] = dbkitpg.VersionStatement{
			Query: recordPluginMigrationVersionQuery, Args: []any{migrationRun.PluginID, version},
		}
	}
	return statements
}
