// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gopherium/framework/pluginkit/wire"
)

// eventsDir is the folder of the events plugin, which declares one setting of each type.
const eventsDir = "testdata/events"

// eventsDefaults is how the settings of the events plugin read at their defaults.
var eventsDefaults = fmt.Sprint([]any{"Events", 40, true, 24 * time.Hour, "list", "", []string{"Main hall", "Garden"}})

// eventsSettings returns the kit's settings of the events plugin and the recorder they fail.
func eventsSettings() (*Settings, *recorder) {
	test := &recorder{}
	return NewSettings(test, eventsDir), test
}

// valuesText returns the value of each setting of the events plugin, read with the method for its type, as text.
func valuesText(reader *Settings) string {
	return fmt.Sprint([]any{
		reader.Text("title"), reader.Count("seats"), reader.Flag("waitlist"), reader.Duration("reminder"),
		reader.Text("layout"), reader.Secret("mail_key"), reader.Lines("venues"),
	})
}

// eventsManifest returns the manifest of the events plugin.
func eventsManifest(t *testing.T) wire.Manifest {
	t.Helper()
	manifest, err := manifestIn(eventsDir)
	if err != nil {
		t.Fatalf("manifestIn(%q) error = %v, want nil", eventsDir, err)
	}
	return manifest
}

func TestManifestInAnswersTheManifestOfThePluginInTheFolder(t *testing.T) {
	t.Parallel()

	manifest, err := manifestIn(eventsDir)

	if err != nil || manifest.ID != "events" || len(manifest.Settings) != 7 {
		t.Errorf("manifestIn(%q) = the plugin %q with %d settings, %v, want events with 7 settings and no error",
			eventsDir, manifest.ID, len(manifest.Settings), err)
	}
}

func TestManifestInNamesPluginJSONInFrontOfWhyTheSiteRejectsIt(t *testing.T) {
	t.Parallel()

	manifest, misspelledErr := manifestIn("testdata/misspelled-key")
	_, missingErr := manifestIn("testdata/no-such-plugin")

	if want := `plugin.json: the key "Name" must be spelled "name"`; errorText(misspelledErr) != want {
		t.Errorf("manifestIn(misspelled-key) error = %q, want %q", errorText(misspelledErr), want)
	}
	if manifest.ID != "" {
		t.Errorf("manifestIn(misspelled-key) = the plugin %q, want no manifest beside the error", manifest.ID)
	}
	if !errors.Is(missingErr, fs.ErrNotExist) || !strings.HasPrefix(errorText(missingErr), "plugin.json: ") {
		t.Errorf("manifestIn(no-such-plugin) error = %v, want plugin.json named in front of %v", missingErr, fs.ErrNotExist)
	}
}

func TestNewSettingsAnswersEachSettingAtItsDefault(t *testing.T) {
	t.Parallel()

	reader, test := eventsSettings()

	if got := valuesText(reader); got != eventsDefaults {
		t.Errorf("the settings read %s, want the defaults %s", got, eventsDefaults)
	}
	if failures := test.failureTexts(); len(failures) != 0 {
		t.Errorf("reading each setting with the method for its type failed the test: %q", failures)
	}
}

func TestNewSettingsFailsTheTestOnAPluginJSONTheSiteRejects(t *testing.T) {
	t.Parallel()

	cases := []struct {
		dir     string
		failure string
	}{
		{"testdata/no-such-plugin", `NewSettings("testdata/no-such-plugin"): ` +
			"plugin.json: open plugin.json: no such file or directory"},
		{"testdata/misspelled-key", `NewSettings("testdata/misspelled-key"): ` +
			`plugin.json: the key "Name" must be spelled "name"`},
		{"testdata/reserved-setting-start", `NewSettings("testdata/reserved-setting-start"): ` +
			"settings[1] job_seats: a key must not start with job_ or db_"},
	}
	for _, testCase := range cases {
		t.Run(testCase.dir, func(t *testing.T) {
			t.Parallel()

			test := &recorder{}

			reader := NewSettings(test, testCase.dir)

			if failures := test.failureTexts(); !slices.Equal(failures, []string{testCase.failure}) {
				t.Fatalf("NewSettings(%q) failed the test with %q, want %q", testCase.dir, failures, testCase.failure)
			}
			reader.Set("title", "Field Notes")
			if got := reader.Text("title"); got != "" || len(test.failureTexts()) != 3 {
				t.Errorf("Text(title) = %q with the failures %q, want a reader with no keys that fails each use",
					got, test.failureTexts())
			}
		})
	}
}

func TestSetChangesEachSettingThroughTheSitesParser(t *testing.T) {
	t.Parallel()

	reader, test := eventsSettings()

	reader.Set("title", "  Field Notes  ")
	reader.Set("seats", "5")
	reader.Set("waitlist", "false")
	reader.Set("reminder", "90m")
	reader.Set("layout", "grid")
	reader.Set("mail_key", " kept as written ")
	reader.Set("venues", "Roof, , Cellar ")

	want := fmt.Sprint([]any{
		"Field Notes", 5, false, 90 * time.Minute, "grid", " kept as written ", []string{"Roof", "Cellar"},
	})
	if got := valuesText(reader); got != want {
		t.Errorf("the settings read %s after Set, want %s", got, want)
	}
	if failures := test.failureTexts(); len(failures) != 0 {
		t.Errorf("setting each setting to a value it takes failed the test: %q", failures)
	}
}

func TestSetWithABlankValueLeavesTheDefaultInPlace(t *testing.T) {
	t.Parallel()

	reader, test := eventsSettings()
	reader.Set("title", "Field Notes")

	reader.Set("title", "  ")

	if got := reader.Text("title"); got != "Events" {
		t.Errorf("Text(title) = %q after a blank Set, want the default %q, as a blank variable leaves it", got, "Events")
	}
	if failures := test.failureTexts(); len(failures) != 0 {
		t.Errorf("a blank Set failed the test: %q", failures)
	}
}

func TestSetFailsTheTestWhenTheSettingRejectsTheValue(t *testing.T) {
	t.Parallel()

	cases := []struct {
		key     string
		value   string
		failure string
	}{
		{"seats", "many", `Set("seats"): GOPHENBERG_PLUGIN_EVENTS__SEATS: must be a whole number, got "many"`},
		{"seats", "0", `Set("seats"): GOPHENBERG_PLUGIN_EVENTS__SEATS: must stand at or above 1, got "0"`},
		{"seats", "501", `Set("seats"): GOPHENBERG_PLUGIN_EVENTS__SEATS: must stand at or below 500, got "501"`},
		{"waitlist", "perhaps", `Set("waitlist"): GOPHENBERG_PLUGIN_EVENTS__WAITLIST: must be true or false, got "perhaps"`},
		{"reminder", "soon", `Set("reminder"): GOPHENBERG_PLUGIN_EVENTS__REMINDER: must be a duration like 30s, got "soon"`},
		{"reminder", "0s", `Set("reminder"): GOPHENBERG_PLUGIN_EVENTS__REMINDER: must stand above zero, got "0s"`},
		{"layout", "table", `Set("layout"): GOPHENBERG_PLUGIN_EVENTS__LAYOUT: must be one of list, grid, got "table"`},
	}
	for _, testCase := range cases {
		t.Run(testCase.key+" "+testCase.value, func(t *testing.T) {
			t.Parallel()

			reader, test := eventsSettings()

			reader.Set(testCase.key, testCase.value)

			if failures := test.failureTexts(); !slices.Equal(failures, []string{testCase.failure}) {
				t.Errorf("Set(%q, %q) failed the test with %q, want %q",
					testCase.key, testCase.value, failures, testCase.failure)
			}
			if got := valuesText(reader); got != eventsDefaults {
				t.Errorf("the settings read %s after a rejected Set, want the defaults %s", got, eventsDefaults)
			}
		})
	}
}

func TestARejectedSetKeepsTheChangesMadeBeforeIt(t *testing.T) {
	t.Parallel()

	reader, _ := eventsSettings()
	reader.Set("seats", "5")
	reader.Set("title", "Field Notes")

	reader.Set("seats", "many")

	if seats, title := reader.Count("seats"), reader.Text("title"); seats != 5 || title != "Field Notes" {
		t.Errorf("Count(seats) = %d, Text(title) = %q after a rejected Set, want 5 and %q", seats, title, "Field Notes")
	}
}

func TestSetFailsTheTestOnAKeyPluginJSONDoesNotDeclare(t *testing.T) {
	t.Parallel()

	reader, test := eventsSettings()

	reader.Set("max_seats", "5")

	want := []string{`Set("max_seats"): the plugin.json of events declares no such setting`}
	if failures := test.failureTexts(); !slices.Equal(failures, want) {
		t.Errorf("Set(max_seats) failed the test with %q, want %q", failures, want)
	}
}

func TestSetCoreSetsACoreSettingTheSiteLendsTrimmedAsTheSiteTrimsIt(t *testing.T) {
	t.Parallel()

	reader, test := eventsSettings()

	valueBefore := reader.Core("TRUSTED_PROXIES")
	reader.SetCore("TRUSTED_PROXIES", " 192.0.2.0/24 ")
	valueAfter := reader.Core("TRUSTED_PROXIES")

	if valueBefore != "" || valueAfter != "192.0.2.0/24" {
		t.Errorf("Core(TRUSTED_PROXIES) = %q, then %q after SetCore, want nothing, then the trimmed 192.0.2.0/24",
			valueBefore, valueAfter)
	}
	if failures := test.failureTexts(); len(failures) != 0 {
		t.Errorf("reading and setting a core setting the site lends failed the test: %q", failures)
	}
}

func TestSetCoreFailsTheTestOnACoreSettingTheSiteDoesNotLend(t *testing.T) {
	t.Parallel()

	reader, test := eventsSettings()

	reader.SetCore("SITE_NAME", "Example")

	want := []string{`SetCore("SITE_NAME"): the site does not lend the core setting SITE_NAME to plugins`}
	if failures := test.failureTexts(); !slices.Equal(failures, want) {
		t.Errorf("SetCore(SITE_NAME) failed the test with %q, want %q", failures, want)
	}
	if got := reader.Core("SITE_NAME"); got != "" {
		t.Errorf("Core(SITE_NAME) = %q after the rejected SetCore, want nothing", got)
	}
}

func TestEachFailureIsBlamedOnTheFunctionThatCalledTheSettings(t *testing.T) {
	t.Parallel()

	test := &recorder{}
	NewSettings(test, "testdata/misspelled-key")
	reader := NewSettings(test, eventsDir)
	reader.Text("seats")
	reader.Count("title")
	reader.Flag("title")
	reader.Duration("title")
	reader.Lines("title")
	reader.Secret("title")
	reader.Core("SITE_NAME")
	reader.Set("seats", "many")
	reader.Set("max_seats", "5")
	reader.SetCore("SITE_NAME", "Example")

	blamedFunctions := test.blamedFunctions()
	if len(blamedFunctions) != 11 {
		t.Fatalf("the recorder kept %d failures, want 11: %q", len(blamedFunctions), test.failureTexts())
	}
	for i, function := range blamedFunctions {
		if !strings.HasSuffix(function, ".TestEachFailureIsBlamedOnTheFunctionThatCalledTheSettings") {
			t.Errorf("failure %d, %q, is blamed on %s, want this test, the caller", i, test.failureTexts()[i], function)
		}
	}
}

func TestTheKitsOwnReaderTakesARejectedChangeWithNoTestToFail(t *testing.T) {
	t.Parallel()

	reader, err := newSettings(eventsManifest(t))
	if err != nil {
		t.Fatalf("newSettings() error = %v, want nil", err)
	}

	reader.Set("seats", "many")
	reader.SetCore("SITE_NAME", "Example")

	if got := valuesText(reader); got != eventsDefaults || len(reader.misreads()) != 0 {
		t.Errorf("the settings read %s with the misreads %v after two rejected changes, want the defaults and no misread",
			got, reader.misreads())
	}
}

func TestTheKitsOwnReaderOfSettingsTheSiteRejectsHasNoKeysAndTheReason(t *testing.T) {
	t.Parallel()

	manifest := eventsManifest(t)
	manifest.Settings = []wire.Setting{{Key: "db_seats", Type: "count", Default: "40"}}

	reader, err := newSettings(manifest)

	if want := "settings[0] db_seats: a key must not start with job_ or db_"; errorText(err) != want {
		t.Errorf("newSettings() error = %q, want %q", errorText(err), want)
	}
	if got := reader.Count("db_seats"); got != 0 || len(reader.misreads()) != 1 {
		t.Errorf("Count(db_seats) = %d with the misreads %v, want a reader with no keys", got, reader.misreads())
	}
}
