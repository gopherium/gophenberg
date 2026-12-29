// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"slices"
	"testing"
)

func TestSettingsPrefixStartsEveryPluginSettingVariable(t *testing.T) {
	t.Parallel()

	if SettingsPrefix != "GOPHENBERG_PLUGIN_" {
		t.Errorf("SettingsPrefix = %q, want GOPHENBERG_PLUGIN_", SettingsPrefix)
	}
}

func TestEachListHoldsTheRulesTheSiteApplies(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		list func() []string
		want []string
	}{
		"ReservedSettingStarts": {list: ReservedSettingStarts, want: []string{"job_", "db_"}},
		"CoreSettings":          {list: CoreSettings, want: []string{"TRUSTED_PROXIES"}},
		"ReservedIDs": {list: ReservedIDs, want: []string{
			"help", "list", "version", "check", "serve", "migrate", "seed", "account", "about", "core",
			"update", "server", "database", "plugin", "theme", "setup", "build", "health", "dev",
			"db", "query", "tx", "start", "hook", "hook-save", "hook-timed", "migration",
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if got := tc.list(); !slices.Equal(got, tc.want) {
				t.Errorf("%s() = %q, want %q", name, got, tc.want)
			}
		})
	}
}

func TestEachListIsANewSliceOnEveryCall(t *testing.T) {
	t.Parallel()

	for name, list := range map[string]func() []string{
		"ReservedSettingStarts": ReservedSettingStarts,
		"CoreSettings":          CoreSettings,
		"ReservedIDs":           ReservedIDs,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			firstList := list()
			want := slices.Clone(firstList)
			firstList[0] = "changed"

			if got := list(); !slices.Equal(got, want) {
				t.Errorf("%s() after a caller changed its answer = %q, want %q", name, got, want)
			}
		})
	}
}
