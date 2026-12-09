// SPDX-License-Identifier: Apache-2.0

package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"

	"github.com/gopherium/gophenberg/internal/pluginsettings"
	"github.com/gopherium/gophenberg/internal/sqlite/db"
)

// PluginSettingStore meets the plugin settings store contract.
var _ pluginsettings.Store = (*PluginSettingStore)(nil)

// PluginSettingStore keeps the plugin settings an administrator saved in the site's SQLite file.
type PluginSettingStore struct {
	handle  *sql.DB
	queries *db.Queries
}

// NewPluginSettingStore returns a [PluginSettingStore] on the site's one SQLite handle.
func NewPluginSettingStore(handle *sql.DB) *PluginSettingStore {
	return &PluginSettingStore{handle: handle, queries: db.New(handle)}
}

// Saved returns every saved value in one read, keyed by plugin id and then by setting key.
func (s *PluginSettingStore) Saved(ctx context.Context) (map[string]map[string]string, error) {
	rows, err := s.queries.ListPluginSettings(ctx)
	if err != nil {
		return nil, failed("reading the plugin settings", err)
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

// Change hands change plugin id's saved values inside one write transaction and saves each value it answers.
func (s *PluginSettingStore) Change(
	ctx context.Context, id string, change func(held map[string]string) (map[string]string, error),
) error {
	action := fmt.Sprintf("changing the settings of the plugin %q", id)
	tx, err := s.handle.BeginTx(ctx, nil)
	if err != nil {
		return failed(action, err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := changePluginValues(ctx, s.queries.WithTx(tx), id, change); err != nil {
		return err
	}
	return failed(action, tx.Commit())
}

// changePluginValues finds plugin id's record through queries, hands change its held values and writes its answer.
func changePluginValues(
	ctx context.Context, queries *db.Queries, id string, change func(held map[string]string) (map[string]string, error),
) error {
	if err := findPluginRecord(ctx, queries, id); err != nil {
		return err
	}
	held, err := heldPluginValues(ctx, queries, id)
	if err != nil {
		return err
	}
	answer, err := change(held)
	if err != nil {
		return err
	}
	return writePluginValues(ctx, queries, id, answer)
}

// findPluginRecord looks for plugin id's record through queries, answering ErrNoRecord when no record has the id.
func findPluginRecord(ctx context.Context, queries *db.Queries, id string) error {
	_, err := queries.FindPluginRecord(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("sqlite: finding the plugin record %q: %w", id, pluginsettings.ErrNoRecord)
	}
	return failed(fmt.Sprintf("finding the plugin record %q", id), err)
}

// heldPluginValues returns the values saved for plugin id through queries, an empty map when none is.
func heldPluginValues(ctx context.Context, queries *db.Queries, id string) (map[string]string, error) {
	rows, err := queries.HeldPluginSettings(ctx, id)
	if err != nil {
		return nil, failed(fmt.Sprintf("reading the settings of the plugin %q", id), err)
	}
	held := make(map[string]string, len(rows))
	for _, row := range rows {
		held[row.Key] = row.Value
	}
	return held, nil
}

// writePluginValues saves each value of answer for plugin id through queries, adding new keys and replacing held ones.
func writePluginValues(ctx context.Context, queries *db.Queries, id string, answer map[string]string) error {
	changed := db.SetPluginSettingsParams{PluginID: id, ChangedValues: jsonObject(answer)}
	return failed(fmt.Sprintf("writing the settings of the plugin %q", id), queries.SetPluginSettings(ctx, changed))
}

// jsonObject returns values as the JSON object text the queries read with json_each, an empty object for none.
func jsonObject(values map[string]string) string {
	object := map[string]string{}
	maps.Copy(object, values)
	text, _ := json.Marshal(object)
	return string(text)
}
