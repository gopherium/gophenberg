// SPDX-License-Identifier: Apache-2.0

package pluginmigrations

import (
	"context"
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/gopherium/framework/pluginkit"
	"github.com/gopherium/framework/pluginkit/migrationstoretest"
)

// errStoreUnreachable is the error of a migration store the site cannot reach.
var errStoreUnreachable = errors.New("the migration store is unreachable")

// storeFailingEachRead is a migration store that records in the store it holds and fails every Versions.
type storeFailingEachRead struct {
	pluginkit.MigrationStore
}

// Versions fails.
func (storeFailingEachRead) Versions(context.Context) (map[string]string, error) {
	return nil, errStoreUnreachable
}

// storeFailingEachRecord is a migration store that answers the versions of the store it holds and fails every Record.
type storeFailingEachRecord struct {
	pluginkit.MigrationStore
}

// Record fails.
func (storeFailingEachRecord) Record(context.Context, string, string) error {
	return errStoreUnreachable
}

// readVersions reads every version into recordedVersions, stopping t when the store cannot answer.
func readVersions(t *testing.T, recordedVersions *RecordedVersions) map[string]string {
	t.Helper()
	versions, err := recordedVersions.Versions(t.Context())
	if err != nil {
		t.Fatalf("Versions: %v", err)
	}
	return versions
}

// checkVersionOf checks that recordedVersions answers wantVersion as the version of the plugin id.
func checkVersionOf(t *testing.T, recordedVersions *RecordedVersions, id, wantVersion string) {
	t.Helper()
	if version := recordedVersions.VersionOf(id); version != wantVersion {
		t.Errorf("VersionOf(%q) = %q, want %q", id, version, wantVersion)
	}
}

func TestRecordedVersionsKeepsTheContractOfAMigrationStore(t *testing.T) {
	t.Parallel()

	migrationstoretest.Run(t, func(*testing.T) pluginkit.MigrationStore {
		return NewRecordedVersions(migrationstoretest.NewMemory(nil))
	})
}

func TestRecordedVersionsAnswersEachVersionItsLastReadFound(t *testing.T) {
	t.Parallel()

	store := migrationstoretest.NewMemory(map[string]string{"notes": createItemsVersion})
	recordedVersions := NewRecordedVersions(store)
	checkVersionOf(t, recordedVersions, "notes", "")

	readVersions(t, recordedVersions)
	checkVersionOf(t, recordedVersions, "notes", createItemsVersion)

	if err := store.Record(t.Context(), "notes", indexTitlesVersion); err != nil {
		t.Fatalf("Record on the store: %v", err)
	}
	checkVersionOf(t, recordedVersions, "notes", createItemsVersion)

	readVersions(t, recordedVersions)
	checkVersionOf(t, recordedVersions, "notes", indexTitlesVersion)
}

func TestRecordedVersionsAnswersEachVersionItRecords(t *testing.T) {
	t.Parallel()

	store := migrationstoretest.NewMemory(map[string]string{"events": createItemsVersion})
	recordedVersions := NewRecordedVersions(store)
	readVersions(t, recordedVersions)

	if err := recordedVersions.Record(t.Context(), "notes", indexTitlesVersion); err != nil {
		t.Fatalf("Record: %v", err)
	}

	checkVersionOf(t, recordedVersions, "notes", indexTitlesVersion)
	checkVersionOf(t, recordedVersions, "events", createItemsVersion)
	wantVersions := map[string]string{"events": createItemsVersion, "notes": indexTitlesVersion}
	if versions, err := store.Versions(t.Context()); err != nil || !maps.Equal(versions, wantVersions) {
		t.Errorf("the store holds %v (%v), want %v", versions, err, wantVersions)
	}
}

func TestRecordedVersionsKeepsItsVersionsApartFromTheMapItReturns(t *testing.T) {
	t.Parallel()

	recordedVersions := NewRecordedVersions(migrationstoretest.NewMemory(map[string]string{"notes": createItemsVersion}))

	versions := readVersions(t, recordedVersions)
	if versions["notes"] != createItemsVersion {
		t.Fatalf("Versions = %v, want notes at %q", versions, createItemsVersion)
	}

	versions["notes"] = indexTitlesVersion
	checkVersionOf(t, recordedVersions, "notes", createItemsVersion)
	delete(versions, "notes")
	checkVersionOf(t, recordedVersions, "notes", createItemsVersion)
}

func TestRecordedVersionsReplacesWhatItsStoreHoldsUnlessThatIsAHigherVersion(t *testing.T) {
	t.Parallel()

	otherHashVersion := "2:" + strings.Repeat("0", 64)
	unreadableText := "a version from another program"
	for name, testCase := range map[string]struct{ storedText, newText, wantText string }{
		"a lower version after a higher one": {
			storedText: indexTitlesVersion, newText: createItemsVersion, wantText: indexTitlesVersion,
		},
		"a higher version after a lower one": {
			storedText: createItemsVersion, newText: indexTitlesVersion, wantText: indexTitlesVersion,
		},
		"another hash under the same number": {
			storedText: indexTitlesVersion, newText: otherHashVersion, wantText: otherHashVersion,
		},
		"a version after a text no version writes": {
			storedText: unreadableText, newText: createItemsVersion, wantText: createItemsVersion,
		},
		"a version after a higher number that no hash follows": {
			storedText: "9:", newText: createItemsVersion, wantText: createItemsVersion,
		},
		"a text no version writes after a version": {
			storedText: indexTitlesVersion, newText: unreadableText, wantText: unreadableText,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			store := migrationstoretest.NewMemory(map[string]string{"notes": testCase.storedText})
			recordedVersions := NewRecordedVersions(store)

			if err := recordedVersions.Record(t.Context(), "notes", testCase.newText); err != nil {
				t.Fatalf("Record: %v", err)
			}

			checkVersionOf(t, recordedVersions, "notes", testCase.wantText)
			if versions, err := store.Versions(t.Context()); err != nil || versions["notes"] != testCase.wantText {
				t.Errorf("the store holds %v (%v), want notes at %q", versions, err, testCase.wantText)
			}
		})
	}
}

func TestRecordedVersionsWritesNothingWhenItsStoreHoldsTheVersionOrAHigherOne(t *testing.T) {
	t.Parallel()

	for name, storedVersion := range map[string]string{
		"the version": createItemsVersion, "a higher version": indexTitlesVersion,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			store := migrationstoretest.NewMemory(map[string]string{"notes": storedVersion})
			recordedVersions := NewRecordedVersions(storeFailingEachRecord{MigrationStore: store})

			if err := recordedVersions.Record(t.Context(), "notes", createItemsVersion); err != nil {
				t.Errorf("Record error = %v, want no write since the store holds %q", err, storedVersion)
			}

			checkVersionOf(t, recordedVersions, "notes", storedVersion)
		})
	}
}

func TestRecordedVersionsKeepsNoVersionItsStoreFailsToRecord(t *testing.T) {
	t.Parallel()

	recordedVersions := NewRecordedVersions(storeFailingEachRecord{MigrationStore: migrationstoretest.NewMemory(nil)})

	if err := recordedVersions.Record(t.Context(), "notes", createItemsVersion); !errors.Is(err, errStoreUnreachable) {
		t.Errorf("Record error = %v, want %v", err, errStoreUnreachable)
	}

	checkVersionOf(t, recordedVersions, "notes", "")
}

func TestRecordedVersionsWritesNothingWhenItCannotReadItsStore(t *testing.T) {
	t.Parallel()

	store := migrationstoretest.NewMemory(map[string]string{"notes": indexTitlesVersion})
	recordedVersions := NewRecordedVersions(storeFailingEachRead{MigrationStore: store})

	if _, err := recordedVersions.Versions(t.Context()); !errors.Is(err, errStoreUnreachable) {
		t.Errorf("Versions error = %v, want %v", err, errStoreUnreachable)
	}
	if err := recordedVersions.Record(t.Context(), "notes", createItemsVersion); !errors.Is(err, errStoreUnreachable) {
		t.Errorf("Record error = %v, want %v", err, errStoreUnreachable)
	}

	checkVersionOf(t, recordedVersions, "notes", "")
	if versions, err := store.Versions(t.Context()); err != nil || versions["notes"] != indexTitlesVersion {
		t.Errorf("the store holds %v (%v), want notes still at %q", versions, err, indexTitlesVersion)
	}
}
