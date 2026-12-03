// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"io/fs"
	"os"
	"slices"
	"testing"
)

const (
	// fixManifestText is the fix of the rule manifest.
	fixManifestText = "Correct plugin.json where the problem points, so the site can read it."
	// fixReservedIDText is the fix of the rule reserved-id.
	fixReservedIDText = "Give the plugin another id, in plugin.json and in its ID method, " +
		"one the site does not keep for itself and the generated wiring can name."
	// fixSettingsText is the fix of the rule settings.
	fixSettingsText = "Correct the setting the problem names under settings in plugin.json, " +
		"so the site can check it and work out its default."
)

func TestAPluginJSONTheSiteAcceptsGivesItsManifestAndNoFinding(t *testing.T) {
	t.Parallel()

	manifest, findings := manifestFindingsIn(eventsDir)

	if manifest.ID != "events" || len(manifest.Settings) != 7 || len(findings) != 0 {
		t.Errorf("manifestFindingsIn(%q) = id %q with %d settings and %v, want events with 7 settings and no finding",
			eventsDir, manifest.ID, len(manifest.Settings), findings)
	}
}

func TestAPluginJSONTheSiteRejectsIsAFindingUnderItsRule(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		dir  string
		want Finding
	}{
		{"a misspelled key", "testdata/misspelled-key", Finding{Rule: "manifest",
			Problem: `plugin.json: the key "Name" must be spelled "name"`, Fix: fixManifestText}},
		{"an empty hook", "testdata/empty-hook", Finding{Rule: "manifest",
			Problem: "plugin.json: hooks[0]: must not be empty", Fix: fixManifestText}},
		{"an id the site keeps", "testdata/reserved-id", Finding{Rule: "reserved-id",
			Problem: `id "core" is reserved`, Fix: fixReservedIDText}},
		{"an id the generated Go wiring uses", "testdata/wiring-id", Finding{Rule: "reserved-id",
			Problem: `id "fmt" collides with the generated Go wiring`, Fix: fixReservedIDText}},
		{"a setting key with a reserved start", "testdata/reserved-setting-start", Finding{Rule: "settings",
			Problem: "settings[1] job_seats: a key must not start with job_ or db_", Fix: fixSettingsText}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, findings := manifestFindingsIn(testCase.dir)

			if want := []Finding{testCase.want}; !slices.Equal(findings, want) {
				t.Errorf("manifestFindingsIn(%q) = %v, want %v", testCase.dir, findings, want)
			}
		})
	}
}

func TestAFolderWithNoPluginJSONIsAFindingUnderManifest(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	_, readErr := fs.ReadFile(os.DirFS(dir), "plugin.json")

	_, findings := manifestFindingsIn(dir)

	want := []Finding{{Rule: "manifest", Problem: "plugin.json: " + readErr.Error(), Fix: fixManifestText}}
	if !slices.Equal(findings, want) {
		t.Errorf("manifestFindingsIn(an empty folder) = %v, want %v", findings, want)
	}
}
