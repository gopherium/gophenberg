// SPDX-License-Identifier: Apache-2.0

package postgres_test

import (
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

func TestPluginRecordsBehindALockedTableAnswersDbkitsBusyClass(t *testing.T) {
	t.Parallel()

	_, pool := pluginStoreWithPool(t)
	holdInRival(t, pool.Config().ConnString(), "LOCK TABLE core.plugins IN ACCESS EXCLUSIVE MODE")
	timed := postgres.NewPluginStore(lockTimedPool(t, pool.Config().ConnString()))

	_, err := timed.Records(t.Context())

	if !errors.Is(err, dbkit.ErrBusy) || !strings.Contains(fmt.Sprint(err), "reading the plugin records") {
		t.Errorf("Records() behind a locked table error = %v, want dbkit.ErrBusy under the read", err)
	}
}
