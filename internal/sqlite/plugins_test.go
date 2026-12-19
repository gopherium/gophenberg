// SPDX-License-Identifier: Apache-2.0

package sqlite_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/gopherium/framework/dbkit"
	"github.com/gopherium/framework/pluginkit"

	"github.com/gopherium/gophenberg/internal/sqlite"
	"github.com/gopherium/gophenberg/internal/sqlite/db"
)

// notesVersion is a migration version of the plugin notes, its highest file number and the hash of its files.
const notesVersion = "1:9f86d081"

// pluginCall is one call of the plugin store with the statement it runs and the text its failure starts with.
type pluginCall struct {
	name, statement, prefix string
	call                    func(ctx context.Context, store *sqlite.PluginStore) error
}

// pluginWrites are the writes of the plugin store, each on the plugin events.
var pluginWrites = []pluginCall{
	{"an activation names its plugin", db.ActivatePlugin, `sqlite: activating the plugin "events": `,
		func(ctx context.Context, store *sqlite.PluginStore) error {
			return store.Activate(ctx, "events")
		}},
	{"a pause names its plugin", db.PausePlugin, `sqlite: pausing the plugin "events": `,
		func(ctx context.Context, store *sqlite.PluginStore) error {
			return store.Pause(ctx, "events", pluginkit.StepRegister, "a setting is missing")
		}},
	{"a migration version names its plugin", db.RecordPluginMigrationVersion,
		`sqlite: recording the migration version of the plugin "events": `,
		func(ctx context.Context, store *sqlite.PluginStore) error {
			return store.Record(ctx, "events", "1:9f86d081")
		}},
}

// pluginReads are the reads of the plugin store.
var pluginReads = []pluginCall{
	{"a read names the plugin records", db.ListPlugins, "sqlite: reading the plugin records: ",
		func(ctx context.Context, store *sqlite.PluginStore) error {
			_, err := store.Records(ctx)
			return err
		}},
	{"a read names the plugin migration versions", db.ListPluginMigrationVersions,
		"sqlite: reading the plugin migration versions: ",
		func(ctx context.Context, store *sqlite.PluginStore) error {
			_, err := store.Versions(ctx)
			return err
		}},
}

// checkStoreHolds checks that store answers record as its one plugin record and versions as its migration versions.
func checkStoreHolds(
	t *testing.T, store *sqlite.PluginStore, record pluginkit.PluginRecord, versions map[string]string,
) {
	t.Helper()
	records := map[string]pluginkit.PluginRecord{record.ID: record}
	gotRecords, err := store.Records(t.Context())
	if err != nil || !maps.Equal(gotRecords, records) {
		t.Errorf("Records() = %+v (%v), want %+v", gotRecords, err, records)
	}
	gotVersions, err := store.Versions(t.Context())
	if err != nil || !maps.Equal(gotVersions, versions) {
		t.Errorf("Versions() = %v (%v), want %v", gotVersions, err, versions)
	}
}

func TestPluginStoreKeepsTheMigrationVersionThroughAPauseAndAnActivation(t *testing.T) {
	t.Parallel()

	store := sqlite.NewPluginStore(migrated(t))
	if err := store.Record(t.Context(), "notes", notesVersion); err != nil {
		t.Fatalf("Record() error = %v, want the version kept", err)
	}
	notesVersions := map[string]string{"notes": notesVersion}

	if err := store.Pause(t.Context(), "notes", pluginkit.StepStart, "the port is taken"); err != nil {
		t.Fatalf("Pause() error = %v, want the record paused", err)
	}
	pausedRecord := pluginkit.PluginRecord{
		ID: "notes", State: pluginkit.PluginPaused, Step: pluginkit.StepStart, LastError: "the port is taken",
	}
	checkStoreHolds(t, store, pausedRecord, notesVersions)
	if err := store.Activate(t.Context(), "notes"); err != nil {
		t.Fatalf("Activate() error = %v, want the record active", err)
	}
	checkStoreHolds(t, store, pluginkit.PluginRecord{ID: "notes", State: pluginkit.PluginActive}, notesVersions)
}

func TestPluginStoreRecordsAMigrationVersionAndLeavesAPauseAlone(t *testing.T) {
	t.Parallel()

	store := sqlite.NewPluginStore(migrated(t))
	if err := store.Pause(t.Context(), "notes", pluginkit.StepMigrate, "the items table is missing"); err != nil {
		t.Fatalf("Pause() error = %v, want the record paused", err)
	}

	if err := store.Record(t.Context(), "notes", notesVersion); err != nil {
		t.Fatalf("Record() error = %v, want the version kept", err)
	}

	pausedRecord := pluginkit.PluginRecord{
		ID: "notes", State: pluginkit.PluginPaused, Step: pluginkit.StepMigrate, LastError: "the items table is missing",
	}
	checkStoreHolds(t, store, pausedRecord, map[string]string{"notes": notesVersion})
}

func TestPluginStoreAddsAnActiveRecordWithTheMigrationVersionOfAPluginItHasNoRecordOf(t *testing.T) {
	t.Parallel()

	store := sqlite.NewPluginStore(migrated(t))

	if err := store.Record(t.Context(), "notes", notesVersion); err != nil {
		t.Fatalf("Record() error = %v, want the record added", err)
	}

	activeRecord := pluginkit.PluginRecord{ID: "notes", State: pluginkit.PluginActive}
	checkStoreHolds(t, store, activeRecord, map[string]string{"notes": notesVersion})
}

func TestPluginStoreKeepsARecordedVersionWhoseFileNumberIsHigherThanTheOneItIsGiven(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		recordedVersion, givenVersion, want string
	}{
		"a lower file number": {
			recordedVersion: "10:fcde2b2e", givenVersion: "9:2c26b46b", want: "10:fcde2b2e",
		},
		"the same file number": {
			recordedVersion: "1:2c26b46b", givenVersion: "1:9f86d081", want: "1:9f86d081",
		},
		"a higher file number": {
			recordedVersion: "9:2c26b46b", givenVersion: "10:fcde2b2e", want: "10:fcde2b2e",
		},
		"a recorded text no version writes": {
			recordedVersion: "another program's", givenVersion: "1:9f86d081", want: "1:9f86d081",
		},
		"a given text no version writes": {
			recordedVersion: "1:9f86d081", givenVersion: "another program's", want: "another program's",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			store := sqlite.NewPluginStore(migrated(t))
			if err := store.Record(t.Context(), "notes", tc.recordedVersion); err != nil {
				t.Fatalf("Record() of the recorded version error = %v, want nil", err)
			}

			if err := store.Record(t.Context(), "notes", tc.givenVersion); err != nil {
				t.Fatalf("Record() of the given version error = %v, want nil", err)
			}

			if versions, err := store.Versions(t.Context()); err != nil || versions["notes"] != tc.want {
				t.Errorf("Versions() = %v (%v), want notes at %q", versions, err, tc.want)
			}
		})
	}
}

func TestPluginStoreListsNoMigrationVersionForARecordWithoutOne(t *testing.T) {
	t.Parallel()

	store := sqlite.NewPluginStore(migrated(t))

	if err := store.Activate(t.Context(), "feed"); err != nil {
		t.Fatalf("Activate() error = %v, want the record added", err)
	}

	checkStoreHolds(t, store, pluginkit.PluginRecord{ID: "feed", State: pluginkit.PluginActive}, map[string]string{})
}

func TestPluginStoreReportsAStatementThatFails(t *testing.T) {
	t.Parallel()

	for _, storeCall := range slices.Concat(pluginReads, pluginWrites) {
		t.Run(storeCall.name, func(t *testing.T) {
			t.Parallel()
			handle, faults := faultyHandle(t)
			faults.FailStatement(storeCall.statement, errPlanted)

			err := storeCall.call(t.Context(), sqlite.NewPluginStore(handle))

			wantPlanted(t, err, storeCall.prefix)
		})
	}
}

func TestPluginWritesBehindAnotherWriterAnswerDbkitsBusyClass(t *testing.T) {
	t.Parallel()

	for _, tc := range pluginWrites {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			handle := impatientHandle(t)
			holdWrites(t, handle)

			err := tc.call(t.Context(), sqlite.NewPluginStore(handle))

			if !errors.Is(err, dbkit.ErrBusy) || !strings.HasPrefix(fmt.Sprint(err), tc.prefix) {
				t.Errorf("the write behind another writer = %v, want dbkit.ErrBusy under %q", err, tc.prefix)
			}
		})
	}
}

func TestPluginRecordsBehindAnExclusiveConnectionAnswerDbkitsBusyClass(t *testing.T) {
	t.Parallel()

	handle := impatientHandle(t)
	store := sqlite.NewPluginStore(handle)
	if err := store.Activate(t.Context(), "events"); err != nil {
		t.Fatalf("Activate() error = %v, want the record added", err)
	}
	owner := otherWriter(t, handle)
	for _, statement := range []string{"PRAGMA locking_mode=EXCLUSIVE", "BEGIN IMMEDIATE",
		"UPDATE core_plugins SET last_error = 'held'", "COMMIT"} {
		if _, err := owner.ExecContext(t.Context(), statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}

	_, err := store.Records(t.Context())

	named := strings.HasPrefix(fmt.Sprint(err), "sqlite: reading the plugin records: ")
	if !errors.Is(err, dbkit.ErrBusy) || !named {
		t.Errorf("Records() behind an exclusive connection = %v, want dbkit.ErrBusy under the read", err)
	}
}
