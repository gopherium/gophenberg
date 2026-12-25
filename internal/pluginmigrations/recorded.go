// SPDX-License-Identifier: Apache-2.0

package pluginmigrations

import (
	"context"
	"maps"

	"github.com/gopherium/framework/pluginkit"
)

// RecordedVersions meets the migration store contract.
var _ pluginkit.MigrationStore = (*RecordedVersions)(nil)

// RecordedVersions is the site's migration store, keeping the versions its last read answered.
type RecordedVersions struct {
	store        pluginkit.MigrationStore
	versionsByID map[string]string
}

// NewRecordedVersions returns the recorded versions over the engine's migration store.
func NewRecordedVersions(store pluginkit.MigrationStore) *RecordedVersions {
	return &RecordedVersions{store: store, versionsByID: map[string]string{}}
}

// Versions reads every version from the store, keeps them and returns them as a map the caller owns.
func (r *RecordedVersions) Versions(ctx context.Context) (map[string]string, error) {
	versions, err := r.store.Versions(ctx)
	if err != nil {
		return nil, err
	}
	r.versionsByID = make(map[string]string, len(versions))
	maps.Copy(r.versionsByID, versions)
	return versions, nil
}

// Record reads the store again and records version for the plugin id unless the store holds it or a higher one.
func (r *RecordedVersions) Record(ctx context.Context, id, version string) error {
	versions, err := r.Versions(ctx)
	if err != nil {
		return err
	}
	if recordedText := versions[id]; recordedText == version || isRecordedVersionHigher(recordedText, version) {
		return nil
	}
	if err := r.store.Record(ctx, id, version); err != nil {
		return err
	}
	r.versionsByID[id] = version
	return nil
}

// VersionOf returns the version of the plugin id that the last read found or a record wrote, empty when none did.
func (r *RecordedVersions) VersionOf(id string) string {
	return r.versionsByID[id]
}
