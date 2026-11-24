// SPDX-License-Identifier: Apache-2.0

package pluginsettings

import (
	"log/slog"
	"maps"
	"reflect"
	"slices"
	"sync"
	"testing"

	"github.com/gopherium/framework/gonsole/testkit"
	"github.com/gopherium/framework/pluginkit/settings"
	"github.com/gopherium/framework/pluginkit/wire"

	"github.com/gopherium/gophenberg/sdk/rules"
)

// titleSettings returns one text setting, title, with the default Notes.
func titleSettings() []wire.Setting {
	return []wire.Setting{{Key: "title", Type: settings.TypeText, Default: "Notes"}}
}

// savedTitle returns values in which plugin notes holds title as a saved text.
func savedTitle(title string) map[string]settings.Values {
	return map[string]settings.Values{
		"notes": {"title": {Type: settings.TypeText, Source: settings.SourceSaved, Text: title}},
	}
}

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

func TestAReaderLentBeforeTheValuesChangeReadsTheNewValues(t *testing.T) {
	t.Parallel()

	set := New(map[string][]wire.Setting{"notes": titleSettings()}, testkit.Getenv(nil), nil)
	notes := set.For("notes")
	if got := notes.Text("title"); got != "Notes" {
		t.Fatalf("notes reads %q for title before the change, want the default Notes", got)
	}

	nextValues := savedTitle("Field Notes")
	set.values.Store(&nextValues)

	if got := notes.Text("title"); got != "Field Notes" {
		t.Errorf("the reader lent before the change reads %q for title, want Field Notes from the new values", got)
	}
}

func TestReadsWhileTheValuesChangeAnswerTheOldOrTheNewValue(t *testing.T) {
	t.Parallel()

	set := New(map[string][]wire.Setting{"notes": titleSettings()}, testkit.Getenv(nil), nil)
	nextValues := savedTitle("Field Notes")

	var reads sync.WaitGroup
	for range 8 {
		reads.Go(func() {
			if got := set.For("notes").Text("title"); !slices.Contains([]string{"Notes", "Field Notes"}, got) {
				t.Errorf("a read during the change answers %q, want Notes or Field Notes", got)
			}
		})
	}
	set.values.Store(&nextValues)
	reads.Wait()
}

func TestNewKeepsTheSchemaAndTheEnvironmentOfAnAcceptedPlugin(t *testing.T) {
	t.Parallel()

	set := New(map[string][]wire.Setting{"notes": {
		{Key: "title", Type: settings.TypeText, Default: "Notes"},
		{Key: "per_page", Type: settings.TypeCount, Default: "10"},
	}}, testkit.Getenv(map[string]string{"GOPHENBERG_PLUGIN_NOTES__TITLE": "Field Notes"}), nil)

	notes := set.plugins["notes"]
	if notes == nil {
		t.Fatal("notes is not kept, want its schema and environment kept")
	}
	keys := make([]string, 0, len(notes.schema.Fields))
	for _, field := range notes.schema.Fields {
		keys = append(keys, field.Key)
	}
	if want := []string{"title", "per_page"}; !slices.Equal(keys, want) {
		t.Errorf("notes keeps a schema of the keys %q, want %q", keys, want)
	}
	want := map[string]string{"GOPHENBERG_PLUGIN_NOTES__TITLE": "Field Notes", "GOPHENBERG_PLUGIN_NOTES__PER_PAGE": ""}
	if !maps.Equal(notes.env, want) {
		t.Errorf("notes keeps the environment %q, want %q", notes.env, want)
	}
}

func TestAPluginThatDeclaresNoSettingIsKnown(t *testing.T) {
	t.Parallel()

	set := New(map[string][]wire.Setting{"gallery": nil}, testkit.Getenv(nil), nil)

	gallery, isKnown := set.plugins["gallery"]
	if !isKnown {
		t.Fatal("gallery is not known, want every plugin handed to New known even one that declares no setting")
	}
	if gallery.rejection != nil {
		t.Errorf("gallery is rejected with %v, want no rejection for a plugin that declares no setting", gallery.rejection)
	}
	if _, hasValues := (*set.values.Load())["gallery"]; !hasValues {
		t.Error("gallery has no values, want its empty values beside the other plugins'")
	}
	if _, isKnown := set.plugins["unlisted"]; isKnown {
		t.Error("unlisted is known, want only the plugins handed to New known")
	}
}

func TestARejectedPluginIsKnownAndKeepsNoValues(t *testing.T) {
	t.Parallel()

	set := New(map[string][]wire.Setting{"notes": {{Key: "per_page", Type: settings.TypeCount, Default: "10"}}},
		testkit.Getenv(map[string]string{"GOPHENBERG_PLUGIN_NOTES__PER_PAGE": "banana"}), nil)

	notes, isKnown := set.plugins["notes"]
	if !isKnown {
		t.Fatal("the rejected notes is not known, want every plugin handed to New known")
	}
	if notes.rejection == nil {
		t.Error("notes keeps no rejection, want the rejection of its per_page")
	}
	if _, hasValues := (*set.values.Load())["notes"]; hasValues {
		t.Error("the rejected notes has values, want none")
	}
}
