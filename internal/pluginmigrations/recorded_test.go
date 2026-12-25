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

// unreachableStore is a migration store whose every read and write fails.
type unreachableStore struct{}

// Versions fails.
func (unreachableStore) Versions(context.Context) (map[string]string, error) {
	return nil, errStoreUnreachable
}

// Record fails.
func (unreachableStore) Record(context.Context, string, string) error {
	return errStoreUnreachable
}

// higherVersionKeepingStore is a migration store in memory that keeps a version over a lower one, as the site's do.
type higherVersionKeepingStore struct{ *migrationstoretest.Memory }

// Record keeps version as the one the plugin id has now applied, unless both are versions and the stored one is higher.
func (s higherVersionKeepingStore) Record(ctx context.Context, id, version string) error {
	versions, err := s.Versions(ctx)
	if err != nil {
		return err
	}
	storedVersion, isStoredReadable := recordedVersionOf(versions[id])
	newVersion, isNewReadable := recordedVersionOf(version)
	if isStoredReadable && isNewReadable && storedVersion.highestNumber > newVersion.highestNumber {
		return nil
	}
	return s.Memory.Record(ctx, id, version)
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

// checkVersionOf checks that recordedVersions answers want as the version of the plugin id.
func checkVersionOf(t *testing.T, recordedVersions *RecordedVersions, id, want string) {
	t.Helper()
	if got := recordedVersions.VersionOf(id); got != want {
		t.Errorf("VersionOf(%q) = %q, want %q", id, got, want)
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
	want := map[string]string{"events": createItemsVersion, "notes": indexTitlesVersion}
	if got, err := store.Versions(t.Context()); err != nil || !maps.Equal(got, want) {
		t.Errorf("the store holds %v (%v), want %v", got, err, want)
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

func TestRecordedVersionsKeepsWhatItsStoreKeeps(t *testing.T) {
	t.Parallel()

	otherHashVersion := "2:" + strings.Repeat("0", 64)
	unreadableText := "a version from another program"
	for name, tc := range map[string]struct{ storedText, recordText, want string }{
		"a lower version after a higher one": {
			storedText: indexTitlesVersion, recordText: createItemsVersion, want: indexTitlesVersion,
		},
		"a higher version after a lower one": {
			storedText: createItemsVersion, recordText: indexTitlesVersion, want: indexTitlesVersion,
		},
		"another hash under the same number": {
			storedText: indexTitlesVersion, recordText: otherHashVersion, want: otherHashVersion,
		},
		"a version after a text no version writes": {
			storedText: unreadableText, recordText: createItemsVersion, want: createItemsVersion,
		},
		"a version after a higher number that no hash follows": {
			storedText: "9:", recordText: createItemsVersion, want: createItemsVersion,
		},
		"a text no version writes after a version": {
			storedText: indexTitlesVersion, recordText: unreadableText, want: unreadableText,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			store := migrationstoretest.NewMemory(map[string]string{"notes": tc.storedText})
			recordedVersions := NewRecordedVersions(higherVersionKeepingStore{Memory: store})
			readVersions(t, recordedVersions)

			if err := recordedVersions.Record(t.Context(), "notes", tc.recordText); err != nil {
				t.Fatalf("Record: %v", err)
			}

			checkVersionOf(t, recordedVersions, "notes", tc.want)
			if got, err := store.Versions(t.Context()); err != nil || got["notes"] != tc.want {
				t.Errorf("the store holds %v (%v), want notes at %q", got, err, tc.want)
			}
		})
	}
}

func TestRecordedVersionsPassesOnAFailureOfItsStoreAndKeepsNoVersion(t *testing.T) {
	t.Parallel()

	recordedVersions := NewRecordedVersions(unreachableStore{})

	if _, err := recordedVersions.Versions(t.Context()); !errors.Is(err, errStoreUnreachable) {
		t.Errorf("Versions error = %v, want %v", err, errStoreUnreachable)
	}
	if err := recordedVersions.Record(t.Context(), "notes", createItemsVersion); !errors.Is(err, errStoreUnreachable) {
		t.Errorf("Record error = %v, want %v", err, errStoreUnreachable)
	}
	checkVersionOf(t, recordedVersions, "notes", "")
}
