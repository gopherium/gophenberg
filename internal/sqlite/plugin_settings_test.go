// SPDX-License-Identifier: Apache-2.0

package sqlite_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/gopherium/framework/dbkit"

	"github.com/gopherium/gophenberg/internal/pluginsettings"
	"github.com/gopherium/gophenberg/internal/sqlite"
	"github.com/gopherium/gophenberg/internal/sqlite/db"
)

// changingNotes is the text a failed transaction of a change of the notes plugin starts with.
const changingNotes = `sqlite: changing the settings of the plugin "notes": `

// pluginSettingCall is one store call with the statement it runs and the text its failure starts with.
type pluginSettingCall struct {
	name, statement, prefix string
	call                    func(ctx context.Context, store *sqlite.PluginSettingStore) error
}

// answeringWith returns a change that ignores what was held and answers values.
func answeringWith(values map[string]string) func(map[string]string) (map[string]string, error) {
	return func(map[string]string) (map[string]string, error) {
		return values, nil
	}
}

// readPluginSettings reads every saved value through store, answering only the error.
func readPluginSettings(ctx context.Context, store *sqlite.PluginSettingStore) error {
	_, err := store.Saved(ctx)
	return err
}

// saveTitle saves a title for the notes plugin through store.
func saveTitle(ctx context.Context, store *sqlite.PluginSettingStore) error {
	return store.Change(ctx, "notes", answeringWith(map[string]string{"title": "Field Notes"}))
}

// recordPlugins adds an active record for each plugin id to the file behind handle.
func recordPlugins(t *testing.T, handle *sql.DB, ids ...string) {
	t.Helper()
	records := sqlite.NewPluginStore(handle)
	for _, id := range ids {
		if err := records.Activate(t.Context(), id); err != nil {
			t.Fatalf("adding the plugin record %s: %v", id, err)
		}
	}
}

// wantPluginSettings fails the test unless store reads back exactly want.
func wantPluginSettings(t *testing.T, store *sqlite.PluginSettingStore, want map[string]map[string]string) {
	t.Helper()
	saved, err := store.Saved(t.Context())
	if err != nil || !reflect.DeepEqual(saved, want) {
		t.Errorf("Saved() = %v (%v), want %v", saved, err, want)
	}
}

// pluginSettingStatements are the statements of the plugin settings store, each with a call that runs it.
var pluginSettingStatements = []pluginSettingCall{
	{"a read names the plugin settings", db.ListPluginSettings, "sqlite: reading the plugin settings: ",
		readPluginSettings},
	{"a change names the record it looks for", db.FindPluginRecord, `sqlite: finding the plugin record "notes": `,
		saveTitle},
	{"a change names the plugin whose values it reads", db.HeldPluginSettings,
		`sqlite: reading the settings of the plugin "notes": `, saveTitle},
	{"a change names the plugin whose values it writes", db.SetPluginSettings,
		`sqlite: writing the settings of the plugin "notes": `, saveTitle},
}

func TestPluginSettingStoreReportsAStatementThatFails(t *testing.T) {
	t.Parallel()

	for _, tc := range pluginSettingStatements {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			handle, faults := faultyHandle(t)
			recordPlugins(t, handle, "notes")
			faults.FailStatement(tc.statement, errPlanted)

			err := tc.call(t.Context(), sqlite.NewPluginSettingStore(handle))

			wantPlanted(t, err, tc.prefix)
			if errors.Is(err, pluginsettings.ErrNoRecord) {
				t.Errorf("error = %v, want the failed statement never taken for a missing record", err)
			}
		})
	}
}

func TestPluginSettingChangeSavesNothingWhenItsCommitFails(t *testing.T) {
	t.Parallel()

	handle, faults := faultyHandle(t)
	recordPlugins(t, handle, "notes")
	store := sqlite.NewPluginSettingStore(handle)
	faults.FailNextCommit(errPlanted)

	err := saveTitle(t.Context(), store)

	wantPlanted(t, err, changingNotes)
	wantPluginSettings(t, store, map[string]map[string]string{})
}

func TestPluginSettingChangeBehindAnotherWriterAnswersDbkitsBusyClass(t *testing.T) {
	t.Parallel()

	handle := impatientHandle(t)
	recordPlugins(t, handle, "notes")
	holdWrites(t, handle)

	err := saveTitle(t.Context(), sqlite.NewPluginSettingStore(handle))

	if !errors.Is(err, dbkit.ErrBusy) || !strings.HasPrefix(fmt.Sprint(err), changingNotes) {
		t.Errorf("Change() behind another writer = %v, want dbkit.ErrBusy under %q", err, changingNotes)
	}
}

func TestPluginSettingsBehindAnExclusiveConnectionAnswerDbkitsBusyClass(t *testing.T) {
	t.Parallel()

	handle := impatientHandle(t)
	store := sqlite.NewPluginSettingStore(handle)
	recordPlugins(t, handle, "notes")
	owner := otherWriter(t, handle)
	for _, statement := range []string{"PRAGMA locking_mode=EXCLUSIVE", "BEGIN IMMEDIATE",
		"INSERT INTO core_plugin_settings (plugin_id, key, value) VALUES ('notes', 'title', 'held')", "COMMIT"} {
		if _, err := owner.ExecContext(t.Context(), statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}

	err := readPluginSettings(t.Context(), store)

	named := strings.HasPrefix(fmt.Sprint(err), "sqlite: reading the plugin settings: ")
	if !errors.Is(err, dbkit.ErrBusy) || !named {
		t.Errorf("Saved() behind an exclusive connection = %v, want dbkit.ErrBusy under the read", err)
	}
}

func TestPluginSettingChangesOfOnePluginRunOneAfterAnotherFromNothingSaved(t *testing.T) {
	t.Parallel()

	handle := migrated(t)
	recordPlugins(t, handle, "notes")
	store := sqlite.NewPluginSettingStore(handle)
	var group sync.WaitGroup
	for range 20 {
		group.Go(func() {
			if err := store.Change(t.Context(), "notes", counted); err != nil {
				t.Errorf("Change() error = %v, want nil", err)
			}
		})
	}
	group.Wait()

	wantPluginSettings(t, store, map[string]map[string]string{"notes": {"count": "20"}})
}
