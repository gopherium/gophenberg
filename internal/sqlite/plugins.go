// SPDX-License-Identifier: Apache-2.0

package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	dbsqlite "github.com/gopherium/framework/dbkit/sqlite"
	"github.com/gopherium/framework/pluginkit"

	"github.com/gopherium/gophenberg/internal/pluginmigrations"
	"github.com/gopherium/gophenberg/internal/sqlite/db"
)

// PluginStore meets the plugin record store contract.
var _ pluginkit.PluginStore = (*PluginStore)(nil)

// PluginStore meets the migration store contract.
var _ pluginkit.MigrationStore = (*PluginStore)(nil)

// PluginStore keeps each plugin's state, the step and error of a pause and its migration version, in the SQLite file.
type PluginStore struct {
	queries *db.Queries
}

// NewPluginStore returns a [PluginStore] on the site's one SQLite handle.
func NewPluginStore(handle *sql.DB) *PluginStore {
	return &PluginStore{queries: db.New(handle)}
}

// Records returns every plugin record, keyed by plugin id, in one read.
func (s *PluginStore) Records(ctx context.Context) (map[string]pluginkit.PluginRecord, error) {
	rows, err := s.queries.ListPlugins(ctx)
	if err != nil {
		return nil, failed("reading the plugin records", err)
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
		return failed(fmt.Sprintf("activating the plugin %q", id), err)
	}
	return nil
}

// Pause marks the plugin id paused at step with reason, its own error, adding its record when it has none.
func (s *PluginStore) Pause(ctx context.Context, id string, step pluginkit.Step, reason string) error {
	paused := db.PausePluginParams{ID: id, LastError: reason, Step: string(step)}
	if err := s.queries.PausePlugin(ctx, paused); err != nil {
		return failed(fmt.Sprintf("pausing the plugin %q", id), err)
	}
	return nil
}

// Versions returns the migration version each plugin last applied, keyed by plugin id, in one read.
func (s *PluginStore) Versions(ctx context.Context) (map[string]string, error) {
	rows, err := s.queries.ListPluginMigrationVersions(ctx)
	if err != nil {
		return nil, failed("reading the plugin migration versions", err)
	}
	versions := make(map[string]string, len(rows))
	for _, row := range rows {
		versions[row.ID] = row.MigrationVersion
	}
	return versions, nil
}

// Record keeps version as the migration version the plugin id applied, adding an active record when it has none.
func (s *PluginStore) Record(ctx context.Context, id, version string) error {
	versionRow := db.RecordPluginMigrationVersionParams{ID: id, MigrationVersion: version}
	if err := s.queries.RecordPluginMigrationVersion(ctx, versionRow); err != nil {
		return failed(fmt.Sprintf("recording the migration version of the plugin %q", id), err)
	}
	return nil
}

// versionStatementsOf returns the statements that record the versions of migrationRun, each under its file number.
func versionStatementsOf(migrationRun pluginmigrations.MigrationRun) map[int64]dbsqlite.VersionStatement {
	statements := make(map[int64]dbsqlite.VersionStatement, len(migrationRun.VersionsByFileNumber))
	for fileNumber, version := range migrationRun.VersionsByFileNumber {
		statements[fileNumber] = dbsqlite.VersionStatement{
			Query: db.RecordPluginMigrationVersion, Args: []any{migrationRun.PluginID, version},
		}
	}
	return statements
}
