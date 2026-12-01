// SPDX-License-Identifier: Apache-2.0

package pluginsettings

import (
	"log/slog"
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/gopherium/framework/gonsole/testkit"
	"github.com/gopherium/framework/pluginkit/settings"

	"github.com/gopherium/gophenberg/sdk/rules"
)

func TestANilLoggerFallsBackToTheDiscardHandler(t *testing.T) {
	t.Parallel()

	set := New(nil, testkit.Getenv(nil), nil)

	if got := set.logger.Handler(); got != slog.DiscardHandler {
		t.Errorf("a nil logger leaves the handler %T, want slog.DiscardHandler", got)
	}
}

func TestSettingsRulesAreTheSDKRules(t *testing.T) {
	t.Parallel()

	want := settings.Rules{Prefix: rules.SettingsPrefix, Reserved: rules.ReservedSettingStarts()}

	if !reflect.DeepEqual(settingsRules, want) {
		t.Errorf("settingsRules = %+v, want %+v", settingsRules, want)
	}
}

func TestTheCoreValuesAreTheSDKCoreSettings(t *testing.T) {
	t.Parallel()

	set := New(nil, testkit.Getenv(nil), nil)

	got := slices.Sorted(maps.Keys(set.core))
	if want := slices.Sorted(slices.Values(rules.CoreSettings())); !slices.Equal(got, want) {
		t.Errorf("the core values hold %q, want %q", got, want)
	}
}
