// SPDX-License-Identifier: Apache-2.0

package postgres

import (
	"context"
	"errors"
	"fmt"

	dbkitpg "github.com/gopherium/framework/dbkit/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gopherium/gophenberg/internal/pluginsettings"
	"github.com/gopherium/gophenberg/internal/postgres/db"
)

// PluginSettingStore meets the plugin settings store contract.
var _ pluginsettings.Store = (*PluginSettingStore)(nil)

// PluginSettingStore keeps the plugin settings an administrator saved in the core schema.
type PluginSettingStore struct {
	pool    *pgxpool.Pool
	queries *db.Queries
}

// NewPluginSettingStore returns a [PluginSettingStore] backed by pool.
func NewPluginSettingStore(pool *pgxpool.Pool) *PluginSettingStore {
	return &PluginSettingStore{pool: pool, queries: db.New(classified{conn: pool})}
}

// Saved returns every saved value in one read, keyed by plugin id and then by setting key.
func (s *PluginSettingStore) Saved(ctx context.Context) (map[string]map[string]string, error) {
	rows, err := s.queries.ListPluginSettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("postgres: reading the plugin settings: %w", err)
	}
	saved := make(map[string]map[string]string)
	for _, row := range rows {
		values, found := saved[row.PluginID]
		if !found {
			values = make(map[string]string)
			saved[row.PluginID] = values
		}
		values[row.Key] = row.Value
	}
	return saved, nil
}

// Change locks plugin id's record, hands change its saved values and saves each value it answers, every one or none.
func (s *PluginSettingStore) Change(
	ctx context.Context, id string, change func(held map[string]string) (map[string]string, error),
) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("postgres: changing the settings of the plugin %q: %w", id, dbkitpg.Classify(err))
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := changeHeld(ctx, db.New(classified{conn: tx}), id, change); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("postgres: changing the settings of the plugin %q: %w", id, dbkitpg.Classify(err))
	}
	return nil
}

// changeHeld locks plugin id's record through queries, hands change the values held for it and writes its answer.
func changeHeld(
	ctx context.Context, queries *db.Queries, id string, change func(held map[string]string) (map[string]string, error),
) error {
	if err := lockRecord(ctx, queries, id); err != nil {
		return err
	}
	held, err := heldValues(ctx, queries, id)
	if err != nil {
		return err
	}
	answer, err := change(held)
	if err != nil {
		return err
	}
	return writeValues(ctx, queries, id, answer)
}

// lockRecord locks plugin id's record through queries, answering ErrNoRecord when no record has the id.
func lockRecord(ctx context.Context, queries *db.Queries, id string) error {
	_, err := queries.LockPluginRecord(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("postgres: locking the plugin record %q: %w", id, pluginsettings.ErrNoRecord)
	}
	if err != nil {
		return fmt.Errorf("postgres: locking the plugin record %q: %w", id, err)
	}
	return nil
}

// heldValues returns the values saved for plugin id through queries, an empty map when none is.
func heldValues(ctx context.Context, queries *db.Queries, id string) (map[string]string, error) {
	rows, err := queries.HeldPluginSettings(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("postgres: reading the settings of the plugin %q: %w", id, err)
	}
	held := make(map[string]string, len(rows))
	for _, row := range rows {
		held[row.Key] = row.Value
	}
	return held, nil
}

// writeValues saves each value of answer for plugin id through queries, adding a new key and replacing a held one.
func writeValues(ctx context.Context, queries *db.Queries, id string, answer map[string]string) error {
	keys := make([]string, 0, len(answer))
	values := make([]string, 0, len(answer))
	for key, value := range answer {
		keys = append(keys, key)
		values = append(values, value)
	}
	err := queries.SetPluginSettings(ctx, db.SetPluginSettingsParams{PluginID: id, Keys: keys, ChangedValues: values})
	if err != nil {
		return fmt.Errorf("postgres: writing the settings of the plugin %q: %w", id, err)
	}
	return nil
}
