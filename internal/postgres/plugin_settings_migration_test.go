// SPDX-License-Identifier: Apache-2.0

package postgres_test

import (
	"database/sql"
	"testing"

	"github.com/pressly/goose/v3"
)

// pluginSettingsVersion is the migration that adds the table of the plugin settings an administrator saved.
const pluginSettingsVersion = 30

// notNullViolation is the SQLSTATE code of a NULL stored in a column that takes none.
const notNullViolation = "23502"

// savedSetting is one row of the plugin settings table, any column of it possibly NULL.
type savedSetting struct {
	pluginID, key, value any
}

// databaseBeforePluginSettings returns a database before plugin settings and its migration provider.
func databaseBeforePluginSettings(t *testing.T) (*sql.DB, *goose.Provider) {
	t.Helper()
	database, provider := databaseBeforePauseSteps(t)
	if _, err := provider.UpTo(t.Context(), pluginSettingsVersion-1); err != nil {
		t.Fatalf("migrating to the shape before plugin settings: %v", err)
	}
	return database, provider
}

// insertPluginSetting stores one saved value of a plugin as it stands.
func insertPluginSetting(db *sql.DB, row savedSetting) error {
	_, err := db.Exec(
		`INSERT INTO core.plugin_settings (plugin_id, key, value) VALUES ($1, $2, $3)`, row.pluginID, row.key, row.value,
	)
	return err
}

// mustInsertPluginSetting stores one saved value of a plugin, failing the test when the table takes no such row.
func mustInsertPluginSetting(t *testing.T, db *sql.DB, row savedSetting) {
	t.Helper()
	if err := insertPluginSetting(db, row); err != nil {
		t.Fatalf("storing %+v: %v", row, err)
	}
}

// mustRecordPlugin stores an active record for each plugin id.
func mustRecordPlugin(t *testing.T, db *sql.DB, ids ...string) {
	t.Helper()
	for _, id := range ids {
		if _, err := db.Exec(`INSERT INTO core.plugins (id, state) VALUES ($1, 'active')`, id); err != nil {
			t.Fatalf("storing the plugin record %s: %v", id, err)
		}
	}
}

// savedCount returns how many values the table holds for the plugin id.
func savedCount(t *testing.T, db *sql.DB, id string) int {
	t.Helper()
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM core.plugin_settings WHERE plugin_id = $1`, id).Scan(&count); err != nil {
		t.Fatalf("counting the values saved for %s: %v", id, err)
	}
	return count
}

// settingsTableExists reports whether the core schema of db holds the plugin settings table.
func settingsTableExists(t *testing.T, db *sql.DB) bool {
	t.Helper()
	var found bool
	if err := db.QueryRow(`SELECT to_regclass('core.plugin_settings') IS NOT NULL`).Scan(&found); err != nil {
		t.Fatalf("looking for the plugin settings table: %v", err)
	}
	return found
}

func TestPluginSettingsMigrationKeepsOneValuePerPluginAndKey(t *testing.T) {
	t.Parallel()

	db := newTestDB(t)
	mustRecordPlugin(t, db, "notes", "gallery")
	mustInsertPluginSetting(t, db, savedSetting{"notes", "title", "Field Notes"})

	sameKeyElsewhere := insertPluginSetting(db, savedSetting{"gallery", "title", "Trail Log"})
	sameKeyAgain := insertPluginSetting(db, savedSetting{"notes", "title", "Trail Log"})

	if sameKeyElsewhere != nil {
		t.Errorf("the same key under another plugin: %v, want it stored", sameKeyElsewhere)
	}
	if code := pgErrorCode(sameKeyAgain); code != uniqueViolation {
		t.Errorf("the same key twice under one plugin: %v, want unique violation %s", sameKeyAgain, uniqueViolation)
	}
}

func TestPluginSettingsMigrationRejectsAValueForAnIDWithNoRecord(t *testing.T) {
	t.Parallel()

	db := newTestDB(t)
	mustRecordPlugin(t, db, "notes")

	err := insertPluginSetting(db, savedSetting{"gallery", "title", "Trail Log"})

	if code := pgErrorCode(err); code != foreignKeyViolation {
		t.Errorf("a value for a plugin with no record: %v, want foreign key violation %s", err, foreignKeyViolation)
	}
}

func TestPluginSettingsMigrationRejectsANullInEachColumn(t *testing.T) {
	t.Parallel()

	db := newTestDB(t)
	mustRecordPlugin(t, db, "notes")
	rows := map[string]savedSetting{
		"plugin_id": {nil, "title", "Field Notes"},
		"key":       {"notes", nil, "Field Notes"},
		"value":     {"notes", "title", nil},
	}

	for column, row := range rows {
		if err := insertPluginSetting(db, row); pgErrorCode(err) != notNullViolation {
			t.Errorf("a NULL %s: %v, want not null violation %s", column, err, notNullViolation)
		}
	}
}

func TestPluginSettingsMigrationKeepsAnEmptyValue(t *testing.T) {
	t.Parallel()

	db := newTestDB(t)
	mustRecordPlugin(t, db, "notes")

	if err := insertPluginSetting(db, savedSetting{"notes", "title", ""}); err != nil {
		t.Errorf("an empty value: %v, want it stored", err)
	}
}

func TestPluginSettingsMigrationDeletesTheValuesWithTheirPluginRecord(t *testing.T) {
	t.Parallel()

	db := newTestDB(t)
	mustRecordPlugin(t, db, "notes", "gallery")
	mustInsertPluginSetting(t, db, savedSetting{"notes", "title", "Field Notes"})
	mustInsertPluginSetting(t, db, savedSetting{"notes", "per_page", "20"})
	mustInsertPluginSetting(t, db, savedSetting{"gallery", "title", "Trail Log"})

	if _, err := db.Exec(`DELETE FROM core.plugins WHERE id = 'notes'`); err != nil {
		t.Fatalf("deleting the notes record: %v, want its values deleted with it", err)
	}

	if notes, gallery := savedCount(t, db, "notes"), savedCount(t, db, "gallery"); notes != 0 || gallery != 1 {
		t.Errorf("values left = %d for notes and %d for gallery, want 0 and the other plugin's 1", notes, gallery)
	}
}

func TestPluginSettingsMigrationAddsAnEmptyTableBesideTheRecordsAndDropsItOnTheWayDown(t *testing.T) {
	t.Parallel()

	database, provider := databaseBeforePluginSettings(t)
	mustRecordPlugin(t, database, "notes")

	if _, err := provider.Up(t.Context()); err != nil {
		t.Fatalf("migrating the stored record: %v, want nil", err)
	}
	if count := savedCount(t, database, "notes"); count != 0 {
		t.Errorf("values saved for notes after the migration = %d, want none", count)
	}
	mustInsertPluginSetting(t, database, savedSetting{"notes", "title", "Field Notes"})
	if _, err := provider.DownTo(t.Context(), pluginSettingsVersion-1); err != nil {
		t.Fatalf("rolling the plugin settings back: %v, want nil", err)
	}

	if settingsTableExists(t, database) {
		t.Error("the plugin settings table is still there after the rollback, want it dropped")
	}
	var recordCount int
	err := database.QueryRow(`SELECT count(*) FROM core.plugins WHERE id = 'notes'`).Scan(&recordCount)
	if err != nil || recordCount != 1 {
		t.Errorf("notes records after the rollback = %d (%v), want the record kept", recordCount, err)
	}
}
