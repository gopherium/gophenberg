// SPDX-License-Identifier: Apache-2.0

package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/gopherium/framework/dbkit"
	"github.com/gopherium/framework/pluginkit"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gopherium/gophenberg/internal/postgres"
)

// notesVersion is a migration version of the plugin notes, its highest file number and the hash of its files.
const notesVersion = "1:9f86d081"

// versionText returns a migration version as the site writes it, with a files hash of 64 copies of hashDigit.
func versionText(highestNumber int, hashDigit string) string {
	return fmt.Sprintf("%d:%s", highestNumber, strings.Repeat(hashDigit, 64))
}

// pluginStoreWithPool returns a plugin store over a fresh migrated database and the pool behind it.
func pluginStoreWithPool(t *testing.T) (*postgres.PluginStore, *pgxpool.Pool) {
	t.Helper()
	pool := migratedPool(t)
	return postgres.NewPluginStore(pool), pool
}

// checkStoreHolds checks that store answers record as its one plugin record and versions as its migration versions.
func checkStoreHolds(
	t *testing.T, store *postgres.PluginStore, record pluginkit.PluginRecord, versions map[string]string,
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

	store, _ := pluginStoreWithPool(t)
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

	store, _ := pluginStoreWithPool(t)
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

	store, _ := pluginStoreWithPool(t)

	if err := store.Record(t.Context(), "notes", notesVersion); err != nil {
		t.Fatalf("Record() error = %v, want the record added", err)
	}

	activeRecord := pluginkit.PluginRecord{ID: "notes", State: pluginkit.PluginActive}
	checkStoreHolds(t, store, activeRecord, map[string]string{"notes": notesVersion})
}

func TestPluginStoreKeepsARecordedVersionWhoseFileNumberIsHigherThanTheOneItIsGiven(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		recordedVersion, givenVersion, wantVersion string
	}{
		"a lower file number": {
			recordedVersion: versionText(10, "c"), givenVersion: versionText(9, "b"), wantVersion: versionText(10, "c"),
		},
		"the same file number": {
			recordedVersion: versionText(1, "b"), givenVersion: versionText(1, "a"), wantVersion: versionText(1, "a"),
		},
		"a higher file number": {
			recordedVersion: versionText(9, "b"), givenVersion: versionText(10, "c"), wantVersion: versionText(10, "c"),
		},
		"a given text no version writes": {
			recordedVersion: versionText(1, "a"), givenVersion: "another program's", wantVersion: "another program's",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			store, _ := pluginStoreWithPool(t)
			if err := store.Record(t.Context(), "notes", testCase.recordedVersion); err != nil {
				t.Fatalf("Record() of the recorded version error = %v, want nil", err)
			}

			if err := store.Record(t.Context(), "notes", testCase.givenVersion); err != nil {
				t.Fatalf("Record() of the given version error = %v, want nil", err)
			}

			if versions, err := store.Versions(t.Context()); err != nil || versions["notes"] != testCase.wantVersion {
				t.Errorf("Versions() = %v (%v), want notes at %q", versions, err, testCase.wantVersion)
			}
		})
	}
}

func TestPluginStoreReplacesARecordedTextNoVersionWritesWhateverItsNumber(t *testing.T) {
	t.Parallel()

	filesHash := strings.Repeat("a", 64)
	givenVersion := versionText(1, "b")
	for name, recordedText := range map[string]string{
		"another program's text":       "another program's",
		"no colon":                     "2" + filesHash,
		"no number":                    ":" + filesHash,
		"a number of zero":             "0:" + filesHash,
		"a number below zero":          "-2:" + filesHash,
		"a number with a leading zero": "02:" + filesHash,
		"a number with a plus sign":    "+2:" + filesHash,
		"a number with letters":        "2abc:" + filesHash,
		"a number past 64 bits":        "9223372036854775808:" + filesHash,
		"a space before the number":    " 2:" + filesHash,
		"a short hash":                 "2:" + filesHash[:62],
		"a long hash":                  "2:" + filesHash + "00",
		"a hash in capitals":           "2:" + strings.ToUpper(filesHash),
		"a hash that is not hex":       "2:" + strings.Repeat("g", 64),
		"a second colon":               versionText(2, "a") + ":1",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			store, _ := pluginStoreWithPool(t)
			if err := store.Record(t.Context(), "notes", recordedText); err != nil {
				t.Fatalf("Record() of the recorded text error = %v, want nil", err)
			}

			if err := store.Record(t.Context(), "notes", givenVersion); err != nil {
				t.Fatalf("Record() of the given version error = %v, want nil", err)
			}

			if versions, err := store.Versions(t.Context()); err != nil || versions["notes"] != givenVersion {
				t.Errorf("Versions() = %v (%v), want notes at %q", versions, err, givenVersion)
			}
		})
	}
}

func TestPluginStoreListsNoMigrationVersionForARecordWithoutOne(t *testing.T) {
	t.Parallel()

	store, _ := pluginStoreWithPool(t)

	if err := store.Activate(t.Context(), "feed"); err != nil {
		t.Fatalf("Activate() error = %v, want the record added", err)
	}

	checkStoreHolds(t, store, pluginkit.PluginRecord{ID: "feed", State: pluginkit.PluginActive}, map[string]string{})
}

func TestPluginStoreReportsMigrationVersionsItCannotRead(t *testing.T) {
	t.Parallel()

	store, pool := pluginStoreWithPool(t)
	sabotage(t, pool, "ALTER TABLE core.plugins RENAME TO plugins_gone")

	_, err := store.Versions(t.Context())
	if err == nil || !strings.Contains(err.Error(), "reading the plugin migration versions") {
		t.Errorf("Versions() error = %v, want the failed read named", err)
	}
}

func TestPluginStoreReportsAMigrationVersionItCannotRecord(t *testing.T) {
	t.Parallel()

	store, pool := pluginStoreWithPool(t)
	sabotage(t, pool, "ALTER TABLE core.plugins RENAME TO plugins_gone")

	err := store.Record(t.Context(), "events", "1:9f86d081")
	if err == nil || !strings.Contains(err.Error(), `recording the migration version of the plugin "events"`) {
		t.Errorf("Record() error = %v, want the failed record named", err)
	}
}

func TestPluginStoreReportsRecordsItCannotRead(t *testing.T) {
	t.Parallel()

	store, pool := pluginStoreWithPool(t)
	sabotage(t, pool, "ALTER TABLE core.plugins RENAME TO plugins_gone")

	_, err := store.Records(t.Context())
	if err == nil || !strings.Contains(err.Error(), "reading the plugin records") {
		t.Errorf("Records() error = %v, want the failed read named", err)
	}
}

func TestPluginStoreReportsAnActivationItCannotWrite(t *testing.T) {
	t.Parallel()

	store, pool := pluginStoreWithPool(t)
	sabotage(t, pool, "ALTER TABLE core.plugins RENAME TO plugins_gone")

	err := store.Activate(t.Context(), "events")
	if err == nil || !strings.Contains(err.Error(), `activating the plugin "events"`) {
		t.Errorf("Activate() error = %v, want the failed activation named", err)
	}
}

func TestPluginStoreReportsAPauseItCannotWrite(t *testing.T) {
	t.Parallel()

	store, pool := pluginStoreWithPool(t)
	sabotage(t, pool, "ALTER TABLE core.plugins RENAME TO plugins_gone")

	err := store.Pause(t.Context(), "events", pluginkit.StepRegister, "a setting is missing")
	if err == nil || !strings.Contains(err.Error(), `pausing the plugin "events"`) {
		t.Errorf("Pause() error = %v, want the failed pause named", err)
	}
}

func TestPluginMigrationRefusesAnUnknownState(t *testing.T) {
	t.Parallel()

	_, pool := pluginStoreWithPool(t)

	_, err := pool.Exec(t.Context(), "INSERT INTO core.plugins (id, state) VALUES ('events', 'broken')")
	if err == nil || !strings.Contains(err.Error(), "plugins_state_check") {
		t.Errorf("a plugin in an unknown state was stored with error %v, want the state check to refuse it", err)
	}
}

func TestPluginStoreBehindALockedTableAnswersDbkitsBusyClass(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		prefix string
		call   func(ctx context.Context, store *postgres.PluginStore) error
	}{
		"a read of the plugin records": {
			prefix: "postgres: reading the plugin records: ",
			call: func(ctx context.Context, store *postgres.PluginStore) error {
				_, err := store.Records(ctx)
				return err
			},
		},
		"a write of a migration version": {
			prefix: `postgres: recording the migration version of the plugin "notes": `,
			call: func(ctx context.Context, store *postgres.PluginStore) error {
				return store.Record(ctx, "notes", notesVersion)
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			address := migratedAddress(t)
			holdInRival(t, address, "LOCK TABLE core.plugins IN ACCESS EXCLUSIVE MODE")

			err := testCase.call(t.Context(), postgres.NewPluginStore(lockTimedPool(t, address)))

			if !errors.Is(err, dbkit.ErrBusy) || !strings.HasPrefix(err.Error(), testCase.prefix) {
				t.Errorf("%s behind a locked table error = %v, want dbkit.ErrBusy under %q", name, err, testCase.prefix)
			}
		})
	}
}
