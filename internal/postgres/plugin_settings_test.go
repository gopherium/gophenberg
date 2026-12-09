// SPDX-License-Identifier: Apache-2.0

package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/gopherium/framework/dbkit"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gopherium/gophenberg/internal/postgres"
)

// pluginSettingCall is one call of a plugin settings store under ctx, answering the error it ends with.
type pluginSettingCall func(ctx context.Context, store *postgres.PluginSettingStore) error

// pluginSettingFailure is one way the database fails a plugin settings store and what the store answers.
type pluginSettingFailure struct {
	name   string
	breaks func(t *testing.T, pool *pgxpool.Pool)
	call   pluginSettingCall
	want   string
	busy   bool
}

// pluginSettingStoreWithPool returns a plugin settings store over a fresh migrated database and the pool behind it.
func pluginSettingStoreWithPool(t *testing.T) (*postgres.PluginSettingStore, *pgxpool.Pool) {
	t.Helper()
	pool := migratedPool(t)
	return postgres.NewPluginSettingStore(pool), pool
}

// lockTimedPluginSettings returns a plugin settings store on pool's database that gives up on a held lock.
func lockTimedPluginSettings(t *testing.T, pool *pgxpool.Pool) *postgres.PluginSettingStore {
	t.Helper()
	return postgres.NewPluginSettingStore(lockTimedPool(t, pool.Config().ConnString()))
}

// activatePlugins adds an active record for each plugin id to the database behind pool.
func activatePlugins(t *testing.T, pool *pgxpool.Pool, ids ...string) {
	t.Helper()
	records := postgres.NewPluginStore(pool)
	for _, id := range ids {
		if err := records.Activate(t.Context(), id); err != nil {
			t.Fatalf("adding the plugin record %s: %v", id, err)
		}
	}
}

// answeringWith returns a change that ignores what was held and answers values.
func answeringWith(values map[string]string) func(map[string]string) (map[string]string, error) {
	return func(map[string]string) (map[string]string, error) {
		return values, nil
	}
}

// readAll reads every saved value through store, answering only the error.
func readAll(ctx context.Context, store *postgres.PluginSettingStore) error {
	_, err := store.Saved(ctx)
	return err
}

// saveTitle saves a title for the notes plugin through store.
func saveTitle(ctx context.Context, store *postgres.PluginSettingStore) error {
	return store.Change(ctx, "notes", answeringWith(map[string]string{"title": "Field Notes"}))
}

// saveTitleCancelled saves a title for the notes plugin through store under a context already cancelled.
func saveTitleCancelled(ctx context.Context, store *postgres.PluginSettingStore) error {
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	return saveTitle(cancelled, store)
}

// renameSettingsTable moves the plugin settings table out of the way of every statement.
func renameSettingsTable(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	sabotage(t, pool, "ALTER TABLE core.plugin_settings RENAME TO plugin_settings_gone")
}

// wantPluginSettings fails the test unless store reads back exactly want.
func wantPluginSettings(t *testing.T, store *postgres.PluginSettingStore, want map[string]map[string]string) {
	t.Helper()
	saved, err := store.Saved(t.Context())
	if err != nil || !reflect.DeepEqual(saved, want) {
		t.Errorf("Saved() = %v (%v), want %v", saved, err, want)
	}
}

// pluginSettingFailures are the ways the database fails a plugin settings store, each with the error it answers.
var pluginSettingFailures = []pluginSettingFailure{
	{
		name: "a read of a missing table", breaks: renameSettingsTable, call: readAll,
		want: "postgres: reading the plugin settings: ",
	},
	{
		name: "a read behind a locked table",
		breaks: func(t *testing.T, pool *pgxpool.Pool) {
			holdInRival(t, pool.Config().ConnString(), "LOCK TABLE core.plugin_settings IN ACCESS EXCLUSIVE MODE")
		},
		call: readAll, want: "postgres: reading the plugin settings: ", busy: true,
	},
	{
		name: "a change under a cancelled context", breaks: func(*testing.T, *pgxpool.Pool) {}, call: saveTitleCancelled,
		want: `postgres: changing the settings of the plugin "notes": `,
	},
	{
		name: "a change whose held values sit in a missing table", breaks: renameSettingsTable, call: saveTitle,
		want: `postgres: reading the settings of the plugin "notes": `,
	},
	{
		name: "a change whose write a trigger stops",
		breaks: func(t *testing.T, pool *pgxpool.Pool) {
			raiseOn(t, pool, "core.plugin_settings", "INSERT")
		},
		call: saveTitle, want: `postgres: writing the settings of the plugin "notes": `,
	},
	{
		name: "a change whose commit loses its serialization",
		breaks: func(t *testing.T, pool *pgxpool.Pool) {
			loseSerializationAtCommit(t, pool, "core.plugin_settings")
		},
		call: saveTitle, want: `postgres: changing the settings of the plugin "notes": `, busy: true,
	},
}

func TestPluginSettingStoreNamesEachFailureAndMarksABusyDatabase(t *testing.T) {
	t.Parallel()

	for _, c := range pluginSettingFailures {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			_, pool := pluginSettingStoreWithPool(t)
			activatePlugins(t, pool, "notes")
			c.breaks(t, pool)

			err := c.call(t.Context(), lockTimedPluginSettings(t, pool))

			if !strings.HasPrefix(fmt.Sprint(err), c.want) || errors.Is(err, dbkit.ErrBusy) != c.busy {
				t.Errorf("error = %v, want it under %q and dbkit.ErrBusy %v", err, c.want, c.busy)
			}
		})
	}
}

func TestPluginSettingStoreSavesNothingWhenItsCommitFails(t *testing.T) {
	t.Parallel()

	store, pool := pluginSettingStoreWithPool(t)
	activatePlugins(t, pool, "notes")
	loseSerializationAtCommit(t, pool, "core.plugin_settings")

	if err := saveTitle(t.Context(), store); err == nil {
		t.Fatal("Change() whose commit fails error = nil, want the failed commit")
	}

	wantPluginSettings(t, store, map[string]map[string]string{})
}

func TestPluginSettingChangesOfOnePluginQueueEvenWithNothingSaved(t *testing.T) {
	t.Parallel()

	store, pool := pluginSettingStoreWithPool(t)
	activatePlugins(t, pool, "notes", "gallery")
	timed := lockTimedPluginSettings(t, pool)
	var samePlugin, otherPlugin error

	err := store.Change(t.Context(), "notes", func(map[string]string) (map[string]string, error) {
		samePlugin = timed.Change(t.Context(), "notes", answeringWith(map[string]string{"title": "Trail Log"}))
		otherPlugin = timed.Change(t.Context(), "gallery", answeringWith(map[string]string{"title": "Trail Log"}))
		return map[string]string{"title": "Field Notes"}, nil
	})

	if err != nil || otherPlugin != nil {
		t.Fatalf("Change() = %v with a change of another plugin inside it %v, want both nil", err, otherPlugin)
	}
	locking := `postgres: locking the plugin record "notes": `
	if !errors.Is(samePlugin, dbkit.ErrBusy) || !strings.HasPrefix(fmt.Sprint(samePlugin), locking) {
		t.Errorf("a second change of notes while one runs = %v, want dbkit.ErrBusy under the record lock", samePlugin)
	}
	wantPluginSettings(t, store, map[string]map[string]string{
		"notes": {"title": "Field Notes"}, "gallery": {"title": "Trail Log"},
	})
}
