// SPDX-License-Identifier: Apache-2.0

package pluginbuild_test

import (
	"testing"

	"github.com/gopherium/framework/gonsole"
	"github.com/gopherium/framework/gonsole/testkit"

	"github.com/gopherium/gophenberg/internal/pluginbuild"
)

func TestSettingsFromTakesTheDefaultsOfASiteWithNoRepository(t *testing.T) {
	t.Parallel()

	settings, err := pluginbuild.SettingsFrom(gonsole.Env{Prefix: "GOPHENBERG_", Getenv: testkit.Getenv(nil)})

	if err != nil {
		t.Fatalf("SettingsFrom() error = %v, want the defaults", err)
	}
	if settings.Repository != nil || settings.MaxListSize != 32<<20 || settings.MinFreeMemory != 320<<20 {
		t.Errorf("SettingsFrom() = %+v, want no repository, lists of 32 MB and 320 MB of free memory", settings)
	}
}

func TestSettingsFromReadsTheSettings(t *testing.T) {
	t.Parallel()

	settings, err := pluginbuild.SettingsFrom(gonsole.Env{Prefix: "GOPHENBERG_", Getenv: testkit.Getenv(map[string]string{
		"GOPHENBERG_PLUGIN_REPOSITORY_URL": "https://example.com/plugins", "GOPHENBERG_PLUGIN_LIST_CAP_MB": "2",
		"GOPHENBERG_PLUGIN_LINK_MEMORY_MB": "0",
	})})

	if err != nil {
		t.Fatalf("SettingsFrom() error = %v, want the settings read", err)
	}
	if settings.Repository.String() != "https://example.com/plugins" || settings.MaxListSize != 2<<20 ||
		settings.MinFreeMemory != 0 {
		t.Errorf("SettingsFrom() = %+v, want what the settings name", settings)
	}
}

func TestSettingsFromRejectsAValueItCannotUse(t *testing.T) {
	t.Parallel()

	for name, value := range map[string]string{
		"GOPHENBERG_PLUGIN_REPOSITORY_URL": "http://example.com/plugins",
		"GOPHENBERG_PLUGIN_LIST_CAP_MB":    "0",
		"GOPHENBERG_PLUGIN_LINK_MEMORY_MB": "-1",
	} {
		_, err := pluginbuild.SettingsFrom(gonsole.Env{
			Prefix: "GOPHENBERG_", Getenv: testkit.Getenv(map[string]string{name: value}),
		})

		wantError(t, err, name)
	}
}
